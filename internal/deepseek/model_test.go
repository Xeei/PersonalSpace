package deepseek

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Xeei/PersonalSpace/internal/chat"
)

func TestModelSendsToolsAndReadsCalls(t *testing.T) {
	var req struct {
		Messages []map[string]any
		Tools    []struct{ Function struct{ Name string } }
		Choice   string `json:"tool_choice"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &req); err != nil {
			t.Error(err)
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"c2","type":"function","function":{"name":"get_github","arguments":"{}"}}]}}]}`)
	}))
	t.Cleanup(srv.Close)
	store := memoryStore{}
	_ = SaveKey(store, "sk-test")

	m := &Model{Store: store, URL: srv.URL}
	got, err := m.Next(t.Context(), []chat.Message{
		{Role: chat.RoleUser, Content: "hi"},
		{Role: chat.RoleAssistant, Calls: []chat.Call{{ID: "c1", Name: "get_homework", Arguments: "{}"}}},
		{Role: chat.RoleTool, CallID: "c1", Content: "{}"},
	}, []chat.Tool{{Name: "get_github", Parameters: map[string]any{"type": "object"}}}, true)

	if err != nil {
		t.Fatal(err)
	}
	if len(got.Calls) != 1 || got.Calls[0] != (chat.Call{ID: "c2", Name: "get_github", Arguments: "{}"}) {
		t.Errorf("message = %+v", got)
	}
	if req.Choice != "none" || req.Tools[0].Function.Name != "get_github" || req.Messages[2]["tool_call_id"] != "c1" || req.Messages[1]["tool_calls"] == nil {
		t.Errorf("request = %+v", req)
	}
}
