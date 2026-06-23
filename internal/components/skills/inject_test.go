package skills

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

// fakeAdapter is a minimal Adapter implementation for tests. Only the
// methods Inject actually consults are wired up — the rest panic on use
// so a future call site that needs them is forced to extend this fake
// instead of silently getting a zero value.
type fakeAdapter struct {
	dir            string
	supportsSkills bool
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
func (f *fakeAdapter) SupportsSkills() bool           { return f.supportsSkills }
func (f *fakeAdapter) SupportsMCP() bool              { return true }
func (f *fakeAdapter) SupportsWorkflows() bool        { return true }

func newFakeAdapter(t *testing.T) *fakeAdapter {
	t.Helper()
	return &fakeAdapter{dir: t.TempDir(), supportsSkills: true}
}

// TestInject_RejectsAdaptersWithoutSkillsSupport pins the contract: agents
// that report SupportsSkills() == false get a clear error, not a silent
// no-op. A silent no-op would be the worst outcome — the user thinks
// QATES installed and gets nothing.
func TestInject_RejectsAdaptersWithoutSkillsSupport(t *testing.T) {
	adapter := newFakeAdapter(t)
	adapter.supportsSkills = false

	err := Inject(adapter, model.PresetFoundation)
	if err == nil {
		t.Fatal("Inject(adapter without skills support) returned nil error, want explicit rejection")
	}
}

// TestInject_FoundationCreatesAllSkills is the sanity check: the basic
// happy path produces a SKILL.md per skill ID returned by ForPreset.
// If this ever drops below the expected count the rest of the test suite
// is meaningless because Inject is not even doing the basic thing.
func TestInject_FoundationCreatesAllSkills(t *testing.T) {
	adapter := newFakeAdapter(t)

	if err := Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatalf("Inject failed: %v", err)
	}

	qatesDir := filepath.Join(adapter.SkillsDir(), "qates")
	expected := ForPreset(model.PresetFoundation)
	for _, skillID := range expected {
		path := filepath.Join(qatesDir, string(skillID), "SKILL.md")
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected skill file at %q, got error: %v", path, err)
		}
	}
}

// TestInject_IsIdempotent pins that running Inject twice with the same
// preset produces the same output. Sync hits this every time the user
// upgrades QATES — a non-idempotent Inject would leak old state across
// upgrades.
func TestInject_IsIdempotent(t *testing.T) {
	adapter := newFakeAdapter(t)

	if err := Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatalf("first Inject failed: %v", err)
	}
	firstSnapshot := snapshotDir(t, filepath.Join(adapter.SkillsDir(), "qates"))

	if err := Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatalf("second Inject failed: %v", err)
	}
	secondSnapshot := snapshotDir(t, filepath.Join(adapter.SkillsDir(), "qates"))

	if !equalSnapshots(firstSnapshot, secondSnapshot) {
		t.Errorf("Inject is not idempotent.\nfirst:  %v\nsecond: %v", firstSnapshot, secondSnapshot)
	}
}

// TestInject_PresetDowngradeRemovesStaleSkills pins the contract that a
// preset change actually changes what's on disk. Without this, switching
// from Optimization down to Foundation would leave Optimization-only
// skills lying around — the agent would still see them and try to use
// them, contradicting the user's choice of preset.
func TestInject_PresetDowngradeRemovesStaleSkills(t *testing.T) {
	adapter := newFakeAdapter(t)

	// Install Optimization (largest preset).
	if err := Inject(adapter, model.PresetOptimization); err != nil {
		t.Fatalf("Optimization Inject failed: %v", err)
	}
	qatesDir := filepath.Join(adapter.SkillsDir(), "qates")

	// Pick a skill that's only in Optimization — used as a tracer.
	optimizationOnly := optimizationOnlySkill(t)
	tracerPath := filepath.Join(qatesDir, string(optimizationOnly), "SKILL.md")
	if _, err := os.Stat(tracerPath); err != nil {
		t.Fatalf("setup: tracer skill %q not present after Optimization install: %v",
			optimizationOnly, err)
	}

	// Downgrade to Foundation.
	if err := Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatalf("Foundation Inject failed: %v", err)
	}

	// The tracer must be gone.
	if _, err := os.Stat(tracerPath); !os.IsNotExist(err) {
		t.Errorf("Optimization-only skill %q survived downgrade to Foundation (err=%v)",
			optimizationOnly, err)
	}

	// And every Foundation skill must be present.
	for _, skillID := range ForPreset(model.PresetFoundation) {
		p := filepath.Join(qatesDir, string(skillID), "SKILL.md")
		if _, err := os.Stat(p); err != nil {
			t.Errorf("Foundation skill %q missing after downgrade: %v", skillID, err)
		}
	}
}

// TestInject_AtomicOnFailure_PreservesPreviousState is the regression
// test for the destructive-Inject bug found 2026-04-25. Before the fix:
// Inject called os.RemoveAll(targetDir) up front and then wrote skills
// one by one; if any single write failed, the user was left with a
// partially-populated qates/ directory and no way to know which skills
// were missing. After the fix: Inject must build the new tree in a
// staging area and only swap it in atomically once every skill is
// written successfully. A failure mid-flight must leave the previous
// directory contents unchanged.
//
// The seam: readSkillFile is package-level overridable so the test can
// inject a deterministic failure on a known skill ID.
func TestInject_AtomicOnFailure_PreservesPreviousState(t *testing.T) {
	adapter := newFakeAdapter(t)

	// First install — succeed normally so the qates/ dir exists with the
	// previous (good) state we want to protect.
	if err := Inject(adapter, model.PresetFoundation); err != nil {
		t.Fatalf("setup Inject failed: %v", err)
	}
	qatesDir := filepath.Join(adapter.SkillsDir(), "qates")
	goodSnapshot := snapshotDir(t, qatesDir)
	if len(goodSnapshot) == 0 {
		t.Fatal("setup: snapshot of good state is empty")
	}

	// Now force the next Inject to fail mid-flight on a Foundation skill
	// that we know is part of the preset.
	failOn := string(model.SkillTestPlanGen)
	original := readSkillFile
	readSkillFile = func(srcPath string) ([]byte, error) {
		if strings.Contains(srcPath, failOn) {
			return nil, errors.New("simulated read failure")
		}
		return original(srcPath)
	}
	t.Cleanup(func() { readSkillFile = original })

	err := Inject(adapter, model.PresetFoundation)
	if err == nil {
		t.Fatal("Inject succeeded despite simulated read failure, want error")
	}

	// Invariant: the previous state is preserved exactly.
	postFailSnapshot := snapshotDir(t, qatesDir)
	if !equalSnapshots(goodSnapshot, postFailSnapshot) {
		t.Errorf("Inject failed but mutated the on-disk state.\nbefore: %v\nafter:  %v",
			goodSnapshot, postFailSnapshot)
	}
}

// --- helpers ---

// snapshotDir returns a map[relativePath]content for every regular file
// under root. Used to compare directory states before/after operations.
func snapshotDir(t *testing.T, root string) map[string]string {
	t.Helper()
	out := make(map[string]string)
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		out[rel] = string(data)
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("snapshot of %q failed: %v", root, err)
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

// optimizationOnlySkill returns a SkillID that's in Optimization but not
// in Foundation. Picked dynamically so the test stays correct when the
// preset composition changes.
func optimizationOnlySkill(t *testing.T) model.SkillID {
	t.Helper()
	foundationSet := make(map[model.SkillID]bool)
	for _, s := range ForPreset(model.PresetFoundation) {
		foundationSet[s] = true
	}
	for _, s := range ForPreset(model.PresetOptimization) {
		if !foundationSet[s] {
			return s
		}
	}
	t.Fatal("no skill is in Optimization but not Foundation — preset definitions diverged from test assumption")
	return ""
}
