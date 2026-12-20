package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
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
// calendars and window, as Google does, or an error. It counts its calls, so
// tests can see when the Dashboard went to Google.
type fakeCalendar struct {
	mu     sync.Mutex
	events []calendar.Event
	err    error
	calls  int
}

func (f *fakeCalendar) set(events []calendar.Event, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events, f.err = events, err
}

func (f *fakeCalendar) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeCalendar) Events(_ context.Context, calendarIDs []string, from, to time.Time) ([]calendar.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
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
	State       string        `json:"state"`
	FetchedAt   *time.Time    `json:"fetchedAt"`
	NextRetryAt *time.Time    `json:"nextRetryAt"`
	Data        []calendarDay `json:"data"`
	Problem     *struct {
		Message string `json:"message"`
		Command string `json:"command"`
	} `json:"problem"`
}

type calendarDay = struct {
	Date         string          `json:"date"`
	AllDayEvents []calendarEvent `json:"allDayEvents"`
	TimedEvents  []calendarEvent `json:"timedEvents"`
}

type calendarEvent struct {
	Title       string    `json:"title"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Link        string    `json:"link"`
	MeetingLink string    `json:"meetingLink"`
	IsNow       bool      `json:"isNow"`
	HasEnded    bool      `json:"hasEnded"`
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
	if len(env.Data) == 0 {
		t.Fatal("got no days, want today first")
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
	if len(env.Data) != 8 || env.Data[0].Date != "2026-12-21" {
		t.Fatalf("data = %+v, want 8 days from today", env.Data)
	}
	for _, day := range env.Data {
		if len(day.TimedEvents) != 0 || len(day.AllDayEvents) != 0 {
			t.Errorf("%s has events %+v, want none", day.Date, day)
		}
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

// day finds the day with the given date in the Calendar's data.
func day(t *testing.T, env calendarEnvelope, date string) calendarDay {
	t.Helper()
	for _, d := range env.Data {
		if d.Date == date {
			return d
		}
	}
	t.Fatalf("no day %s in %+v", date, env.Data)
	return calendarDay{}
}

func titles(events []calendarEvent) []string {
	out := []string{}
	for _, e := range events {
		out = append(out, e.Title)
	}
	return out
}

func TestCalendarShowsTodayThroughSevenDaysAheadInLocalTime(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Seventh day ahead", Start: at(9, 0).AddDate(0, 0, 7), End: at(10, 0).AddDate(0, 0, 7)},
		{ID: "2", CalendarID: "primary", Title: "Eighth day ahead", Start: at(0, 30).AddDate(0, 0, 8), End: at(1, 0).AddDate(0, 0, 8)},
		{ID: "3", CalendarID: "primary", Title: "Yesterday", Start: at(23, 0).AddDate(0, 0, -1), End: at(23, 30).AddDate(0, 0, -1)},
	}}
	srv := startServerWith(t, serverDeps{calendar: cal, now: at(14, 12)})

	env := getCalendar(t, srv.URL)

	var dates []string
	for _, d := range env.Data {
		dates = append(dates, d.Date)
	}
	want := []string{"2026-12-21", "2026-12-22", "2026-12-23", "2026-12-24", "2026-12-25", "2026-12-26", "2026-12-27", "2026-12-28"}
	if !slices.Equal(dates, want) {
		t.Fatalf("days = %v, want %v", dates, want)
	}
	if got := titles(day(t, env, "2026-12-28").TimedEvents); !slices.Equal(got, []string{"Seventh day ahead"}) {
		t.Errorf("28 Dec events = %v, want the seventh day's event", got)
	}
	for _, d := range env.Data {
		for _, e := range append(d.TimedEvents, d.AllDayEvents...) {
			if e.Title == "Eighth day ahead" || e.Title == "Yesterday" {
				t.Errorf("%s shows %q, which is outside the window", d.Date, e.Title)
			}
		}
	}
}

// allDay is an all-day event from the first to the last day it covers, as the
// Google adapter reports it: local midnights, with the end exclusive.
func allDay(id, title string, firstDay, lastDay int) calendar.Event {
	return calendar.Event{ID: id, CalendarID: "primary", Title: title, AllDay: true,
		Start: at(0, 0).AddDate(0, 0, firstDay), End: at(0, 0).AddDate(0, 0, lastDay+1)}
}

func TestCalendarAllDayEventsSitInEachCoveredDaysAllDayRow(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		allDay("1", "Trip: Chiang Mai", 1, 3), // Tue 22 to Thu 24
		allDay("2", "Christmas Day", 4, 4),
	}}
	srv := startServerWith(t, serverDeps{calendar: cal})

	env := getCalendar(t, srv.URL)

	want := map[string][]string{
		"2026-12-21": {},
		"2026-12-22": {"Trip: Chiang Mai"},
		"2026-12-23": {"Trip: Chiang Mai"},
		"2026-12-24": {"Trip: Chiang Mai"},
		"2026-12-25": {"Christmas Day"},
		"2026-12-26": {},
	}
	for date, wantTitles := range want {
		d := day(t, env, date)
		if got := titles(d.AllDayEvents); !slices.Equal(got, wantTitles) {
			t.Errorf("%s all-day row = %v, want %v", date, got, wantTitles)
		}
		if len(d.TimedEvents) != 0 {
			t.Errorf("%s timed events = %v, want none: all-day events stay in the all-day row", date, titles(d.TimedEvents))
		}
	}
}

func TestCalendarTimedEventCrossingMidnightAppearsOnEachDay(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Late release", Start: at(23, 30), End: at(0, 30).AddDate(0, 0, 1)},
	}}
	srv := startServerWith(t, serverDeps{calendar: cal})

	env := getCalendar(t, srv.URL)

	for _, date := range []string{"2026-12-21", "2026-12-22"} {
		if got := titles(day(t, env, date).TimedEvents); !slices.Equal(got, []string{"Late release"}) {
			t.Errorf("%s timed events = %v, want the late release", date, got)
		}
	}
	if got := titles(day(t, env, "2026-12-23").TimedEvents); len(got) != 0 {
		t.Errorf("23 Dec timed events = %v, want none", got)
	}
}

func TestCalendarHidesDeclinedEvents(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Going", Start: at(10, 0), End: at(11, 0), Response: "accepted"},
		{ID: "2", CalendarID: "primary", Title: "Maybe", Start: at(11, 0), End: at(12, 0), Response: "tentative"},
		{ID: "3", CalendarID: "primary", Title: "Not going", Start: at(12, 0), End: at(13, 0), Response: "declined"},
	}}
	srv := startServerWith(t, serverDeps{calendar: cal})

	env := getCalendar(t, srv.URL)

	if got := titles(env.Data[0].TimedEvents); !slices.Equal(got, []string{"Going", "Maybe"}) {
		t.Errorf("timed events = %v, want the declined one hidden", got)
	}
}

func TestCalendarWithOnlyDeclinedEventsIsEmpty(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Not going", Start: at(12, 0), End: at(13, 0), Response: "declined"},
	}}
	srv := startServerWith(t, serverDeps{calendar: cal})

	if env := getCalendar(t, srv.URL); env.State != "empty" {
		t.Errorf("state = %q, want empty", env.State)
	}
}

func TestCalendarFlagsExactlyTheEventInProgress(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Ended just now", Start: at(13, 0), End: at(14, 12)},
		{ID: "2", CalendarID: "primary", Title: "In progress", Start: at(14, 0), End: at(14, 30)},
		{ID: "3", CalendarID: "primary", Title: "Starts later", Start: at(14, 30), End: at(15, 0)},
		allDay("4", "Sprint 14 ends", 0, 0),
	}}
	srv := startServerWith(t, serverDeps{calendar: cal, now: at(14, 12)})

	env := getCalendar(t, srv.URL)

	var now []string
	for _, e := range append(env.Data[0].TimedEvents, env.Data[0].AllDayEvents...) {
		if e.IsNow {
			now = append(now, e.Title)
		}
	}
	if !slices.Equal(now, []string{"In progress"}) {
		t.Errorf("isNow on %v, want only the event in progress", now)
	}
}

func TestCalendarEventStartingNowIsInProgress(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Starts now", Start: at(14, 12), End: at(15, 0)},
	}}
	srv := startServerWith(t, serverDeps{calendar: cal, now: at(14, 12)})

	if e := getCalendar(t, srv.URL).Data[0].TimedEvents[0]; !e.IsNow {
		t.Errorf("%q has isNow false, want true: start <= now < end", e.Title)
	}
}

func TestCalendarPlacesEventsByLocalDayWhateverTheSourcesTimeZone(t *testing.T) {
	// 18:00 UTC on 21 Dec is 01:00 on 22 Dec in Bangkok.
	start := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Call with London", Start: start, End: start.Add(time.Hour)},
	}}
	srv := startServerWith(t, serverDeps{calendar: cal, now: at(14, 12)})

	env := getCalendar(t, srv.URL)

	if got := titles(day(t, env, "2026-12-21").TimedEvents); len(got) != 0 {
		t.Errorf("21 Dec events = %v, want none", got)
	}
	tomorrow := day(t, env, "2026-12-22").TimedEvents
	if len(tomorrow) != 1 {
		t.Fatalf("22 Dec events = %v, want the call", titles(tomorrow))
	}
	if _, offset := tomorrow[0].Start.Zone(); offset != 7*60*60 {
		t.Errorf("start = %v, want it in local time (+07:00)", tomorrow[0].Start)
	}
}

func TestCalendarTodayTurnsOverAtLocalMidnight(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Late release", Start: at(23, 30), End: at(0, 30).AddDate(0, 0, 1)},
	}}
	midnight := at(0, 0).AddDate(0, 0, 1)
	srv := startServerWith(t, serverDeps{calendar: cal, now: midnight})

	env := getCalendar(t, srv.URL)

	if env.Data[0].Date != "2026-12-22" || env.Data[7].Date != "2026-12-29" {
		t.Errorf("days run %s to %s, want 22 Dec to 29 Dec", env.Data[0].Date, env.Data[7].Date)
	}
	today := env.Data[0].TimedEvents
	if len(today) != 1 || !today[0].IsNow {
		t.Errorf("today's events = %+v, want the late release, in progress", today)
	}
}

func TestCalendarMarksTodaysEventsThatHaveEnded(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Ended just now", Start: at(13, 0), End: at(14, 12)},
		{ID: "2", CalendarID: "primary", Title: "In progress", Start: at(14, 0), End: at(14, 30)},
		{ID: "3", CalendarID: "primary", Title: "Starts later", Start: at(14, 30), End: at(15, 0)},
	}}
	srv := startServerWith(t, serverDeps{calendar: cal, now: at(14, 12)})

	env := getCalendar(t, srv.URL)

	var ended []string
	for _, e := range env.Data[0].TimedEvents {
		if e.HasEnded {
			ended = append(ended, e.Title)
		}
	}
	if !slices.Equal(ended, []string{"Ended just now"}) {
		t.Errorf("hasEnded on %v, want only the event that ended", ended)
	}
}

func TestCalendarFlagsAnEventInProgressAcrossMidnightOnlyToday(t *testing.T) {
	cal := &fakeCalendar{events: []calendar.Event{
		{ID: "1", CalendarID: "primary", Title: "Late release", Start: at(23, 30), End: at(0, 30).AddDate(0, 0, 1)},
	}}
	srv := startServerWith(t, serverDeps{calendar: cal, now: at(23, 45)})

	env := getCalendar(t, srv.URL)

	if e := day(t, env, "2026-12-21").TimedEvents[0]; !e.IsNow {
		t.Error("today's late release has isNow false, want true")
	}
	if e := day(t, env, "2026-12-22").TimedEvents[0]; e.IsNow {
		t.Error("tomorrow's copy of the late release has isNow true, want only today's flagged")
	}
}
