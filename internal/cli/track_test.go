package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/components/usage"
)

// runTrackWith pipes the given stdin through the track subcommand for
// hookEvent and returns captured stdout. Mirrors how Claude Code drives
// the hook: JSON on stdin, exit code is all that matters.
func runTrackWith(t *testing.T, hookEvent string, stdin string) string {
	t.Helper()
	var out bytes.Buffer
	trackCmd.SetIn(strings.NewReader(stdin))
	trackCmd.SetOut(&out)
	trackCmd.SetErr(&out)
	t.Cleanup(func() {
		trackCmd.SetIn(nil)
		trackCmd.SetOut(nil)
		trackCmd.SetErr(nil)
	})
	if err := runTrack(trackCmd, hookEvent); err != nil {
		t.Fatalf("runTrack(%s) error = %v, want nil (track must always succeed)", hookEvent, err)
	}
	return out.String()
}

func TestRunTrack_QADelegationWritesEvent(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "usage.jsonl")
	t.Setenv(usage.LogEnv, logPath)

	stdout := runTrackWith(t, "PreToolUse", `{
		"session_id": "s1",
		"cwd": "/work/demo",
		"hook_event_name": "PreToolUse",
		"tool_name": "Task",
		"tool_input": {"subagent_type": "qa-automator"},
		"tool_use_id": "toolu_777"
	}`)

	if stdout != "" {
		t.Errorf("track wrote to stdout: %q (must stay silent)", stdout)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("usage log not written: %v", err)
	}
	line := strings.TrimSpace(string(data))
	for _, want := range []string{`"v":1`, `"event":"tool_start"`, `"tool_use_id":"toolu_777"`, `"agent":"qa-automator"`, `"project":"demo"`} {
		if !strings.Contains(line, want) {
			t.Errorf("event line missing %s: %s", want, line)
		}
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(logPath)
		if info.Mode().Perm() != 0o600 {
			t.Errorf("usage log mode = %v, want 0600", info.Mode().Perm())
		}
	}
}

func TestRunTrack_JunkInput_SilentNoFile(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "usage.jsonl")
	t.Setenv(usage.LogEnv, logPath)

	for _, junk := range []string{"", "not json at all", `{"tool_name":"Read"}`, `[1,2]`} {
		stdout := runTrackWith(t, "PostToolUse", junk)
		if stdout != "" {
			t.Errorf("junk %q produced output: %q", junk, stdout)
		}
	}
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Errorf("junk input created a usage log (stat err = %v)", err)
	}
}

// TestUsageTracking_InstallSyncUninstallLifecycle pins the CRITICAL
// CONTRACT from sync.go: every injection install does, sync must also
// do — now including the opt-in tracking hooks. It also pins the
// disable path (re-install without the flag removes the hooks) and the
// uninstall path.
func TestUsageTracking_InstallSyncUninstallLifecycle(t *testing.T) {
	home := withFakeClaudeHome(t)
	resetInstallFlags()
	flagUsageTracking = true

	settingsPath := filepath.Join(home, ".claude", "settings.json")

	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("install with --usage-tracking: %v", err)
	}
	assertSettingsContains(t, settingsPath, "qates track pre-tool-use", true)
	assertSettingsContains(t, settingsPath, "qates track post-tool-use", true)

	// Hand-edit: user deletes the hooks. Sync must restore them because
	// state.json says tracking is enabled.
	if err := os.WriteFile(settingsPath, []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("clobber settings: %v", err)
	}
	if err := runSync(syncCmd, nil); err != nil {
		t.Fatalf("sync: %v", err)
	}
	assertSettingsContains(t, settingsPath, "qates track pre-tool-use", true)
	assertSettingsContains(t, settingsPath, "qates track post-tool-use", true)

	// Re-install WITHOUT the flag → tracking disabled and hooks removed.
	resetInstallFlags()
	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("re-install without --usage-tracking: %v", err)
	}
	assertSettingsContains(t, settingsPath, "qates track", false)

	// Enable again, then uninstall must strip the hooks too.
	flagUsageTracking = true
	if err := runInstall(installCmd, nil); err != nil {
		t.Fatalf("install with --usage-tracking (round 2): %v", err)
	}
	assertSettingsContains(t, settingsPath, "qates track", true)
	if err := runUninstall(uninstallCmd, nil); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	assertSettingsContains(t, settingsPath, "qates track", false)
}

func assertSettingsContains(t *testing.T, path, needle string, want bool) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) && !want {
			return
		}
		t.Fatalf("read settings.json: %v", err)
	}
	got := strings.Contains(string(data), needle)
	if got != want {
		t.Errorf("settings.json contains(%q) = %v, want %v\n--- settings ---\n%s", needle, got, want, data)
	}
}

func TestRunTrackStatus_ShowsTransparencyReport(t *testing.T) {
	withFakeClaudeHome(t)
	logPath := filepath.Join(t.TempDir(), "usage.jsonl")
	t.Setenv(usage.LogEnv, logPath)

	var out bytes.Buffer
	trackStatusCmd.SetOut(&out)
	t.Cleanup(func() { trackStatusCmd.SetOut(nil) })

	if err := runTrackStatus(trackStatusCmd, nil); err != nil {
		t.Fatalf("runTrackStatus: %v", err)
	}
	got := out.String()
	for _, want := range []string{
		"Usage tracking: disabled",
		logPath,
		"Events stored:  0",
		"What IS collected",
		"What is NOT collected",
		"file paths or file contents",
		"command strings",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("status output missing %q\n--- got ---\n%s", want, got)
		}
	}
}
