package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newRealRegistry wires the real tools together the same way main will in
// stage 4: one shared Root, every tool registered once.
func newRealRegistry(t *testing.T) *Registry {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := NewRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	return NewRegistry(NewReadFile(root), NewListDir(root))
}

// TestRealToolsContract checks every registered tool against the rules the
// agent and the model rely on, so a new tool added later is checked too.
func TestRealToolsContract(t *testing.T) {
	r := newRealRegistry(t)

	var names []string
	for _, tool := range r.All() {
		names = append(names, tool.Name())

		t.Run(tool.Name(), func(t *testing.T) {
			if tool.Description() == "" {
				t.Error("Description is empty; the model picks tools by this text")
			}

			// Parameters must be a JSON object schema, or the server rejects
			// the whole request. json.Valid only checks syntax, so decode it
			// to look at "type" as well.
			params := tool.Parameters()
			if !json.Valid(params) {
				t.Fatalf("Parameters is not valid JSON: %s", params)
			}
			var schema struct {
				Type       string         `json:"type"`
				Properties map[string]any `json:"properties"`
			}
			if err := json.Unmarshal(params, &schema); err != nil {
				t.Fatalf("decode Parameters: %v", err)
			}
			if schema.Type != "object" {
				t.Errorf(`schema type = %q, want "object"`, schema.Type)
			}
			if _, ok := schema.Properties["path"]; !ok {
				t.Error(`schema has no "path" property`)
			}

			if !tool.ReadOnly() {
				t.Error("stage 3 tools must all be read-only")
			}
		})
	}

	if got := strings.Join(names, ","); got != "list_dir,read_file" {
		t.Errorf("registered tools = %s, want list_dir,read_file", got)
	}
}

// TestRegistryRunsToolsByName is the path the agent will take in stage 4:
// the model names a tool, we look it up, and run it with the raw arguments.
func TestRegistryRunsToolsByName(t *testing.T) {
	r := newRealRegistry(t)

	tests := []struct {
		name string
		args string
		want string
	}{
		{"list_dir", `{}`, "go.mod\n"},
		{"read_file", `{"path":"go.mod"}`, "     1\tmodule demo\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tool, ok := r.Get(tc.name)
			if !ok {
				t.Fatalf("tool %q not registered", tc.name)
			}
			got, err := tool.Run(context.Background(), json.RawMessage(tc.args))
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
