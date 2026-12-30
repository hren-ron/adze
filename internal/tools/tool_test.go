package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// fakeTool is the smallest possible Tool. Tests for the registry only need
// something with a name; they never run it.
type fakeTool struct {
	name string
}

// Compile-time check, same idea as in read.go: fakeTool must satisfy Tool.
var _ Tool = fakeTool{}

func (f fakeTool) Name() string                { return f.name }
func (f fakeTool) Description() string         { return "fake " + f.name }
func (f fakeTool) Parameters() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (f fakeTool) ReadOnly() bool              { return true }
func (f fakeTool) Run(ctx context.Context, args json.RawMessage) (string, error) {
	return "ran " + f.name, nil
}

func TestRegistryGet(t *testing.T) {
	r := NewRegistry(fakeTool{"read_file"}, fakeTool{"list_dir"})

	tool, ok := r.Get("read_file")
	if !ok {
		t.Fatal(`Get("read_file") not found`)
	}
	if tool.Name() != "read_file" {
		t.Errorf("Name() = %q, want read_file", tool.Name())
	}

	// An unknown name is the normal "model asked for a tool we don't have"
	// case: ok must be false and the tool must be nil, never a panic.
	if tool, ok := r.Get("rm_rf"); ok || tool != nil {
		t.Errorf(`Get("rm_rf") = %v, %v; want nil, false`, tool, ok)
	}
}

func TestRegistryAllIsSorted(t *testing.T) {
	r := NewRegistry(fakeTool{"write_file"}, fakeTool{"bash"}, fakeTool{"list_dir"})

	// Run it several times: map iteration order is random, so a missing sort
	// would show up as a flaky failure here.
	for i := 0; i < 20; i++ {
		var names []string
		for _, tool := range r.All() {
			names = append(names, tool.Name())
		}
		got := strings.Join(names, ",")
		if got != "bash,list_dir,write_file" {
			t.Fatalf("All() order = %s, want bash,list_dir,write_file", got)
		}
	}
}

func TestRegistryDuplicatePanics(t *testing.T) {
	// recover only works inside a deferred function. If NewRegistry panics,
	// the deferred function runs, recover returns the panic value, and the
	// test continues instead of crashing.
	defer func() {
		v := recover()
		if v == nil {
			t.Fatal("NewRegistry with a duplicate name did not panic")
		}
		if msg, _ := v.(string); !strings.Contains(msg, "read_file") {
			t.Errorf("panic message %q should name the duplicate tool", msg)
		}
	}()
	NewRegistry(fakeTool{"read_file"}, fakeTool{"read_file"})
}
