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
				[]Message{{Role: "user", Content: "x"}})

			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if msg.Content != tc.wantText {
				t.Errorf("content = %q, want %q", msg.Content, tc.wantText)
			}
		})
	}
}
