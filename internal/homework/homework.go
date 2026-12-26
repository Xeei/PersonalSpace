// Package homework is the Homework Widget: the owner's university homework,
// kept on this Mac, and the conversation that turns what the owner says into
// one homework item.
package homework

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Priorities an item can have.
const (
	PriorityLow    = "low"
	PriorityNormal = "normal"
	PriorityHigh   = "high"
)

const (
	dateLayout = "2006-01-02"
	timeLayout = "15:04"
)

// Details are what the owner notes about one piece of homework. While a
// conversation is still collecting them, any of them can be blank.
type Details struct {
	Title  string `json:"title"`
	Course string `json:"course"`
	// DueDate is a day in the Mac's time zone, "2026-12-31"; blank when there is none.
	DueDate string `json:"dueDate"`
	// DueTime is a time on DueDate, "17:00"; blank means the end of that day.
	DueTime string `json:"dueTime"`
	Notes   string `json:"notes"`
	// Priority is one of the priorities above, or blank when not known yet.
	Priority string `json:"priority"`
}

// Clean trims every detail and refuses a due date, due time or priority that
// isn't valid. It allows blanks.
func (d Details) Clean() (Details, error) {
	for _, s := range []*string{&d.Title, &d.Course, &d.DueDate, &d.DueTime, &d.Notes, &d.Priority} {
		*s = strings.TrimSpace(*s)
	}
	if d.DueDate != "" {
		if _, err := time.Parse(dateLayout, d.DueDate); err != nil {
			return Details{}, fmt.Errorf("due date %q is not a date like 2026-12-31", d.DueDate)
		}
	}
	if d.DueTime != "" {
		// The length check refuses "9:00", which would sort after "10:00".
		if _, err := time.Parse(timeLayout, d.DueTime); err != nil || len(d.DueTime) != len(timeLayout) {
			return Details{}, fmt.Errorf("due time %q is not a time like 17:00", d.DueTime)
		}
		if d.DueDate == "" {
			return Details{}, errors.New("a due time needs a due date")
		}
	}
	if !slices.Contains([]string{"", PriorityLow, PriorityNormal, PriorityHigh}, d.Priority) {
		return Details{}, fmt.Errorf("priority %q is not low, normal or high", d.Priority)
	}
	return d, nil
}

// Item is one saved piece of homework.
type Item struct {
	ID string `json:"id"`
	Details
	Done      bool      `json:"done"`
	CreatedAt time.Time `json:"createdAt"`
}

// View is what the Homework Widget shows.
type View struct {
	// Open is the homework still to do, soonest due first and undated last.
	Open []ViewItem `json:"open"`
	// Done is the finished homework, newest first.
	Done []ViewItem `json:"done"`
}

// ViewItem is an item with what depends on the current time.
type ViewItem struct {
	Item
	// IsOverdue is set on open homework whose due time has passed.
	IsOverdue bool `json:"isOverdue"`
	// DaysLeft counts calendar days from today to the due date; absent without one.
	DaysLeft *int `json:"daysLeft,omitempty"`
}

// BuildView builds the Widget's view of items at the current time, in now's time zone.
func BuildView(items []Item, now time.Time) View {
	view := View{Open: []ViewItem{}, Done: []ViewItem{}}
	for _, it := range items {
		v := ViewItem{Item: it}
		if due, err := time.Parse(dateLayout, it.DueDate); err == nil {
			// Both days are taken at midnight UTC, so a clock change can't make a short day.
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
			days := int(due.Sub(today).Hours() / 24)
			v.DaysLeft = &days
			v.IsOverdue = !it.Done && (days < 0 ||
				days == 0 && it.DueTime != "" && it.DueTime <= now.Format(timeLayout))
		}
		if it.Done {
			view.Done = append(view.Done, v)
		} else {
			view.Open = append(view.Open, v)
		}
	}
	slices.SortStableFunc(view.Open, func(a, b ViewItem) int {
		return cmp.Or(
			cmp.Compare(dueKey(a.Details), dueKey(b.Details)),
			cmp.Compare(priorityRank(a.Priority), priorityRank(b.Priority)),
			a.CreatedAt.Compare(b.CreatedAt),
		)
	})
	slices.SortStableFunc(view.Done, func(a, b ViewItem) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return view
}

// dueKey sorts by due time: a day without a time counts as its end, and no
// date at all comes after every date.
func dueKey(d Details) string {
	return cmp.Or(d.DueDate, "9999-99-99") + " " + cmp.Or(d.DueTime, "24:00")
}

func priorityRank(p string) int {
	switch p {
	case PriorityHigh:
		return 0
	case PriorityLow:
		return 2
	default:
		return 1
	}
}

// Courses lists the courses used so far, latest first, so the conversation can
// reuse their names.
func Courses(items []Item) []string {
	courses := []string{}
	for _, it := range slices.Backward(items) {
		if it.Course != "" && !slices.Contains(courses, it.Course) {
			courses = append(courses, it.Course)
		}
	}
	return courses
}

// Errors an Assistant returns when the owner has to do something about it.
var (
	// ErrNotSetUp means no API key is stored.
	ErrNotSetUp = errors.New("no API key stored")
	// ErrKeyRefused means the service refused the stored API key.
	ErrKeyRefused = errors.New("API key refused")
	// ErrNoBalance means the account behind the API key has run out of credit.
	ErrNoBalance = errors.New("no balance left")
)

// Assistant asks the owner about one piece of homework and reads the answers.
type Assistant interface {
	Reply(ctx context.Context, c Conversation) (Reply, error)
}

// Who wrote a message.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// Message is one message of the conversation.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Conversation is everything the Assistant needs for its next reply.
type Conversation struct {
	// Messages end with the owner's latest one.
	Messages []Message
	// Draft holds the details collected so far.
	Draft Details
	// Courses are the names used before.
	Courses []string
	Now     time.Time
}

// Step is where the conversation stands after a reply.
type Step string

const (
	// StepAsk means a detail is still missing and the reply asks for it.
	StepAsk Step = "ask"
	// StepConfirm means the draft is complete and the reply asks whether to save it.
	StepConfirm Step = "confirm"
	// StepSave means the owner agreed to save the draft.
	StepSave Step = "save"
)

// Reply is the Assistant's next message with the updated draft.
type Reply struct {
	Message string  `json:"message"`
	Draft   Details `json:"draft"`
	Step    Step    `json:"step"`
	// Suggestions are short answers the owner can pick instead of typing.
	Suggestions []string `json:"suggestions"`
}

// Guard keeps the Assistant from saving anything the owner hasn't seen: a save
// counts only when the owner was asked about exactly this draft. shown is the
// draft the owner last saw, and confirming whether they were asked to save it.
func Guard(r Reply, shown Details, confirming bool) Reply {
	if r.Draft.Title == "" {
		if r.Step != StepAsk {
			r.Step, r.Message, r.Suggestions = StepAsk, "What's the homework called?", nil
		}
	} else if r.Step == StepSave && !(confirming && r.Draft == shown) {
		r.Step, r.Message, r.Suggestions = StepConfirm, "Here's what I have. Should I save it?", nil
	}
	if r.Suggestions == nil {
		r.Suggestions = []string{}
	}
	return r
}
