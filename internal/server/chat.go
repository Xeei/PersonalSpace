package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/Xeei/PersonalSpace/internal/calendar"
	"github.com/Xeei/PersonalSpace/internal/chat"
	"github.com/Xeei/PersonalSpace/internal/github"
)

// maxMessages is how much of a long conversation is passed on.
const maxMessages = 30

// chatMessage is one message as the frontend sends it.
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chatHandler serves the Chat. It changes nothing: the conversation lives in
// the browser and comes along with every question.
func chatHandler(opts Options, githubLists *githubLists) http.Handler {
	c := &chat.Chat{Model: opts.ChatModel, Now: opts.Now, Sources: chat.Sources{
		// Asked directly, not from the Widget's cache, which holds only 8 days.
		Events: func(ctx context.Context, from, to time.Time) ([]calendar.Event, error) {
			ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
			defer cancel()
			return opts.Calendar.Events(ctx, opts.CalendarIDs, from, to)
		},
		GitHub: func(ctx context.Context) (chat.GitHubLists, error) {
			if len(opts.GitHub) == 0 {
				return chat.GitHubLists{}, github.ErrNotSetUp
			}
			res := githubLists.Get(ctx)
			var token ownerTokenProblem
			if errors.As(res.Err, &token) {
				return chat.GitHubLists{}, token.err
			}
			if !res.HasValue {
				return chat.GitHubLists{}, res.Err
			}
			return chat.GitHubLists{Owners: res.Value, FetchedAt: res.FetchedAt, Stale: res.Err != nil}, nil
		},
		Homework: opts.Homework.List,
	}}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []chatMessage `json:"messages"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		messages, ok := conversation(w, body.Messages)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), chatTimeout)
		defer cancel()
		answer, err := c.Reply(ctx, messages)
		if err != nil {
			chatFailed(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, answer)
	})
}

// conversation checks the messages a browser sent, or answers what's wrong
// with them, and keeps the latest.
func conversation(w http.ResponseWriter, sent []chatMessage) ([]chat.Message, bool) {
	if len(sent) == 0 || sent[len(sent)-1].Role != chat.RoleUser {
		writeProblem(w, http.StatusBadRequest, problem{Message: "the last message must be the owner's"})
		return nil, false
	}
	var messages []chat.Message
	for _, m := range sent[max(0, len(sent)-maxMessages):] {
		if m.Role != chat.RoleUser && m.Role != chat.RoleAssistant {
			writeProblem(w, http.StatusBadRequest, problem{Message: "a message has an unknown role"})
			return nil, false
		}
		messages = append(messages, chat.Message{Role: m.Role, Content: m.Content})
	}
	return messages, true
}

// chatFailed answers why DeepSeek gave no reply.
func chatFailed(w http.ResponseWriter, r *http.Request, err error) {
	const authCommand = "personalspace auth deepseek"
	switch {
	case r.Context().Err() != nil:
		// The owner cancelled or closed the page: nobody is waiting for an answer.
	case errors.Is(err, chat.ErrNotSetUp):
		writeProblem(w, http.StatusServiceUnavailable, problem{Message: "No DeepSeek API key is stored", Command: authCommand})
	case errors.Is(err, chat.ErrKeyRefused):
		writeProblem(w, http.StatusServiceUnavailable, problem{Message: "DeepSeek refused the API key", Command: authCommand})
	case errors.Is(err, chat.ErrNoBalance):
		writeProblem(w, http.StatusServiceUnavailable, problem{Message: "Your DeepSeek account has no balance left"})
	case errors.Is(err, context.DeadlineExceeded):
		log.Printf("chat: no answer within %v", chatTimeout)
		writeProblem(w, http.StatusGatewayTimeout, problem{Message: "DeepSeek took too long to answer. Your message is back in the box, so you can send it again"})
	default:
		log.Printf("chat: %v", err)
		writeProblem(w, http.StatusBadGateway, problem{Message: "DeepSeek didn't answer"})
	}
}
