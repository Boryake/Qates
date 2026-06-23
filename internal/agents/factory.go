package agents

import (
	"fmt"

	"github.com/FacundoPasqua/qates/internal/agents/claude"
	"github.com/FacundoPasqua/qates/internal/agents/cursor"
	"github.com/FacundoPasqua/qates/internal/agents/gemini"
	"github.com/FacundoPasqua/qates/internal/agents/windsurf"
	"github.com/FacundoPasqua/qates/internal/model"
)

// NewAdapter creates an adapter for the given agent ID.
func NewAdapter(id model.AgentID) (Adapter, error) {
	switch id {
	case model.AgentClaudeCode:
		return claude.New(), nil
	case model.AgentCursor:
		return cursor.New(), nil
	case model.AgentWindsurf:
		return windsurf.New(), nil
	case model.AgentGemini:
		return gemini.New(), nil
	default:
		return nil, fmt.Errorf("unsupported agent: %s", id)
	}
}
