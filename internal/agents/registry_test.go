package agents

import (
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

func TestNewRegistry(t *testing.T) {
	t.Run("creates a registry", func(t *testing.T) {
		r := NewRegistry()
		if r == nil {
			t.Fatal("expected non-nil registry")
		}
	})
}

func TestRegistry_Get(t *testing.T) {
	r := NewRegistry()

	t.Run("returns Claude adapter", func(t *testing.T) {
		adapter := r.Get(model.AgentClaudeCode)
		if adapter == nil {
			t.Fatal("expected non-nil adapter for claude-code")
		}
		if got := adapter.Agent(); got != model.AgentClaudeCode {
			t.Errorf("Agent() = %q, want %q", got, model.AgentClaudeCode)
		}
	})

	t.Run("returns nil for unknown", func(t *testing.T) {
		adapter := r.Get("unknown")
		if adapter != nil {
			t.Errorf("expected nil for unknown agent, got %v", adapter)
		}
	})
}

func TestRegistry_All(t *testing.T) {
	t.Run("returns at least 1 adapter", func(t *testing.T) {
		r := NewRegistry()
		all := r.All()
		if len(all) < 1 {
			t.Fatalf("expected at least 1 adapter, got %d", len(all))
		}

		// Verify Claude Code is among them
		found := false
		for _, a := range all {
			if a.Agent() == model.AgentClaudeCode {
				found = true
				break
			}
		}
		if !found {
			t.Error("Claude Code adapter not found in All()")
		}
	})
}
