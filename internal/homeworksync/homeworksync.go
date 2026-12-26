// Package homeworksync copies Homework to a Google calendar of its own, so the
// owner sees it on their phone. It goes one way: Homework is what counts, and
// the calendar is made to match it (ADR 0004).
package homeworksync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Xeei/PersonalSpace/internal/homework"
)

// CalendarName is what the calendar is called in Google Calendar.
const CalendarName = "Homework"

const (
	// interval is how often the calendar is compared even when nothing changed,
	// which also repeats a copy that failed.
	interval = 15 * time.Minute
	// retryAfter is how soon a failed copy may be repeated when the owner looks.
	retryAfter = time.Minute
	// timeout bounds one comparison.
	timeout = 2 * time.Minute
	// shown is how long before the due time a timed event starts.
	shown = 30 * time.Minute
)

// Errors a Calendar returns when something other than a retry is needed.
var (
	// ErrNotSetUp means the owner hasn't signed in to Google, or has to again.
	ErrNotSetUp = errors.New("not signed in to Google")
	// ErrNotAllowed means the sign-in doesn't allow a calendar for Homework:
	// it's from before the Dashboard asked, or the owner left it unticked.
	ErrNotAllowed = errors.New("the Google sign-in doesn't allow a Homework calendar")
	// ErrCalendarGone means there is no calendar with the given ID.
	ErrCalendarGone = errors.New("the Homework calendar no longer exists")
)

// Event is one piece of Homework in the calendar.
type Event struct {
	// ID is Google's; blank on an event that isn't there yet.
	ID string
	// HomeworkID says which Homework it is.
	HomeworkID  string
	Title       string
	Description string
	Start, End  time.Time
	AllDay      bool
	// Remind is off for Homework that's done.
	Remind bool
}

// Calendar is Google Calendar, limited to calendars the Dashboard made. The
// real one is a thin adapter; tests use a fake.
type Calendar interface {
	// Create makes a calendar and returns its ID.
	Create(ctx context.Context, name string) (string, error)
	// List returns the calendar's events that carry a HomeworkID. Remind isn't filled in.
	List(ctx context.Context, calendarID string) ([]Event, error)
	Insert(ctx context.Context, calendarID string, e Event) error
	Update(ctx context.Context, calendarID string, e Event) error
	Delete(ctx context.Context, calendarID, eventID string) error
}

// State is how the calendar stands compared with Homework.
type State string

const (
	// StateWaiting means a change is still being copied.
	StateWaiting State = "waiting"
	// StateSynced means the calendar matched Homework at the last comparison.
	StateSynced State = "synced"
	// StateSignIn means the owner has to sign in to Google, again or for the first time.
	StateSignIn State = "signIn"
	// StateFailed means the last copy failed and will be repeated.
	StateFailed State = "failed"
)

// Syncer keeps the calendar matching Homework.
type Syncer struct {
	store    *homework.Store
	calendar Calendar
	now      func() time.Time
	wake     chan struct{}

	mu sync.Mutex
	// asked counts requests to copy, done is the latest one that was handled.
	asked, done int
	lastErr     error
	lastAt      time.Time
}

// New returns a Syncer, which does nothing until Run.
func New(store *homework.Store, calendar Calendar, now func() time.Time) *Syncer {
	return &Syncer{store: store, calendar: calendar, now: now, wake: make(chan struct{}, 1), asked: 1}
}

// Run copies now, after every change and every 15 minutes, until ctx ends.
func (s *Syncer) Run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		s.once(ctx)
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-ticker.C:
		}
	}
}

func (s *Syncer) once(ctx context.Context) {
	s.mu.Lock()
	handling := s.asked
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	err := s.sync(ctx)
	if err != nil && !errors.Is(err, ErrNotSetUp) && !errors.Is(err, ErrNotAllowed) {
		log.Printf("homework calendar: %v", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.done, s.lastErr, s.lastAt = handling, err, s.now()
}

// Changed says that Homework changed and has to be copied.
func (s *Syncer) Changed() {
	s.mu.Lock()
	s.asked++
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default: // already about to run
	}
}

// State returns how the calendar stands. The owner is looking, so a copy that
// failed a while ago is tried again.
func (s *Syncer) State() State {
	s.mu.Lock()
	waiting, err := s.done < s.asked, s.lastErr
	again := !waiting && err != nil && s.now().Sub(s.lastAt) >= retryAfter
	s.mu.Unlock()
	if again {
		s.Changed()
	}
	switch {
	case waiting:
		return StateWaiting
	case err == nil:
		return StateSynced
	case errors.Is(err, ErrNotSetUp), errors.Is(err, ErrNotAllowed):
		return StateSignIn
	default:
		return StateFailed
	}
}

// sync makes the calendar match Homework. It compares everything each time, so
// whatever went wrong before is put right, and events the owner added to the
// calendar themselves are left alone.
func (s *Syncer) sync(ctx context.Context) error {
	items, err := s.store.List()
	if err != nil {
		return err
	}
	calendarID, err := s.store.CalendarID()
	if err != nil {
		return err
	}
	var existing []Event
	if calendarID != "" {
		existing, err = s.calendar.List(ctx, calendarID)
		if errors.Is(err, ErrCalendarGone) {
			calendarID = ""
		} else if err != nil {
			return err
		}
	}

	wanted := map[string]Event{}
	for _, it := range items {
		if e, ok := eventFor(it, s.now().Location()); ok {
			wanted[it.ID] = e
		}
	}
	if calendarID == "" {
		if len(wanted) == 0 {
			// Still find out whether the sign-in allows it, so the owner is told now.
			if checker, ok := s.calendar.(interface{ Check(context.Context) error }); ok {
				return checker.Check(ctx)
			}
			return nil
		}
		if calendarID, err = s.calendar.Create(ctx, CalendarName); err != nil {
			return err
		}
		if err := s.store.SetCalendarID(calendarID); err != nil {
			return err
		}
	}

	for _, e := range existing {
		want, ok := wanted[e.HomeworkID]
		if !ok {
			// Its Homework is deleted or has no due date any more, or this is a second copy.
			if err := s.calendar.Delete(ctx, calendarID, e.ID); err != nil {
				return fmt.Errorf("deleting an event: %w", err)
			}
			continue
		}
		delete(wanted, e.HomeworkID)
		if !same(e, want) {
			want.ID = e.ID
			if err := s.calendar.Update(ctx, calendarID, want); err != nil {
				return fmt.Errorf("updating an event: %w", err)
			}
		}
	}
	missing := make([]Event, 0, len(wanted))
	for _, e := range wanted {
		missing = append(missing, e)
	}
	slices.SortFunc(missing, func(a, b Event) int {
		return cmp.Or(a.Start.Compare(b.Start), cmp.Compare(a.HomeworkID, b.HomeworkID))
	})
	for _, e := range missing {
		if err := s.calendar.Insert(ctx, calendarID, e); err != nil {
			return fmt.Errorf("adding an event: %w", err)
		}
	}
	return nil
}

func same(a, b Event) bool {
	return a.Title == b.Title && a.Description == b.Description && a.AllDay == b.AllDay &&
		a.Start.Equal(b.Start) && a.End.Equal(b.End)
}

// eventFor is Homework as an event: the whole day when it has no due time, or
// else the half hour that ends when it's due. Without a due date there is none.
func eventFor(it homework.Item, loc *time.Location) (Event, bool) {
	day, err := time.ParseInLocation(time.DateOnly, it.DueDate, loc)
	if err != nil {
		return Event{}, false
	}
	e := Event{HomeworkID: it.ID, AllDay: true, Start: day, End: day.AddDate(0, 0, 1), Remind: !it.Done}
	if it.DueTime != "" {
		due, err := time.ParseInLocation(time.DateOnly+" 15:04", it.DueDate+" "+it.DueTime, loc)
		if err != nil {
			return Event{}, false
		}
		e.AllDay, e.Start, e.End = false, due.Add(-shown), due
	}

	e.Title = it.Title
	if it.Course != "" {
		e.Title += " (" + it.Course + ")"
	}
	if it.Done {
		e.Title = "✓ " + e.Title
	} else {
		e.Title = "Due: " + e.Title
	}
	var about []string
	if it.Notes != "" {
		about = append(about, it.Notes)
	}
	if it.Priority == homework.PriorityHigh {
		about = append(about, "High priority")
	}
	about = append(about, "From PersonalSpace. Change it there: changes made here are overwritten.")
	e.Description = strings.Join(about, "\n\n")
	return e, true
}
