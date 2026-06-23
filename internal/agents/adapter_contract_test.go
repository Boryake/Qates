package agents

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

// TestAdapterContract_Universal iterates every registered adapter and
// asserts invariants that must hold for ANY agent implementation. Before
// this test existed, Claude had 45% coverage from adapter_test.go while
// Cursor/Windsurf/Gemini had 0% — a silent copy-paste trap where a typo
// in one path function only surfaced when a customer hit it.
//
// The invariants encoded here are the minimum contract. Agent-specific
// details (exact filenames, tier levels) live in TestAdapterContract_PerAgent
// below — this test is for things every adapter must honour regardless.
func TestAdapterContract_Universal(t *testing.T) {
	reg := NewRegistry()
	all := reg.All()

	// Sanity: the registry must expose at least the four agents the
	// README advertises. If this ever drops below 4, we broke factory.go.
	if len(all) < 4 {
		t.Fatalf("registry returned %d adapters, expected >= 4 (claude, cursor, windsurf, gemini)", len(all))
	}

	for _, adapter := range all {
		adapter := adapter // capture for t.Run closure
		agentID := adapter.Agent()

		t.Run(string(agentID), func(t *testing.T) {
			// --- Identity ------------------------------------------------
			t.Run("Agent() matches the registry key", func(t *testing.T) {
				if got := reg.Get(agentID); got == nil {
					t.Fatalf("registry has no adapter for %q despite All() returning it", agentID)
				}
				// Round-trip: an adapter must declare the same ID it's
				// registered under, otherwise NewRegistry()/Get() desync.
				if got := adapter.Agent(); got != agentID {
					t.Errorf("Agent() = %q, want %q", got, agentID)
				}
			})

			t.Run("Name() is non-empty", func(t *testing.T) {
				if adapter.Name() == "" {
					t.Error("Name() returned empty string")
				}
			})

			t.Run("Tier() is a recognised level", func(t *testing.T) {
				tier := adapter.Tier()
				if tier != model.Tier1 && tier != model.Tier2 {
					t.Errorf("Tier() = %d, want Tier1(1) or Tier2(2)", tier)
				}
			})

			// --- Paths ---------------------------------------------------
			//
			// Every path method must return a non-empty string AND — this
			// is the one that catches real bugs — must live under the
			// adapter's GlobalConfigDir. Before persona.Inject was fixed,
			// it called MkdirAll(GlobalConfigDir()) instead of
			// MkdirAll(filepath.Dir(SystemPromptPath())) and silently
			// failed for Cursor (~/.cursor/rules wasn't created). If
			// SystemPromptPath escapes GlobalConfigDir, components that
			// compose them break in non-obvious ways.
			configDir := adapter.GlobalConfigDir()
			if configDir == "" {
				t.Fatal("GlobalConfigDir() returned empty string")
			}

			pathMethods := map[string]string{
				"SystemPromptPath": adapter.SystemPromptPath(),
				"SkillsDir":        adapter.SkillsDir(),
				"SettingsPath":     adapter.SettingsPath(),
				"MCPConfigPath":    adapter.MCPConfigPath(),
			}

			for name, path := range pathMethods {
				t.Run(name+" is non-empty", func(t *testing.T) {
					if path == "" {
						t.Errorf("%s() returned empty string", name)
					}
				})

				t.Run(name+" is under GlobalConfigDir", func(t *testing.T) {
					rel, err := filepath.Rel(configDir, path)
					if err != nil {
						t.Errorf("%s() = %q not relative to GlobalConfigDir %q: %v",
							name, path, configDir, err)
						return
					}
					// Rel returns ".." prefix when path escapes the base.
					if strings.HasPrefix(rel, "..") {
						t.Errorf("%s() = %q escapes GlobalConfigDir %q (relative: %q)",
							name, path, configDir, rel)
					}
				})
			}

			t.Run("MCPConfigPath is a JSON file", func(t *testing.T) {
				// Every adapter writes MCP config as JSON today. If a
				// future adapter switches to YAML/TOML this assertion is
				// the nudge to update MCPStrategy first — we want a
				// single place to change, not a guessing game.
				if ext := filepath.Ext(adapter.MCPConfigPath()); ext != ".json" {
					t.Errorf("MCPConfigPath() extension = %q, want .json", ext)
				}
			})

			// --- Strategies ---------------------------------------------
			t.Run("SystemPromptStrategy is a valid enum value", func(t *testing.T) {
				// The enum has four values today (iota 0..3). Any new
				// strategy must extend this range — keeping the bound
				// explicit so the test fails and forces an update.
				s := adapter.SystemPromptStrategy()
				if s < model.StrategyMarkdownSections || s > model.StrategyAppendToFile {
					t.Errorf("SystemPromptStrategy() = %d, out of known range [%d..%d]",
						s, model.StrategyMarkdownSections, model.StrategyAppendToFile)
				}
			})

			t.Run("MCPStrategy is a valid enum value", func(t *testing.T) {
				s := adapter.MCPStrategy()
				if s < model.MCPStrategySeparateFiles || s > model.MCPStrategyDedicatedFile {
					t.Errorf("MCPStrategy() = %d, out of known range [%d..%d]",
						s, model.MCPStrategySeparateFiles, model.MCPStrategyDedicatedFile)
				}
			})

			// --- Feature flags ------------------------------------------
			//
			// An adapter that supports nothing is a dead branch — the
			// registry should never hand one out. This check prevents a
			// half-implemented future adapter from shipping accidentally.
			t.Run("at least one Supports* flag is true", func(t *testing.T) {
				if !adapter.SupportsSkills() &&
					!adapter.SupportsMCP() &&
					!adapter.SupportsWorkflows() {
					t.Error("adapter supports nothing — remove it or implement at least one capability")
				}
			})

			// --- Detect --------------------------------------------------
			//
			// Detect must not panic and must return the same configPath
			// GlobalConfigDir declares. Returning a different one would
			// mean components writing to GlobalConfigDir() don't match
			// what detection reports to the user — a guaranteed WTF.
			t.Run("Detect returns the declared GlobalConfigDir", func(t *testing.T) {
				_, cfg, _ := adapter.Detect()
				if cfg != configDir {
					t.Errorf("Detect() configPath = %q, want GlobalConfigDir %q", cfg, configDir)
				}
			})
		})
	}
}

// TestAdapterContract_PerAgent pins the agent-specific facts the README
// and marketing materials rely on. Different from the universal contract
// above: this is where "Cursor is Tier 1" and "Gemini's prompt file is
// GEMINI.md" become mechanical guarantees. Change any of these → change
// the README in the same PR.
func TestAdapterContract_PerAgent(t *testing.T) {
	cases := []struct {
		id                 model.AgentID
		wantName           string
		wantTier           model.Tier
		wantPromptFileName string // basename only — the dir varies per agent
	}{
		{
			id:                 model.AgentClaudeCode,
			wantName:           "Claude Code",
			wantTier:           model.Tier1,
			wantPromptFileName: "CLAUDE.md",
		},
		{
			id:                 model.AgentCursor,
			wantName:           "Cursor",
			wantTier:           model.Tier1,
			wantPromptFileName: "qates.mdc",
		},
		{
			id:                 model.AgentWindsurf,
			wantName:           "Windsurf",
			wantTier:           model.Tier2,
			wantPromptFileName: "qates.md",
		},
		{
			id: model.AgentGemini,
			// "Gemini CLI" (not "Gemini") — the README's support matrix
			// uses the same label. The adapter is for the CLI product,
			// not Gemini-the-model, and that distinction matters in docs.
			wantName:           "Gemini CLI",
			wantTier:           model.Tier2,
			wantPromptFileName: "GEMINI.md",
		},
	}

	reg := NewRegistry()
	for _, tc := range cases {
		t.Run(string(tc.id), func(t *testing.T) {
			adapter := reg.Get(tc.id)
			if adapter == nil {
				t.Fatalf("no adapter registered for %q", tc.id)
			}

			if got := adapter.Name(); got != tc.wantName {
				t.Errorf("Name() = %q, want %q", got, tc.wantName)
			}
			if got := adapter.Tier(); got != tc.wantTier {
				t.Errorf("Tier() = %d, want %d", got, tc.wantTier)
			}
			if got := filepath.Base(adapter.SystemPromptPath()); got != tc.wantPromptFileName {
				t.Errorf("SystemPromptPath basename = %q, want %q", got, tc.wantPromptFileName)
			}
		})
	}
}
