package claude

import (
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

func TestNew(t *testing.T) {
	t.Run("returns non-nil adapter", func(t *testing.T) {
		a := New()
		if a == nil {
			t.Fatal("expected non-nil adapter")
		}
	})
}

func TestAdapter_Paths(t *testing.T) {
	a := New()

	pathMethods := map[string]func() string{
		"GlobalConfigDir":  a.GlobalConfigDir,
		"SystemPromptPath": a.SystemPromptPath,
		"SkillsDir":        a.SkillsDir,
		"SettingsPath":     a.SettingsPath,
		"MCPConfigPath":    a.MCPConfigPath,
	}

	t.Run("all path methods return non-empty strings", func(t *testing.T) {
		for name, fn := range pathMethods {
			if got := fn(); got == "" {
				t.Errorf("%s() returned empty string", name)
			}
		}
	})

	t.Run("GlobalConfigDir ends with .claude", func(t *testing.T) {
		got := a.GlobalConfigDir()
		if !strings.HasSuffix(got, ".claude") {
			t.Errorf("GlobalConfigDir() = %q, want suffix %q", got, ".claude")
		}
	})

	t.Run("SystemPromptPath ends with CLAUDE.md", func(t *testing.T) {
		got := a.SystemPromptPath()
		if !strings.HasSuffix(got, "CLAUDE.md") {
			t.Errorf("SystemPromptPath() = %q, want suffix %q", got, "CLAUDE.md")
		}
	})

	t.Run("SkillsDir ends with skills", func(t *testing.T) {
		got := a.SkillsDir()
		if !strings.HasSuffix(got, "skills") {
			t.Errorf("SkillsDir() = %q, want suffix %q", got, "skills")
		}
	})

	t.Run("MCPConfigPath ends with mcp.json", func(t *testing.T) {
		got := a.MCPConfigPath()
		if !strings.HasSuffix(got, "mcp.json") {
			t.Errorf("MCPConfigPath() = %q, want suffix %q", got, "mcp.json")
		}
	})
}

func TestAdapter_Strategies(t *testing.T) {
	a := New()

	t.Run("SystemPromptStrategy returns StrategyMarkdownSections", func(t *testing.T) {
		if got := a.SystemPromptStrategy(); got != model.StrategyMarkdownSections {
			t.Errorf("SystemPromptStrategy() = %d, want %d", got, model.StrategyMarkdownSections)
		}
	})

	t.Run("MCPStrategy returns MCPStrategySeparateFiles", func(t *testing.T) {
		if got := a.MCPStrategy(); got != model.MCPStrategySeparateFiles {
			t.Errorf("MCPStrategy() = %d, want %d", got, model.MCPStrategySeparateFiles)
		}
	})
}
