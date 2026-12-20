package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/Xeei/PersonalSpace/internal/calendar"
	"github.com/Xeei/PersonalSpace/internal/freshness"
)

// fetchTimeout bounds one call to a Source. The call outlives the request that
// started it, so a closed tab doesn't count as the Source failing.
const fetchTimeout = 30 * time.Second

// calendarHandler serves the Calendar Widget: today and the next 7 days from
// the chosen calendars.
func calendarHandler(opts Options) http.Handler {
	events := freshness.New(func(ctx context.Context) ([]calendar.Event, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fetchTimeout)
		defer cancel()
		from, to := calendar.Window(opts.Now())
		evs, err := opts.Calendar.Events(ctx, opts.CalendarIDs, from, to)
		if err != nil && !errors.Is(err, calendar.ErrNotSetUp) {
			log.Printf("calendar: %v", err)
		}
		return evs, err
	}, opts.Now)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res := events.Get(r.Context())
		if errors.Is(res.Err, calendar.ErrNotSetUp) {
			writeJSON(w, http.StatusOK, envelope{State: stateUnavailable, NextRetryAt: &res.NextRetryAt, Problem: &problem{
				Message: "Google Calendar isn't connected",
				Command: "personalspace auth google",
			}})
			return
		}
		if !res.HasValue {
			writeJSON(w, http.StatusOK, envelope{State: stateUnavailable, NextRetryAt: &res.NextRetryAt})
			return
		}
		// The view is rebuilt on every request, so Now and today stay current
		// while the events come from memory.
		view := calendar.View(res.Value, opts.Now())
		env := envelope{State: stateLoaded, FetchedAt: &res.FetchedAt, Data: view}
		switch {
		case res.Err != nil:
			env.State, env.NextRetryAt = stateStale, &res.NextRetryAt
		case calendar.Empty(view):
			env.State = stateEmpty
		}
		writeJSON(w, http.StatusOK, env)
	})
}
