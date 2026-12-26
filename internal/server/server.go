// Package server is the Dashboard's HTTP server: the API, read-only except for
// homework, and the built frontend.
package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/Xeei/PersonalSpace/internal/calendar"
	"github.com/Xeei/PersonalSpace/internal/chat"
	"github.com/Xeei/PersonalSpace/internal/github"
	"github.com/Xeei/PersonalSpace/internal/homework"
	"github.com/Xeei/PersonalSpace/internal/homeworksync"
)

// Options are what the Dashboard's server is built from.
type Options struct {
	// Frontend holds the built frontend, with index.html at its root.
	Frontend fs.FS
	// Calendar is the Calendar Widget's Source.
	Calendar calendar.Source
	// CalendarIDs are the Google calendars the owner chose to show.
	CalendarIDs []string
	// GitHub are the configured GitHub owners, each with its own Source.
	GitHub []github.Owner
	// Homework keeps the owner's homework.
	Homework *homework.Store
	// HomeworkSync copies the homework to Google Calendar; nil when that is turned off.
	HomeworkSync *homeworksync.Syncer
	// Assistant runs the Homework chat.
	Assistant homework.Assistant
	// ChatModel answers in the Chat.
	ChatModel chat.Model
	// Now tells the current time; tests pass a fake clock.
	Now func() time.Time
}

// New returns the Dashboard's HTTP handler.
func New(opts Options) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /api/calendar", calendarHandler(opts))
	lists := newGitHubLists(opts)
	mux.Handle("GET /api/github", githubHandler(opts, lists))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	mux.Handle("/", frontendHandler(opts.Frontend))

	root := http.NewServeMux()
	root.Handle("/", readOnly(mux))
	root.Handle("POST /api/chat", chatHandler(opts, lists)) // a POST, but changes nothing
	homeworkRoutes(root, opts)
	return ownPagesOnly(root)
}

// ownPagesOnly refuses requests that other websites make the owner's browser
// send. Binding to localhost doesn't stop those: a page anywhere can post to
// 127.0.0.1, or point its own host name at it (DNS rebinding).
func ownPagesOnly(next http.Handler) http.Handler {
	sameOrigin := http.NewCrossOriginProtection().Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "open the Dashboard at 127.0.0.1", http.StatusForbidden)
			return
		}
		sameOrigin.ServeHTTP(w, r)
	})
}

// readOnly refuses every method that could change something: everything but
// homework only ever reads.
func readOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// frontendHandler serves the built frontend's files. Any other path without a
// file extension is a client-side page route, so it gets index.html and the
// frontend's router picks the page.
func frontendHandler(frontend fs.FS) http.Handler {
	files := http.FileServerFS(frontend)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" {
			if _, err := fs.Stat(frontend, name); err == nil {
				files.ServeHTTP(w, r)
				return
			} else if !errors.Is(err, fs.ErrNotExist) || path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
		}
		http.ServeFileFS(w, r, frontend, "index.html")
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Listen opens the Dashboard's listener on 127.0.0.1 only, so nothing outside
// this machine can reach it (ADR 0001). Port 0 picks a free port.
func Listen(port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}
