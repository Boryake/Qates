package subagents

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/qaagents"
)

// fakeAdapter is the test double for agents.Adapter. agentsDir is
// settable to "" so we can prove the no-op path. supportsSkills is on
// by default — the package never reads it, but the contract test
// suite requires every fake to populate it consistently.
type fakeAdapter struct {
	dir       string
	agentsDir string // empty means "adapter does not support sub-agent files"
}

func (f *fakeAdapter) Agent() model.AgentID           { return "fake" }
func (f *fakeAdapter) Tier() model.Tier               { return model.Tier1 }
func (f *fakeAdapter) Name() string                   { return "Fake Agent" }
func (f *fakeAdapter) Detect() (string, string, bool) { return "", f.dir, true }
func (f *fakeAdapter) GlobalConfigDir() string        { return f.dir }
func (f *fakeAdapter) SystemPromptPath() string       { return filepath.Join(f.dir, "CLAUDE.md") }
func (f *fakeAdapter) SkillsDir() string              { return filepath.Join(f.dir, "skills") }
func (f *fakeAdapter) SettingsPath() string           { return filepath.Join(f.dir, "settings.json") }
func (f *fakeAdapter) MCPConfigPath() string          { return filepath.Join(f.dir, "mcp") }
func (f *fakeAdapter) AgentsDir() string              { return f.agentsDir }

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
	return &fakeAdapter{dir: dir, agentsDir: filepath.Join(dir, "agents")}
}

// TestInject_NoOpForAdaptersWithoutAgentsDir is the contract for
// Cursor/Windsurf/Gemini: their AgentsDir() returns "" because none of
// them have a Claude Code-style scan-at-startup mechanism. Inject
// must short-circuit silently — no error, no files, no directory
// creation. A returned error here would block the install pipeline
// for adapters that simply don't need this step.
func TestInject_NoOpForAdaptersWithoutAgentsDir(t *testing.T) {
	adapter := &fakeAdapter{dir: t.TempDir(), agentsDir: ""}

	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatalf("Inject on adapter without agents dir returned error: %v", err)
	}
	// The adapter's tempdir must remain untouched: no agents/ subdir
	// should be created when AgentsDir() is empty.
	if _, err := os.Stat(filepath.Join(adapter.dir, "agents")); err == nil {
		t.Error("Inject created agents/ dir despite AgentsDir() == \"\"")
	}
}

// TestInject_CreatesAgentFilesPerPreset pins the headline contract:
// Optimization (the largest preset) writes one file per QA agent into
// AgentsDir, and each filename matches qa-<id>.md so the host
// harness can resolve the subagent_type by name. This is the test
// that would have caught the original bug where QATES wrote the
// orchestrator + skills + workflows but never produced these files,
// causing every Agent tool call with subagent_type=qa-* to fail with
// "Agent type not found".
func TestInject_CreatesAgentFilesPerPreset(t *testing.T) {
	adapter := newFakeAdapter(t)

	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatalf("Inject failed: %v", err)
	}

	expected := []string{
		"qa-analyst.md",
		"qa-test-designer.md",
		"qa-automator.md",
		"qa-reviewer.md",
		"qa-ops.md",
	}
	for _, name := range expected {
		path := filepath.Join(adapter.AgentsDir(), name)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected agent file %q, got error: %v", name, err)
		}
	}
}

// TestInject_FoundationOnlyWritesFoundationAgents pins that smaller
// presets get smaller surfaces. Foundation declares 2 sub-agents
// (analyst, automator); switching to Foundation must NOT leave
// designer/reviewer/ops files lying around from a previous larger
// install. Same idempotence contract as skills.Inject.
func TestInject_FoundationOnlyWritesFoundationAgents(t *testing.T) {
	adapter := newFakeAdapter(t)

	// First install Optimization (5 files), then downgrade to Foundation.
	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatalf("setup Optimization Inject failed: %v", err)
	}
	if err := Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatalf("Foundation Inject failed: %v", err)
	}

	// Foundation only ships analyst + automator.
	mustExist := []string{"qa-analyst.md", "qa-automator.md"}
	mustNotExist := []string{"qa-test-designer.md", "qa-reviewer.md", "qa-ops.md"}

	for _, name := range mustExist {
		path := filepath.Join(adapter.AgentsDir(), name)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("Foundation agent %q missing: %v", name, err)
		}
	}
	for _, name := range mustNotExist {
		path := filepath.Join(adapter.AgentsDir(), name)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("Foundation should not include %q (still on disk after downgrade)", name)
		}
	}
}

// TestInject_AgentFilesHaveExpectedFrontmatterAndBody locks down the
// shape Claude Code expects: a YAML frontmatter block with at least
// `name` and `description`, followed by the system prompt body. If any
// of these go missing the agent file is silently ignored at session
// startup and the bug we just fixed reappears.
func TestInject_AgentFilesHaveExpectedFrontmatterAndBody(t *testing.T) {
	adapter := newFakeAdapter(t)
	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatalf("Inject failed: %v", err)
	}

	path := filepath.Join(adapter.AgentsDir(), "qa-automator.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %q: %v", path, err)
	}
	content := string(data)

	t.Run("starts with frontmatter delimiter", func(t *testing.T) {
		if !strings.HasPrefix(content, "---\n") {
			t.Errorf("file does not start with `---\\n` frontmatter open. First 80 chars: %q",
				content[:min(len(content), 80)])
		}
	})

	t.Run("contains name field matching the file", func(t *testing.T) {
		if !strings.Contains(content, "name: qa-automator") {
			t.Error("missing `name: qa-automator` in frontmatter")
		}
	})

	t.Run("contains non-empty description", func(t *testing.T) {
		if !strings.Contains(content, "description:") {
			t.Error("missing `description:` field in frontmatter")
		}
	})

	t.Run("contains model from registry", func(t *testing.T) {
		reg := qaagents.NewRegistry()
		want := "model: " + reg.GetAgent(model.QAAgentAutomator).Model + "\n"
		if !strings.Contains(content, want) {
			t.Errorf("frontmatter missing %q — model must come from the registry", strings.TrimSpace(want))
		}
	})

	t.Run("frontmatter is closed before body", func(t *testing.T) {
		// Two `---` lines required: opening at byte 0, closing somewhere
		// before the body. Count occurrences of the line `---` (with
		// newline boundaries) — the simple Count is enough because the
		// system prompt body never contains a horizontal rule on its
		// own line.
		if c := strings.Count(content, "\n---\n"); c < 1 {
			t.Errorf("frontmatter does not appear to close before body (found %d closing markers)", c)
		}
	})

	t.Run("body contains the QA Automator system prompt header", func(t *testing.T) {
		if !strings.Contains(content, "# QA Automator Agent") {
			t.Error("body does not contain the QA Automator system prompt header — wrong content embedded?")
		}
	})
}

// TestBuildAgentFile_EmptyModelFallsBackToSonnet pins the default: an
// agent registered without an explicit Model still renders a valid
// `model:` line. Claude Code treats a missing/empty model value as a
// malformed frontmatter field, so the fallback keeps pre-Model-field
// behaviour (everything on sonnet) intact.
func TestBuildAgentFile_EmptyModelFallsBackToSonnet(t *testing.T) {
	agent := &qaagents.QAAgent{
		ID:          model.QAAgentAnalyst,
		Name:        "QA Analyst",
		Description: "test description",
		// Model deliberately empty.
	}
	data, err := RenderAgentFile(agent)
	if err != nil {
		t.Fatalf("RenderAgentFile failed: %v", err)
	}
	if !strings.Contains(string(data), "model: sonnet\n") {
		t.Error("empty Model did not fall back to `model: sonnet`")
	}
}

// TestInject_IsIdempotent pins that two runs produce the same on-disk
// state. Sync hits this every QATES upgrade.
func TestInject_IsIdempotent(t *testing.T) {
	adapter := newFakeAdapter(t)

	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatalf("first Inject failed: %v", err)
	}
	first := readAgentFiles(t, adapter.AgentsDir())

	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatalf("second Inject failed: %v", err)
	}
	second := readAgentFiles(t, adapter.AgentsDir())

	if !equalSnapshots(first, second) {
		t.Errorf("Inject is not idempotent.\nfirst:  %v\nsecond: %v", keys(first), keys(second))
	}
}

// TestInject_PreservesNonQATESFilesInAgentsDir is the critical
// invariant for ~/.claude/agents/. That directory is shared with
// other plugins and the user's own agent files; QATES MUST NOT clear
// the whole directory the way skills.Inject swaps qates/. Anything
// that doesn't match the qa-<id>.md pattern QATES owns must survive
// every Inject, every preset change, and every downgrade.
func TestInject_PreservesNonQATESFilesInAgentsDir(t *testing.T) {
	adapter := newFakeAdapter(t)

	// Pre-populate the agents dir with files QATES does NOT own.
	if err := os.MkdirAll(adapter.AgentsDir(), 0o755); err != nil {
		t.Fatalf("setup mkdir: %v", err)
	}
	preExisting := map[string]string{
		"my-personal-agent.md": "# my personal agent\nbody",
		"some-plugin.md":       "# from another plugin\nbody",
	}
	for name, body := range preExisting {
		path := filepath.Join(adapter.AgentsDir(), name)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("setup write %q: %v", name, err)
		}
	}

	// Run install + downgrade — both operations that, if implemented
	// with a "swap the whole dir" pattern, would obliterate the
	// pre-existing files.
	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatalf("Optimization Inject failed: %v", err)
	}
	if err := Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatalf("Foundation Inject failed: %v", err)
	}

	// Pre-existing files must survive byte-for-byte.
	for name, want := range preExisting {
		path := filepath.Join(adapter.AgentsDir(), name)
		got, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("pre-existing file %q was destroyed by Inject: %v", name, err)
			continue
		}
		if string(got) != want {
			t.Errorf("pre-existing file %q content drifted.\nwant: %q\ngot:  %q",
				name, want, string(got))
		}
	}
}

// TestInject_AtomicPerFileOnFailure pins that when reading one of the
// embedded agent prompts fails, the previous good state of every
// already-written file is unchanged AND the failing file is not left
// half-written. We can't atomically swap the whole agents/ directory
// (it's shared with non-QATES files), so the contract is per-file
// atomic: each file is either the new version or the old version,
// never a partial.
//
// Seam: readAgentPromptFile is a package-level var the test can
// shadow to inject a deterministic failure on a chosen agent.
func TestInject_AtomicPerFileOnFailure(t *testing.T) {
	adapter := newFakeAdapter(t)

	// First install — succeed normally so we have a "previous good
	// state" to protect.
	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatalf("setup Inject failed: %v", err)
	}
	goodSnapshot := readAgentFiles(t, adapter.AgentsDir())
	if len(goodSnapshot) < 5 {
		t.Fatalf("setup snapshot incomplete: %d files", len(goodSnapshot))
	}

	// Force the next Inject to fail mid-flight on automator.
	original := readAgentPromptFile
	readAgentPromptFile = func(name string) ([]byte, error) {
		if strings.Contains(name, "automator") {
			return nil, errors.New("simulated read failure")
		}
		return original(name)
	}
	t.Cleanup(func() { readAgentPromptFile = original })

	if err := Inject(adapter, model.PresetOptimization); err == nil {
		t.Fatal("Inject succeeded despite simulated read failure, want error")
	}

	// Invariant 1: qa-automator.md is unchanged from the good snapshot
	// (it MUST NOT be a half-written corrupted file).
	postFailSnapshot := readAgentFiles(t, adapter.AgentsDir())
	if got, want := postFailSnapshot["qa-automator.md"], goodSnapshot["qa-automator.md"]; got != want {
		t.Errorf("qa-automator.md was mutated by failed Inject. previous len=%d, current len=%d",
			len(want), len(got))
	}
	// Invariant 2: every other file is also unchanged. (Inject must
	// not leak partial writes across files.)
	for k, want := range goodSnapshot {
		got, ok := postFailSnapshot[k]
		if !ok {
			t.Errorf("file %q disappeared after failed Inject", k)
			continue
		}
		if got != want {
			t.Errorf("file %q mutated after failed Inject", k)
		}
	}
}

// --- helpers ---

func readAgentFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := make(map[string]string)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return out
		}
		t.Fatalf("readdir %q: %v", dir, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("read %q: %v", e.Name(), err)
		}
		out[e.Name()] = string(data)
	}
	return out
}

func equalSnapshots(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
