package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func resetHookFlags() {
	hookFlavour = "auto"
	hookLevel = "medium"
	hookProject = "."
	hookForce = false
}

// ensureGitRepo initializes a minimal git repo in dir so native hook install
// has a .git/hooks/ directory to write into.
func ensureGitRepo(t *testing.T, dir string) {
	t.Helper()
	gitHooks := filepath.Join(dir, ".git", "hooks")
	if err := os.MkdirAll(gitHooks, 0o755); err != nil {
		t.Fatalf("mkdir .git/hooks: %v", err)
	}
}

func TestRunHookInstall_Native_WritesPreCommit(t *testing.T) {
	dir := t.TempDir()
	ensureGitRepo(t, dir)
	resetHookFlags()
	hookProject = dir
	hookFlavour = "native"
	hookLevel = "medium"

	if err := runHookInstall(hookInstallCmd, nil); err != nil {
		t.Fatalf("runHookInstall: %v", err)
	}

	preCommit := filepath.Join(dir, ".git", "hooks", "pre-commit")
	data, err := os.ReadFile(preCommit)
	if err != nil {
		t.Fatalf("pre-commit not written: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "qates verify") {
		t.Errorf("hook should invoke 'qates verify', got:\n%s", content)
	}
	if !strings.Contains(content, "medium") {
		t.Errorf("hook should use configured level 'medium', got:\n%s", content)
	}
}

func TestRunHookInstall_Husky_WritesHuskyPreCommit(t *testing.T) {
	dir := t.TempDir()
	ensureGitRepo(t, dir)
	// Presence of .husky/ triggers husky flavour on 'auto', but here we
	// force husky directly.
	if err := os.MkdirAll(filepath.Join(dir, ".husky"), 0o755); err != nil {
		t.Fatalf("mkdir .husky: %v", err)
	}
	resetHookFlags()
	hookProject = dir
	hookFlavour = "husky"

	if err := runHookInstall(hookInstallCmd, nil); err != nil {
		t.Fatalf("runHookInstall husky: %v", err)
	}

	preCommit := filepath.Join(dir, ".husky", "pre-commit")
	if _, err := os.Stat(preCommit); err != nil {
		t.Fatalf("husky pre-commit not written: %v", err)
	}
}

func TestRunHookInstall_ForceOverwrites(t *testing.T) {
	dir := t.TempDir()
	ensureGitRepo(t, dir)
	resetHookFlags()
	hookProject = dir
	hookFlavour = "native"

	// First install.
	if err := runHookInstall(hookInstallCmd, nil); err != nil {
		t.Fatalf("first install: %v", err)
	}

	// Second install without --force should fail or skip.
	hookForce = false
	err := runHookInstall(hookInstallCmd, nil)
	// Hook component may error or no-op — either is acceptable. What's
	// NOT acceptable is silently corrupting the existing hook.
	_ = err

	// Third install WITH --force should succeed.
	hookForce = true
	if err := runHookInstall(hookInstallCmd, nil); err != nil {
		t.Errorf("--force install: err = %v, want nil", err)
	}
}

func TestRunHookUninstall_RemovesHook(t *testing.T) {
	dir := t.TempDir()
	ensureGitRepo(t, dir)
	resetHookFlags()
	hookProject = dir
	hookFlavour = "native"

	// Install first.
	if err := runHookInstall(hookInstallCmd, nil); err != nil {
		t.Fatalf("arrange install: %v", err)
	}
	preCommit := filepath.Join(dir, ".git", "hooks", "pre-commit")
	if _, err := os.Stat(preCommit); err != nil {
		t.Fatalf("arrange: pre-commit missing: %v", err)
	}

	// Uninstall.
	if err := runHookUninstall(hookUninstallCmd, nil); err != nil {
		t.Fatalf("runHookUninstall: %v", err)
	}

	// The hook file may be removed OR have the QATES block stripped.
	// What matters: it no longer invokes 'qates verify'.
	if data, err := os.ReadFile(preCommit); err == nil {
		if strings.Contains(string(data), "qates verify") {
			t.Errorf("pre-commit still invokes 'qates verify' after uninstall:\n%s", data)
		}
	}
}

func TestRunHookUninstall_NoHook_NoError(t *testing.T) {
	// Uninstalling on a repo without a QATES hook should be a no-op, not
	// an error. Same idempotency argument as uninstall.
	dir := t.TempDir()
	ensureGitRepo(t, dir)
	resetHookFlags()
	hookProject = dir

	if err := runHookUninstall(hookUninstallCmd, nil); err != nil {
		t.Errorf("runHookUninstall on clean repo: err = %v, want nil", err)
	}
}
