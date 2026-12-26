package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Xeei/PersonalSpace/internal/calendar"
	"github.com/Xeei/PersonalSpace/internal/github"
	"github.com/Xeei/PersonalSpace/internal/homework"
)

const (
	// dayLayout writes a day with its weekday: "2026-12-21 Mon".
	dayLayout = "2006-01-02 Mon"
	// monthsAhead is how far ahead the calendar can be looked at.
	monthsAhead = 6
	// maxEvents keeps one lookup of a busy calendar to a sensible size.
	maxEvents = 400
	// maxDone is how many finished homework items are shared, newest first.
	maxDone = 20
	// An evening is free when no timed event overlaps these hours.
	eveningStart, eveningEnd = 18, 22
)

// Sources is where the tools read the Dashboard's information.
type Sources struct {
	// Events lists the calendar events that overlap [from, to).
	Events func(ctx context.Context, from, to time.Time) ([]calendar.Event, error)
	// GitHub returns every configured owner's lists as the GitHub Widget has them.
	GitHub func(ctx context.Context) (GitHubLists, error)
	// Homework lists every item.
	Homework func() ([]homework.Item, error)
}

// GitHubLists is the GitHub Widget's information.
type GitHubLists struct {
	Owners    []github.OwnerLists
	FetchedAt time.Time
	// Stale is set when GitHub couldn't be reached since FetchedAt.
	Stale bool
}

// tool is a Tool the Chat can run.
type tool struct {
	Tool
	// area is what the owner calls the information it reads.
	area string
	run  func(ctx context.Context, arguments string) (any, error)
}

func (s Sources) tools(now time.Time) []tool {
	none := map[string]any{"type": "object", "properties": map[string]any{}}
	date := func(description string) map[string]any {
		return map[string]any{"type": "string", "description": description}
	}
	return []tool{
		{
			Tool: Tool{
				Name:        "get_calendar",
				Description: fmt.Sprintf("The owner's calendar events between two days, both included, from today up to %d months ahead. Also counts the free days and free evenings (%d:00-%d:00) in that stretch.", monthsAhead, eveningStart, eveningEnd),
				Parameters: map[string]any{
					"type":     "object",
					"required": []string{"from", "to"},
					"properties": map[string]any{
						"from": date("First day, YYYY-MM-DD"),
						"to":   date("Last day, YYYY-MM-DD"),
					},
				},
			},
			area: "Calendar",
			run:  func(ctx context.Context, args string) (any, error) { return s.calendar(ctx, args, now) },
		},
		{
			Tool: Tool{
				Name:        "get_github",
				Description: "Open pull requests that are the owner's own (role mine, with CI status) or wait for the owner's review (role review), and open issues assigned to the owner, from the owner's personal GitHub account.",
				Parameters:  none,
			},
			area: "GitHub",
			run:  func(ctx context.Context, _ string) (any, error) { return s.github(ctx, now) },
		},
		{
			Tool: Tool{
				Name:        "get_homework",
				Description: "All of the owner's university homework still to do, soonest due first, and what was finished lately.",
				Parameters:  none,
			},
			area: "Homework",
			run:  func(context.Context, string) (any, error) { return s.homework(now) },
		},
	}
}

type calendarResult struct {
	From string `json:"from"`
	To   string `json:"to"`
	Days int    `json:"days"`
	// FreeDays and FreeEvenings ignore all-day events, which are often only reminders.
	FreeDays         int             `json:"daysWithoutTimedEvents"`
	FreeEvenings     int             `json:"freeEvenings"`
	FreeEveningDates []string        `json:"freeEveningDates,omitempty"`
	Events           []calendarEvent `json:"events"`
	LeftOut          int             `json:"laterEventsLeftOut,omitempty"`
}

type calendarEvent struct {
	Title string `json:"title"`
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
	// FirstDay and LastDay are set on all-day events in place of Start and End.
	FirstDay string `json:"firstDay,omitempty"`
	LastDay  string `json:"lastDay,omitempty"`
}

func (s Sources) calendar(ctx context.Context, arguments string, now time.Time) (any, error) {
	var args struct{ From, To string }
	if err := json.Unmarshal([]byte(arguments), &args); err != nil {
		return nil, toolError("the arguments are not valid JSON")
	}
	loc := now.Location()
	from, err1 := time.ParseInLocation(time.DateOnly, args.From, loc)
	last, err2 := time.ParseInLocation(time.DateOnly, args.To, loc)
	if err1 != nil || err2 != nil {
		return nil, toolError("from and to must be dates like 2026-12-31")
	}
	// Outside the allowed stretch, the nearest days in it are used; the result says which.
	today := day(now, 0)
	limit := lastDay(now)
	if from.Before(today) {
		from = today
	}
	if last.After(limit) {
		last = limit
	}
	if last.Before(from) {
		return nil, toolError(fmt.Sprintf("only days from %s to %s can be looked at, and from can't be after to", today.Format(time.DateOnly), limit.Format(time.DateOnly)))
	}

	events, err := s.Events(ctx, from, day(last, 1))
	if errors.Is(err, calendar.ErrNotSetUp) {
		return nil, toolError("Google Calendar isn't connected. The owner can connect it with: personalspace auth google")
	}
	if err != nil {
		return nil, err
	}
	events = slices.DeleteFunc(slices.Clone(events), func(e calendar.Event) bool { return e.Response == calendar.Declined })
	slices.SortStableFunc(events, func(a, b calendar.Event) int { return a.Start.Compare(b.Start) })

	res := calendarResult{From: from.Format(dayLayout), To: last.Format(dayLayout), Events: []calendarEvent{}}
	for d := from; !d.After(last); d = day(d, 1) {
		res.Days++
		if !busy(events, d, day(d, 1)) {
			res.FreeDays++
		}
		if !busy(events, hour(d, eveningStart), hour(d, eveningEnd)) {
			res.FreeEvenings++
			res.FreeEveningDates = append(res.FreeEveningDates, d.Format(dayLayout))
		}
	}
	if res.Days > 31 {
		res.FreeEveningDates = nil // too many to be useful
	}
	if len(events) > maxEvents {
		res.LeftOut = len(events) - maxEvents
		events = events[:maxEvents]
	}
	for _, e := range events {
		out := calendarEvent{Title: e.Title}
		if out.Title == "" {
			out.Title = "(No title)"
		}
		start, end := e.Start.In(loc), e.End.In(loc)
		if e.AllDay {
			// An all-day event ends at the start of the day after its last one.
			out.FirstDay, out.LastDay = start.Format(dayLayout), end.Add(-time.Second).Format(dayLayout)
		} else {
			out.Start, out.End = start.Format(dayLayout+" 15:04"), end.Format(dayLayout+" 15:04")
		}
		res.Events = append(res.Events, out)
	}
	return res, nil
}

// lastDay is the last day of the calendar the Chat can look at.
func lastDay(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month()+monthsAhead, now.Day(), 0, 0, 0, 0, now.Location())
}

// day is midnight n days after t's day; hour is an hour on t's day. Both are
// built from the date, so a clock change can't shift them.
func day(t time.Time, n int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()+n, 0, 0, 0, 0, t.Location())
}

func hour(t time.Time, h int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), h, 0, 0, 0, t.Location())
}

// busy reports whether a timed event overlaps [from, to).
func busy(events []calendar.Event, from, to time.Time) bool {
	return slices.ContainsFunc(events, func(e calendar.Event) bool {
		return !e.AllDay && e.Start.Before(to) && e.End.After(from)
	})
}

type githubResult struct {
	PullRequests []pullRequest `json:"pullRequests"`
	Issues       []issue       `json:"assignedIssues"`
	AsOf         string        `json:"asOf"`
	Old          string        `json:"old,omitempty"`
	LeftOut      string        `json:"leftOut,omitempty"`
}

type pullRequest struct {
	Repository string          `json:"repository"`
	Number     int             `json:"number"`
	Title      string          `json:"title"`
	Role       github.Role     `json:"role"`
	CIStatus   github.CIStatus `json:"ciStatus,omitempty"`
	UpdatedAt  string          `json:"updatedAt"`
}

type issue struct {
	Repository string                 `json:"repository"`
	Number     int                    `json:"number"`
	Title      string                 `json:"title"`
	Statuses   []github.ProjectStatus `json:"projectStatuses,omitempty"`
	UpdatedAt  string                 `json:"updatedAt"`
}

func (s Sources) github(ctx context.Context, now time.Time) (any, error) {
	lists, err := s.GitHub(ctx)
	switch {
	case errors.Is(err, github.ErrNotSetUp):
		return nil, toolError("GitHub isn't connected. The GitHub page says which command to run")
	case errors.Is(err, github.ErrTokenRefused):
		return nil, toolError("GitHub refused the stored token. The GitHub page says which command to run")
	case err != nil:
		return nil, err
	}
	// Organizations' work is not the owner's to share, so it never reaches the
	// Model. Only a user account has a contribution calendar.
	personal := slices.DeleteFunc(slices.Clone(lists.Owners), func(o github.OwnerLists) bool { return o.Lists.Contributions == nil })

	layout := dayLayout + " 15:04"
	view := github.BuildView(personal, now)
	res := githubResult{PullRequests: []pullRequest{}, Issues: []issue{}, AsOf: lists.FetchedAt.In(now.Location()).Format(layout)}
	for _, pr := range view.PullRequests {
		res.PullRequests = append(res.PullRequests, pullRequest{pr.Repository, pr.Number, pr.Title, pr.Role, pr.CIStatus, pr.UpdatedAt.In(now.Location()).Format(layout)})
	}
	for _, is := range view.AssignedIssues {
		res.Issues = append(res.Issues, issue{is.Repository, is.Number, is.Title, is.ProjectStatuses, is.UpdatedAt.In(now.Location()).Format(layout)})
	}
	if lists.Stale {
		res.Old = "GitHub can't be reached, so this is from " + res.AsOf
	}
	if len(personal) < len(lists.Owners) {
		res.LeftOut = "Work in organizations is not shared with this chat. The GitHub page shows it"
	}
	return res, nil
}

type homeworkResult struct {
	OpenCount    int            `json:"openCount"`
	OverdueCount int            `json:"overdueCount"`
	Open         []homeworkItem `json:"open"`
	Done         []homeworkItem `json:"recentlyDone"`
}

type homeworkItem struct {
	Title    string `json:"title"`
	Course   string `json:"course,omitempty"`
	Due      string `json:"due,omitempty"`
	DaysLeft *int   `json:"daysLeft,omitempty"`
	Overdue  bool   `json:"overdue,omitempty"`
	Priority string `json:"priority,omitempty"`
	Notes    string `json:"notes,omitempty"`
}

func (s Sources) homework(now time.Time) (any, error) {
	items, err := s.Homework()
	if err != nil {
		return nil, err
	}
	view := homework.BuildView(items, now)
	res := homeworkResult{OpenCount: len(view.Open), Open: []homeworkItem{}, Done: []homeworkItem{}}
	for _, it := range view.Open {
		if it.IsOverdue {
			res.OverdueCount++
		}
		res.Open = append(res.Open, homeworkResultItem(it))
	}
	for _, it := range view.Done[:min(len(view.Done), maxDone)] {
		done := homeworkResultItem(it)
		done.DaysLeft = nil // says nothing once it's done
		res.Done = append(res.Done, done)
	}
	return res, nil
}

func homeworkResultItem(it homework.ViewItem) homeworkItem {
	out := homeworkItem{Title: it.Title, Course: it.Course, DaysLeft: it.DaysLeft, Overdue: it.IsOverdue, Priority: it.Priority, Notes: it.Notes}
	if due, err := time.Parse(time.DateOnly, it.DueDate); err == nil {
		out.Due = due.Format(dayLayout)
		if it.DueTime != "" {
			out.Due += " " + it.DueTime
		}
	}
	return out
}
