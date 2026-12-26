package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/Xeei/PersonalSpace/internal/homework"
	"github.com/Xeei/PersonalSpace/internal/homeworksync"
)

const (
	// chatTimeout is how long the owner waits for one reply at most.
	chatTimeout = 60 * time.Second
	// maxBody is the largest request body accepted: room for maxMessages long
	// messages in a script that takes 3 bytes a letter, such as Thai.
	maxBody = 256 << 10
)

// homeworkRoutes adds the Homework Widget's endpoints. They are the only ones
// that change anything.
func homeworkRoutes(mux *http.ServeMux, opts Options) {
	h := homeworkHandlers{store: opts.Homework, sync: opts.HomeworkSync, assistant: opts.Assistant, now: opts.Now}
	mux.HandleFunc("GET /api/homework", h.list)
	mux.HandleFunc("POST /api/homework", h.add)
	mux.HandleFunc("PATCH /api/homework/{id}", h.setDone)
	mux.HandleFunc("DELETE /api/homework/{id}", h.remove)
	mux.HandleFunc("POST /api/homework/chat", h.chat)
}

type homeworkHandlers struct {
	store     *homework.Store
	sync      *homeworksync.Syncer // nil when turned off
	assistant homework.Assistant
	now       func() time.Time
}

// changed has a change copied to Google Calendar. The owner doesn't wait for it.
func (h homeworkHandlers) changed() {
	if h.sync != nil {
		h.sync.Changed()
	}
}

// homeworkView is the Homework Widget's data.
type homeworkView struct {
	homework.View
	// CalendarSync is how the Google calendar stands; absent when that is turned off.
	CalendarSync homeworksync.State `json:"calendarSync,omitempty"`
}

func (h homeworkHandlers) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.List()
	if err != nil {
		log.Printf("homework: %v", err)
		writeJSON(w, http.StatusOK, envelope{State: stateUnavailable})
		return
	}
	now := h.now()
	view := homeworkView{View: homework.BuildView(items, now)}
	if h.sync != nil {
		view.CalendarSync = h.sync.State()
	}
	env := envelope{State: stateLoaded, FetchedAt: &now, Data: view}
	if len(items) == 0 {
		env.State = stateEmpty
	}
	writeJSON(w, http.StatusOK, env)
}

func (h homeworkHandlers) add(w http.ResponseWriter, r *http.Request) {
	var details homework.Details
	if !readJSON(w, r, &details) {
		return
	}
	details, err := details.Clean()
	if err != nil {
		writeProblem(w, http.StatusBadRequest, problem{Message: err.Error()})
		return
	}
	if details.Title == "" {
		writeProblem(w, http.StatusBadRequest, problem{Message: "homework needs a title"})
		return
	}
	if details.Priority == "" {
		details.Priority = homework.PriorityNormal
	}
	item, err := h.store.Add(details, h.now())
	if err != nil {
		h.storeFailed(w, err)
		return
	}
	h.changed()
	writeJSON(w, http.StatusCreated, item)
}

func (h homeworkHandlers) setDone(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Done *bool `json:"done"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Done == nil {
		writeProblem(w, http.StatusBadRequest, problem{Message: "done is missing"})
		return
	}
	if err := h.store.SetDone(r.PathValue("id"), *body.Done); err != nil {
		h.storeFailed(w, err)
		return
	}
	h.changed()
	w.WriteHeader(http.StatusNoContent)
}

func (h homeworkHandlers) remove(w http.ResponseWriter, r *http.Request) {
	if err := h.store.Delete(r.PathValue("id")); err != nil {
		h.storeFailed(w, err)
		return
	}
	h.changed()
	w.WriteHeader(http.StatusNoContent)
}

func (h homeworkHandlers) storeFailed(w http.ResponseWriter, err error) {
	if errors.Is(err, homework.ErrNotFound) {
		writeProblem(w, http.StatusNotFound, problem{Message: "That homework no longer exists"})
		return
	}
	log.Printf("homework: %v", err)
	writeProblem(w, http.StatusInternalServerError, problem{Message: "The homework file couldn't be updated"})
}

// chat answers the owner's latest message. It saves nothing: when the owner
// has agreed to the draft it says so, and the frontend adds the item.
func (h homeworkHandlers) chat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Messages []chatMessage `json:"messages"`
		// Draft is the draft the owner last saw.
		Draft homework.Details `json:"draft"`
		// Confirming is whether the owner was just asked to save Draft.
		Confirming bool `json:"confirming"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	messages, ok := conversation(w, body.Messages)
	if !ok {
		return
	}
	asked := make([]homework.Message, len(messages))
	for i, m := range messages {
		asked[i] = homework.Message{Role: m.Role, Content: m.Content}
	}

	items, err := h.store.List()
	if err != nil {
		// Known courses are a convenience; saving reports a broken file.
		log.Printf("homework: %v", err)
	}
	ctx, cancel := context.WithTimeout(r.Context(), chatTimeout)
	defer cancel()
	reply, err := h.assistant.Reply(ctx, homework.Conversation{
		Messages: asked,
		Draft:    body.Draft,
		Courses:  homework.Courses(items),
		Now:      h.now(),
	})
	if err != nil {
		chatFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, homework.Guard(reply, body.Draft, body.Confirming))
}

// readJSON decodes the request's body into v, or answers why it can't.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		writeProblem(w, http.StatusBadRequest, problem{Message: "the request isn't valid JSON"})
		return false
	}
	return true
}

func writeProblem(w http.ResponseWriter, status int, p problem) {
	writeJSON(w, status, map[string]problem{"problem": p})
}
