package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %q, want /chat/completions", r.URL.Path)
		}

		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content-type = %q, want application/json", got)
		}

		var req struct {
			chatRequest
			Tools json.RawMessage `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("request body is not valid JSON: %v", err)
		}

		if req.Model != "test-model" {
			t.Errorf("model = %q, want test-model", req.Model)
		}

		if len(req.Messages) != 1 || req.Messages[0].Content != "hello" {
			t.Errorf("messages = %+v", req.Messages)
		}
		if req.Tools != nil {
			t.Errorf("tools = %s, want field omitted for text chat", req.Tools)
		}

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message": {"role":"assistant", "content":"hi there"}, "finish_reason":"stop"}]}`)
	}))
	defer srv.Close()

	c := New(srv.URL, "", "test-model")

	msg, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hello"}}, nil)
	if err != nil {
		t.Fatalf("chat returned an error: %v", err)
	}

	if msg.Content != "hi there" {
		t.Errorf("content = %q", msg.Content)
	}

	if msg.Role != "assistant" {
		t.Errorf("role = %q", msg.Role)
	}
}

func TestChatHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error": "model not found"}`)
	}))

	defer srv.Close()

	c := New(srv.URL, "", "bad_model")
	_, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, nil)
	if err == nil {
		t.Errorf("expected error, got nil")
	}
}

func TestChatResponses(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		wantErr  bool
		wantText string
	}{
		{"ok", 200, `{"choices":[{"message":{"role":"assistant","content":"hi"}}]}`, false, "hi"},
		{"http 400", 400, `{"error":"bad"}`, true, ""},
		{"http 500", 500, `oops`, true, ""},
		{"no choices", 200, `{"choices":[]}`, true, ""},
		{"not json", 200, `hello`, true, ""},
		{"missing role", 200, `{"choices":[{"message":{"content":"hi"}}]}`, false, "hi"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()

			msg, err := New(srv.URL, "", "m").Chat(context.Background(),
				[]Message{{Role: "user", Content: "x"}}, nil)

			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if msg.Content != tc.wantText {
				t.Errorf("content = %q, want %q", msg.Content, tc.wantText)
			}
		})
	}
}

// TestChatWithTools checks both directions of the tool protocol: the request
// carries the tool descriptions, and a tool_calls reply is decoded into the
// Message instead of being lost.
func TestChatWithTools(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("request body is not valid JSON: %v", err)
		}
		if len(req.Tools) != 1 {
			t.Errorf("tools length = %d, want 1", len(req.Tools))
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		tool := req.Tools[0]
		if tool.Type != "function" || tool.Function.Name != "read_file" {
			t.Errorf("tool = %+v", tool)
		}
		if tool.Function.Description == "" {
			t.Error("tool description is empty")
		}

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"go.mod\"}"}}]},"finish_reason":"tool_calls"}]}`)
	}))
	defer srv.Close()

	tools := []Tool{{
		Type: "function",
		Function: FunctionDef{
			Name:        "read_file",
			Description: "Read a file",
			Parameters:  json.RawMessage(`{"type":"object"}`),
		},
	}}
	c := New(srv.URL, "", "test-model")
	msg, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "read go.mod"}}, tools)
	if err != nil {
		t.Fatalf("Chat returned an error: %v", err)
	}
	if len(msg.ToolCalls) != 1 {
		t.Fatalf("len(tool_calls) = %d, want 1", len(msg.ToolCalls))
	}
	tc := msg.ToolCalls[0]
	if tc.ID != "call_1" || tc.Function.Name != "read_file" {
		t.Errorf("tool call = %+v", tc)
	}
	if tc.Function.Arguments != `{"path":"go.mod"}` {
		t.Errorf("arguments = %q", tc.Function.Arguments)
	}
}

func TestChatToolCalls(t *testing.T) {
	const arguments = `{"path":"main.go"}`
	const result = "1: package main\n(end of file)\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Tools []struct {
				Type     string `json:"type"`
				Function struct {
					Name        string `json:"name"`
					Description string `json:"description"`
					Parameters  struct {
						Type     string   `json:"type"`
						Required []string `json:"required"`
					} `json:"parameters"`
				} `json:"function"`
			} `json:"tools"`
			Messages []map[string]json.RawMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(req.Tools) != 1 {
			t.Errorf("len(tools) = %d, want 1", len(req.Tools))
		} else {
			tool := req.Tools[0]
			if tool.Type != "function" || tool.Function.Name != "read_file" || tool.Function.Description != "Read a file." {
				t.Errorf("tool = %+v", tool)
			}
			schema := tool.Function.Parameters
			if schema.Type != "object" || len(schema.Required) != 1 || schema.Required[0] != "path" {
				t.Errorf("parameters = %+v, want an object schema requiring path", schema)
			}
		}
		switch len(req.Messages) {
		case 1:
			if req.Messages[0]["tool_calls"] != nil || req.Messages[0]["tool_call_id"] != nil {
				t.Errorf("user message has tool fields: %s", req.Messages[0])
			}
			fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"read_file","arguments":%q}}]}}]}`, arguments)
		case 3:
			if string(req.Messages[1]["role"]) != `"assistant"` || req.Messages[1]["tool_calls"] == nil {
				t.Errorf("assistant message is missing its tool call: %s", req.Messages[1])
			}
			toolResult := req.Messages[2]
			if string(toolResult["role"]) != `"tool"` || string(toolResult["tool_call_id"]) != `"call_1"` || string(toolResult["content"]) != fmt.Sprintf("%q", result) {
				t.Errorf("unexpected tool message: %s", toolResult)
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"It declares package main."}}]}`)
		default:
			t.Errorf("unexpected message count %d", len(req.Messages))
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	c := New(srv.URL, "", "test-model")
	defs := []Tool{{Type: "function", Function: FunctionDef{
		Name:        "read_file",
		Description: "Read a file.",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
	}}}
	history := []Message{{Role: "user", Content: "What is in main.go?"}}
	ctx := context.Background()
	reply, err := c.Chat(ctx, history, defs)
	if err != nil {
		t.Fatalf("send tool definitions: %v", err)
	}
	want := ToolCall{ID: "call_1", Type: "function", Function: FunctionCall{Name: "read_file", Arguments: arguments}}
	if reply.Role != "assistant" || reply.Content != "" || len(reply.ToolCalls) != 1 || reply.ToolCalls[0] != want {
		t.Fatalf("reply = %+v, want an assistant tool call %+v", reply, want)
	}

	// Feeding back one fixed result tests the wire format without an agent loop.
	history = append(history, reply, Message{Role: "tool", ToolCallID: reply.ToolCalls[0].ID, Content: result})
	reply, err = c.Chat(ctx, history, defs)
	if err != nil {
		t.Fatalf("send tool result: %v", err)
	}
	if reply.Content != "It declares package main." || len(reply.ToolCalls) != 0 {
		t.Errorf("reply = %+v, want the final text answer", reply)
	}
}

// TestChatWireFormatForToolMessages pins down the JSON field names of the
// assistant/tool pair. If those names drift, real servers reject the request
// with HTTP 400, and this test says why.
func TestChatWireFormatForToolMessages(t *testing.T) {
	var seen map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&seen); err != nil {
			t.Errorf("decode request: %v", err)
		}
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"done"}}]}`)
	}))
	defer srv.Close()

	history := []Message{
		{Role: "user", Content: "read it"},
		{Role: "assistant", ToolCalls: []ToolCall{{
			ID: "call_1", Type: "function",
			Function: FunctionCall{Name: "read_file", Arguments: `{"path":"go.mod"}`},
		}}},
		{Role: "tool", ToolCallID: "call_1", Content: "     1\tmodule adze"},
	}
	c := New(srv.URL, "", "test-model")
	if _, err := c.Chat(context.Background(), history, nil); err != nil {
		t.Fatalf("Chat: %v", err)
	}

	msgs, _ := seen["messages"].([]any)
	if len(msgs) != 3 {
		t.Fatalf("len(messages) = %d, want 3", len(msgs))
	}

	assistant, _ := msgs[1].(map[string]any)
	calls, _ := assistant["tool_calls"].([]any)
	if len(calls) != 1 {
		t.Fatalf("assistant.tool_calls = %v, want one entry", assistant["tool_calls"])
	}
	call, _ := calls[0].(map[string]any)
	if call["id"] != "call_1" {
		t.Errorf("tool call id = %v", call["id"])
	}
	fn, _ := call["function"].(map[string]any)
	if fn["name"] != "read_file" {
		t.Errorf("function name = %v", fn["name"])
	}

	toolMsg, _ := msgs[2].(map[string]any)
	if toolMsg["role"] != "tool" || toolMsg["tool_call_id"] != "call_1" {
		t.Errorf("tool message = %v", toolMsg)
	}
	if _, has := toolMsg["tool_calls"]; has {
		t.Error("tool message should not carry tool_calls")
	}
}
