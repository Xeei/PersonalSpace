package server

import (
	"errors"
	"log"
	"net/http"

	"github.com/Xeei/PersonalSpace/internal/calendar"
)

// calendarHandler serves the Calendar Widget: today's events from the chosen calendars.
func calendarHandler(opts Options) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := opts.Now()
		from, to := calendar.Window(now)
		events, err := opts.Calendar.Events(r.Context(), opts.CalendarIDs, from, to)
		if errors.Is(err, calendar.ErrNotSetUp) {
			writeJSON(w, http.StatusOK, envelope{State: stateUnavailable, Problem: &problem{
				Message: "Google Calendar isn't connected",
				Command: "personalspace auth google",
			}})
			return
		}
		if err != nil {
			log.Printf("calendar: %v", err)
			writeJSON(w, http.StatusOK, envelope{State: stateUnavailable})
			return
		}
		view := calendar.View(events, now)
		state := stateLoaded
		if calendar.Empty(view) {
			state = stateEmpty
		}
		writeJSON(w, http.StatusOK, envelope{State: state, FetchedAt: &now, Data: view})
	})
}
