package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const (
	defaultReadLimit = 200  // lines returned when the model does not say
	maxReadLimit     = 2000 // hard cap, so one call cannot flood the context
	maxLineRunes            // one very long line (minified JS, data) is clipped
)

// Compile-time check: *ReadFile must satisfy Tool.
// The blank identifier throws the value away; the statement only exists so the
// compiler complains here if a method goes missing
var _ Tool = (*ReadFile)(nil)

// ReadFile reads a slice of a text file and prefixes each line with its number
type ReadFile struct {
	root *Root
}

// NewReadFile returns a read_file tool confined to root
func NewReadFile(root *Root) *ReadFile {
	return &ReadFile{root: root}
}

func (t *ReadFile) Name() string { return "read_file" }

func (t *ReadFile) Description() string {
	return "Read a text file from the working directory. " +
		"Returns the lines with line numbers. " +
		"Use offset and limit to read a large file in pages."
}

func (t *ReadFile) ReadOnly() bool { return true }

// Parameters returns a JSON Schema. json.RawMessage is a []byte that already
// hold JSON, so it is sent to the model as-is, without escaping.
func (t *ReadFile) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"path": {"type": "string", "description": "File path relative to the working directory."},
			"offset": {"type": "integer", "description": "1-based line number to start at (default 1)"},
			"limit": {"type": "integer", "description": "Maximum lines to return (default 200, max 2000)."}
		},
		"required": ["path"]
	}`)
}

// readArgs is the shape of the JSON the model sends as arguments.
// Unmarshal ignores unknown fields, so extra keys are harmless.
type readArgs struct {
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

func (t *ReadFile) Run(ctx context.Context, row json.RawMessage) (string, error) {

	if err := ctx.Err(); err != nil {
		// Respect cancellation before doing any work.
		return "", err
	}

	var args readArgs
	// Unmarshal decodes the raw JSON into the tool's own typed arguments.
	if err := json.Unmarshal(row, &args); err != nil {
		return "", fmt.Errorf("invalid arguments: %w", err)
	}
	//if args.Offset < 0 || args.Limit < 0 {
	//	return "", fmt.Errorf("validate read_file arguments: offset and limit must be non-negative")
	//}
	//if args.Limit == 0 {
	//	args.Limit = defaultReadLimit
	//}

	path, err := t.root.Resolve(args.Path)
	if err != nil {
		return "", err
	}

	// Check the file type before opening, since opening a named pipe can block.
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", args.Path, err)
	}

	if info.IsDir() {
		return "", fmt.Errorf("path %q is a directory; use list_dir to see its entries", args.Path)
	}

	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("read file %q under %q: expected a regular file", path, t.Name())
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", args.Path, err)
	}

	// A NUL byte does not occur in text files but is common in binaries. Seed
	// the refusal back as an error instead of dumping garbage to the model.
	if bytes.IndexByte(data, 0) >= 0 {
		return "", fmt.Errorf("%s looks like a binary file, not text", args.Path)
	}

	// Split on "\n". A trailing newline ends the last line; it does not start
	// an extra empty line.
	lines := strings.Split(string(data), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return "(empty file)", nil
	}

	offset := args.Offset
	if offset == 0 {
		offset = 1 // zero means "not given"
	}
	if offset < 1 {
		return "", fmt.Errorf("offset must be 1 or greater, got %d", offset)
	}
	limit := args.Limit
	if limit <= 0 {
		limit = defaultReadLimit
	}
	if limit > maxReadLimit {
		limit = maxReadLimit
	}

	total := len(lines)
	if offset > total {
		return "", fmt.Errorf("offset %d is beyond the end of the file (%d lines)", offset, total)
	}
	end := offset - 1 + limit
	if end > total {
		end = total
	}

	// strings.Builder grows a buffer without copying everything on every
	// append; it is the usual way to build a long string piece by piece.
	var b strings.Builder
	for i := offset - 1; i < end; i++ {
		// Files written on Windows end lines with "\r\n"; drop the "\r" so
		// the model does not see stray control characters.
		text := strings.TrimSuffix(lines[i], "\r")
		fmt.Fprintf(&b, "%6d\t%s\n", i+1, clipLine(text, maxLineRunes))
	}

	if end < total {
		fmt.Fprintf(&b, "... (%d more lines; call read_file again with offset=%d)\n", total-end, end+1)
	}
	return b.String(), nil
}

// clipLine keeps at most max characters of one line, It counts runes
// (characters), not bytes: a Chinese character takes 3 bytes in UTF-8, so
// cutting by byte length could split one in half and produce broken text.
func clipLine(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + fmt.Sprintf(" … (line truncated: %d characters total)", len(r))
}
