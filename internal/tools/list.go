package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Compile-time check: *ListDir must satisfy tool.
var _ Tool = (*ListDir)(nil)

// skipped lists directory names that are noise for a coding agent:
// they are large, rarely edited by hand, and would flood the output
var skipped = map[string]bool{
	".git":         true,
	"node_modules": true,
}

// ListDir lists the immediate children of a directory beneath its root.
// ListDir lists the entries of one directory.
type ListDir struct {
	root *Root
}

// NewListDir uses a root opened by the caller, who closes it when done.
func NewListDir(root *Root) *ListDir {
	return &ListDir{root: root}
}

func (t *ListDir) Name() string { return "list_dir" }
func (t *ListDir) Description() string {
	return "List the entries of a directory in the working directory. " +
		"Subdirectories end with /. Use it to explore the project layout."
}
func (t *ListDir) ReadOnly() bool { return true }

func (t *ListDir) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"path": {"type": "string", "description": "Directory path, relative to the working directory (default \".\")"}
		}
	}`)
}

type ListArgs struct {
	Path string `json:"path"`
}

func (t *ListDir) Run(ctx context.Context, row json.RawMessage) (string, error) {

	if err := ctx.Err(); err != nil {
		return "", err
	}

	var args ListArgs
	if err := json.Unmarshal(row, &args); err != nil {
		return "", fmt.Errorf("invalid arguments: %w", err)
	}

	display := args.Path
	if strings.TrimSpace(display) == "" {
		display = "."
	}

	path, err := t.root.Resolve(display)
	if err != nil {
		return "", err
	}

	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("cannot list %s: %w", display, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory; use read_file to read it", display)
	}

	// os.readDir returns entries already sorted by name, so appending to two slices in this order keeps each group sorted.
	entries, err := os.ReadDir(path)
	if err != nil {
		return "", fmt.Errorf("cannot list %s: %w", display, err)
	}

	var dirs, files []string
	for _, e := range entries {
		name := e.Name()
		if skipped[name] {
			continue
		}

		if e.IsDir() {
			dirs = append(dirs, name+"/")
		} else {
			files = append(files, name)
		}

	}
	if len(dirs)+len(files) == 0 {
		return "(empty directory)", nil
	}

	out := append(dirs, files...)
	return strings.Join(out, "\n") + "\n", nil
}
