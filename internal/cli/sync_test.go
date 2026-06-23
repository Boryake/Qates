package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/state"
)

// syncFakeAdapter is a local fake adapter for testing applySync end-to-end.
// It mirrors the one in internal/components/persona/inject_test.go; we
// duplicate it here rather than export it because cross-package test
// helpers in Go are awkward (test files aren't importable).
type syncFakeAdapter struct {
	dir string
}

func (f *syncFakeAdapter) Agent() model.AgentID           { return "fake" }
func (f *syncFakeAdapter) Tier() model.Tier               { return model.Tier1 }
func (f *syncFakeAdapter) Name() string                   { return "Fake Agent" }
func (f *syncFakeAdapter) Detect() (string, string, bool) { return "", f.dir, true }
func (f *syncFakeAdapter) GlobalConfigDir() string        { return f.dir }
func (f *syncFakeAdapter) SystemPromptPath() string       { return filepath.Join(f.dir, "CLAUDE.md") }
func (f *syncFakeAdapter) SkillsDir() string              { return filepath.Join(f.dir, "skills") }
func (f *syncFakeAdapter) AgentsDir() string              { return filepath.Join(f.dir, "agents") }
func (f *syncFakeAdapter) SettingsPath() string           { return filepath.Join(f.dir, "settings.json") }
func (f *syncFakeAdapter) MCPConfigPath() string          { return filepath.Join(f.dir, "mcp") }
func (f *syncFakeAdapter) SystemPromptStrategy() model.SystemPromptStrategy {
	return model.StrategyMarkdownSections
}
func (f *syncFakeAdapter) MCPStrategy() model.MCPStrategy { return model.MCPStrategySeparateFiles }
func (f *syncFakeAdapter) SupportsSkills() bool           { return true }
func (f *syncFakeAdapter) SupportsMCP() bool              { return true }
func (f *syncFakeAdapter) SupportsWorkflows() bool        { return true }

// TestApplySync_InjectsPersonaSkillsAndWorkflows pins the contract that
// `qates sync` must refresh EVERYTHING `qates install` writes — not just
// skills.
//
// Background: the original sync.go only called skills.Inject(). If a
// QATES upgrade modified the orchestrator prompt (in persona) or the
// workflow files, a user running `qates sync` would NOT pick those
// changes up — their CLAUDE.md would keep the old orchestrator, giving
// them the (correct) impression that "my console is stale". This test
// encodes the rule that sync is idempotent with install.
func TestApplySync_InjectsPersonaSkillsAndWorkflows(t *testing.T) {
	adapter := &syncFakeAdapter{dir: t.TempDir()}

	if err := applySync(adapter, model.PresetOptimization); err != nil {
		t.Fatalf("applySync failed: %v", err)
	}

	t.Run("persona prompt injected", func(t *testing.T) {
		data, err := os.ReadFile(adapter.SystemPromptPath())
		if err != nil {
			t.Fatalf("system prompt file missing after sync: %v", err)
		}
		content := string(data)
		if !strings.Contains(content, "<!-- qates:system-prompt -->") {
			t.Error("sync did not inject the QATES system prompt section")
		}
		// The delegation orchestrator must be present — this is the
		// exact change that was missing before the fix.
		if !strings.Contains(content, "call the Agent tool") {
			t.Error("sync did not inject the delegation orchestrator prompt")
		}
	})

	t.Run("skills injected", func(t *testing.T) {
		skillsRoot := filepath.Join(adapter.SkillsDir(), "qates")
		entries, err := os.ReadDir(skillsRoot)
		if err != nil {
			t.Fatalf("skills dir missing: %v", err)
		}
		if len(entries) == 0 {
			t.Error("no skills injected by sync")
		}
	})

	t.Run("workflows injected", func(t *testing.T) {
		// Workflows land as invocable skills inside <skillsDir>/qates/<workflowID>/SKILL.md.
		// For preset=optimization there are 4 workflows; at least one of them
		// must be present by ID.
		want := filepath.Join(adapter.SkillsDir(), "qates", "spec-to-test", "SKILL.md")
		if _, err := os.Stat(want); err != nil {
			t.Errorf("workflow spec-to-test not injected by sync: %v", err)
		}
	})
}

func TestRunSync_NoInstall_ReturnsError(t *testing.T) {
	// sync is useless before install — it must tell the user that, not
	// silently do nothing. Pin: an earlier version read an empty state and
	// succeeded with zero work, which made "qates sync" look broken on
	// fresh machines.
	withFakeClaudeHome(t)

	err := runSync(syncCmd, nil)
	if err == nil {
		t.Fatal("runSync on clean home: err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "no agents installed") {
		t.Errorf("error = %v, want mention of 'no agents installed'", err)
	}
}

func TestRunSync_AfterInstall_Succeeds(t *testing.T) {
	// Full integration: install → sync. Sync should re-inject without
	// changing state and without erroring.
	withFakeClaudeHome(t)
	resetInstallFlags()

	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("arrange install: %v", err)
	}

	if err := runSync(syncCmd, nil); err != nil {
		t.Fatalf("runSync after install: %v", err)
	}
}

func TestRefreshSyncState_RecomputesPresetDerivedFields(t *testing.T) {
	projectDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(projectDir, "go.mod"), []byte("module example.com/app\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	installedAt := time.Date(2026, 4, 27, 12, 0, 0, 0, time.UTC)
	st := &state.State{
		InstalledAgents:    []model.AgentID{model.AgentClaudeCode},
		Preset:             model.PresetOptimization,
		DetectedFrameworks: []model.FrameworkID{model.FrameworkJest},
		ActiveWorkflows:    []model.WorkflowID{model.WorkflowSpecToTest},
		ActiveSkills:       []model.SkillID{model.SkillUnitTestGen},
		InstalledAt:        installedAt,
	}

	refreshSyncState(st, projectDir)

	if len(st.ActiveSkills) != len(model.AllSkills()) {
		t.Fatalf("ActiveSkills len = %d, want %d", len(st.ActiveSkills), len(model.AllSkills()))
	}
	if len(st.ActiveWorkflows) != len(model.AllWorkflows()) {
		t.Fatalf("ActiveWorkflows len = %d, want %d", len(st.ActiveWorkflows), len(model.AllWorkflows()))
	}
	if !st.InstalledAt.Equal(installedAt) {
		t.Fatalf("InstalledAt = %v, want preserved %v", st.InstalledAt, installedAt)
	}
	if !containsFramework(st.DetectedFrameworks, model.FrameworkGoTest) {
		t.Fatalf("DetectedFrameworks = %v, want %s after project rescan", st.DetectedFrameworks, model.FrameworkGoTest)
	}
}

func TestRunSync_RefreshesStaleStateCounts(t *testing.T) {
	withFakeClaudeHome(t)
	resetInstallFlags()
	flagPreset = string(model.PresetOptimization)

	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("arrange install: %v", err)
	}

	st, err := state.Read()
	if err != nil {
		t.Fatalf("read installed state: %v", err)
	}
	if len(st.ActiveSkills) < 44 {
		t.Fatalf("test requires optimization to have at least 44 skills, got %d", len(st.ActiveSkills))
	}
	st.ActiveSkills = st.ActiveSkills[:43]
	st.ActiveWorkflows = nil
	if err := state.Write(st); err != nil {
		t.Fatalf("write stale state: %v", err)
	}

	if err := runSync(syncCmd, nil); err != nil {
		t.Fatalf("runSync after stale state: %v", err)
	}

	got, err := state.Read()
	if err != nil {
		t.Fatalf("read synced state: %v", err)
	}
	if len(got.ActiveSkills) != len(model.AllSkills()) {
		t.Fatalf("ActiveSkills len = %d, want %d", len(got.ActiveSkills), len(model.AllSkills()))
	}
	if len(got.ActiveWorkflows) != len(model.AllWorkflows()) {
		t.Fatalf("ActiveWorkflows len = %d, want %d", len(got.ActiveWorkflows), len(model.AllWorkflows()))
	}
}

func containsFramework(ids []model.FrameworkID, want model.FrameworkID) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func TestRunSync_IsIdempotent(t *testing.T) {
	// Running sync multiple times in a row must be safe — CI pipelines
	// often run `qates sync` on every build.
	withFakeClaudeHome(t)
	resetInstallFlags()

	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("install: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := runSync(syncCmd, nil); err != nil {
			t.Fatalf("runSync iteration %d: %v", i, err)
		}
	}
}
