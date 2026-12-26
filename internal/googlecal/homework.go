package googlecal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/Xeei/PersonalSpace/internal/calendar"
	"github.com/Xeei/PersonalSpace/internal/homeworksync"
)

const calendarsURL = "https://www.googleapis.com/calendar/v3/calendars"

// homeworkProperty is the private property that says which Homework an event is.
const homeworkProperty = "personalspaceHomework"

// Homework is the real Homework calendar: a thin adapter over the Google
// Calendar API that can only change calendars the Dashboard made.
type Homework struct {
	// Source holds the sign-in, shared with the Calendar Widget.
	Source *Source
	// URL and HTTP replace Google's address and the signed-in client in tests.
	URL  string
	HTTP *http.Client
}

var _ homeworksync.Calendar = (*Homework)(nil)

// Check reports whether the sign-in allows a Homework calendar.
func (h *Homework) Check(ctx context.Context) error {
	_, err := h.client(ctx)
	return err
}

// Create makes a calendar in the time zone of the owner's own calendar, which
// decides when the reminders of all-day events come.
func (h *Homework) Create(ctx context.Context, name string) (string, error) {
	var primary struct {
		TimeZone string `json:"timeZone"`
	}
	if err := h.do(ctx, http.MethodGet, "/primary", nil, &primary); err != nil {
		if errors.Is(err, homeworksync.ErrNotSetUp) || errors.Is(err, homeworksync.ErrNotAllowed) {
			return "", err
		}
		log.Printf("homework calendar: reading the time zone: %v", err)
	}
	body := map[string]string{"summary": name, "description": "University homework, copied from PersonalSpace."}
	if primary.TimeZone != "" {
		body["timeZone"] = primary.TimeZone
	}
	var made struct {
		ID string `json:"id"`
	}
	if err := h.do(ctx, http.MethodPost, "", body, &made); err != nil {
		return "", fmt.Errorf("making the calendar: %w", err)
	}
	if made.ID == "" {
		return "", errors.New("making the calendar: Google gave no ID")
	}
	return made.ID, nil
}

// homeworkEvent is an event as this adapter reads and writes it.
type homeworkEvent struct {
	ID           string     `json:"id,omitempty"`
	Summary      string     `json:"summary"`
	Description  string     `json:"description"`
	Start        eventTime  `json:"start"`
	End          eventTime  `json:"end"`
	Transparency string     `json:"transparency,omitempty"`
	Reminders    *reminders `json:"reminders,omitempty"`
	Properties   struct {
		Private map[string]string `json:"private,omitempty"`
	} `json:"extendedProperties"`
}

type reminders struct {
	UseDefault bool       `json:"useDefault"`
	Overrides  []reminder `json:"overrides"`
}

type reminder struct {
	Method  string `json:"method"`
	Minutes int    `json:"minutes"`
}

// List returns the calendar's events that carry a HomeworkID.
func (h *Homework) List(ctx context.Context, calendarID string) ([]homeworksync.Event, error) {
	var events []homeworksync.Event
	q := url.Values{"maxResults": {"250"}}
	for {
		var page struct {
			Items         []homeworkEvent `json:"items"`
			NextPageToken string          `json:"nextPageToken"`
		}
		err := h.do(ctx, http.MethodGet, "/"+url.PathEscape(calendarID)+"/events?"+q.Encode(), nil, &page)
		if err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			id := item.Properties.Private[homeworkProperty]
			if id == "" {
				continue
			}
			e := homeworksync.Event{ID: item.ID, HomeworkID: id, Title: item.Summary, Description: item.Description}
			// A time that can't be read stays zero, so the event is written again.
			if item.Start.Date != "" {
				e.AllDay = true
				e.Start, _ = time.ParseInLocation(time.DateOnly, item.Start.Date, time.Local)
				e.End, _ = time.ParseInLocation(time.DateOnly, item.End.Date, time.Local)
			} else {
				e.Start, _ = time.Parse(time.RFC3339, item.Start.DateTime)
				e.End, _ = time.Parse(time.RFC3339, item.End.DateTime)
			}
			events = append(events, e)
		}
		if page.NextPageToken == "" {
			return events, nil
		}
		q.Set("pageToken", page.NextPageToken)
	}
}

// Insert adds an event.
func (h *Homework) Insert(ctx context.Context, calendarID string, e homeworksync.Event) error {
	return h.do(ctx, http.MethodPost, "/"+url.PathEscape(calendarID)+"/events", toGoogle(e), nil)
}

// Update replaces the event with e's ID.
func (h *Homework) Update(ctx context.Context, calendarID string, e homeworksync.Event) error {
	return h.do(ctx, http.MethodPut, "/"+url.PathEscape(calendarID)+"/events/"+url.PathEscape(e.ID), toGoogle(e), nil)
}

// Delete removes an event. One that is already gone is fine.
func (h *Homework) Delete(ctx context.Context, calendarID, eventID string) error {
	err := h.do(ctx, http.MethodDelete, "/"+url.PathEscape(calendarID)+"/events/"+url.PathEscape(eventID), nil, nil)
	if errors.Is(err, homeworksync.ErrCalendarGone) {
		return nil
	}
	return err
}

func toGoogle(e homeworksync.Event) homeworkEvent {
	out := homeworkEvent{
		Summary:      e.Title,
		Description:  e.Description,
		Transparency: "transparent", // a deadline doesn't make the owner busy
		Reminders:    &reminders{Overrides: []reminder{}},
	}
	out.Properties.Private = map[string]string{homeworkProperty: e.HomeworkID}
	if e.AllDay {
		out.Start.Date, out.End.Date = e.Start.Format(time.DateOnly), e.End.Format(time.DateOnly)
	} else {
		out.Start.DateTime, out.End.DateTime = e.Start.Format(time.RFC3339), e.End.Format(time.RFC3339)
	}
	switch {
	case !e.Remind:
	case e.AllDay:
		// Counted back from midnight: 18:00 the evening before.
		out.Reminders.Overrides = []reminder{{"popup", 6 * 60}}
	default:
		out.Reminders.Overrides = []reminder{{"popup", 24 * 60}, {"popup", 2 * 60}}
	}
	return out
}

// client is an HTTP client signed in with a sign-in that allows a Homework calendar.
func (h *Homework) client(ctx context.Context) (*http.Client, error) {
	if h.HTTP != nil {
		return h.HTTP, nil
	}
	tokens, err := h.Source.tokenSource()
	if err != nil {
		return nil, homeworkError(err)
	}
	token, err := tokens.Token()
	if err != nil {
		return nil, homeworkError(signInError(err))
	}
	// Google says what the owner allowed each time it gives out a token.
	if scopes, ok := token.Extra("scope").(string); ok && scopes != "" && !allows(scopes, homeworkScope) {
		return nil, homeworksync.ErrNotAllowed
	}
	return oauth2.NewClient(ctx, tokens), nil
}

// homeworkError turns the Calendar Widget's "not set up" into this calendar's.
func homeworkError(err error) error {
	if errors.Is(err, calendar.ErrNotSetUp) {
		return fmt.Errorf("%v: %w", err, homeworksync.ErrNotSetUp)
	}
	return err
}

// do sends one request below /calendars and decodes the answer into out, if any.
func (h *Homework) do(ctx context.Context, method, path string, body, out any) error {
	client, err := h.client(ctx)
	if err != nil {
		return err
	}
	var sent io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		sent = bytes.NewReader(b)
	}
	base := h.URL
	if base == "" {
		base = calendarsURL
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, sent)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return homeworkError(signInError(err))
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
		switch {
		case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
			return homeworksync.ErrCalendarGone
		case res.StatusCode == http.StatusForbidden && strings.Contains(strings.ToLower(string(msg)), "insufficient"):
			return homeworksync.ErrNotAllowed
		}
		return fmt.Errorf("google calendar API answered %s: %s", res.Status, msg)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}
