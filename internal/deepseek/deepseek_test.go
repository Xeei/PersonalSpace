package deepseek

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Xeei/PersonalSpace/internal/chat"
	"github.com/Xeei/PersonalSpace/internal/homework"
	"github.com/Xeei/PersonalSpace/internal/secrets"
)

type memoryStore map[string]string

func (m memoryStore) Get(key string) (string, error) {
	if v, ok := m[key]; ok {
		return v, nil
	}
	return "", secrets.ErrNotFound
}

func (m memoryStore) Set(key, value string) error { m[key] = value; return nil }

// fakeAPI answers each call with the next answer (a tool call's arguments, or
// a status code) and keeps the last request.
type fakeAPI struct {
	answers []any
	calls   int
	auth    string
	body    string
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.auth, f.body = r.Header.Get("Authorization"), string(b)
	answer := f.answers[f.calls]
	f.calls++
	if status, ok := answer.(int); ok {
		w.WriteHeader(status)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{
		"tool_calls": []any{map[string]any{"function": map[string]any{"name": toolName, "arguments": answer}}},
	}}}})
}

func ask(t *testing.T, api *fakeAPI) (homework.Reply, error) {
	t.Helper()
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	store := memoryStore{}
	if err := SaveKey(store, "sk-test"); err != nil {
		t.Fatal(err)
	}
	a := &Assistant{Store: store, URL: srv.URL}
	return a.Reply(t.Context(), homework.Conversation{
		Messages: []homework.Message{{Role: homework.RoleUser, Content: "lab 3 due friday"}},
		Courses:  []string{"Physics"},
		Now:      time.Date(2026, 12, 21, 14, 12, 0, 0, time.UTC),
	})
}

const goodAnswer = `{"message":"Which course?","step":"ask","suggestions":["Physics"],"draft":{"title":" Lab 3 ","course":"","dueDate":"2026-12-25","dueTime":"","notes":"","priority":""}}`

func TestReply(t *testing.T) {
	api := &fakeAPI{answers: []any{goodAnswer}}

	r, err := ask(t, api)

	if err != nil {
		t.Fatal(err)
	}
	if r.Message != "Which course?" || r.Draft.Title != "Lab 3" || r.Draft.DueDate != "2026-12-25" || r.Suggestions[0] != "Physics" {
		t.Errorf("reply = %+v", r)
	}
	if api.auth != "Bearer sk-test" {
		t.Errorf("Authorization = %q", api.auth)
	}
	var req struct {
		Thinking struct{ Type string }
		Messages []homework.Message
	}
	if err := json.Unmarshal([]byte(api.body), &req); err != nil {
		t.Fatal(err)
	}
	if req.Thinking.Type != "disabled" {
		t.Errorf("thinking = %q; a forced tool call needs it disabled", req.Thinking.Type)
	}
	if len(req.Messages) != 2 || req.Messages[0].Role != "system" || req.Messages[1].Content != "lab 3 due friday" {
		t.Fatalf("messages = %+v", req.Messages)
	}
	for _, want := range []string{"Monday, 2026-12-21 14:12", "2026-12-25 Friday", `["Physics"]`} {
		if !strings.Contains(req.Messages[0].Content, want) {
			t.Errorf("system prompt lacks %q", want)
		}
	}
}

func TestBadAnswerIsAskedForOnceMore(t *testing.T) {
	bad := strings.Replace(goodAnswer, "2026-12-25", "Friday", 1)

	api := &fakeAPI{answers: []any{bad, goodAnswer}}
	if _, err := ask(t, api); err != nil || api.calls != 2 {
		t.Errorf("err = %v after %d calls, want success on the second", err, api.calls)
	}

	api = &fakeAPI{answers: []any{bad, "{truncated"}}
	if _, err := ask(t, api); err == nil || api.calls != 2 {
		t.Errorf("err = %v after %d calls, want an error after two", err, api.calls)
	}
}

func TestErrorsTheOwnerCanFix(t *testing.T) {
	if _, err := ask(t, &fakeAPI{answers: []any{401}}); !errors.Is(err, chat.ErrKeyRefused) {
		t.Errorf("401: err = %v", err)
	}
	if _, err := ask(t, &fakeAPI{answers: []any{402}}); !errors.Is(err, chat.ErrNoBalance) {
		t.Errorf("402: err = %v", err)
	}
	a := &Assistant{Store: memoryStore{}}
	if _, err := a.Reply(t.Context(), homework.Conversation{}); !errors.Is(err, chat.ErrNotSetUp) {
		t.Errorf("no key: err = %v", err)
	}
}
