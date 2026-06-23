package claude

import (
	"os"

	"github.com/FacundoPasqua/qates/internal/model"
)

// Adapter implements agents.Adapter for Claude Code.
type Adapter struct{}

func New() *Adapter { return &Adapter{} }

func (a *Adapter) Agent() model.AgentID { return model.AgentClaudeCode }
func (a *Adapter) Tier() model.Tier     { return model.Tier1 }
func (a *Adapter) Name() string         { return "Claude Code" }

func (a *Adapter) Detect() (string, string, bool) {
	bin := detectBinary()
	cfg := globalConfigDir()
	// Binary in PATH is ideal but not required — on Windows Desktop,
	// Claude Code runs as an app and ~/.claude/ exists without a PATH entry.
	if _, err := os.Stat(cfg); os.IsNotExist(err) {
		return bin, cfg, false
	}
	return bin, cfg, true
}

func (a *Adapter) GlobalConfigDir() string  { return globalConfigDir() }
func (a *Adapter) SystemPromptPath() string { return systemPromptPath() }
func (a *Adapter) SkillsDir() string        { return skillsDir() }
func (a *Adapter) SettingsPath() string     { return settingsPath() }
func (a *Adapter) MCPConfigPath() string    { return mcpConfigPath() }
func (a *Adapter) AgentsDir() string        { return agentsDir() }

func (a *Adapter) SystemPromptStrategy() model.SystemPromptStrategy {
	return model.StrategyMarkdownSections
}

func (a *Adapter) MCPStrategy() model.MCPStrategy {
	return model.MCPStrategySeparateFiles
}

func (a *Adapter) SupportsSkills() bool    { return true }
func (a *Adapter) SupportsMCP() bool       { return true }
func (a *Adapter) SupportsWorkflows() bool { return true }
