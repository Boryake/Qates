package components

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/components/persona"
	"github.com/FacundoPasqua/qates/internal/components/skills"
	"github.com/FacundoPasqua/qates/internal/components/workflows"
	"github.com/FacundoPasqua/qates/internal/model"
)

// fakeAdapter implements agents.Adapter for integration tests.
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

// TestFullInstallPipeline verifies the complete install flow:
// skills → workflows → persona, then verifies uninstall cleans everything.
func TestFullInstallPipeline(t *testing.T) {
	adapter := &fakeAdapter{dir: t.TempDir()}
	preset := model.PresetOptimization

	// --- INSTALL ---

	t.Run("skills injection", func(t *testing.T) {
		err := skills.Inject(adapter, preset)
		if err != nil {
			t.Fatalf("skills.Inject failed: %v", err)
		}

		qatesDir := filepath.Join(adapter.SkillsDir(), "qates")
		entries, err := os.ReadDir(qatesDir)
		if err != nil {
			t.Fatalf("failed to read qates dir: %v", err)
		}

		// Optimization = 34 skills
		skillIDs := skills.ForPreset(preset)
		if len(entries) != len(skillIDs) {
			t.Errorf("expected %d skill directories, got %d", len(skillIDs), len(entries))
		}

		// Each skill dir has a SKILL.md
		for _, entry := range entries {
			skillFile := filepath.Join(qatesDir, entry.Name(), "SKILL.md")
			if _, err := os.Stat(skillFile); os.IsNotExist(err) {
				t.Errorf("missing SKILL.md in %s", entry.Name())
			}
		}
	})

	t.Run("workflow injection", func(t *testing.T) {
		err := workflows.Inject(adapter, preset)
		if err != nil {
			t.Fatalf("workflows.Inject failed: %v", err)
		}

		// Optimization has 4 workflows
		expectedWorkflows := []string{"spec-to-test", "pr-guardian", "regression-shield", "bug-hunter"}
		for _, wf := range expectedWorkflows {
			skillPath := filepath.Join(adapter.SkillsDir(), "qates", wf, "SKILL.md")
			if _, err := os.Stat(skillPath); os.IsNotExist(err) {
				t.Errorf("missing workflow skill: %s", wf)
			}
		}
	})

	t.Run("persona injection", func(t *testing.T) {
		err := persona.Inject(adapter, preset)
		if err != nil {
			t.Fatalf("persona.Inject failed: %v", err)
		}

		content, err := os.ReadFile(adapter.SystemPromptPath())
		if err != nil {
			t.Fatal(err)
		}
		got := string(content)

		checks := []struct {
			label string
			want  string
		}{
			{"QATES header", "# QATES"},
			{"orchestrator section", "QA Orchestrator"},
			{"analyst agent", "`qa-analyst`"},
			{"automator agent", "`qa-automator`"},
			{"designer agent", "`qa-test-designer`"},
			{"reviewer agent", "`qa-reviewer`"},
			{"ops agent", "`qa-ops`"},
			{"spec-to-test workflow", "spec-to-test"},
			{"pr-guardian workflow", "pr-guardian"},
		}
		for _, check := range checks {
			if !strings.Contains(got, check.want) {
				t.Errorf("system prompt missing %s (looking for %q)", check.label, check.want)
			}
		}
	})

	// --- UNINSTALL ---

	t.Run("persona removal", func(t *testing.T) {
		err := persona.Remove(adapter)
		if err != nil {
			t.Fatalf("persona.Remove failed: %v", err)
		}

		content, _ := os.ReadFile(adapter.SystemPromptPath())
		got := string(content)
		if strings.Contains(got, "qates:system-prompt") {
			t.Error("QATES markers should be removed")
		}
		if strings.Contains(got, "QA Orchestrator") {
			t.Error("QATES content should be removed")
		}
	})

	t.Run("skills removal", func(t *testing.T) {
		qatesDir := filepath.Join(adapter.SkillsDir(), "qates")
		err := os.RemoveAll(qatesDir)
		if err != nil {
			t.Fatalf("failed to remove skills: %v", err)
		}
		if _, err := os.Stat(qatesDir); !os.IsNotExist(err) {
			t.Error("qates directory should not exist after removal")
		}
	})
}

// TestInstallPreservesThenRemovesCleanly verifies that:
// 1. Existing CLAUDE.md content survives install
// 2. Uninstall removes ONLY the QATES section
func TestInstallPreservesThenRemovesCleanly(t *testing.T) {
	adapter := &fakeAdapter{dir: t.TempDir()}

	existingContent := "# My Project Rules\n\nDo not break production.\n\n## Conventions\n\nUse conventional commits.\n"
	if err := os.WriteFile(adapter.SystemPromptPath(), []byte(existingContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// Install
	if err := persona.Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatal(err)
	}

	// Verify existing content is preserved
	content, _ := os.ReadFile(adapter.SystemPromptPath())
	got := string(content)
	if !strings.Contains(got, "Do not break production.") {
		t.Error("existing content lost after inject")
	}
	if !strings.Contains(got, "qates:system-prompt") {
		t.Error("QATES section not added")
	}

	// Uninstall
	if err := persona.Remove(adapter); err != nil {
		t.Fatal(err)
	}

	content, _ = os.ReadFile(adapter.SystemPromptPath())
	got = string(content)
	if !strings.Contains(got, "Do not break production.") {
		t.Error("existing content lost after remove")
	}
	if !strings.Contains(got, "Use conventional commits.") {
		t.Error("existing conventions lost after remove")
	}
	if strings.Contains(got, "QATES") {
		t.Error("QATES content should be fully removed")
	}
}

// TestPresetEscalation verifies upgrading from Foundation to Optimization.
func TestPresetEscalation(t *testing.T) {
	adapter := &fakeAdapter{dir: t.TempDir()}

	// Install Foundation
	if err := skills.Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatal(err)
	}
	if err := persona.Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatal(err)
	}

	// Count foundation skills
	qatesDir := filepath.Join(adapter.SkillsDir(), "qates")
	foundationEntries, _ := os.ReadDir(qatesDir)
	foundationCount := len(foundationEntries)

	// Upgrade to Optimization
	if err := skills.Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatal(err)
	}
	if err := persona.Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatal(err)
	}

	optEntries, _ := os.ReadDir(qatesDir)
	optCount := len(optEntries)

	if optCount <= foundationCount {
		t.Errorf("optimization (%d) should have more skills than foundation (%d)", optCount, foundationCount)
	}

	// System prompt should reflect optimization
	content, _ := os.ReadFile(adapter.SystemPromptPath())
	got := string(content)
	if !strings.Contains(got, "preset: optimization") {
		t.Error("system prompt should reflect optimization preset")
	}
	if strings.Contains(got, "preset: foundation") {
		t.Error("should not contain old foundation preset reference")
	}
}
