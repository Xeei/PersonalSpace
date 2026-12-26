package server_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Xeei/PersonalSpace/internal/calendar"
	"github.com/Xeei/PersonalSpace/internal/chat"
	"github.com/Xeei/PersonalSpace/internal/github"
	"github.com/Xeei/PersonalSpace/internal/homework"
	"github.com/Xeei/PersonalSpace/internal/homeworksync"
	"github.com/Xeei/PersonalSpace/internal/server"
)

// serverDeps are the fakes a test hands the server; zero values get harmless defaults.
type serverDeps struct {
	calendar    calendar.Source
	calendarIDs []string
	github      []github.Owner
	// homeworkPath is the homework file; blank means a new one in a temporary folder.
	homeworkPath string
	assistant    homework.Assistant
	chatModel    chat.Model
	// now fixes the clock; clock, when set, is a clock the test moves itself.
	now   time.Time
	clock *fakeClock
	// homeworkCalendar turns on the copy to Google Calendar.
	homeworkCalendar homeworksync.Calendar
}

// fakeClock is a clock a test can move forward.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// startServer runs the real Dashboard server in memory with a fake built frontend.
func startServer(t *testing.T) *httptest.Server {
	return startServerWith(t, serverDeps{})
}

func startServerWith(t *testing.T, deps serverDeps) *httptest.Server {
	t.Helper()
	frontend := fstest.MapFS{
		"index.html":      {Data: []byte("<!doctype html><title>PersonalSpace</title>")},
		"assets/app-1.js": {Data: []byte("console.log('app')")},
	}
	if deps.calendar == nil {
		deps.calendar = &fakeCalendar{}
	}
	if deps.calendarIDs == nil {
		deps.calendarIDs = []string{"primary"}
	}
	if deps.now.IsZero() {
		deps.now = at(14, 12)
	}
	if deps.clock == nil {
		deps.clock = &fakeClock{now: deps.now}
	}
	if deps.homeworkPath == "" {
		deps.homeworkPath = filepath.Join(t.TempDir(), "personalspace", "homework.json")
	}
	if deps.assistant == nil {
		deps.assistant = &fakeAssistant{}
	}
	store := homework.NewStore(deps.homeworkPath)
	var homeworkSync *homeworksync.Syncer
	if deps.homeworkCalendar != nil {
		homeworkSync = homeworksync.New(store, deps.homeworkCalendar, deps.clock.Now)
		ctx, stop := context.WithCancel(context.Background())
		stopped := make(chan struct{})
		go func() { defer close(stopped); homeworkSync.Run(ctx) }()
		t.Cleanup(func() { stop(); <-stopped })
	}
	srv := httptest.NewServer(server.New(server.Options{
		Frontend:     frontend,
		Calendar:     deps.calendar,
		CalendarIDs:  deps.calendarIDs,
		GitHub:       deps.github,
		Homework:     store,
		HomeworkSync: homeworkSync,
		Assistant:    deps.assistant,
		ChatModel:    deps.chatModel,
		Now:          deps.clock.Now,
	}))
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(b)
}

func TestServesDashboardPageForEveryPageRoute(t *testing.T) {
	srv := startServer(t)

	for _, path := range []string{"/", "/calendar", "/github", "/homework"} {
		t.Run(path, func(t *testing.T) {
			res, body := get(t, srv.URL+path)
			if res.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200", res.StatusCode)
			}
			if !strings.Contains(body, "<title>PersonalSpace</title>") {
				t.Errorf("body = %q, want the built index.html", body)
			}
			if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
				t.Errorf("Content-Type = %q, want text/html", ct)
			}
		})
	}
}

func TestServesBuiltAssets(t *testing.T) {
	srv := startServer(t)

	res, body := get(t, srv.URL+"/assets/app-1.js")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	if body != "console.log('app')" {
		t.Errorf("body = %q, want the asset", body)
	}
}

func TestMissingAssetIsNotFound(t *testing.T) {
	srv := startServer(t)

	res, _ := get(t, srv.URL+"/assets/missing.js")
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", res.StatusCode)
	}
}

func TestUnknownAPIPathIsJSONNotFound(t *testing.T) {
	srv := startServer(t)

	res, body := get(t, srv.URL+"/api/nope")
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if strings.Contains(body, "<title>") {
		t.Errorf("body = %q, want no HTML page for an API path", body)
	}
}

func TestEverythingButHomeworkIsReadOnly(t *testing.T) {
	srv := startServer(t)

	for _, path := range []string{"/", "/calendar", "/api/calendar"} {
		t.Run(path, func(t *testing.T) {
			res, err := http.Post(srv.URL+path, "text/plain", strings.NewReader("x"))
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != http.StatusMethodNotAllowed {
				t.Errorf("POST status = %d, want 405", res.StatusCode)
			}
		})
	}
}

func TestListensOnLoopbackOnly(t *testing.T) {
	ln, err := server.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("Addr() = %T, want *net.TCPAddr", ln.Addr())
	}
	if !addr.IP.Equal(net.IPv4(127, 0, 0, 1)) {
		t.Errorf("listening on %v, want 127.0.0.1 only", addr.IP)
	}
}
