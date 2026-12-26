package deepseek

import (
	"context"

	"github.com/Xeei/PersonalSpace/internal/chat"
	"github.com/Xeei/PersonalSpace/internal/secrets"
)

// Model is the Chat's Model.
type Model struct {
	Store secrets.Store
	// URL is the API's address; blank means DeepSeek's.
	URL string
}

var _ chat.Model = (*Model)(nil)

// Next asks DeepSeek for the next message.
func (m *Model) Next(ctx context.Context, messages []chat.Message, tools []chat.Tool, mustAnswer bool) (chat.Message, error) {
	sent := make([]message, len(messages))
	for i, msg := range messages {
		sent[i] = message{Role: msg.Role, Content: msg.Content, ToolCallID: msg.CallID}
		for _, c := range msg.Calls {
			tc := toolCall{ID: c.ID, Type: "function"}
			tc.Function.Name, tc.Function.Arguments = c.Name, c.Arguments
			sent[i].ToolCalls = append(sent[i].ToolCalls, tc)
		}
	}
	functions := make([]any, len(tools))
	for i, t := range tools {
		functions[i] = map[string]any{"type": "function", "function": map[string]any{
			"name": t.Name, "description": t.Description, "parameters": t.Parameters,
		}}
	}
	choice := "auto"
	if mustAnswer {
		choice = "none"
	}
	got, err := complete(ctx, m.Store, m.URL, map[string]any{
		"model":       model,
		"messages":    sent,
		"tools":       functions,
		"tool_choice": choice,
		// Thinking makes every reply slower, and would have to be sent back each time.
		"thinking":    map[string]string{"type": "disabled"},
		"temperature": 0,
		"max_tokens":  1500,
	})
	if err != nil {
		return chat.Message{}, err
	}
	out := chat.Message{Role: chat.RoleAssistant, Content: got.Content}
	for _, tc := range got.ToolCalls {
		out.Calls = append(out.Calls, chat.Call{ID: tc.ID, Name: tc.Function.Name, Arguments: tc.Function.Arguments})
	}
	return out, nil
}
