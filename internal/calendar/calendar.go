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

// windowDays is how many days the Calendar Widget shows: today and the 7 after it.
const windowDays = 8

// Declined is the owner's response to an event they won't attend.
const Declined = "declined"

// Window is the stretch of time the Calendar Widget shows: from the start of
// today to the end of the 7th day after today, in now's time zone.
func Window(now time.Time) (from, to time.Time) {
	from = startOfDay(now, 0)
	return from, startOfDay(now, windowDays)
}

// startOfDay is midnight n days after now's day, in now's time zone. Building
// it from the date, not by adding hours, keeps it right across DST changes.
func startOfDay(now time.Time, n int) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d+n, 0, 0, 0, 0, now.Location())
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
	// IsNow marks today's timed event in progress: start <= now < end.
	IsNow bool `json:"isNow"`
	// HasEnded marks a timed event that ended by now. The Widget mutes it and
	// offers no Join; deciding it here keeps one clock, the injected one.
	HasEnded bool `json:"hasEnded"`
}

// View builds the Calendar Widget's days, today first, from the Source's
// events. An event appears on every day it overlaps; events the owner declined
// are left out. Times are in now's time zone.
func View(events []Event, now time.Time) []Day {
	shown := slices.DeleteFunc(slices.Clone(events), func(e Event) bool { return e.Response == Declined })
	view := make([]Day, windowDays)
	for i := range view {
		dayStart, dayEnd := startOfDay(now, i), startOfDay(now, i+1)
		day := Day{Date: dayStart.Format(time.DateOnly), AllDayEvents: []EventView{}, TimedEvents: []EventView{}}
		for _, e := range shown {
			if !e.Start.Before(dayEnd) || !e.End.After(dayStart) {
				continue
			}
			if e.AllDay {
				day.AllDayEvents = append(day.AllDayEvents, eventView(e, now, false))
			} else {
				day.TimedEvents = append(day.TimedEvents, eventView(e, now, i == 0))
			}
		}
		// Events from several calendars arrive one calendar after another.
		slices.SortStableFunc(day.TimedEvents, func(a, b EventView) int { return a.Start.Compare(b.Start) })
		view[i] = day
	}
	return view
}

// eventView is e as the Widget shows it. Only timed events today can be in
// progress or have ended.
func eventView(e Event, now time.Time, timedToday bool) EventView {
	loc := now.Location()
	title := e.Title
	if title == "" {
		title = "(No title)" // as Google Calendar shows it
	}
	return EventView{
		Title:       title,
		Start:       e.Start.In(loc),
		End:         e.End.In(loc),
		Link:        e.Link,
		MeetingLink: e.MeetingLink,
		IsNow:       timedToday && !now.Before(e.Start) && now.Before(e.End),
		HasEnded:    timedToday && !now.Before(e.End),
	}
}

// Empty reports whether the view has nothing to show on any day.
func Empty(view []Day) bool {
	for _, d := range view {
		if len(d.AllDayEvents) > 0 || len(d.TimedEvents) > 0 {
			return false
		}
	}
	return true
}
