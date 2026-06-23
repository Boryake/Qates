package qaagents

import "github.com/FacundoPasqua/qates/internal/model"

// QAAgent represents a specialized QA sub-agent with its own system prompt and skill set.
type QAAgent struct {
	ID          model.QAAgentID
	Name        string
	Description string
	Skills      []model.SkillID
	// SystemPrompt is loaded from assets at runtime.
	SystemPrompt string
	// Model is the Claude Code agent frontmatter model value; empty
	// means default (sonnet).
	Model string
}

// Step represents a single step in a workflow orchestration.
type Step struct {
	Agent    model.QAAgentID
	Parallel bool // true = can run concurrently with adjacent parallel steps
}

// Workflow represents a compound orchestration that delegates to QA agents.
type Workflow struct {
	ID          model.WorkflowID
	Name        string
	Description string
	Steps       []Step
}
