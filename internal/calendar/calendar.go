// Package calendar is the Calendar Widget: its Source interface and the logic
// that builds the Widget's view from raw events.
package calendar

import (
	"context"
	"errors"
	"slices"
	"time"
)

// ErrNotSetUp means the Source can't be used until the owner signs in to Google
// with `personalspace auth google`.
var ErrNotSetUp = errors.New("google calendar is not set up")

// Source lists events from Google Calendar. The real one is a thin adapter over
// the Google Calendar API; tests use a fake.
type Source interface {
	// Events lists the events in the given calendars that overlap [from, to).
	Events(ctx context.Context, calendarIDs []string, from, to time.Time) ([]Event, error)
}

// Event is one calendar event as the Source reports it.
type Event struct {
	ID         string
	CalendarID string
	Title      string
	Start      time.Time
	End        time.Time
	AllDay     bool
	Link       string
	// MeetingLink is the video meeting link, or "" when the event has none.
	MeetingLink string
	// Response is the owner's response: "accepted", "declined", "tentative" or "needsAction".
	Response string
}

// Window is the stretch of time the Calendar Widget shows: from the start of
// today to the start of tomorrow, in now's time zone.
func Window(now time.Time) (from, to time.Time) {
	y, m, d := now.Date()
	from = time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	return from, from.AddDate(0, 0, 1)
}

// Day is one day of the Calendar Widget's view.
type Day struct {
	Date         string      `json:"date"`
	AllDayEvents []EventView `json:"allDayEvents"`
	TimedEvents  []EventView `json:"timedEvents"`
}

// EventView is one event as the Widget shows it.
type EventView struct {
	Title       string    `json:"title"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Link        string    `json:"link"`
	MeetingLink string    `json:"meetingLink,omitempty"`
}

// View builds the Calendar Widget's days from the Source's events, with times
// in now's time zone.
func View(events []Event, now time.Time) []Day {
	from, _ := Window(now)
	today := Day{Date: from.Format(time.DateOnly), AllDayEvents: []EventView{}, TimedEvents: []EventView{}}
	for _, e := range events {
		title := e.Title
		if title == "" {
			title = "(No title)" // as Google Calendar shows it
		}
		v := EventView{
			Title:       title,
			Start:       e.Start.In(now.Location()),
			End:         e.End.In(now.Location()),
			Link:        e.Link,
			MeetingLink: e.MeetingLink,
		}
		if e.AllDay {
			today.AllDayEvents = append(today.AllDayEvents, v)
		} else {
			today.TimedEvents = append(today.TimedEvents, v)
		}
	}
	// Events from several calendars arrive one calendar after another.
	slices.SortStableFunc(today.TimedEvents, func(a, b EventView) int { return a.Start.Compare(b.Start) })
	return []Day{today}
}
