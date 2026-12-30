package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newReadTool creates a temp root with the given files and returns a
// read_file tool for it. t.Helper marks this as a helper, so a failure here is
// reported at the caller's line instead of inside this function.
func newReadTool(t *testing.T, files map[string]string) *ReadFile {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := NewRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	return NewReadFile(root)
}

func TestReadFileOutput(t *testing.T) {
	tool := newReadTool(t, map[string]string{
		"hello.go":  "package main\n\nfunc main() {}\n",
		"crlf.txt":  "a\r\nb\r\n",
		"empty.txt": "",
		"中文.txt":    "你好\n世界\n",
	})

	tests := []struct {
		name string
		args string
		want string
	}{
		{"line numbers", `{"path":"hello.go"}`,
			"     1\tpackage main\n     2\t\n     3\tfunc main() {}\n"},
		{"windows line endings", `{"path":"crlf.txt"}`,
			"     1\ta\n     2\tb\n"},
		{"empty file", `{"path":"empty.txt"}`, "(empty file)"},
		{"unicode name and content", `{"path":"中文.txt"}`,
			"     1\t你好\n     2\t世界\n"},
		{"offset and limit", `{"path":"hello.go","offset":2,"limit":1}`,
			"     2\t\n... (1 more lines; call read_file again with offset=3)\n"},
		{"unknown fields are ignored", `{"path":"hello.go","limit":1,"extra":true}`,
			"     1\tpackage main\n... (2 more lines; call read_file again with offset=2)\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tool.Run(context.Background(), json.RawMessage(tc.args))
			if err != nil {
				t.Fatalf("Run(%s) error: %v", tc.args, err)
			}
			if got != tc.want {
				t.Errorf("Run(%s)\n got: %q\nwant: %q", tc.args, got, tc.want)
			}
		})
	}
}

func TestReadFileErrors(t *testing.T) {
	tool := newReadTool(t, map[string]string{
		"a.txt":   "one\ntwo\n",
		"bin.dat": "ab\x00cd",
		"dir/x":   "x",
	})

	tests := []struct {
		name    string
		args    string
		wantMsg string // the error must contain this, so the model knows what to fix
	}{
		{"not json", `not json`, "invalid arguments"},
		{"missing path", `{}`, "path is required"},
		{"outside root", `{"path":"../secret"}`, "outside the working directory"},
		{"no such file", `{"path":"nope.txt"}`, "cannot read nope.txt"},
		{"directory", `{"path":"dir"}`, "use list_dir"},
		{"binary", `{"path":"bin.dat"}`, "binary"},
		{"negative offset", `{"path":"a.txt","offset":-1}`, "offset must be 1 or greater"},
		{"offset past end", `{"path":"a.txt","offset":5}`, "beyond the end of the file (2 lines)"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tool.Run(context.Background(), json.RawMessage(tc.args))
			if err == nil {
				t.Fatalf("Run(%s) = %q, want an error", tc.args, got)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Errorf("error = %q, want it to contain %q", err, tc.wantMsg)
			}
		})
	}
}

func TestReadFileLimits(t *testing.T) {
	var big strings.Builder
	for i := 0; i < 2500; i++ {
		big.WriteString("x\n")
	}
	tool := newReadTool(t, map[string]string{"big.txt": big.String()})

	countLines := func(s string) int { return strings.Count(s, "\tx\n") }

	got, err := tool.Run(context.Background(), json.RawMessage(`{"path":"big.txt"}`))
	if err != nil {
		t.Fatal(err)
	}
	if n := countLines(got); n != defaultReadLimit {
		t.Errorf("default read returned %d lines, want %d", n, defaultReadLimit)
	}

	got, err = tool.Run(context.Background(), json.RawMessage(`{"path":"big.txt","limit":99999}`))
	if err != nil {
		t.Fatal(err)
	}
	if n := countLines(got); n != maxReadLimit {
		t.Errorf("huge limit returned %d lines, want the cap %d", n, maxReadLimit)
	}
	if !strings.Contains(got, "offset=2001") {
		t.Errorf("capped read should tell the model where to continue; got tail %q", got[len(got)-80:])
	}
}

func TestReadFileCanceled(t *testing.T) {
	tool := newReadTool(t, map[string]string{"a.txt": "a\n"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already canceled before Run starts

	if _, err := tool.Run(ctx, json.RawMessage(`{"path":"a.txt"}`)); err != context.Canceled {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestClipLine(t *testing.T) {
	if got := clipLine("short", 10); got != "short" {
		t.Errorf("short line changed: %q", got)
	}
	// 5 Chinese characters are 15 bytes but only 5 runes: clip at 3 runes
	// must give 3 whole characters, never a broken byte sequence.
	got := clipLine("一二三四五", 3)
	if !strings.HasPrefix(got, "一二三 …") {
		t.Errorf("clipLine = %q, want it to start with 一二三 …", got)
	}
	if !strings.Contains(got, "5 characters total") {
		t.Errorf("clipLine = %q, want the original length in runes", got)
	}
}
