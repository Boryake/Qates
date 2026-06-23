package persona

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

// fakeAdapter implements agents.Adapter for testing persona injection.
type fakeAdapter struct {
	dir string
}

func (f *fakeAdapter) Agent() model.AgentID           { return "fake" }
func (f *fakeAdapter) Tier() model.Tier               { return model.Tier1 }
func (f *fakeAdapter) Name() string                   { return "Fake Agent" }
func (f *fakeAdapter) Detect() (string, string, bool) { return "", f.dir, true }
func (f *fakeAdapter) GlobalConfigDir() string        { return f.dir }
func (f *fakeAdapter) SystemPromptPath() string       { return filepath.Join(f.dir, "CLAUDE.md") }
func (f *fakeAdapter) SkillsDir() string              { return filepath.Join(f.dir, "skills") }
func (f *fakeAdapter) AgentsDir() string              { return filepath.Join(f.dir, "agents") }
func (f *fakeAdapter) SettingsPath() string           { return filepath.Join(f.dir, "settings.json") }
func (f *fakeAdapter) MCPConfigPath() string          { return filepath.Join(f.dir, "mcp") }
func (f *fakeAdapter) SystemPromptStrategy() model.SystemPromptStrategy {
	return model.StrategyMarkdownSections
}
func (f *fakeAdapter) MCPStrategy() model.MCPStrategy { return model.MCPStrategySeparateFiles }
func (f *fakeAdapter) SupportsSkills() bool           { return true }
func (f *fakeAdapter) SupportsMCP() bool              { return true }
func (f *fakeAdapter) SupportsWorkflows() bool        { return true }

func newFakeAdapter(t *testing.T) *fakeAdapter {
	t.Helper()
	dir := t.TempDir()
	return &fakeAdapter{dir: dir}
}

func TestInject_CreatesSystemPromptFile(t *testing.T) {
	adapter := newFakeAdapter(t)

	err := Inject(adapter, model.PresetFoundation)
	if err != nil {
		t.Fatalf("Inject failed: %v", err)
	}

	content, err := os.ReadFile(adapter.SystemPromptPath())
	if err != nil {
		t.Fatalf("failed to read system prompt: %v", err)
	}

	got := string(content)

	t.Run("has start marker", func(t *testing.T) {
		if !strings.Contains(got, markerStart) {
			t.Error("missing start marker")
		}
	})

	t.Run("has end marker", func(t *testing.T) {
		if !strings.Contains(got, markerEnd) {
			t.Error("missing end marker")
		}
	})

	t.Run("has QATES header", func(t *testing.T) {
		if !strings.Contains(got, "# QATES") {
			t.Error("missing QATES header")
		}
	})

	t.Run("has active agents section", func(t *testing.T) {
		if !strings.Contains(got, "## Active QA Agents") {
			t.Error("missing active agents section")
		}
	})

	t.Run("has workflows section", func(t *testing.T) {
		if !strings.Contains(got, "## Available Workflows") {
			t.Error("missing workflows section")
		}
	})

	t.Run("has usage section", func(t *testing.T) {
		if !strings.Contains(got, "## How to Use QATES") {
			t.Error("missing usage section")
		}
	})
}

// TestInject_CreatesNestedParentDir pins the Cursor/Windsurf-class contract.
//
// For those adapters, GlobalConfigDir = ~/.cursor but SystemPromptPath lives
// in ~/.cursor/rules/qates.mdc — i.e. a nested subdirectory. If Inject calls
// MkdirAll on GlobalConfigDir only, the nested rules/ dir never gets created
// on a fresh machine and os.WriteFile fails with "no such file or directory".
//
// The fix is for Inject to MkdirAll(filepath.Dir(promptPath)) instead.
func TestInject_CreatesNestedParentDir(t *testing.T) {
	// fakeNestedAdapter deliberately separates GlobalConfigDir from
	// filepath.Dir(SystemPromptPath) the same way Cursor/Windsurf do.
	adapter := &fakeNestedAdapter{fakeAdapter: *newFakeAdapter(t)}

	// Sanity: the nested dir does NOT exist yet — this is exactly the
	// first-install case we want to exercise.
	nestedDir := filepath.Join(adapter.dir, "rules")
	if _, err := os.Stat(nestedDir); !os.IsNotExist(err) {
		t.Fatalf("arrange: nested dir should not exist yet, got err=%v", err)
	}

	if err := Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatalf("Inject on nested-path adapter: %v", err)
	}

	// The prompt file must exist at its nested location.
	if _, err := os.Stat(adapter.SystemPromptPath()); err != nil {
		t.Fatalf("system prompt was not written: %v", err)
	}
}

// fakeNestedAdapter mimics Cursor/Windsurf layout: the prompt lives in a
// subdirectory of GlobalConfigDir, not at its root.
type fakeNestedAdapter struct {
	fakeAdapter
}

func (f *fakeNestedAdapter) SystemPromptPath() string {
	return filepath.Join(f.dir, "rules", "qates.mdc")
}

func TestInject_PreservesExistingContent(t *testing.T) {
	adapter := newFakeAdapter(t)
	existing := "# My Existing Config\n\nSome important rules here.\n"
	if err := os.WriteFile(adapter.SystemPromptPath(), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	err := Inject(adapter, model.PresetFoundation)
	if err != nil {
		t.Fatalf("Inject failed: %v", err)
	}

	content, _ := os.ReadFile(adapter.SystemPromptPath())
	got := string(content)

	if !strings.HasPrefix(got, "# My Existing Config") {
		t.Error("existing content should be preserved at the beginning")
	}
	if !strings.Contains(got, "Some important rules here.") {
		t.Error("existing content body should be preserved")
	}
	if !strings.Contains(got, markerStart) {
		t.Error("QATES section should be appended")
	}
}

func TestInject_ReplacesExistingQATESSection(t *testing.T) {
	adapter := newFakeAdapter(t)

	// First injection
	if err := Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatal(err)
	}

	// Second injection with different preset
	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatal(err)
	}

	content, _ := os.ReadFile(adapter.SystemPromptPath())
	got := string(content)

	// Should have exactly one QATES section
	count := strings.Count(got, markerStart)
	if count != 1 {
		t.Errorf("expected 1 QATES section, got %d", count)
	}

	// Should reflect the latest preset
	if !strings.Contains(got, "preset: optimization") {
		t.Error("should contain the latest preset (optimization)")
	}
}

func TestInject_IncludesAgentsForPreset(t *testing.T) {
	adapter := newFakeAdapter(t)

	tests := []struct {
		name   string
		preset model.PresetID
		agents []string
	}{
		{
			name:   "foundation has analyst and automator",
			preset: model.PresetFoundation,
			agents: []string{"qa-analyst", "qa-automator"},
		},
		{
			name:   "optimization has all agents",
			preset: model.PresetOptimization,
			agents: []string{"qa-analyst", "qa-test-designer", "qa-automator", "qa-reviewer", "qa-ops"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := Inject(adapter, tt.preset); err != nil {
				t.Fatal(err)
			}
			content, _ := os.ReadFile(adapter.SystemPromptPath())
			got := string(content)
			for _, agent := range tt.agents {
				if !strings.Contains(got, "`"+agent+"`") {
					t.Errorf("missing agent %s in output", agent)
				}
			}
		})
	}
}

func TestRemove_CleansQATESSection(t *testing.T) {
	adapter := newFakeAdapter(t)
	existing := "# Config\n\nRules here.\n"
	if err := os.WriteFile(adapter.SystemPromptPath(), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	// Inject then remove
	if err := Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatal(err)
	}
	if err := Remove(adapter); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}

	content, _ := os.ReadFile(adapter.SystemPromptPath())
	got := string(content)

	if strings.Contains(got, markerStart) {
		t.Error("start marker should be removed")
	}
	if strings.Contains(got, markerEnd) {
		t.Error("end marker should be removed")
	}
	if strings.Contains(got, "QATES") {
		t.Error("QATES content should be removed")
	}
	if !strings.Contains(got, "Rules here.") {
		t.Error("original content should be preserved")
	}
}

func TestRemove_NoopWhenFileDoesNotExist(t *testing.T) {
	adapter := newFakeAdapter(t)

	err := Remove(adapter)
	if err != nil {
		t.Errorf("Remove should be a no-op when file doesn't exist, got: %v", err)
	}
}

func TestRemoveSection_NoMarkers(t *testing.T) {
	input := "# Hello\n\nWorld\n"
	got := removeSection(input)
	if got != input {
		t.Errorf("removeSection should return unchanged content when no markers, got: %q", got)
	}
}

func TestRemoveSection_OnlyStartMarker(t *testing.T) {
	input := "# Hello\n" + markerStart + "\nSome content\n"
	got := removeSection(input)
	if got != input {
		t.Error("removeSection should return unchanged content when only start marker present")
	}
}

func TestBuildSection_Foundation(t *testing.T) {
	section, err := buildSection(model.PresetFoundation)
	if err != nil {
		t.Fatalf("buildSection failed: %v", err)
	}

	if !strings.HasPrefix(section, markerStart) {
		t.Error("section should start with start marker")
	}
	if !strings.HasSuffix(strings.TrimSpace(section), markerEnd) {
		t.Error("section should end with end marker")
	}
}

// TestBuildSection_EnforcesImperativeDelegation verifies that the composed
// system prompt uses imperative, unambiguous language that forces the host
// AI coding agent to delegate QA work via the Agent tool rather than doing
// it inline.
//
// Background: the original orchestrator.md used descriptive language ("You
// do NOT execute testing tasks yourself") which Claude rationalizes away —
// it reads as a suggestion, not a constraint. In live demos the host agent
// would answer QA prompts directly, making QATES invisible: the whole
// point of the product (specialized sub-agent orchestration) never
// surfaced. This test pins down the imperative phrasing we rely on so a
// casual edit to the markdown cannot silently regress the behaviour.
func TestBuildSection_EnforcesImperativeDelegation(t *testing.T) {
	section, err := buildSection(model.PresetOptimization)
	if err != nil {
		t.Fatalf("buildSection failed: %v", err)
	}

	// Each phrase below is load-bearing: removing it weakens the prompt
	// enough that Claude starts answering QA requests inline again.
	//
	// History: the 2026-04-27 revision used threat-style anchors
	// ("FORBIDDEN", "STOP", "Discard what you wrote") to combat recency
	// bias after an agent wrote a Playwright spec inline. The 2026-06-11
	// reframe keeps the same mechanics — first-action tool call, scope
	// check, answer-directly lane — as criterion-based guidance with no
	// all-caps shouting. What the phrases protect:
	//   - "first action is to call the Agent tool": the delegation anchor
	//     placed at the top so it survives recency drift in long prompts.
	//   - "treat that draft as input": the recovery path for "I already
	//     started, no point stopping now".
	//   - "When not to route" / "Answer directly": the anti-anchor from
	//     the pilot post-mortem where qa-automator was spawned for a curl.
	//   - "Scope check before delegation": the batch-confirmation rule
	//     after 22 Jira tickets were updated without scope confirmation.
	mustContain := []string{
		"first action is to call the Agent tool",
		"delegate it to the matching sub-agent",
		"treat that draft as input for the sub-agent",
		"Routing Signals",
		"When not to route",
		"Answer directly",
		"Scope check before delegation",
	}
	for _, phrase := range mustContain {
		if !strings.Contains(section, phrase) {
			t.Errorf("orchestrator prompt missing required imperative phrase: %q", phrase)
		}
	}

	// The word "sub-agent" must appear enough times that the concept is
	// reinforced, not mentioned in passing.
	const minSubAgentMentions = 3
	if got := strings.Count(section, "sub-agent"); got < minSubAgentMentions {
		t.Errorf("'sub-agent' mentioned %d times, want at least %d — concept under-reinforced",
			got, minSubAgentMentions)
	}
}

// fakeInlineAdapter mimics Cursor/Windsurf/Gemini: no agents dir, so the
// host cannot spawn sub-agents and must adopt QA roles inline.
type fakeInlineAdapter struct {
	fakeAdapter
}

func (f *fakeInlineAdapter) AgentsDir() string { return "" }

// TestInject_SelectsOrchestratorVariantByAgentsDir pins the persona split:
// adapters with an agents dir (Claude Code) get the delegation
// orchestrator; adapters without one (Cursor, Windsurf, Gemini) get the
// inline role-adoption variant. Handing the delegation prompt to a target
// that cannot spawn sub-agents instructs Agent tool calls that always
// dead-end — the host then improvises, and QATES structure is lost.
func TestInject_SelectsOrchestratorVariantByAgentsDir(t *testing.T) {
	t.Run("delegating adapter gets delegation orchestrator", func(t *testing.T) {
		adapter := newFakeAdapter(t)
		if err := Inject(adapter, model.PresetOptimization); err != nil {
			t.Fatalf("Inject failed: %v", err)
		}
		content, _ := os.ReadFile(adapter.SystemPromptPath())
		got := string(content)

		if !strings.Contains(got, "first action is to call the Agent tool") {
			t.Error("delegating adapter missing the Agent tool delegation anchor")
		}
		if strings.Contains(got, "does not support sub-agent spawning") {
			t.Error("delegating adapter received the inline variant")
		}
	})

	t.Run("non-delegating adapter gets inline variant", func(t *testing.T) {
		adapter := &fakeInlineAdapter{fakeAdapter: *newFakeAdapter(t)}
		if err := Inject(adapter, model.PresetOptimization); err != nil {
			t.Fatalf("Inject failed: %v", err)
		}
		content, _ := os.ReadFile(adapter.SystemPromptPath())
		got := string(content)

		if !strings.Contains(got, "does not support sub-agent spawning") {
			t.Error("inline adapter missing the role-adoption variant")
		}
		if !strings.Contains(got, "adopt the matching QA role") {
			t.Error("inline adapter missing the role-adoption instruction")
		}
		// Both variants share the routing tables — embedded once.
		for _, shared := range []string{"Routing Signals", "When not to route", "Synthesis Output Format"} {
			if !strings.Contains(got, shared) {
				t.Errorf("inline adapter missing shared routing section %q", shared)
			}
		}
		// The inline target has no Agent tool surface for qa-* types, so
		// the persona must never instruct Agent-tool delegation.
		if strings.Contains(got, "Agent tool") {
			t.Error("inline adapter persona instructs Agent-tool delegation")
		}
	})
}

func TestBuildSection_IncludesAgentSystemPrompts(t *testing.T) {
	section, err := buildSection(model.PresetOptimization)
	if err != nil {
		t.Fatal(err)
	}

	// Optimization has all agents — each should have a <details> block
	expectedPrompts := []string{
		"QA Analyst Agent",
		"QA Test Designer Agent",
		"QA Automator Agent",
		"QA Reviewer Agent",
		"QA Ops Agent",
	}
	for _, prompt := range expectedPrompts {
		if !strings.Contains(section, prompt) {
			t.Errorf("missing agent system prompt for: %s", prompt)
		}
	}
}

// TestBuildSection_QAAutomatorHasSelfHealLoopWithHardLimit pins the
// failure-recovery contract added 2026-04-27. Before this change the
// qa-automator's failure rule said "Re-run until green or explain why" --
// ambiguous wording that produced two real failure modes in the wild:
// silent infinite loops when the fix kept missing, and rationalized
// excuses ("explain why") instead of escalation when the agent ran out
// of ideas. The new rule has a hard limit of 3 attempts and a
// structured handoff template the agent must emit when the limit is
// reached.
//
// The strings below are load-bearing: removing any of them weakens the
// contract enough that a future SKILL.md edit could regress to the
// previous ambiguous behaviour without anyone noticing.
func TestBuildSection_QAAutomatorHasSelfHealLoopWithHardLimit(t *testing.T) {
	section, err := buildSection(model.PresetOptimization)
	if err != nil {
		t.Fatal(err)
	}

	mustContain := []string{
		"self-heal loop with hard limit of 3 attempts",
		"HARD STOP after 3 attempts",
		"SELF-HEAL LIMIT REACHED",
		"handoff required",
		"What I tried (3 attempts)",
		"escalate immediately, attempt 0",
	}
	for _, phrase := range mustContain {
		if !strings.Contains(section, phrase) {
			t.Errorf("qa-automator self-heal loop missing required phrase: %q", phrase)
		}
	}
}
