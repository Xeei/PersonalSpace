package googlecal_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/Xeei/PersonalSpace/internal/googlecal"
	"github.com/Xeei/PersonalSpace/internal/homeworksync"
)

type request struct {
	method, uri string
	body        map[string]any
}

// fakeGoogle answers "METHOD uri" with a canned status and body, and keeps
// what it was sent.
func fakeGoogle(t *testing.T, answers map[string]string, status int) (*googlecal.Homework, *[]request) {
	t.Helper()
	got := &[]request{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := request{method: r.Method, uri: r.URL.RequestURI()}
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			if err := json.Unmarshal(b, &req.body); err != nil {
				t.Errorf("%s %s: body isn't JSON: %v", req.method, req.uri, err)
			}
		}
		*got = append(*got, req)
		answer, ok := answers[r.Method+" "+req.uri]
		if !ok {
			t.Errorf("unexpected request %s %s", r.Method, req.uri)
		}
		w.WriteHeader(status)
		io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	return &googlecal.Homework{URL: srv.URL, HTTP: srv.Client()}, got
}

func TestHomeworkCalendarIsMadeInTheOwnersTimeZone(t *testing.T) {
	h, got := fakeGoogle(t, map[string]string{
		"GET /primary": `{"timeZone":"Asia/Bangkok"}`,
		"POST /":       `{"id":"new@group.calendar.google.com"}`,
	}, http.StatusOK)

	id, err := h.Create(context.Background(), "Homework")

	if err != nil || id != "new@group.calendar.google.com" {
		t.Fatalf("Create() = %q, %v", id, err)
	}
	made := (*got)[1].body
	if made["summary"] != "Homework" || made["timeZone"] != "Asia/Bangkok" {
		t.Errorf("made %v, want it named Homework in Asia/Bangkok", made)
	}
}

func TestHomeworkEventsAreWrittenForGoogle(t *testing.T) {
	bangkok := time.FixedZone("Bangkok", 7*60*60)
	popup := func(minutes float64) any { return map[string]any{"method": "popup", "minutes": minutes} }
	timed := homeworksync.Event{
		ID: "e1", HomeworkID: "h1", Title: "Due: Lab", Description: "notes", Remind: true,
		Start: time.Date(2026, 12, 22, 16, 30, 0, 0, bangkok), End: time.Date(2026, 12, 22, 17, 0, 0, 0, bangkok),
	}
	allDay := homeworksync.Event{
		ID: "e1", HomeworkID: "h1", Title: "Due: Lab", Description: "notes", Remind: true, AllDay: true,
		Start: time.Date(2026, 12, 22, 0, 0, 0, 0, bangkok), End: time.Date(2026, 12, 23, 0, 0, 0, 0, bangkok),
	}
	done := allDay
	done.Remind = false
	for name, tt := range map[string]struct {
		event      homeworksync.Event
		start, end map[string]any
		reminders  []any
	}{
		"timed": {
			timed, map[string]any{"dateTime": "2026-12-22T16:30:00+07:00"}, map[string]any{"dateTime": "2026-12-22T17:00:00+07:00"},
			[]any{popup(1440), popup(120)},
		},
		"all day": {allDay, map[string]any{"date": "2026-12-22"}, map[string]any{"date": "2026-12-23"}, []any{popup(360)}},
		"done":    {done, map[string]any{"date": "2026-12-22"}, map[string]any{"date": "2026-12-23"}, []any{}},
	} {
		t.Run(name, func(t *testing.T) {
			h, got := fakeGoogle(t, map[string]string{
				"POST /cal@x/events": `{}`, "PUT /cal@x/events/e1": `{}`,
			}, http.StatusOK)
			if err := h.Insert(context.Background(), "cal@x", tt.event); err != nil {
				t.Fatal(err)
			}
			if err := h.Update(context.Background(), "cal@x", tt.event); err != nil {
				t.Fatal(err)
			}
			want := map[string]any{
				"summary": "Due: Lab", "description": "notes", "transparency": "transparent",
				"start": tt.start, "end": tt.end,
				"reminders":          map[string]any{"useDefault": false, "overrides": tt.reminders},
				"extendedProperties": map[string]any{"private": map[string]any{"personalspaceHomework": "h1"}},
			}
			for _, req := range *got {
				if !reflect.DeepEqual(req.body, want) {
					t.Errorf("%s sent %v, want %v", req.method, req.body, want)
				}
			}
		})
	}
}

func TestHomeworkEventsAreReadFromEveryPage(t *testing.T) {
	h, _ := fakeGoogle(t, map[string]string{
		"GET /cal@x/events?maxResults=250": `{"nextPageToken":"p2","items":[
			{"id":"own","summary":"Study group","start":{"date":"2026-12-22"},"end":{"date":"2026-12-23"}},
			{"id":"e1","summary":"Due: Essay","start":{"date":"2026-12-22"},"end":{"date":"2026-12-23"},
			 "extendedProperties":{"private":{"personalspaceHomework":"h1"}}}]}`,
		"GET /cal@x/events?maxResults=250&pageToken=p2": `{"items":[
			{"id":"e2","summary":"Due: Lab","description":"notes","start":{"dateTime":"2026-12-22T16:30:00+07:00"},"end":{"dateTime":"2026-12-22T10:00:00Z"},
			 "extendedProperties":{"private":{"personalspaceHomework":"h2"}}}]}`,
	}, http.StatusOK)

	events, err := h.List(context.Background(), "cal@x")

	if err != nil || len(events) != 2 {
		t.Fatalf("List() = %+v, %v; want the 2 homework events", events, err)
	}
	essay, lab := events[0], events[1]
	if essay.ID != "e1" || essay.HomeworkID != "h1" || !essay.AllDay ||
		!essay.Start.Equal(time.Date(2026, 12, 22, 0, 0, 0, 0, time.Local)) || !essay.End.Equal(time.Date(2026, 12, 23, 0, 0, 0, 0, time.Local)) {
		t.Errorf("essay = %+v", essay)
	}
	if lab.HomeworkID != "h2" || lab.Description != "notes" || lab.AllDay || lab.End.Sub(lab.Start) != 30*time.Minute {
		t.Errorf("lab = %+v", lab)
	}
}

func TestHomeworkCalendarErrors(t *testing.T) {
	const list = "GET /cal@x/events?maxResults=250"
	for name, tt := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"deleted calendar":   {http.StatusNotFound, `{"error":{"message":"Not Found"}}`, homeworksync.ErrCalendarGone},
		"missing permission": {http.StatusForbidden, `{"error":{"message":"Request had insufficient authentication scopes."}}`, homeworksync.ErrNotAllowed},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := fakeGoogle(t, map[string]string{list: tt.body}, tt.status)
			if _, err := h.List(context.Background(), "cal@x"); !errors.Is(err, tt.want) {
				t.Errorf("List() error = %v, want %v", err, tt.want)
			}
		})
	}
	t.Run("rate limit is only a failure", func(t *testing.T) {
		h, _ := fakeGoogle(t, map[string]string{list: `{"error":{"message":"Rate Limit Exceeded"}}`}, http.StatusForbidden)
		_, err := h.List(context.Background(), "cal@x")
		if err == nil || errors.Is(err, homeworksync.ErrNotAllowed) || errors.Is(err, homeworksync.ErrCalendarGone) {
			t.Errorf("List() error = %v, want an ordinary failure", err)
		}
	})
	t.Run("event already deleted", func(t *testing.T) {
		h, _ := fakeGoogle(t, map[string]string{"DELETE /cal@x/events/e1": ""}, http.StatusGone)
		if err := h.Delete(context.Background(), "cal@x", "e1"); err != nil {
			t.Errorf("Delete() error = %v, want none", err)
		}
	})
}
