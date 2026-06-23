package agents

import "github.com/FacundoPasqua/qates/internal/model"

// Adapter defines the interface that every AI agent must implement.
// Components never switch on agent IDs — they call adapter methods.
type Adapter interface {
	// Identity
	Agent() model.AgentID
	Tier() model.Tier
	Name() string

	// Detection
	Detect() (binaryPath string, configPath string, found bool)

	// Configuration paths
	GlobalConfigDir() string
	SystemPromptPath() string
	SkillsDir() string
	SettingsPath() string
	MCPConfigPath() string
	// AgentsDir is the directory where the host harness reads files
	// to register additional sub-agent types invocable via the Agent
	// tool. Today this only matters for Claude Code, which scans
	// ~/.claude/agents/*.md at session start. Adapters that don't have
	// an equivalent surface MUST return an empty string — that empty
	// string is the signal to skip sub-agent file injection.
	AgentsDir() string

	// Injection strategies
	SystemPromptStrategy() model.SystemPromptStrategy
	MCPStrategy() model.MCPStrategy

	// Feature support
	SupportsSkills() bool
	SupportsMCP() bool
	SupportsWorkflows() bool
}
