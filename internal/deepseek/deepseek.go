// Package deepseek is the Homework chat's Assistant over the DeepSeek API.
package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Xeei/PersonalSpace/internal/homework"
	"github.com/Xeei/PersonalSpace/internal/secrets"
)

const (
	apiURL = "https://api.deepseek.com"
	model  = "deepseek-flash"
	// toolName is the function the model must call with its reply.
	toolName = "reply_to_owner"
	keyName  = "deepseek-api-key"
)

// SaveKey stores the DeepSeek API key in the secret store.
func SaveKey(store secrets.Store, key string) error { return store.Set(keyName, key) }

// Assistant talks to DeepSeek. It reads the API key from the secret store on
// each call, so a key stored while the Dashboard runs takes effect without a restart.
type Assistant struct {
	Store secrets.Store
	// URL is the API's address; blank means DeepSeek's.
	URL string
}

var _ homework.Assistant = (*Assistant)(nil)

// Reply asks the model for the next message and the updated draft.
func (a *Assistant) Reply(ctx context.Context, c homework.Conversation) (homework.Reply, error) {
	key, err := a.Store.Get(keyName)
	if errors.Is(err, secrets.ErrNotFound) {
		return homework.Reply{}, homework.ErrNotSetUp
	}
	if err != nil {
		return homework.Reply{}, err
	}

	messages := []homework.Message{{Role: "system", Content: systemPrompt(c)}}
	body, err := json.Marshal(map[string]any{
		"model":    model,
		"messages": append(messages, c.Messages...),
		// DeepSeek refuses a forced tool call in thinking mode, which is on by default.
		"thinking":    map[string]string{"type": "disabled"},
		"temperature": 0,
		"max_tokens":  1500,
		"tools":       []any{replyTool},
		"tool_choice": map[string]any{"type": "function", "function": map[string]string{"name": toolName}},
	})
	if err != nil {
		return homework.Reply{}, err
	}

	// The model can get the arguments wrong, so a bad answer is asked for once more.
	var bad error
	for range 2 {
		args, err := a.call(ctx, key, body)
		if err != nil {
			return homework.Reply{}, err
		}
		reply, err := parseReply(args)
		if err == nil {
			return reply, nil
		}
		bad = err
	}
	return homework.Reply{}, fmt.Errorf("DeepSeek's answer: %w", bad)
}

// call sends one request and returns the arguments of the model's tool call,
// blank when it made none.
func (a *Assistant) call(ctx context.Context, key string, body []byte) (string, error) {
	url := a.URL
	if url == "" {
		url = apiURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return "", homework.ErrKeyRefused
	case http.StatusPaymentRequired:
		return "", homework.ErrNoBalance
	default:
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 500))
		return "", fmt.Errorf("DeepSeek answered %s: %s", res.Status, msg)
	}

	var out struct {
		Choices []struct {
			Message struct {
				ToolCalls []struct {
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("reading DeepSeek's answer: %w", err)
	}
	for _, choice := range out.Choices {
		for _, tc := range choice.Message.ToolCalls {
			if tc.Function.Name == toolName {
				return tc.Function.Arguments, nil
			}
		}
	}
	return "", nil
}

func parseReply(args string) (homework.Reply, error) {
	if args == "" {
		return homework.Reply{}, errors.New("no reply")
	}
	var r homework.Reply
	if err := json.Unmarshal([]byte(args), &r); err != nil {
		return homework.Reply{}, fmt.Errorf("not the expected JSON: %w", err)
	}
	switch r.Step {
	case homework.StepAsk, homework.StepConfirm, homework.StepSave:
	default:
		return homework.Reply{}, fmt.Errorf("unknown step %q", r.Step)
	}
	if strings.TrimSpace(r.Message) == "" && r.Step != homework.StepSave {
		return homework.Reply{}, errors.New("blank message")
	}
	draft, err := r.Draft.Clean()
	if err != nil {
		return homework.Reply{}, err
	}
	r.Draft = draft
	return r, nil
}

func text(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

var replyTool = map[string]any{
	"type": "function",
	"function": map[string]any{
		"name":        toolName,
		"description": "Send the next chat message to the owner, with the homework details known so far.",
		"parameters": map[string]any{
			"type":     "object",
			"required": []string{"message", "draft", "step", "suggestions"},
			"properties": map[string]any{
				"message": text("The next chat message."),
				"step": map[string]any{
					"type":        "string",
					"enum":        []homework.Step{homework.StepAsk, homework.StepConfirm, homework.StepSave},
					"description": "ask: a detail is still missing. confirm: everything was asked, and the message asks whether to save. save: the owner just agreed to save.",
				},
				"suggestions": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "Up to 4 short likely answers to the message.",
				},
				"draft": map[string]any{
					"type":     "object",
					"required": []string{"title", "course", "dueDate", "dueTime", "notes", "priority"},
					"properties": map[string]any{
						"title":   text("Short name of the homework. Blank if unknown."),
						"course":  text("Course name. Blank if unknown or none."),
						"dueDate": text("YYYY-MM-DD. Blank if unknown or none."),
						"dueTime": text("24-hour HH:MM. Blank if unknown or none."),
						"notes":   text("Anything else worth remembering. Blank if none."),
						"priority": map[string]any{
							"type":        "string",
							"enum":        []string{"", homework.PriorityLow, homework.PriorityNormal, homework.PriorityHigh},
							"description": "Blank if unknown.",
						},
					},
				},
			},
		},
	},
}

// systemPrompt tells the model its job and what it can't know by itself: the
// time, the draft and the courses used before. Upcoming days are spelled out
// because models are bad at working out which date a weekday falls on.
func systemPrompt(c homework.Conversation) string {
	var days strings.Builder
	for i := range 15 {
		d := c.Now.AddDate(0, 0, i)
		fmt.Fprintf(&days, "- %s %s\n", d.Format(time.DateOnly), d.Weekday())
	}
	draft, _ := json.Marshal(c.Draft) // strings only, can't fail
	courses, _ := json.Marshal(c.Courses)

	return fmt.Sprintf(`You help a university student (the owner) note down one piece of homework at a time through a short chat.

Always answer by calling %s. The owner sees only "message" and "suggestions", plus a card with the draft.

How to run the chat:
- Collect the title, course, due date and time, priority and notes.
- Take every detail the owner already gave, even several in one message. Ask only for what is missing, one short question per message.
- The owner may skip any detail except the title. Never ask again about something they answered or skipped.
- Never invent details. If a date is unclear, ask.
- Reuse a course name from the known courses when the owner clearly means it.
- When everything was asked, use step "confirm" and ask whether to save.
- Use step "save" only when the owner agrees to save the unchanged draft. If they change something, update the draft and use "confirm" again.
- Never say the homework is saved. The app says so.
- After the app says an item was saved, start over with a blank draft for the next one. If the owner mentioned several, go on with the next.
- Copy the current draft into every reply, changed only by what the owner says.
- Write in the language the owner writes in. Keep messages to one or two short sentences, without Markdown.
- If the owner talks about something else, bring them back to the homework briefly.

Now: %s, %s.
Days ahead:
%s
Known courses: %s
Current draft: %s`,
		toolName, c.Now.Weekday(), c.Now.Format("2006-01-02 15:04"), days.String(), courses, draft)
}
