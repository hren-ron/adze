package main

import (
	"adze/internal/llm"
	"bytes"
	"io"
	"strings"
	"testing"
)

func newHistory() []llm.Message {
	return []llm.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "hello"},
	}
}

// TestHandleCommand is table-driven: each row is one input and what we expect back.
// Adding a case means adding a row, not another test function
func TestHandleCommand(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		wantLen  int
		wantExit bool
		wantOut  string
	}{
		{"exit", "/exit", 3, true, ""},
		{"quit is an alias", "/quit", 3, true, ""},
		{"clear keeps system", "/clear", 1, false, "conversations cleared"},
		{"extra spaces", "/clear    now", 1, false, "conversations cleared"},
		{"help", "/help", 3, false, "/clear"},
		{"unknown", "/foo", 3, false, `unknown command: "/foo"`},
		{"empty line does not panic", "", 3, false, ""},
	}

	for _, tc := range tests {
		// t.Run starts a subtest, it shows up as TestHnadleCommand/<name>.
		t.Run(tc.name, func(t *testing.T) {

			var out bytes.Buffer
			got, exit := handleCommand(tc.line, newHistory(), &out)

			if exit != tc.wantExit {
				t.Errorf("exit = %v; want %v", exit, tc.wantExit)
			}
			if len(got) != tc.wantLen {
				t.Errorf("len(history) = %d; want %d", len(got), tc.wantLen)
			}
			if got[0].Role != "system" {
				t.Errorf("history[0].Role = %q; want system", got[0].Role)
			}

			printed := out.String()
			if tc.wantOut == "" && printed != "" {
				t.Errorf("printed = %q; want nothing", printed)
			}
			if !strings.Contains(printed, tc.wantOut) {
				t.Errorf("printed = %q; want it to contain %q", printed, tc.wantOut)
			}
		})
	}
}

func TestClearThenAppend(t *testing.T) {
	history := newHistory()

	cleared, _ := handleCommand("/clear", history, io.Discard)
	cleared = append(cleared, llm.Message{Role: "user", Content: "new"})

	if len(cleared) != 2 || cleared[1].Content != "new" {
		t.Fatalf("cleared = %+v; want [system, user:new]", cleared)
	}
	if history[1].Content != "new" {
		t.Errorf("history[1] = %q; expected the shared array slot to be overwritten", history[1].Content)
	}
}
