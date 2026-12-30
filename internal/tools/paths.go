package tools

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Root confines every path a tool touches to one directory tree.
type Root struct {
	dir string
}

// NewRoot turns dir into an absolute path so later comparisons are exact
func NewRoot(dir string) (*Root, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve working directory: %w", err)
	}

	//Clean removes "." elements, doubled separators and "dir/.." pairs.
	return &Root{dir: filepath.Clean(abs)}, nil
}

// Dir returns the root directory as an absolute path.
func (r *Root) Dir() string {
	return r.dir
}

// Resolve turns a path from the model into an absolute path inside the root.
//
// Relative paths are joined onto the root. Absolute paths are kept as they are, but
// must still land inside the root. The check works by asking filepath.Rel
// how to get from the root to the target: ".." or "../x" means the target escaped.
//
// This is a lexical check, not a sandbox: a symbolic link inside the root
// that points outside is not caught here (a real sandbox comes in stage 9).
func (r *Root) Resolve(p string) (string, error) {
	p = strings.TrimSpace(p)

	if p == "" {
		return "", fmt.Errorf("path is required")
	}

	var abs string
	if filepath.IsAbs(p) {
		abs = filepath.Clean(p)
	} else {
		abs = filepath.Join(r.dir, p)
	}

	rel, err := filepath.Rel(r.dir, abs)
	if err != nil {
		return "", fmt.Errorf("path %q is outside the working directory (%s)", p, r.dir)
	}

	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q is outside the working directory (%s)", p, r.dir)
	}
	return abs, nil
}
