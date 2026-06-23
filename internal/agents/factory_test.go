package agents

import (
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

func TestNewAdapter_ClaudeCode(t *testing.T) {
	t.Run("returns non-nil adapter", func(t *testing.T) {
		adapter, err := NewAdapter(model.AgentClaudeCode)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if adapter == nil {
			t.Fatal("expected non-nil adapter")
		}
	})

	t.Run("has correct Agent ID", func(t *testing.T) {
		adapter, _ := NewAdapter(model.AgentClaudeCode)
		if got := adapter.Agent(); got != model.AgentClaudeCode {
			t.Errorf("Agent() = %q, want %q", got, model.AgentClaudeCode)
		}
	})

	t.Run("has Tier1", func(t *testing.T) {
		adapter, _ := NewAdapter(model.AgentClaudeCode)
		if got := adapter.Tier(); got != model.Tier1 {
			t.Errorf("Tier() = %d, want %d", got, model.Tier1)
		}
	})

	t.Run("Name is Claude Code", func(t *testing.T) {
		adapter, _ := NewAdapter(model.AgentClaudeCode)
		if got := adapter.Name(); got != "Claude Code" {
			t.Errorf("Name() = %q, want %q", got, "Claude Code")
		}
	})

	t.Run("supports skills MCP and workflows", func(t *testing.T) {
		adapter, _ := NewAdapter(model.AgentClaudeCode)
		if !adapter.SupportsSkills() {
			t.Error("SupportsSkills() = false, want true")
		}
		if !adapter.SupportsMCP() {
			t.Error("SupportsMCP() = false, want true")
		}
		if !adapter.SupportsWorkflows() {
			t.Error("SupportsWorkflows() = false, want true")
		}
	})
}

func TestNewAdapter_Unknown(t *testing.T) {
	t.Run("returns error for unknown agent", func(t *testing.T) {
		adapter, err := NewAdapter("unknown-agent")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if adapter != nil {
			t.Fatal("expected nil adapter on error")
		}
	})
}
