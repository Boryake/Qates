package workflows

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

// fakeAdapter implements agents.Adapter for testing workflow injection.
type fakeAdapter struct {
	dir              string
	supportsWorkflow bool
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
func (f *fakeAdapter) SupportsWorkflows() bool        { return f.supportsWorkflow }

func newFakeAdapter(t *testing.T, supportsWorkflows bool) *fakeAdapter {
	t.Helper()
	return &fakeAdapter{dir: t.TempDir(), supportsWorkflow: supportsWorkflows}
}

func TestInject_CreatesWorkflowSkillFiles(t *testing.T) {
	adapter := newFakeAdapter(t, true)

	err := Inject(adapter, model.PresetOptimization)
	if err != nil {
		t.Fatalf("Inject failed: %v", err)
	}

	// Optimization has all 4 workflows
	expectedWorkflows := []string{
		"spec-to-test",
		"pr-guardian",
		"regression-shield",
		"bug-hunter",
	}

	qatesDir := filepath.Join(adapter.SkillsDir(), "qates")
	for _, wf := range expectedWorkflows {
		skillPath := filepath.Join(qatesDir, wf, "SKILL.md")
		if _, err := os.Stat(skillPath); os.IsNotExist(err) {
			t.Errorf("expected workflow skill file at %s", skillPath)
		}
	}
}

func TestInject_SkillFilesHaveContent(t *testing.T) {
	adapter := newFakeAdapter(t, true)

	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatal(err)
	}

	skillPath := filepath.Join(adapter.SkillsDir(), "qates", "spec-to-test", "SKILL.md")
	content, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatalf("failed to read workflow skill: %v", err)
	}

	if len(content) == 0 {
		t.Error("workflow skill file should not be empty")
	}
}

func TestInject_SkipsWhenWorkflowsNotSupported(t *testing.T) {
	adapter := newFakeAdapter(t, false)

	err := Inject(adapter, model.PresetOptimization)
	if err != nil {
		t.Fatalf("Inject should succeed silently: %v", err)
	}

	qatesDir := filepath.Join(adapter.SkillsDir(), "qates")
	if _, err := os.Stat(qatesDir); !os.IsNotExist(err) {
		t.Error("should not create qates directory when workflows not supported")
	}
}

func TestInject_FoundationHasFewerWorkflows(t *testing.T) {
	adapter := newFakeAdapter(t, true)

	if err := Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatal(err)
	}

	qatesDir := filepath.Join(adapter.SkillsDir(), "qates")

	// Foundation has spec-to-test
	specPath := filepath.Join(qatesDir, "spec-to-test", "SKILL.md")
	if _, err := os.Stat(specPath); os.IsNotExist(err) {
		t.Error("foundation should have spec-to-test workflow")
	}

	// Foundation should NOT have bug-hunter (optimization only)
	bugPath := filepath.Join(qatesDir, "bug-hunter", "SKILL.md")
	if _, err := os.Stat(bugPath); !os.IsNotExist(err) {
		t.Error("foundation should not have bug-hunter workflow")
	}
}

func TestInject_Idempotent(t *testing.T) {
	adapter := newFakeAdapter(t, true)

	// Inject twice
	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatal(err)
	}
	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatal(err)
	}

	// Should still have exactly the expected files
	skillPath := filepath.Join(adapter.SkillsDir(), "qates", "spec-to-test", "SKILL.md")
	if _, err := os.Stat(skillPath); os.IsNotExist(err) {
		t.Error("workflow file should exist after double inject")
	}
}
