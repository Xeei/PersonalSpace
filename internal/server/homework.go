package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/Xeei/PersonalSpace/internal/homework"
)

const (
	// chatTimeout is how long the Assistant gets for one reply.
	chatTimeout = 45 * time.Second
	// maxBody is the largest request body accepted: room for maxMessages long
	// messages in a script that takes 3 bytes a letter, such as Thai.
	maxBody = 256 << 10
	// maxMessages is how much of a long conversation the Assistant gets.
	maxMessages = 30
)

// homeworkRoutes adds the Homework Widget's endpoints. They are the only ones
// that change anything.
func homeworkRoutes(mux *http.ServeMux, opts Options) {
	h := homeworkHandlers{store: opts.Homework, assistant: opts.Assistant, now: opts.Now}
	mux.HandleFunc("GET /api/homework", h.list)
	mux.HandleFunc("POST /api/homework", h.add)
	mux.HandleFunc("PATCH /api/homework/{id}", h.setDone)
	mux.HandleFunc("DELETE /api/homework/{id}", h.remove)
	mux.HandleFunc("POST /api/homework/chat", h.chat)
}

type homeworkHandlers struct {
	store     *homework.Store
	assistant homework.Assistant
	now       func() time.Time
}

func (h homeworkHandlers) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.List()
	if err != nil {
		log.Printf("homework: %v", err)
		writeJSON(w, http.StatusOK, envelope{State: stateUnavailable})
		return
	}
	now := h.now()
	env := envelope{State: stateLoaded, FetchedAt: &now, Data: homework.BuildView(items, now)}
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
	w.WriteHeader(http.StatusNoContent)
}

func (h homeworkHandlers) remove(w http.ResponseWriter, r *http.Request) {
	if err := h.store.Delete(r.PathValue("id")); err != nil {
		h.storeFailed(w, err)
		return
	}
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
		Messages []homework.Message `json:"messages"`
		// Draft is the draft the owner last saw.
		Draft homework.Details `json:"draft"`
		// Confirming is whether the owner was just asked to save Draft.
		Confirming bool `json:"confirming"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	messages := body.Messages
	if len(messages) == 0 || messages[len(messages)-1].Role != homework.RoleUser {
		writeProblem(w, http.StatusBadRequest, problem{Message: "the last message must be the owner's"})
		return
	}
	for _, m := range messages {
		if m.Role != homework.RoleUser && m.Role != homework.RoleAssistant {
			writeProblem(w, http.StatusBadRequest, problem{Message: "a message has an unknown role"})
			return
		}
	}
	messages = messages[max(0, len(messages)-maxMessages):]

	items, err := h.store.List()
	if err != nil {
		// Known courses are a convenience; saving reports a broken file.
		log.Printf("homework: %v", err)
	}
	ctx, cancel := context.WithTimeout(r.Context(), chatTimeout)
	defer cancel()
	reply, err := h.assistant.Reply(ctx, homework.Conversation{
		Messages: messages,
		Draft:    body.Draft,
		Courses:  homework.Courses(items),
		Now:      h.now(),
	})
	const authCommand = "personalspace auth deepseek"
	switch {
	case errors.Is(err, homework.ErrNotSetUp):
		writeProblem(w, http.StatusServiceUnavailable, problem{Message: "No DeepSeek API key is stored", Command: authCommand})
	case errors.Is(err, homework.ErrKeyRefused):
		writeProblem(w, http.StatusServiceUnavailable, problem{Message: "DeepSeek refused the API key", Command: authCommand})
	case errors.Is(err, homework.ErrNoBalance):
		writeProblem(w, http.StatusServiceUnavailable, problem{Message: "Your DeepSeek account has no balance left"})
	case r.Context().Err() != nil:
		// The owner cancelled or closed the page: nobody is waiting for an answer.
	case errors.Is(err, context.DeadlineExceeded):
		log.Printf("homework chat: no answer within %v", chatTimeout)
		writeProblem(w, http.StatusGatewayTimeout, problem{Message: "DeepSeek took too long to answer. Your message is back in the box, so you can send it again"})
	case err != nil:
		log.Printf("homework chat: %v", err)
		writeProblem(w, http.StatusBadGateway, problem{Message: "DeepSeek didn't answer"})
	default:
		writeJSON(w, http.StatusOK, homework.Guard(reply, body.Draft, body.Confirming))
	}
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
