package windsurf

import (
	"path/filepath"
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

func TestAdapter_Identity(t *testing.T) {
	a := New()

	t.Run("Agent() returns AgentWindsurf", func(t *testing.T) {
		if got := a.Agent(); got != model.AgentWindsurf {
			t.Errorf("Agent() = %q, want %q", got, model.AgentWindsurf)
		}
	})

	t.Run("Name() returns Windsurf", func(t *testing.T) {
		if got := a.Name(); got != "Windsurf" {
			t.Errorf("Name() = %q, want %q", got, "Windsurf")
		}
	})

	t.Run("Tier() returns Tier2", func(t *testing.T) {
		if got := a.Tier(); got != model.Tier2 {
			t.Errorf("Tier() = %d, want %d (Tier2)", got, model.Tier2)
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

	t.Run("GlobalConfigDir ends with .windsurf", func(t *testing.T) {
		got := a.GlobalConfigDir()
		if !strings.HasSuffix(got, ".windsurf") {
			t.Errorf("GlobalConfigDir() = %q, want suffix %q", got, ".windsurf")
		}
	})

	t.Run("SystemPromptPath ends with rules/qates.md", func(t *testing.T) {
		got := a.SystemPromptPath()
		want := filepath.Join(".windsurf", "rules", "qates.md")
		if !strings.HasSuffix(got, want) {
			t.Errorf("SystemPromptPath() = %q, want suffix %q", got, want)
		}
	})

	t.Run("SkillsDir is the rules directory", func(t *testing.T) {
		// Windsurf has no dedicated skills directory — skills are injected
		// as rule files alongside the system prompt.
		got := a.SkillsDir()
		want := filepath.Join(".windsurf", "rules")
		if !strings.HasSuffix(got, want) {
			t.Errorf("SkillsDir() = %q, want suffix %q", got, want)
		}
	})

	t.Run("SettingsPath ends with settings.json", func(t *testing.T) {
		got := a.SettingsPath()
		if !strings.HasSuffix(got, "settings.json") {
			t.Errorf("SettingsPath() = %q, want suffix %q", got, "settings.json")
		}
	})

	t.Run("MCPConfigPath ends with mcp.json", func(t *testing.T) {
		got := a.MCPConfigPath()
		if !strings.HasSuffix(got, "mcp.json") {
			t.Errorf("MCPConfigPath() = %q, want suffix %q", got, "mcp.json")
		}
	})
}

// TestAdapter_AgentsDir pins the no-sub-agent contract. This is
// load-bearing: persona/inject.go checks AgentsDir() == "" to decide
// whether to inject the delegating orchestrator (Claude Code, which has
// real sub-agents under ~/.claude/agents/) or the INLINE orchestrator
// variant (everything else). If Windsurf ever returned a non-empty
// AgentsDir without an actual scan-at-startup agent mechanism, users
// would get an orchestrator that delegates into the void.
func TestAdapter_AgentsDir(t *testing.T) {
	a := New()
	if got := a.AgentsDir(); got != "" {
		t.Errorf("AgentsDir() = %q, want \"\" — Windsurf has no sub-agent mechanism; "+
			"persona injection selects the inline orchestrator based on this", got)
	}
}

func TestAdapter_Strategies(t *testing.T) {
	a := New()

	t.Run("SystemPromptStrategy returns StrategyAppendToFile", func(t *testing.T) {
		if got := a.SystemPromptStrategy(); got != model.StrategyAppendToFile {
			t.Errorf("SystemPromptStrategy() = %d, want %d (StrategyAppendToFile)",
				got, model.StrategyAppendToFile)
		}
	})

	t.Run("MCPStrategy returns MCPStrategyDedicatedFile", func(t *testing.T) {
		if got := a.MCPStrategy(); got != model.MCPStrategyDedicatedFile {
			t.Errorf("MCPStrategy() = %d, want %d (MCPStrategyDedicatedFile)",
				got, model.MCPStrategyDedicatedFile)
		}
	})
}

func TestAdapter_FeatureFlags(t *testing.T) {
	a := New()

	if !a.SupportsSkills() {
		t.Error("SupportsSkills() = false, want true")
	}
	if !a.SupportsMCP() {
		t.Error("SupportsMCP() = false, want true")
	}
	if !a.SupportsWorkflows() {
		t.Error("SupportsWorkflows() = false, want true — the installer injects workflows for Windsurf")
	}
}

// TestAdapter_Detect asserts the deterministic invariants of Detect().
//
// Limitation: Detect() calls exec.LookPath("windsurf") and os.Stat on
// the real home directory with no injection seam, so whether the binary
// and config dir actually exist depends on the machine running the
// tests. Asserting installed==true/false would be flaky in CI. What IS
// stable on any machine: the returned configPath must match
// GlobalConfigDir() (components write there; detection must report the
// same location), and "installed" must never be true without a resolved
// binary.
func TestAdapter_Detect(t *testing.T) {
	a := New()
	bin, cfg, installed := a.Detect()

	if cfg != a.GlobalConfigDir() {
		t.Errorf("Detect() configPath = %q, want GlobalConfigDir() %q", cfg, a.GlobalConfigDir())
	}
	if installed && bin == "" {
		t.Error("Detect() reported installed=true with an empty binary path")
	}
}
