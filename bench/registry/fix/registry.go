// Package plugins keeps the table of command handlers a CLI dispatches to.
package plugins

import (
	"errors"
	"fmt"
	"strings"
)

// Handler runs one command.
type Handler func(args []string) error

// Registry maps command names to handlers. The zero value is an empty
// registry ready to use.
type Registry struct {
	handlers map[string]Handler
	order    []string
}

// New returns an empty registry.
func New() *Registry {
	return &Registry{handlers: map[string]Handler{}}
}

// Register adds h under name. Names are case-insensitive; registering the
// same name twice is an error.
func (r *Registry) Register(name string, h Handler) error {
	if strings.TrimSpace(name) == "" || h == nil {
		return errors.New("plugins: empty name or nil handler")
	}
	key := strings.ToLower(name)
	if _, dup := r.handlers[key]; dup {
		return fmt.Errorf("plugins: %q already registered", name)
	}
	if r.handlers == nil {
		r.handlers = make(map[string]Handler)
	}
	r.handlers[key] = h
	r.order = append(r.order, key)
	return nil
}

// Lookup returns the handler registered under name (case-insensitive).
func (r *Registry) Lookup(name string) (Handler, bool) {
	h, ok := r.handlers[strings.ToLower(name)]
	return h, ok
}

// Names returns the registered names in registration order.
func (r *Registry) Names() []string {
	return append([]string(nil), r.order...)
}
