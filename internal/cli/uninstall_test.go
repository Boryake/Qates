package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/state"
)

func resetUninstallFlags() {
	flagUninstallAgent = "claude-code"
}

func TestRunUninstall_RemovesSkillsPromptAndState(t *testing.T) {
	home := withFakeClaudeHome(t)
	resetInstallFlags()
	resetUninstallFlags()

	// Arrange: install first so there's something to remove.
	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("arrange install: %v", err)
	}
	qatesSkills := filepath.Join(home, ".claude", "skills", "qates")
	if _, err := os.Stat(qatesSkills); err != nil {
		t.Fatalf("arrange: qates skills dir should exist after install, got %v", err)
	}

	// Act.
	if err := runUninstall(uninstallCmd, nil); err != nil {
		t.Fatalf("runUninstall: %v", err)
	}

	// Assert: skills gone.
	if _, err := os.Stat(qatesSkills); !os.IsNotExist(err) {
		t.Errorf("qates skills dir still present after uninstall, err=%v", err)
	}

	// Assert: state file removed. ~/.qates/ itself may survive because the
	// memory dir is preserved by contract — see TestRemove_PreservesMemoryDir
	// in internal/state. What matters is that state.json is gone.
	stateFile := filepath.Join(home, ".qates", "state.json")
	if _, err := os.Stat(stateFile); !os.IsNotExist(err) {
		t.Errorf("state.json still present after uninstall, err=%v", err)
	}

	// Assert: persona section removed from CLAUDE.md (file may still exist
	// but without the QATES markers).
	promptPath := filepath.Join(home, ".claude", "CLAUDE.md")
	if data, err := os.ReadFile(promptPath); err == nil {
		if strings.Contains(string(data), "<!-- qates:system-prompt -->") {
			t.Error("CLAUDE.md still contains QATES system prompt markers after uninstall")
		}
	}
}

func TestRunUninstall_UnsupportedAgent_ReturnsError(t *testing.T) {
	withFakeClaudeHome(t)
	resetUninstallFlags()

	flagUninstallAgent = "totally-fake-agent"
	err := runUninstall(uninstallCmd, nil)
	if err == nil {
		t.Fatal("runUninstall with unsupported agent: err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "unsupported agent") {
		t.Errorf("error = %v, want mention of 'unsupported agent'", err)
	}
}

func TestRunUninstall_Idempotent_NoErrorOnCleanHome(t *testing.T) {
	// Uninstalling on a home that never had QATES installed should not
	// explode. It's a no-op that reports "done" cleanly. Idempotency matters
	// because CI pipelines may re-run uninstall as a cleanup step.
	withFakeClaudeHome(t)
	resetUninstallFlags()

	if err := runUninstall(uninstallCmd, nil); err != nil {
		t.Errorf("runUninstall on clean home: err = %v, want nil (idempotent)", err)
	}

	// Run it twice — still OK.
	if err := runUninstall(uninstallCmd, nil); err != nil {
		t.Errorf("second runUninstall: err = %v, want nil", err)
	}
}

func TestRunUninstall_AfterInstall_StateIsEmpty(t *testing.T) {
	withFakeClaudeHome(t)
	resetInstallFlags()
	resetUninstallFlags()

	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("install: %v", err)
	}
	if err := runUninstall(uninstallCmd, nil); err != nil {
		t.Fatalf("uninstall: %v", err)
	}

	// Reading state after uninstall should return a zero-value State, not
	// an error — Read() returns empty when the file is missing.
	st, err := state.Read()
	if err != nil {
		t.Fatalf("state.Read after uninstall: %v", err)
	}
	if len(st.InstalledAgents) != 0 {
		t.Errorf("InstalledAgents = %v after uninstall, want empty", st.InstalledAgents)
	}
	if st.Preset != "" {
		t.Errorf("Preset = %q after uninstall, want empty", st.Preset)
	}
}
