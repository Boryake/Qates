package memory

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

// withTempHome returns a temp dir that Detect/DetectIn can treat as $HOME.
// Keeping the helper local (instead of pulling withIsolatedHome from the
// state package) keeps memory's test suite self-contained.
func withTempHome(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func TestDetectIn_EmptyHome_OnlyFileBackendAvailable(t *testing.T) {
	// A brand new home has no engram config and no ~/.qates/memory/ yet.
	// The file backend should still report as available because its
	// parent (~/.qates) is creatable — EnsureFileStore will materialize
	// the directory on first save. Pin: an earlier draft required the
	// directory to pre-exist, which defeated the "graceful by default"
	// promise of the three-layer design.
	home := withTempHome(t)

	s := DetectIn(home)

	if s.Engram {
		t.Error("Engram should be false on clean home")
	}
	if !s.File {
		t.Errorf("File backend should be available on clean home (parent is writable)")
	}
	if s.Active() != BackendFile {
		t.Errorf("Active = %v, want %v", s.Active(), BackendFile)
	}
	if s.FilePath == "" {
		t.Error("FilePath should be populated")
	}
}

func TestDetectIn_EngramViaClaudeJSON_Detected(t *testing.T) {
	home := withTempHome(t)
	cfg := filepath.Join(home, ".claude.json")
	payload := `{"mcpServers":{"engram":{"command":"npx","args":["-y","@stravu/engram-mcp"]}}}`
	if err := os.WriteFile(cfg, []byte(payload), 0o644); err != nil {
		t.Fatalf("write .claude.json: %v", err)
	}

	s := DetectIn(home)

	if !s.Engram {
		t.Fatal("Engram should be detected when .claude.json names engram")
	}
	if s.EngramPath != cfg {
		t.Errorf("EngramPath = %q, want %q", s.EngramPath, cfg)
	}
	if s.Active() != BackendEngram {
		t.Errorf("Engram must win over files, got Active=%v", s.Active())
	}
}

func TestDetectIn_EngramPluginDir_Detected(t *testing.T) {
	home := withTempHome(t)
	pluginDir := filepath.Join(home, ".claude", "plugins", "engram")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("mkdir plugin dir: %v", err)
	}

	s := DetectIn(home)

	if !s.Engram {
		t.Fatal("Engram should be detected via plugin directory")
	}
	if s.Source != "Claude Code plugin" {
		t.Errorf("Source = %q, want 'Claude Code plugin'", s.Source)
	}
}

func TestDetectIn_BothPresent_EngramWins(t *testing.T) {
	home := withTempHome(t)
	// Arrange: both backends available.
	cfg := filepath.Join(home, ".claude.json")
	if err := os.WriteFile(cfg, []byte(`{"engram":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureFileStore(home); err != nil {
		t.Fatal(err)
	}

	s := DetectIn(home)

	if !s.Engram || !s.File {
		t.Fatalf("both backends should be detected, got engram=%v file=%v", s.Engram, s.File)
	}
	if s.Active() != BackendEngram {
		t.Errorf("when both present, Active must be engram, got %v", s.Active())
	}
}

func TestEnsureFileStore_CreatesDirectory(t *testing.T) {
	home := withTempHome(t)
	dir, err := EnsureFileStore(home)
	if err != nil {
		t.Fatalf("EnsureFileStore: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("Stat after Ensure: %v", err)
	}
	if !info.IsDir() {
		t.Errorf("memory path should be a dir, got mode=%v", info.Mode())
	}

	// Idempotent: second call must not error.
	if _, err := EnsureFileStore(home); err != nil {
		t.Errorf("second EnsureFileStore: %v", err)
	}
}

func TestGate_Foundation_AlwaysPasses(t *testing.T) {
	// Foundation is the "try QATES" preset; missing memory should warn,
	// not block. Pin: clients evaluating QATES should not hit a hard wall
	// during their first install.
	ok, msg := Gate(model.PresetFoundation, Status{})
	if !ok {
		t.Errorf("Foundation gate must always pass, got ok=false msg=%s", msg)
	}
}

func TestGate_Acceleration_FailsWhenNoBackend(t *testing.T) {
	ok, msg := Gate(model.PresetAcceleration, Status{})
	if ok {
		t.Fatal("Acceleration gate with no backend should FAIL, got ok=true")
	}
	if msg == "" {
		t.Error("failure message should be non-empty with user-facing instructions")
	}
	// Actionable: message must suggest at least one of the two fixes.
	wantFragments := []string{"engram", "~/.qates/memory/", "foundation"}
	for _, frag := range wantFragments {
		if !contains(msg, frag) {
			t.Errorf("failure message should mention %q for actionability, got:\n%s", frag, msg)
		}
	}
}

func TestGate_Acceleration_PassesWithFileBackend(t *testing.T) {
	// File-only is a valid setup per the three-layer design.
	ok, _ := Gate(model.PresetAcceleration, Status{File: true})
	if !ok {
		t.Error("Acceleration gate must pass when only file backend is present")
	}
}

func TestGate_Acceleration_PassesWithEngram(t *testing.T) {
	ok, _ := Gate(model.PresetAcceleration, Status{Engram: true})
	if !ok {
		t.Error("Acceleration gate must pass with engram")
	}
}

func TestGate_Optimization_SameAsAcceleration(t *testing.T) {
	// Optimization must enforce the same rule as Acceleration — losing
	// memory at the top tier would silently degrade the most-valuable
	// workflows.
	ok, _ := Gate(model.PresetOptimization, Status{})
	if ok {
		t.Error("Optimization gate must fail without any backend")
	}
	ok, _ = Gate(model.PresetOptimization, Status{File: true})
	if !ok {
		t.Error("Optimization gate must pass with file backend")
	}
}

func TestStatus_Active_NoneWhenEmpty(t *testing.T) {
	if got := (Status{}).Active(); got != BackendNone {
		t.Errorf("empty Status.Active() = %v, want %v", got, BackendNone)
	}
}

// --- helpers ---

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
