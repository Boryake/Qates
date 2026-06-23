package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/state"
)

// withFakeClaudeHome redirects HOME/USERPROFILE to an isolated tmp dir and
// pre-creates ~/.claude/ so the Claude Code adapter's Detect() returns true.
// Every CLI test that exercises a real adapter end-to-end must call this.
func withFakeClaudeHome(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)

	claudeDir := filepath.Join(tmp, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatalf("mkdir fake .claude: %v", err)
	}
	return tmp
}

// resetInstallFlags clears the package-level flag vars between tests so one
// test doesn't leak into the next. Without this, a previous test's `--preset
// optimization` bleeds forward.
func resetInstallFlags() {
	flagAgent = "claude-code"
	flagPreset = "foundation"
	flagFrameworks = nil
	flagTrackers = nil
	flagDocs = nil
	flagConcerns = nil
	flagSkipMemoryGate = false
	flagUsageTracking = false
}

func TestRunInstall_HappyPath_Foundation(t *testing.T) {
	home := withFakeClaudeHome(t)
	resetInstallFlags()

	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("runInstall() error = %v, want nil", err)
	}

	// State should be persisted with the correct preset and agent.
	st, err := state.Read()
	if err != nil {
		t.Fatalf("state.Read: %v", err)
	}
	if st.Preset != "foundation" {
		t.Errorf("state.Preset = %q, want %q", st.Preset, "foundation")
	}
	if len(st.InstalledAgents) != 1 || string(st.InstalledAgents[0]) != "claude-code" {
		t.Errorf("state.InstalledAgents = %v, want [claude-code]", st.InstalledAgents)
	}
	if len(st.ActiveSkills) == 0 {
		t.Error("state.ActiveSkills is empty, install should populate it")
	}

	// Skills dir should exist with qates subdirectory.
	qatesSkills := filepath.Join(home, ".claude", "skills", "qates")
	entries, err := os.ReadDir(qatesSkills)
	if err != nil {
		t.Fatalf("ReadDir %s: %v", qatesSkills, err)
	}
	if len(entries) == 0 {
		t.Error("no skills injected into ~/.claude/skills/qates/")
	}

	// System prompt should contain the QATES marker and imperative orchestrator.
	promptPath := filepath.Join(home, ".claude", "CLAUDE.md")
	data, err := os.ReadFile(promptPath)
	if err != nil {
		t.Fatalf("read CLAUDE.md: %v", err)
	}
	if !strings.Contains(string(data), "<!-- qates:system-prompt -->") {
		t.Error("CLAUDE.md missing QATES system prompt marker")
	}
}

func TestRunInstall_Acceleration_InjectsMoreSkillsThanFoundation(t *testing.T) {
	// Foundation and Acceleration install into the same home sequentially;
	// the second install must REPLACE, not merge — state should reflect the
	// latest preset only.
	home := withFakeClaudeHome(t)
	resetInstallFlags()

	flagPreset = "foundation"
	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("foundation install: %v", err)
	}
	foundationState, _ := state.Read()
	foundationSkills := len(foundationState.ActiveSkills)

	flagPreset = "acceleration"
	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("acceleration install: %v", err)
	}
	accelState, _ := state.Read()

	if accelState.Preset != "acceleration" {
		t.Errorf("Preset = %q, want acceleration after second install", accelState.Preset)
	}
	if len(accelState.ActiveSkills) <= foundationSkills {
		t.Errorf("Acceleration skills (%d) should be > Foundation skills (%d)",
			len(accelState.ActiveSkills), foundationSkills)
	}

	// Sanity: skills dir reflects the preset change.
	qatesSkills := filepath.Join(home, ".claude", "skills", "qates")
	entries, _ := os.ReadDir(qatesSkills)
	if len(entries) <= foundationSkills {
		t.Errorf("skills on disk (%d) should exceed foundation (%d) after acceleration install",
			len(entries), foundationSkills)
	}
}

func TestRunInstall_UnsupportedAgent_ReturnsError(t *testing.T) {
	withFakeClaudeHome(t)
	resetInstallFlags()

	flagAgent = "nonexistent-agent-9000"
	err := runInstall(installCmd, nil)
	if err == nil {
		t.Fatal("runInstall with unsupported agent: err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "unsupported agent") {
		t.Errorf("error = %v, want mention of 'unsupported agent'", err)
	}
}

func TestRunInstall_AgentNotOnSystem_ReturnsError(t *testing.T) {
	// Isolate HOME but do NOT create ~/.claude/. Detect() should return false.
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	resetInstallFlags()

	err := runInstall(installCmd, nil)
	if err == nil {
		t.Fatal("runInstall without ~/.claude/: err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "not found on system") {
		t.Errorf("error = %v, want mention of 'not found on system'", err)
	}
}

func TestRunInstall_Acceleration_CreatesMemoryStore(t *testing.T) {
	// Pin the 3-layer memory design: install at Acceleration+ must either
	// accept a working backend OR abort. With no engram but a writable
	// tempdir, the file backend is available, so install succeeds AND the
	// ~/.qates/memory/ directory is materialized for agents to write to.
	home := withFakeClaudeHome(t)
	resetInstallFlags()
	flagPreset = "acceleration"

	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("runInstall acceleration: %v", err)
	}

	memDir := filepath.Join(home, ".qates", "memory")
	info, err := os.Stat(memDir)
	if err != nil {
		t.Fatalf("memory store not created: %v", err)
	}
	if !info.IsDir() {
		t.Errorf("memory path should be a directory, got mode=%v", info.Mode())
	}
}

func TestRunInstall_SkipMemoryGate_FlagPresent(t *testing.T) {
	// The escape hatch must exist for CI pipelines that build a prebuilt
	// image with qates pre-installed but no engram and no writable home.
	// Verify the flag at least parses and does not break the happy path.
	withFakeClaudeHome(t)
	resetInstallFlags()
	flagPreset = "acceleration"
	flagSkipMemoryGate = true

	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("runInstall with --skip-memory-gate: %v", err)
	}
}

func TestRunInstall_PrintsMemoryBackendLine(t *testing.T) {
	// The install command must tell the user which memory backend is active.
	// Before this line existed, installs produced zero output about memory
	// and users had no signal that persistence was wired up. On a clean home
	// with no engram, the file backend is what gets reported.
	withFakeClaudeHome(t)
	resetInstallFlags()

	out := captureStdout(t, func() {
		if err := runInstall(installCmd, nil); err != nil {
			t.Fatalf("runInstall: %v", err)
		}
	})

	if !strings.Contains(out, "Memory:") {
		t.Errorf("install output missing 'Memory:' line.\nfull output:\n%s", out)
	}
	if !strings.Contains(out, "file store") {
		t.Errorf("expected file backend to be reported on a clean home, got:\n%s", out)
	}
}

func TestRunInstall_StatePersistsWorkflows(t *testing.T) {
	// Regression-pin: at one point install left ActiveWorkflows nil, which
	// made `qates doctor` report "Workflows: 0 active" even for
	// optimization. This test pins the fix.
	withFakeClaudeHome(t)
	resetInstallFlags()

	flagPreset = "optimization"
	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("runInstall: %v", err)
	}

	st, err := state.Read()
	if err != nil {
		t.Fatalf("state.Read: %v", err)
	}
	if len(st.ActiveWorkflows) == 0 {
		t.Error("state.ActiveWorkflows is empty for optimization preset — doctor will misreport")
	}
}
