package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newListTool creates a temp root with the given directories and files and
// returns a list_dir tool for it. Names ending in "/" are directories.
func newListTool(t *testing.T, names ...string) *ListDir {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		path := filepath.Join(dir, name)
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := NewRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	return NewListDir(root)
}

func TestListDirOutput(t *testing.T) {
	tool := newListTool(t,
		"README.md", "go.mod", "main.go",
		"cmd/", "internal/", "docs/",
		".git/", "node_modules/",
		"sub/a.go", "sub/z.go",
	)

	tests := []struct {
		name string
		args string
		want string
	}{
		// Directories first, each with a trailing slash, then files; both
		// groups sorted. .git and node_modules are hidden.
		{"root with no path", `{}`,
			"cmd/\ndocs/\ninternal/\nsub/\nREADME.md\ngo.mod\nmain.go\n"},
		{"dot means root", `{"path":"."}`,
			"cmd/\ndocs/\ninternal/\nsub/\nREADME.md\ngo.mod\nmain.go\n"},
		{"subdirectory", `{"path":"sub"}`, "a.go\nz.go\n"},
		{"spaces around path", `{"path":"  sub  "}`, "a.go\nz.go\n"},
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

func TestListDirEmpty(t *testing.T) {
	tool := newListTool(t, "empty/", ".git/")

	got, err := tool.Run(context.Background(), json.RawMessage(`{"path":"empty"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got != "(empty directory)" {
		t.Errorf("got %q, want (empty directory)", got)
	}

	// A directory that only holds skipped entries also looks empty.
	got, err = tool.Run(context.Background(), json.RawMessage(`{"path":".git"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got != "(empty directory)" {
		t.Errorf("listing a skipped dir directly: got %q", got)
	}
}

func TestListDirErrors(t *testing.T) {
	tool := newListTool(t, "a.txt", "dir/x")

	tests := []struct {
		name    string
		args    string
		wantMsg string
	}{
		{"not json", `not json`, "invalid arguments"},
		{"outside root", `{"path":"../secret"}`, "outside the working directory"},
		{"no such directory", `{"path":"nope"}`, "cannot list nope"},
		{"path is a file", `{"path":"a.txt"}`, "is not a directory; use read_file"},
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

func TestListDirCanceled(t *testing.T) {
	tool := newListTool(t, "a.txt")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := tool.Run(ctx, json.RawMessage(`{}`)); err != context.Canceled {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
