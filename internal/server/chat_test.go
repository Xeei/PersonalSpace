package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Xeei/PersonalSpace/internal/calendar"
	"github.com/Xeei/PersonalSpace/internal/chat"
	"github.com/Xeei/PersonalSpace/internal/github"
)

// fakeModel plays back scripted messages, one per call, repeating the last. It
// keeps what it was sent.
type fakeModel struct {
	mu         sync.Mutex
	script     []chat.Message
	err        error
	calls      int
	got        []chat.Message
	mustAnswer bool
}

func (f *fakeModel) Next(_ context.Context, messages []chat.Message, _ []chat.Tool, mustAnswer bool) (chat.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got, f.mustAnswer = slices.Clone(messages), mustAnswer
	if f.err != nil {
		return chat.Message{}, f.err
	}
	m := f.script[min(f.calls, len(f.script)-1)]
	f.calls++
	return m, nil
}

// result is what the model was told by its last tool call.
func (f *fakeModel) result() string { return f.got[len(f.got)-1].Content }

func callTool(name, arguments string) chat.Message {
	return chat.Message{Calls: []chat.Call{{ID: "call-" + name, Name: name, Arguments: arguments}}}
}

func says(text string) chat.Message { return chat.Message{Content: text} }

const question = `{"messages":[{"role":"user","content":"hello"}]}`

func askChat(t *testing.T, url string) chat.Answer {
	t.Helper()
	status, body := send(t, "POST", url+"/api/chat", question)
	if status != http.StatusOK {
		t.Fatalf("status = %d, body %s", status, body)
	}
	var a chat.Answer
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestChatSharesOnlyWhatTheQuestionNeeds(t *testing.T) {
	model := &fakeModel{script: []chat.Message{callTool("get_homework", "{}"), says("Lab 3 is due Friday.")}}
	cal, gh := &fakeCalendar{}, &fakeGitHub{}
	srv := startServerWith(t, serverDeps{chatModel: model, calendar: cal, github: []github.Owner{{Name: "xeei", Source: gh}}})
	addHomework(t, srv.URL, `{"title":"Lab 3","course":"Physics","dueDate":"2026-12-25","dueTime":"17:00","notes":"graphs"}`)

	a := askChat(t, srv.URL)

	if a.Message != "Lab 3 is due Friday." || !slices.Equal(a.LookedAt, []string{"Homework"}) {
		t.Errorf("answer = %+v", a)
	}
	for _, want := range []string{`"title":"Lab 3"`, `"due":"2026-12-25 Fri 17:00"`, `"daysLeft":4`, `"notes":"graphs"`} {
		if !strings.Contains(model.result(), want) {
			t.Errorf("tool result %s lacks %s", model.result(), want)
		}
	}
	if cal.callCount() != 0 || gh.callCount() != 0 {
		t.Errorf("asked Google %d and GitHub %d times, want neither", cal.callCount(), gh.callCount())
	}
	if first := model.got[0]; first.Role != "system" || !strings.Contains(first.Content, "2026-12-21 Mon 14:12") {
		t.Errorf("system message lacks the current time: %+v", first)
	}
}

func TestChatCalendarLooksMonthsAheadAndCountsFreeTime(t *testing.T) {
	event := func(title string, start, end time.Time) calendar.Event {
		return calendar.Event{CalendarID: "primary", Title: title, Start: start, End: end, Link: "https://secret.example", MeetingLink: "https://meet.example"}
	}
	day := func(n int) time.Time { return at(0, 0).AddDate(0, 0, n) }
	allDay := event("เปิดเทอม", day(21), day(22))
	allDay.AllDay = true
	declined := event("Declined party", at(18, 0), at(22, 0))
	declined.Response = calendar.Declined
	cal := &fakeCalendar{events: []calendar.Event{
		allDay, declined,
		event("Dinner", at(21, 0), at(23, 0)),
		event("Class", day(1).Add(9*time.Hour), day(1).Add(12*time.Hour)),
		event("Too late", day(200), day(201)),
	}}
	model := &fakeModel{script: []chat.Message{callTool("get_calendar", `{"from":"2026-12-21","to":"2027-01-11"}`), says("ok")}}
	srv := startServerWith(t, serverDeps{chatModel: model, calendar: cal})

	a := askChat(t, srv.URL)

	if !slices.Equal(a.LookedAt, []string{"Calendar"}) {
		t.Errorf("lookedAt = %q", a.LookedAt)
	}
	res := model.result()
	for _, want := range []string{
		`"days":22`, `"daysWithoutTimedEvents":20`, `"freeEvenings":21`,
		`{"title":"เปิดเทอม","firstDay":"2027-01-11 Mon","lastDay":"2027-01-11 Mon"}`,
		`{"title":"Dinner","start":"2026-12-21 Mon 21:00","end":"2026-12-21 Mon 23:00"}`,
	} {
		if !strings.Contains(res, want) {
			t.Errorf("result lacks %s:\n%s", want, res)
		}
	}
	for _, secret := range []string{"example", "Declined party", "Too late"} {
		if strings.Contains(res, secret) {
			t.Errorf("result shares %q", secret)
		}
	}
}

func TestChatCalendarStaysInItsStretch(t *testing.T) {
	tests := []struct{ name, args, want string }{
		{"past and far future are cut", `{"from":"2020-01-01","to":"2030-01-01"}`, `"from":"2026-12-21 Mon","to":"2027-06-21 Mon"`},
		{"all in the past", `{"from":"2020-01-01","to":"2020-02-01"}`, `"error":"only days from 2026-12-21 to 2027-06-21`},
		{"not dates", `{"from":"friday","to":"sunday"}`, `"error":"from and to must be dates`},
		{"not JSON", `{`, `"error":"the arguments are not valid JSON"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := &fakeModel{script: []chat.Message{callTool("get_calendar", tt.args), says("ok")}}
			askChat(t, startServerWith(t, serverDeps{chatModel: model}).URL)
			if !strings.Contains(model.result(), tt.want) {
				t.Errorf("result = %s, want %s", model.result(), tt.want)
			}
		})
	}
}

func TestChatNeverSharesOrganizationWork(t *testing.T) {
	personal := &fakeGitHub{lists: github.Lists{
		Contributions:  []github.ContributionCount{},
		MyPullRequests: []github.PullRequest{{Issue: issue("personalspace", 3, "Chat panel", at(14, 0)), Statuses: []string{"failure"}}},
		AssignedIssues: []github.AssignedIssue{assigned(issue("personalspace", 2, "Write README", at(12, 0)))},
	}}
	team := &fakeGitHub{lists: github.Lists{
		ReviewRequests: []github.Issue{issue("billing", 482, "Secret refunds", at(13, 0))},
		AssignedIssues: []github.AssignedIssue{assigned(issue("billing", 9, "Secret issue", at(13, 0)))},
	}}
	model := &fakeModel{script: []chat.Message{callTool("get_github", "{}"), says("ok")}}
	srv := startServerWith(t, serverDeps{chatModel: model, github: []github.Owner{{Name: "xeei", Source: personal}, {Name: "acme", Source: team}}})

	askChat(t, srv.URL)

	res := model.result()
	for _, want := range []string{"Chat panel", `"ciStatus":"failing"`, "Write README", "organizations is not shared"} {
		if !strings.Contains(res, want) {
			t.Errorf("result lacks %q: %s", want, res)
		}
	}
	for _, secret := range []string{"Secret", "billing", "acme", "https://"} {
		if strings.Contains(res, secret) {
			t.Errorf("result shares %q: %s", secret, res)
		}
	}
	// The Widget asked for the same lists; both use one cache.
	getGitHub(t, srv.URL)
	if personal.callCount() != 1 {
		t.Errorf("GitHub was asked %d times, want once", personal.callCount())
	}
}

func TestChatTellsTheModelWhenAnAreaFails(t *testing.T) {
	tests := []struct {
		name, tool, want string
		deps             serverDeps
	}{
		{"calendar not connected", "get_calendar", "personalspace auth google", serverDeps{calendar: &fakeCalendar{err: calendar.ErrNotSetUp}}},
		{"calendar down", "get_calendar", "Calendar can't be read right now", serverDeps{calendar: &fakeCalendar{err: errors.New("secret detail")}}},
		{"no GitHub owners", "get_github", "GitHub isn't connected", serverDeps{}},
		{"no such tool", "delete_everything", "there is no tool", serverDeps{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := &fakeModel{script: []chat.Message{callTool(tt.tool, `{"from":"2026-12-21","to":"2026-12-22"}`), says("Sorry.")}}
			tt.deps.chatModel = model

			a := askChat(t, startServerWith(t, tt.deps).URL)

			if !strings.Contains(model.result(), tt.want) || strings.Contains(model.result(), "secret detail") {
				t.Errorf("result = %s, want %q", model.result(), tt.want)
			}
			if len(a.LookedAt) != 0 {
				t.Errorf("lookedAt = %q, want none", a.LookedAt)
			}
		})
	}
}

func TestChatStopsAModelThatNeverAnswers(t *testing.T) {
	model := &fakeModel{script: []chat.Message{callTool("get_homework", "{}")}}
	srv := startServerWith(t, serverDeps{chatModel: model})

	status, _ := send(t, "POST", srv.URL+"/api/chat", question)

	if status != http.StatusBadGateway || model.calls != 6 || !model.mustAnswer {
		t.Errorf("status %d after %d calls, last forced to answer: %v", status, model.calls, model.mustAnswer)
	}
}

func TestChatProblems(t *testing.T) {
	for err, want := range map[error]int{chat.ErrNotSetUp: 503, chat.ErrKeyRefused: 503, chat.ErrNoBalance: 503, context.DeadlineExceeded: 504, errors.New("x"): 502} {
		srv := startServerWith(t, serverDeps{chatModel: &fakeModel{err: err}})
		if status, _ := send(t, "POST", srv.URL+"/api/chat", question); status != want {
			t.Errorf("%v: status = %d, want %d", err, status, want)
		}
	}
	srv := startServer(t)
	for _, body := range []string{`{"messages":[]}`, `{"messages":[{"role":"tool","content":"x"},{"role":"user","content":"x"}]}`} {
		if status, _ := send(t, "POST", srv.URL+"/api/chat", body); status != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", body, status)
		}
	}
	crossSite := func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }
	if status, _ := send(t, "POST", srv.URL+"/api/chat", question, crossSite); status != http.StatusForbidden {
		t.Errorf("cross-site: status = %d, want 403", status)
	}
}
