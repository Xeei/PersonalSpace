package server_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Xeei/PersonalSpace/internal/homeworksync"
)

// fakeHomeworkCalendar is Google Calendar in memory: calendars by ID, each
// with events by ID.
type fakeHomeworkCalendar struct {
	mu        sync.Mutex
	calendars map[string]map[string]homeworksync.Event
	made      int
	writes    int
	err       error
}

func (f *fakeHomeworkCalendar) id(kind string) string {
	f.made++
	return fmt.Sprintf("%s-%d", kind, f.made)
}

func (f *fakeHomeworkCalendar) Create(_ context.Context, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return "", f.err
	}
	if f.calendars == nil {
		f.calendars = map[string]map[string]homeworksync.Event{}
	}
	id := f.id(name)
	f.calendars[id] = map[string]homeworksync.Event{}
	return id, nil
}

func (f *fakeHomeworkCalendar) List(_ context.Context, calendarID string) ([]homeworksync.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	events, ok := f.calendars[calendarID]
	if !ok {
		return nil, homeworksync.ErrCalendarGone
	}
	var out []homeworksync.Event
	for _, e := range events {
		if e.HomeworkID != "" {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *fakeHomeworkCalendar) write(calendarID string, change func(map[string]homeworksync.Event)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	if f.calendars[calendarID] == nil {
		return homeworksync.ErrCalendarGone
	}
	f.writes++
	change(f.calendars[calendarID])
	return nil
}

func (f *fakeHomeworkCalendar) Insert(_ context.Context, calendarID string, e homeworksync.Event) error {
	return f.write(calendarID, func(events map[string]homeworksync.Event) {
		e.ID = f.id("event")
		events[e.ID] = e
	})
}

func (f *fakeHomeworkCalendar) Update(_ context.Context, calendarID string, e homeworksync.Event) error {
	return f.write(calendarID, func(events map[string]homeworksync.Event) { events[e.ID] = e })
}

func (f *fakeHomeworkCalendar) Delete(_ context.Context, calendarID, eventID string) error {
	return f.write(calendarID, func(events map[string]homeworksync.Event) { delete(events, eventID) })
}

func (f *fakeHomeworkCalendar) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

// change edits the fake's calendars directly, as the owner would in Google Calendar.
func (f *fakeHomeworkCalendar) change(edit func(calendars map[string]map[string]homeworksync.Event)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	edit(f.calendars)
}

// events returns every event of the only calendar, by start and then title.
func (f *fakeHomeworkCalendar) events(t *testing.T) []homeworksync.Event {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calendars) != 1 {
		t.Fatalf("there are %d calendars, want 1", len(f.calendars))
	}
	for _, events := range f.calendars {
		return slices.SortedFunc(maps.Values(events), func(a, b homeworksync.Event) int {
			if c := a.Start.Compare(b.Start); c != 0 {
				return c
			}
			return strings.Compare(a.Title, b.Title)
		})
	}
	return nil
}

func eventTitles(events []homeworksync.Event) []string {
	out := []string{}
	for _, e := range events {
		out = append(out, e.Title)
	}
	return out
}

// waitForSync waits until the Dashboard says the copy stands as wanted.
func waitForSync(t *testing.T, url, want string) {
	t.Helper()
	var got string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		env := getHomework(t, url)
		if env.Data == nil || env.Data.CalendarSync == nil {
			t.Fatal("the Homework Widget doesn't say how the calendar stands")
		}
		if got = *env.Data.CalendarSync; got == want {
			return
		}
	}
	t.Fatalf("calendarSync = %q, want %q", got, want)
}

func TestHomeworkIsCopiedToItsOwnGoogleCalendar(t *testing.T) {
	cal := &fakeHomeworkCalendar{}
	srv := startServerWith(t, serverDeps{homeworkCalendar: cal})
	addHomework(t, srv.URL, `{"title":"No date yet"}`)
	addHomework(t, srv.URL, `{"title":"Essay","dueDate":"2026-12-23"}`)
	addHomework(t, srv.URL, `{"title":"Lab 3","course":"Physics","dueDate":"2026-12-22","dueTime":"17:00","notes":"Bring graphs","priority":"high"}`)
	waitForSync(t, srv.URL, "synced")

	events := cal.events(t)

	if got, want := eventTitles(events), []string{"Due: Lab 3 (Physics)", "Due: Essay"}; !slices.Equal(got, want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
	lab, essay := events[0], events[1]
	if lab.AllDay || lab.Start.Format("2006-01-02 15:04") != "2026-12-22 16:30" || lab.End.Format("2006-01-02 15:04") != "2026-12-22 17:00" {
		t.Errorf("lab = %v to %v, all day %v; want the half hour before it's due", lab.Start, lab.End, lab.AllDay)
	}
	if !strings.Contains(lab.Description, "Bring graphs") || !strings.Contains(lab.Description, "High priority") {
		t.Errorf("lab description = %q, want its notes and priority", lab.Description)
	}
	if !essay.AllDay || essay.Start.Format(time.DateOnly) != "2026-12-23" || essay.End.Format(time.DateOnly) != "2026-12-24" {
		t.Errorf("essay = %v to %v, all day %v; want the whole of 23 December", essay.Start, essay.End, essay.AllDay)
	}
	if !lab.Remind || !essay.Remind {
		t.Error("open homework has no reminder")
	}
}

func TestHomeworkCalendarFollowsDoneAndDeleted(t *testing.T) {
	cal := &fakeHomeworkCalendar{}
	srv := startServerWith(t, serverDeps{homeworkCalendar: cal})
	essay := addHomework(t, srv.URL, `{"title":"Essay","dueDate":"2026-12-23"}`)
	quiz := addHomework(t, srv.URL, `{"title":"Quiz","dueDate":"2026-12-24"}`)
	waitForSync(t, srv.URL, "synced")

	send(t, "PATCH", srv.URL+"/api/homework/"+essay.ID, `{"done":true}`)
	send(t, "DELETE", srv.URL+"/api/homework/"+quiz.ID, "")
	waitForSync(t, srv.URL, "synced")

	events := cal.events(t)
	if got := eventTitles(events); !slices.Equal(got, []string{"✓ Essay"}) {
		t.Fatalf("events = %q, want only the ticked Essay", got)
	}
	if events[0].Remind {
		t.Error("done homework still has a reminder")
	}

	send(t, "PATCH", srv.URL+"/api/homework/"+essay.ID, `{"done":false}`)
	waitForSync(t, srv.URL, "synced")
	if got := eventTitles(cal.events(t)); !slices.Equal(got, []string{"Due: Essay"}) {
		t.Errorf("events = %q, want Essay open again", got)
	}
}

func TestHomeworkCalendarIsPutRightButTheOwnersEventsStay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "homework.json")
	cal := &fakeHomeworkCalendar{}
	srv := startServerWith(t, serverDeps{homeworkCalendar: cal, homeworkPath: path})
	addHomework(t, srv.URL, `{"title":"Essay","dueDate":"2026-12-23"}`)
	waitForSync(t, srv.URL, "synced")
	cal.change(func(calendars map[string]map[string]homeworksync.Event) {
		for _, events := range calendars {
			for id, e := range events {
				e.Title = "Moved on the phone"
				e.Start, e.End = e.Start.AddDate(0, 0, 3), e.End.AddDate(0, 0, 3)
				events[id] = e
				e.ID = "copy"
				events["copy"] = e
			}
			events["own"] = homeworksync.Event{ID: "own", Title: "Study group", Start: at(14, 0).AddDate(0, 1, 0)}
		}
	})

	// The Dashboard starts again, and finds the calendar it made.
	again := startServerWith(t, serverDeps{homeworkCalendar: cal, homeworkPath: path})
	waitForSync(t, again.URL, "synced")

	events := cal.events(t)
	if got, want := eventTitles(events), []string{"Due: Essay", "Study group"}; !slices.Equal(got, want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
	if got := events[0].Start.Format(time.DateOnly); got != "2026-12-23" {
		t.Errorf("Essay is on %s, want it back on 2026-12-23", got)
	}
}

func TestHomeworkCalendarIsNotWrittenWhenNothingChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "homework.json")
	cal := &fakeHomeworkCalendar{}
	srv := startServerWith(t, serverDeps{homeworkCalendar: cal, homeworkPath: path})
	addHomework(t, srv.URL, `{"title":"Essay","course":"History","dueDate":"2026-12-23","dueTime":"09:00"}`)
	waitForSync(t, srv.URL, "synced")

	again := startServerWith(t, serverDeps{homeworkCalendar: cal, homeworkPath: path})
	waitForSync(t, again.URL, "synced")

	cal.mu.Lock()
	defer cal.mu.Unlock()
	if cal.writes != 1 {
		t.Errorf("the calendar was written %d times, want once", cal.writes)
	}
}

func TestDeletedHomeworkCalendarIsMadeAgain(t *testing.T) {
	cal := &fakeHomeworkCalendar{}
	srv := startServerWith(t, serverDeps{homeworkCalendar: cal})
	addHomework(t, srv.URL, `{"title":"Essay","dueDate":"2026-12-23"}`)
	waitForSync(t, srv.URL, "synced")
	cal.change(func(calendars map[string]map[string]homeworksync.Event) { clear(calendars) })

	addHomework(t, srv.URL, `{"title":"Quiz","dueDate":"2026-12-24"}`)
	waitForSync(t, srv.URL, "synced")

	if got, want := eventTitles(cal.events(t)), []string{"Due: Essay", "Due: Quiz"}; !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
}

func TestHomeworkIsSavedWhenGoogleFailsAndCopiedLater(t *testing.T) {
	clock := &fakeClock{now: at(14, 12)}
	cal := &fakeHomeworkCalendar{err: errors.New("no network")}
	srv := startServerWith(t, serverDeps{homeworkCalendar: cal, clock: clock})

	addHomework(t, srv.URL, `{"title":"Essay","dueDate":"2026-12-23"}`)
	waitForSync(t, srv.URL, "failed")
	if got := homeworkTitles(getHomework(t, srv.URL).Data.Open); !slices.Equal(got, []string{"Essay"}) {
		t.Fatalf("open = %q, want Essay saved anyway", got)
	}

	cal.fail(nil)
	clock.Advance(time.Minute)
	waitForSync(t, srv.URL, "synced")
	if got := eventTitles(cal.events(t)); !slices.Equal(got, []string{"Due: Essay"}) {
		t.Errorf("events = %q, want Essay copied later", got)
	}
}

func TestHomeworkCalendarAsksForSignIn(t *testing.T) {
	for name, err := range map[string]error{
		"not signed in":       fmt.Errorf("no token: %w", homeworksync.ErrNotSetUp),
		"permission unticked": homeworksync.ErrNotAllowed,
	} {
		t.Run(name, func(t *testing.T) {
			srv := startServerWith(t, serverDeps{homeworkCalendar: &fakeHomeworkCalendar{err: err}})
			addHomework(t, srv.URL, `{"title":"Essay","dueDate":"2026-12-23"}`)
			waitForSync(t, srv.URL, "signIn")
		})
	}
}

func TestHomeworkSaysNothingAboutTheCalendarWhenTurnedOff(t *testing.T) {
	srv := startServer(t)
	addHomework(t, srv.URL, `{"title":"Essay","dueDate":"2026-12-23"}`)

	if got := getHomework(t, srv.URL).Data.CalendarSync; got != nil {
		t.Errorf("calendarSync = %q, want none", *got)
	}
}
