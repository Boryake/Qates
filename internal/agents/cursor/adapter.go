package cursor

import (
	"os"

	"github.com/FacundoPasqua/qates/internal/model"
)

// Adapter implements agents.Adapter for Cursor IDE.
type Adapter struct{}

func New() *Adapter { return &Adapter{} }

func (a *Adapter) Agent() model.AgentID { return model.AgentCursor }
func (a *Adapter) Tier() model.Tier     { return model.Tier1 }
func (a *Adapter) Name() string         { return "Cursor" }

func (a *Adapter) Detect() (string, string, bool) {
	bin := detectBinary()
	cfg := globalConfigDir()
	if bin == "" {
		return "", cfg, false
	}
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

// AgentsDir returns "" because Cursor has no equivalent of Claude
// Code's ~/.claude/agents/ scan-at-startup mechanism. Cursor's "rules"
// system serves a similar purpose but is not the same surface — the
// orchestrator prompt injected into qates.mdc covers Cursor users.
func (a *Adapter) AgentsDir() string { return "" }

func (a *Adapter) SystemPromptStrategy() model.SystemPromptStrategy {
	return model.StrategyInstructionsFile
}

func (a *Adapter) MCPStrategy() model.MCPStrategy {
	return model.MCPStrategyDedicatedFile
}

func (a *Adapter) SupportsSkills() bool    { return true }
func (a *Adapter) SupportsMCP() bool       { return true }
func (a *Adapter) SupportsWorkflows() bool { return true }
