package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/Xeei/PersonalSpace/internal/chat"
	"github.com/Xeei/PersonalSpace/internal/secrets"
)

const (
	apiURL  = "https://api.deepseek.com"
	model   = "deepseek-flash"
	keyName = "deepseek-api-key"
)

// SaveKey stores the DeepSeek API key in the secret store.
func SaveKey(store secrets.Store, key string) error { return store.Set(keyName, key) }

// message is a chat completion message as DeepSeek reads and writes it.
type message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// complete sends one chat completion request and returns the model's message.
// It reads the API key on each call, so a key stored while the Dashboard runs
// takes effect without a restart. A blank url means DeepSeek's.
func complete(ctx context.Context, store secrets.Store, url string, request map[string]any) (message, error) {
	key, err := store.Get(keyName)
	if errors.Is(err, secrets.ErrNotFound) {
		return message{}, chat.ErrNotSetUp
	}
	if err != nil {
		return message{}, err
	}
	body, err := json.Marshal(request)
	if err != nil {
		return message{}, err
	}
	if url == "" {
		url = apiURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return message{}, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return message{}, err
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return message{}, chat.ErrKeyRefused
	case http.StatusPaymentRequired:
		return message{}, chat.ErrNoBalance
	default:
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 500))
		return message{}, fmt.Errorf("DeepSeek answered %s: %s", res.Status, msg)
	}
	var out struct {
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return message{}, fmt.Errorf("reading DeepSeek's answer: %w", err)
	}
	if len(out.Choices) == 0 {
		return message{}, errors.New("DeepSeek's answer has no message")
	}
	return out.Choices[0].Message, nil
}
