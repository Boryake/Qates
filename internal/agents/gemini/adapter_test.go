package gemini

import (
	"path/filepath"
	"runtime"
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

	t.Run("Agent() returns AgentGemini", func(t *testing.T) {
		if got := a.Agent(); got != model.AgentGemini {
			t.Errorf("Agent() = %q, want %q", got, model.AgentGemini)
		}
	})

	t.Run("Name() returns Gemini CLI", func(t *testing.T) {
		// "Gemini CLI", not "Gemini" — the adapter targets the CLI
		// product, not the model, and the README's support matrix uses
		// the same label.
		if got := a.Name(); got != "Gemini CLI" {
			t.Errorf("Name() = %q, want %q", got, "Gemini CLI")
		}
	})

	t.Run("Tier() returns Tier2", func(t *testing.T) {
		if got := a.Tier(); got != model.Tier2 {
			t.Errorf("Tier() = %d, want %d (Tier2)", got, model.Tier2)
		}
	})
}

// expectedConfigDirSuffix mirrors the platform split in paths.go: Gemini
// CLI follows the XDG data dir on Linux but uses a plain dot-dir on
// macOS and Windows. The test runs on whatever OS executes it, so the
// expectation must follow runtime.GOOS the same way the code does.
func expectedConfigDirSuffix() string {
	if runtime.GOOS == "linux" {
		return filepath.Join(".local", "share", "gemini")
	}
	return ".gemini"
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

	t.Run("GlobalConfigDir matches the platform convention", func(t *testing.T) {
		got := a.GlobalConfigDir()
		if want := expectedConfigDirSuffix(); !strings.HasSuffix(got, want) {
			t.Errorf("GlobalConfigDir() = %q, want suffix %q (GOOS=%s)", got, want, runtime.GOOS)
		}
	})

	t.Run("SystemPromptPath ends with GEMINI.md", func(t *testing.T) {
		got := a.SystemPromptPath()
		if !strings.HasSuffix(got, "GEMINI.md") {
			t.Errorf("SystemPromptPath() = %q, want suffix %q", got, "GEMINI.md")
		}
	})

	t.Run("SkillsDir ends with skills", func(t *testing.T) {
		got := a.SkillsDir()
		if !strings.HasSuffix(got, "skills") {
			t.Errorf("SkillsDir() = %q, want suffix %q", got, "skills")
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
// variant (everything else). If Gemini CLI ever returned a non-empty
// AgentsDir without an actual scan-at-startup agent mechanism, users
// would get an orchestrator that delegates into the void.
func TestAdapter_AgentsDir(t *testing.T) {
	a := New()
	if got := a.AgentsDir(); got != "" {
		t.Errorf("AgentsDir() = %q, want \"\" — Gemini CLI has no sub-agent mechanism; "+
			"persona injection selects the inline orchestrator based on this", got)
	}
}

func TestAdapter_Strategies(t *testing.T) {
	a := New()

	t.Run("SystemPromptStrategy returns StrategyMarkdownSections", func(t *testing.T) {
		if got := a.SystemPromptStrategy(); got != model.StrategyMarkdownSections {
			t.Errorf("SystemPromptStrategy() = %d, want %d (StrategyMarkdownSections)",
				got, model.StrategyMarkdownSections)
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

	// Load-bearing: the installer checks SupportsWorkflows() and SKIPS
	// workflow injection for Gemini CLI. Flipping this to true without
	// an actual workflow surface would make the installer write workflow
	// files Gemini never reads.
	if a.SupportsWorkflows() {
		t.Error("SupportsWorkflows() = true, want false — the installer must skip workflow injection for Gemini CLI")
	}
}

// TestAdapter_Detect asserts the deterministic invariants of Detect().
//
// Limitation: Detect() calls exec.LookPath("gemini") and os.Stat on the
// real home directory with no injection seam, so whether the binary and
// config dir actually exist depends on the machine running the tests.
// Asserting installed==true/false would be flaky in CI. What IS stable
// on any machine: the returned configPath must match GlobalConfigDir()
// (components write there; detection must report the same location),
// and "installed" must never be true without a resolved binary.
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
