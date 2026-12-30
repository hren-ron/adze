// Package tools holds the actions the model can ask for,
// and the registry that looks them up by name.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Tool is one capability the model can call. Every concrete tool implements
// this interface, and the registry and the agent stay generic through it.
// Tool describes how to discover and run a capability. In Go, a type satisfies
// an interface by providing its methods. It needs no implements declaration.
type Tool interface {
	// Name is the identifier the model uses in a tool call
	Name() string
	// Description tells the model what the tool does and when to use it.
	Description() string
	// Parameters is a JSON Schema object describing the arguments.
	Parameters() json.RawMessage
	// ReadOnly reports whether the tool never changes anything on disk.
	ReadOnly() bool
	// Run executes the tool. args is the row JSON object produced by the model.
	Run(ctx context.Context, args json.RawMessage) (string, error)
}

// Registry stores tools in a map so they can be found by name.
type Registry struct {
	byName map[string]Tool
}

// NewRegistry registers the given tools. A variadic parameter accepts any
// number of tools. If a name is repeated, the last tool takes precedence.
func NewRegistry(ts ...Tool) *Registry {
	r := &Registry{byName: make(map[string]Tool, len(ts))}
	for _, t := range ts {
		if _, dup := r.byName[t.Name()]; dup {
			panic(fmt.Sprintf("tools: duplicate tool name: %q", t.Name()))
		}
		r.byName[t.Name()] = t
	}
	return r
}

// Get return the tool with the given name.
// Get uses the map's second result to distinguish a missing key from a value.
func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.byName[name]
	return t, ok
}

// All returns the tools in name order because map iteration has no fixed order.
// The list sent to the model is identical on every run.
func (r *Registry) All() []Tool {
	result := make([]Tool, 0, len(r.byName))
	for _, t := range r.byName {
		result = append(result, t)
	}
	slices.SortFunc(result, func(a, b Tool) int {
		return strings.Compare(a.Name(), b.Name())
	})
	return result
}
