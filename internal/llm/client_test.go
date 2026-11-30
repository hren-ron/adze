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

		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("request body is not valid JSON: %v", err)
		}

		if req.Model != "test-model" {
			t.Errorf("model = %q, want test-model", req.Model)
		}

		if len(req.Messages) != 1 || req.Messages[0].Content != "hello" {
			t.Errorf("messages = %+v", req.Messages)
		}

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message": {"role":"assistant", "content":"hi there"}, "finish_reason":"stop"}]}`)
	}))
	defer srv.Close()

	c := New(srv.URL, "", "test-model")

	msg, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hello"}})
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
	_, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if err == nil {
		t.Errorf("expected error, got nil")
	}
}
