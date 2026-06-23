package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FacundoPasqua/qates/internal/model"
)

// withIsolatedHome redirects os.UserHomeDir() to a temporary directory so the
// state package writes to an isolated location instead of the real ~/.qates.
// Cross-platform: Windows reads USERPROFILE, Unix reads HOME.
func withIsolatedHome(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	return tmp
}

func TestState_Roundtrip(t *testing.T) {
	t.Run("empty state marshals and unmarshals", func(t *testing.T) {
		original := &State{}
		data, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		var got State
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
	})

	t.Run("roundtrip preserves all fields", func(t *testing.T) {
		now := time.Now().Truncate(time.Second)
		original := &State{
			InstalledAgents:    []model.AgentID{model.AgentClaudeCode, model.AgentCursor},
			Preset:             model.PresetFoundation,
			DetectedFrameworks: []model.FrameworkID{model.FrameworkPlaywright, model.FrameworkJest},
			ActiveWorkflows:    []model.WorkflowID{model.WorkflowPRGuardian},
			ActiveSkills:       []model.SkillID{model.SkillUnitTestGen, model.SkillE2ETestGen},
			InstalledAt:        now,
			UpdatedAt:          now,
		}

		data, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}

		var got State
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}

		if len(got.InstalledAgents) != len(original.InstalledAgents) {
			t.Errorf("InstalledAgents length = %d, want %d", len(got.InstalledAgents), len(original.InstalledAgents))
		}
		for i, id := range got.InstalledAgents {
			if id != original.InstalledAgents[i] {
				t.Errorf("InstalledAgents[%d] = %q, want %q", i, id, original.InstalledAgents[i])
			}
		}
		if got.Preset != original.Preset {
			t.Errorf("Preset = %q, want %q", got.Preset, original.Preset)
		}
		if !got.InstalledAt.Equal(original.InstalledAt) {
			t.Errorf("InstalledAt = %v, want %v", got.InstalledAt, original.InstalledAt)
		}
		if !got.UpdatedAt.Equal(original.UpdatedAt) {
			t.Errorf("UpdatedAt = %v, want %v", got.UpdatedAt, original.UpdatedAt)
		}
	})
}

// --- Real tests that exercise Read/Write/Remove via an isolated HOME ---

func TestRead_NoFile_ReturnsEmptyState(t *testing.T) {
	withIsolatedHome(t)

	got, err := Read()
	if err != nil {
		t.Fatalf("Read() error = %v, want nil", err)
	}
	if got == nil {
		t.Fatal("Read() returned nil State")
	}
	if len(got.InstalledAgents) != 0 {
		t.Errorf("InstalledAgents = %v, want empty", got.InstalledAgents)
	}
	if got.Preset != "" {
		t.Errorf("Preset = %q, want empty", got.Preset)
	}
	if !got.InstalledAt.IsZero() {
		t.Errorf("InstalledAt = %v, want zero", got.InstalledAt)
	}
}

func TestRead_CorruptedJSON_ReturnsError(t *testing.T) {
	home := withIsolatedHome(t)

	// Write garbage to the state file so json.Unmarshal fails.
	dir := filepath.Join(home, ".qates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("{not json at all"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	_, err := Read()
	if err == nil {
		t.Fatal("Read() with corrupted JSON: err = nil, want non-nil")
	}
}

func TestWrite_CreatesStateDirectory(t *testing.T) {
	home := withIsolatedHome(t)

	// Sanity: dir doesn't exist yet.
	dir := filepath.Join(home, ".qates")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected .qates to not exist before Write, got err=%v", err)
	}

	s := &State{Preset: model.PresetFoundation}
	if err := Write(s); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("Stat .qates after Write: %v", err)
	}
	if !info.IsDir() {
		t.Errorf(".qates should be a directory, got mode=%v", info.Mode())
	}
}

func TestWrite_SetsInstalledAtOnFirstWrite(t *testing.T) {
	withIsolatedHome(t)

	s := &State{Preset: model.PresetFoundation}
	before := time.Now()
	if err := Write(s); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	after := time.Now()

	if s.InstalledAt.IsZero() {
		t.Error("InstalledAt should be set after first Write, got zero")
	}
	if s.InstalledAt.Before(before) || s.InstalledAt.After(after) {
		t.Errorf("InstalledAt = %v, want between %v and %v", s.InstalledAt, before, after)
	}
	if !s.UpdatedAt.Equal(s.InstalledAt) {
		t.Errorf("UpdatedAt = %v, want equal to InstalledAt %v on first write", s.UpdatedAt, s.InstalledAt)
	}
}

func TestWrite_PreservesInstalledAt_UpdatesUpdatedAt(t *testing.T) {
	withIsolatedHome(t)

	originalInstalledAt := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	s := &State{
		Preset:      model.PresetFoundation,
		InstalledAt: originalInstalledAt,
	}

	if err := Write(s); err != nil {
		t.Fatalf("first Write: %v", err)
	}

	if !s.InstalledAt.Equal(originalInstalledAt) {
		t.Errorf("InstalledAt = %v, want preserved as %v", s.InstalledAt, originalInstalledAt)
	}
	if s.UpdatedAt.Equal(originalInstalledAt) {
		t.Error("UpdatedAt should be refreshed to Now(), not preserved as InstalledAt")
	}
	if s.UpdatedAt.Before(originalInstalledAt) {
		t.Errorf("UpdatedAt = %v should be after %v", s.UpdatedAt, originalInstalledAt)
	}
}

func TestWriteRead_Roundtrip_PreservesAllFields(t *testing.T) {
	withIsolatedHome(t)

	original := &State{
		InstalledAgents:    []model.AgentID{model.AgentClaudeCode, model.AgentCursor},
		Preset:             model.PresetAcceleration,
		DetectedFrameworks: []model.FrameworkID{model.FrameworkPlaywright, model.FrameworkReactNative},
		ActiveWorkflows:    []model.WorkflowID{model.WorkflowPRGuardian, model.WorkflowSpecToTest},
		ActiveSkills:       []model.SkillID{model.SkillUnitTestGen, model.SkillDetoxScaffold},
	}

	if err := Write(original); err != nil {
		t.Fatalf("Write: %v", err)
	}

	got, err := Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	if len(got.InstalledAgents) != len(original.InstalledAgents) {
		t.Errorf("InstalledAgents len = %d, want %d", len(got.InstalledAgents), len(original.InstalledAgents))
	}
	for i, id := range original.InstalledAgents {
		if got.InstalledAgents[i] != id {
			t.Errorf("InstalledAgents[%d] = %q, want %q", i, got.InstalledAgents[i], id)
		}
	}
	if got.Preset != original.Preset {
		t.Errorf("Preset = %q, want %q", got.Preset, original.Preset)
	}
	if len(got.DetectedFrameworks) != len(original.DetectedFrameworks) {
		t.Errorf("DetectedFrameworks len = %d, want %d", len(got.DetectedFrameworks), len(original.DetectedFrameworks))
	}
	if len(got.ActiveWorkflows) != len(original.ActiveWorkflows) {
		t.Errorf("ActiveWorkflows len = %d, want %d", len(got.ActiveWorkflows), len(original.ActiveWorkflows))
	}
	if len(got.ActiveSkills) != len(original.ActiveSkills) {
		t.Errorf("ActiveSkills len = %d, want %d", len(got.ActiveSkills), len(original.ActiveSkills))
	}
	if got.InstalledAt.IsZero() {
		t.Error("InstalledAt should not be zero after round-trip")
	}
	if got.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should not be zero after round-trip")
	}
}

func TestWrite_OverwritesExistingFile(t *testing.T) {
	withIsolatedHome(t)

	first := &State{Preset: model.PresetFoundation}
	if err := Write(first); err != nil {
		t.Fatalf("first Write: %v", err)
	}

	second := &State{Preset: model.PresetAcceleration}
	if err := Write(second); err != nil {
		t.Fatalf("second Write: %v", err)
	}

	got, err := Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got.Preset != model.PresetAcceleration {
		t.Errorf("Preset = %q, want %q (second Write should overwrite first)", got.Preset, model.PresetAcceleration)
	}
}

func TestRemove_DeletesStateFile(t *testing.T) {
	home := withIsolatedHome(t)

	s := &State{Preset: model.PresetFoundation}
	if err := Write(s); err != nil {
		t.Fatalf("Write: %v", err)
	}

	statePath := filepath.Join(home, ".qates", "state.json")
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("pre-Remove Stat state.json: %v", err)
	}

	if err := Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	if _, err := os.Stat(statePath); !os.IsNotExist(err) {
		t.Errorf("state.json still exists after Remove, err=%v", err)
	}
}

// TestRemove_PreservesMemoryDir pins the contract that Remove() must NOT
// touch ~/.qates/memory/. That directory holds the Layer 2 file store for
// engram-free installs and represents accumulated user context — uninstall
// must never destroy it silently. If a user wants to wipe memory they can
// `rm -rf ~/.qates/memory/` or use a future `--wipe-memory` flag.
func TestRemove_PreservesMemoryDir(t *testing.T) {
	home := withIsolatedHome(t)

	// Simulate prior install with accumulated memory.
	if err := Write(&State{Preset: model.PresetAcceleration}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	memoryDir := filepath.Join(home, ".qates", "memory")
	if err := os.MkdirAll(memoryDir, 0o755); err != nil {
		t.Fatalf("MkdirAll memory: %v", err)
	}
	memoryFile := filepath.Join(memoryDir, "stack.md")
	if err := os.WriteFile(memoryFile, []byte("# Stack\nplaywright\n"), 0o644); err != nil {
		t.Fatalf("WriteFile memoryFile: %v", err)
	}

	if err := Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	// state.json must be gone.
	statePath := filepath.Join(home, ".qates", "state.json")
	if _, err := os.Stat(statePath); !os.IsNotExist(err) {
		t.Errorf("state.json still exists after Remove, err=%v", err)
	}

	// memory/ and its contents must survive.
	if _, err := os.Stat(memoryDir); err != nil {
		t.Errorf("memory dir was deleted by Remove: %v", err)
	}
	data, err := os.ReadFile(memoryFile)
	if err != nil {
		t.Fatalf("memory file was deleted by Remove: %v", err)
	}
	if string(data) != "# Stack\nplaywright\n" {
		t.Errorf("memory file content corrupted: got %q", string(data))
	}
}

func TestRemove_NonExistent_NoError(t *testing.T) {
	withIsolatedHome(t)

	// Never called Write — dir doesn't exist. Remove should be a no-op.
	if err := Remove(); err != nil {
		t.Errorf("Remove() on non-existent dir: err = %v, want nil (idempotent)", err)
	}
}

func TestRead_AfterRemove_ReturnsEmptyState(t *testing.T) {
	withIsolatedHome(t)

	if err := Write(&State{Preset: model.PresetFoundation}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := Remove(); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	got, err := Read()
	if err != nil {
		t.Fatalf("Read after Remove: %v", err)
	}
	if got == nil {
		t.Fatal("Read returned nil after Remove")
	}
	if got.Preset != "" {
		t.Errorf("Preset = %q, want empty after Remove", got.Preset)
	}
}
