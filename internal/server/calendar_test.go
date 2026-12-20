package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/Xeei/PersonalSpace/internal/calendar"
)

var bangkok = mustLoadLocation("Asia/Bangkok")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// at is a time on Monday 21 December 2026 in Bangkok.
func at(hour, minute int) time.Time {
	return time.Date(2026, 12, 21, hour, minute, 0, 0, bangkok)
}

// fakeCalendar is a calendar.Source that returns canned events from the asked-for
// calendars and window, as Google does, or an error.
type fakeCalendar struct {
	events []calendar.Event
	err    error
}

func (f *fakeCalendar) Events(_ context.Context, calendarIDs []string, from, to time.Time) ([]calendar.Event, error) {
	if f.err != nil {
		return nil, f.err
	}
	var out []calendar.Event
	for _, e := range f.events {
		if !slices.Contains(calendarIDs, e.CalendarID) {
			continue
		}
		if e.End.After(from) && e.Start.Before(to) {
			out = append(out, e)
		}
	}
	return out, nil
}

// calendarEnvelope is the Calendar endpoint's JSON, as the frontend reads it.
type calendarEnvelope struct {
	State       string     `json:"state"`
	FetchedAt   *time.Time `json:"fetchedAt"`
	NextRetryAt *time.Time `json:"nextRetryAt"`
	Data        []struct {
		Date         string          `json:"date"`
		AllDayEvents []calendarEvent `json:"allDayEvents"`
		TimedEvents  []calendarEvent `json:"timedEvents"`
	} `json:"data"`
	Problem *struct {
		Message string `json:"message"`
		Command string `json:"command"`
	} `json:"problem"`
}

type calendarEvent struct {
	Title       string    `json:"title"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Link        string    `json:"link"`
	MeetingLink string    `json:"meetingLink"`
}

func getCalendar(t *testing.T, url string) calendarEnvelope {
	t.Helper()
	res, body := get(t, url+"/api/calendar")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", res.StatusCode, body)
	}
	var env calendarEnvelope
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("decoding %s: %v", body, err)
	}
	return env
}

func TestCalendarShowsTodaysEventsFromConfiguredCalendars(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Daily standup", Start: at(9, 30), End: at(9, 45),
			Link: "https://calendar.google.com/event?eid=1", MeetingLink: "https://meet.google.com/abc"},
		{ID: "2", CalendarID: "team", Title: "1:1 with manager", Start: at(14, 0), End: at(14, 30),
			Link: "https://calendar.google.com/event?eid=2"},
		{ID: "3", CalendarID: "primary", Title: "Sprint 14 ends", AllDay: true,
			Start: at(0, 0), End: at(0, 0).AddDate(0, 0, 1), Link: "https://calendar.google.com/event?eid=3"},
		{ID: "4", CalendarID: "noisy", Title: "Not a chosen calendar", Start: at(10, 0), End: at(11, 0)},
		{ID: "5", CalendarID: "primary", Title: "Tomorrow", Start: at(9, 0).AddDate(0, 0, 1), End: at(10, 0).AddDate(0, 0, 1)},
	}}
	now := at(14, 12)
	srv := startServerWith(t, serverDeps{calendar: cal, calendarIDs: []string{"primary", "team"}, now: now})

	env := getCalendar(t, srv.URL)

	if env.State != "loaded" {
		t.Fatalf("state = %q, want loaded", env.State)
	}
	if env.FetchedAt == nil || !env.FetchedAt.Equal(now) {
		t.Errorf("fetchedAt = %v, want %v", env.FetchedAt, now)
	}
	if env.Problem != nil {
		t.Errorf("problem = %+v, want none", env.Problem)
	}
	if len(env.Data) != 1 {
		t.Fatalf("got %d days, want just today", len(env.Data))
	}
	today := env.Data[0]
	if today.Date != "2026-12-21" {
		t.Errorf("date = %q, want 2026-12-21", today.Date)
	}
	wantTimed := []calendarEvent{
		{Title: "Daily standup", Start: at(9, 30), End: at(9, 45),
			Link: "https://calendar.google.com/event?eid=1", MeetingLink: "https://meet.google.com/abc"},
		{Title: "1:1 with manager", Start: at(14, 0), End: at(14, 30),
			Link: "https://calendar.google.com/event?eid=2"},
	}
	if !equalEvents(today.TimedEvents, wantTimed) {
		t.Errorf("timedEvents = %+v\nwant %+v", today.TimedEvents, wantTimed)
	}
	if len(today.AllDayEvents) != 1 || today.AllDayEvents[0].Title != "Sprint 14 ends" {
		t.Errorf("allDayEvents = %+v, want just Sprint 14 ends", today.AllDayEvents)
	}

}

func equalEvents(got, want []calendarEvent) bool {
	return slices.EqualFunc(got, want, func(a, b calendarEvent) bool {
		return a.Title == b.Title && a.Start.Equal(b.Start) && a.End.Equal(b.End) &&
			a.Link == b.Link && a.MeetingLink == b.MeetingLink
	})
}

func TestCalendarDayWithNoEventsIsEmpty(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Yesterday", Start: at(9, 0).AddDate(0, 0, -1), End: at(10, 0).AddDate(0, 0, -1)},
	}}
	now := at(8, 0)
	srv := startServerWith(t, serverDeps{calendar: cal, now: now})

	env := getCalendar(t, srv.URL)

	if env.State != "empty" {
		t.Fatalf("state = %q, want empty", env.State)
	}
	if env.FetchedAt == nil || !env.FetchedAt.Equal(now) {
		t.Errorf("fetchedAt = %v, want %v", env.FetchedAt, now)
	}
	if len(env.Data) != 1 || env.Data[0].Date != "2026-12-21" ||
		len(env.Data[0].TimedEvents) != 0 || len(env.Data[0].AllDayEvents) != 0 {
		t.Errorf("data = %+v, want today with no events", env.Data)
	}
}

func TestCalendarWithoutGoogleSignInNamesTheSetupCommand(t *testing.T) {
	cal := &fakeCalendar{err: fmt.Errorf("no refresh token in Keychain: %w", calendar.ErrNotSetUp)}
	srv := startServerWith(t, serverDeps{calendar: cal})

	env := getCalendar(t, srv.URL)

	if env.Problem == nil {
		t.Fatal("problem = nil, want one naming the setup command")
	}
	if env.Problem.Command != "personalspace auth google" {
		t.Errorf("problem command = %q, want personalspace auth google", env.Problem.Command)
	}
	if env.Problem.Message == "" {
		t.Error("problem message is empty")
	}
	if env.State != "unavailable" {
		t.Errorf("state = %q, want unavailable", env.State)
	}
	if env.Data != nil || env.FetchedAt != nil {
		t.Errorf("data = %v, fetchedAt = %v, want neither", env.Data, env.FetchedAt)
	}
}

func TestCalendarSourceFailureIsUnavailableWithoutProblem(t *testing.T) {
	cal := &fakeCalendar{err: errors.New("google: 503 backend error")}
	srv := startServerWith(t, serverDeps{calendar: cal})

	env := getCalendar(t, srv.URL)

	if env.State != "unavailable" {
		t.Errorf("state = %q, want unavailable", env.State)
	}
	if env.Problem != nil {
		t.Errorf("problem = %+v, want none: the Source is set up, just failing", env.Problem)
	}
	if env.Data != nil || env.FetchedAt != nil {
		t.Errorf("data = %v, fetchedAt = %v, want neither", env.Data, env.FetchedAt)
	}
}

func TestCalendarMergesConfiguredCalendarsInTimeOrder(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Afternoon on primary", Start: at(14, 0), End: at(15, 0)},
		{ID: "2", CalendarID: "team", Title: "Morning on team", Start: at(10, 0), End: at(11, 0)},
	}}
	srv := startServerWith(t, serverDeps{calendar: cal, calendarIDs: []string{"primary", "team"}})

	env := getCalendar(t, srv.URL)

	var titles []string
	for _, e := range env.Data[0].TimedEvents {
		titles = append(titles, e.Title)
	}
	if want := []string{"Morning on team", "Afternoon on primary"}; !slices.Equal(titles, want) {
		t.Errorf("timed events = %v, want %v", titles, want)
	}
}

func TestCalendarEventWithoutTitleShowsPlaceholder(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "", Start: at(10, 0), End: at(11, 0)},
	}}
	srv := startServerWith(t, serverDeps{calendar: cal})

	env := getCalendar(t, srv.URL)

	if got := env.Data[0].TimedEvents[0].Title; got != "(No title)" {
		t.Errorf("title = %q, want (No title)", got)
	}
}
