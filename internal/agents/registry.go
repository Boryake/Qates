package agents

import "github.com/FacundoPasqua/qates/internal/model"

// Registry holds all known agent adapters.
type Registry struct {
	adapters map[model.AgentID]Adapter
}

// NewRegistry creates a registry with all supported agents.
func NewRegistry() *Registry {
	r := &Registry{adapters: make(map[model.AgentID]Adapter)}
	for _, id := range model.AllAgents() {
		adapter, err := NewAdapter(id)
		if err != nil {
			continue // skip unsupported agents gracefully
		}
		r.adapters[id] = adapter
	}
	return r
}

// Get returns the adapter for the given agent, or nil if not found.
func (r *Registry) Get(id model.AgentID) Adapter {
	return r.adapters[id]
}

// Detect returns all agents found on the system.
func (r *Registry) Detect() []Adapter {
	var found []Adapter
	for _, adapter := range r.adapters {
		if _, _, ok := adapter.Detect(); ok {
			found = append(found, adapter)
		}
	}
	return found
}

// All returns every registered adapter.
func (r *Registry) All() []Adapter {
	out := make([]Adapter, 0, len(r.adapters))
	for _, a := range r.adapters {
		out = append(out, a)
	}
	return out
}
