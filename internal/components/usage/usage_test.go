package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var fixedNow = time.Date(2026, 6, 10, 15, 4, 5, 0, time.UTC)

func TestCaptureFromHook_PreToolUse_QADelegation(t *testing.T) {
	raw := []byte(`{
		"session_id": "sess-1",
		"cwd": "/Users/dev/Documents/GitHub/My App",
		"hook_event_name": "PreToolUse",
		"tool_name": "Task",
		"tool_input": {"subagent_type": "qa-automator", "prompt": "secret prompt"},
		"tool_use_id": "toolu_01ABC"
	}`)
	events := CaptureFromHook("PreToolUse", raw, fixedNow)
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	ev := events[0]
	if ev.V != 1 || ev.Event != "tool_start" || ev.ToolUseID != "toolu_01ABC" ||
		ev.Agent != "qa-automator" || ev.Session != "sess-1" || ev.Project != "my-app" {
		t.Errorf("unexpected event: %+v", ev)
	}
	if ev.TS != "2026-06-10T15:04:05Z" {
		t.Errorf("TS = %q, want fixed RFC3339", ev.TS)
	}
	// Privacy: the prompt must never leak into the serialized event.
	line, _ := json.Marshal(ev)
	if contains(line, "secret prompt") {
		t.Error("event leaked the delegation prompt")
	}
}

func TestCaptureFromHook_PreToolUse_AgentToolNameAccepted(t *testing.T) {
	raw := []byte(`{"hook_event_name":"PreToolUse","tool_name":"Agent","tool_input":{"subagent_type":"qa-analyst"},"tool_use_id":"t1"}`)
	events := CaptureFromHook("PreToolUse", raw, fixedNow)
	if len(events) != 1 || events[0].Agent != "qa-analyst" {
		t.Fatalf("Agent tool name not accepted: %+v", events)
	}
}

func TestCaptureFromHook_PreToolUse_NonQASubagentIgnored(t *testing.T) {
	raw := []byte(`{"hook_event_name":"PreToolUse","tool_name":"Task","tool_input":{"subagent_type":"Explore"},"tool_use_id":"t1"}`)
	if events := CaptureFromHook("PreToolUse", raw, fixedNow); len(events) != 0 {
		t.Fatalf("non-qa subagent recorded: %+v", events)
	}
}

func TestCaptureFromHook_PostToolUse_QADelegationEnd(t *testing.T) {
	raw := []byte(`{
		"hook_event_name": "PostToolUse",
		"tool_name": "Task",
		"tool_input": {"subagent_type": "qa-automator"},
		"tool_response": {"status": "completed", "totalDurationMs": 48211},
		"tool_use_id": "toolu_01ABC",
		"cwd": "/work/qates"
	}`)
	events := CaptureFromHook("PostToolUse", raw, fixedNow)
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	if events[0].Event != "tool_end" || events[0].ToolUseID != "toolu_01ABC" || events[0].Agent != "qa-automator" {
		t.Errorf("unexpected event: %+v", events[0])
	}
}

func TestCaptureFromHook_PostToolUse_TestFileArtifact(t *testing.T) {
	raw := []byte(`{
		"hook_event_name": "PostToolUse",
		"tool_name": "Write",
		"tool_input": {"file_path": "/repo/e2e/login.spec.ts", "content": "secret content"},
		"tool_response": {"filePath": "/repo/e2e/login.spec.ts", "success": true},
		"tool_use_id": "toolu_02",
		"cwd": "/repo",
		"agent_type": "qa-automator"
	}`)
	events := CaptureFromHook("PostToolUse", raw, fixedNow)
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	ev := events[0]
	if ev.Event != "artifact" || ev.Kind != "test_file" || ev.Ext != ".spec.ts" || ev.Agent != "qa-automator" {
		t.Errorf("unexpected artifact event: %+v", ev)
	}
	line, _ := json.Marshal(ev)
	if contains(line, "login") || contains(line, "/repo") || contains(line, "secret content") {
		t.Errorf("artifact event leaked path or content: %s", line)
	}
}

func TestCaptureFromHook_PostToolUse_NonTestWriteIgnored(t *testing.T) {
	raw := []byte(`{"hook_event_name":"PostToolUse","tool_name":"Write","tool_input":{"file_path":"/repo/main.go"}}`)
	if events := CaptureFromHook("PostToolUse", raw, fixedNow); len(events) != 0 {
		t.Fatalf("non-test write recorded: %+v", events)
	}
}

func TestCaptureFromHook_PostToolUse_TestRun(t *testing.T) {
	raw := []byte(`{
		"hook_event_name": "PostToolUse",
		"tool_name": "Bash",
		"tool_input": {"command": "npx playwright test e2e/secret-dir --reporter=dot"},
		"tool_response": {"stdout": "12 passed", "stderr": "", "interrupted": false, "isImage": false},
		"cwd": "/repo"
	}`)
	events := CaptureFromHook("PostToolUse", raw, fixedNow)
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	ev := events[0]
	if ev.Event != "test_run" || ev.Runner != "playwright" {
		t.Errorf("unexpected test_run event: %+v", ev)
	}
	if ev.Success != nil {
		t.Errorf("Success should be omitted (not determinable from Bash tool_response), got %v", *ev.Success)
	}
	line, _ := json.Marshal(ev)
	if contains(line, "secret-dir") || contains(line, "reporter") {
		t.Errorf("test_run event leaked the command string: %s", line)
	}
}

func TestCaptureFromHook_PostToolUse_NonTestBashIgnored(t *testing.T) {
	raw := []byte(`{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"git status"}}`)
	if events := CaptureFromHook("PostToolUse", raw, fixedNow); len(events) != 0 {
		t.Fatalf("non-test bash recorded: %+v", events)
	}
}

func TestCaptureFromHook_JunkInput(t *testing.T) {
	for name, raw := range map[string][]byte{
		"empty":        nil,
		"not json":     []byte("hello"),
		"json array":   []byte(`[1,2,3]`),
		"empty object": []byte(`{}`),
	} {
		if events := CaptureFromHook("PostToolUse", raw, fixedNow); len(events) != 0 {
			t.Errorf("%s: recorded events from junk: %+v", name, events)
		}
	}
}

func TestCaptureFromHook_EventNameMismatchIgnored(t *testing.T) {
	// A PostToolUse payload piped into the pre-tool-use subcommand must
	// not fabricate a tool_start.
	raw := []byte(`{"hook_event_name":"PostToolUse","tool_name":"Task","tool_input":{"subagent_type":"qa-ops"},"tool_use_id":"t9"}`)
	if events := CaptureFromHook("PreToolUse", raw, fixedNow); len(events) != 0 {
		t.Fatalf("mismatched event recorded: %+v", events)
	}
}

func TestAppend_CreatesFileWith0600AndAppends(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "nested", "usage.jsonl")
	t.Setenv(LogEnv, logPath)

	Append([]Event{{V: 1, TS: "2026-06-10T00:00:00Z", Event: "tool_start", ToolUseID: "a"}})
	Append([]Event{{V: 1, TS: "2026-06-10T00:01:00Z", Event: "tool_end", ToolUseID: "a"}})

	info, err := os.Stat(logPath)
	if err != nil {
		t.Fatalf("usage log not created: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %v, want 0600", info.Mode().Perm())
	}
	if got := CountEvents(); got != 2 {
		t.Errorf("CountEvents = %d, want 2", got)
	}
}

func TestAppend_EmptyWritesNothing(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "usage.jsonl")
	t.Setenv(LogEnv, logPath)

	Append(nil)
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Errorf("Append(nil) created a file (stat err = %v)", err)
	}
}

func TestProjectSlug(t *testing.T) {
	cases := map[string]string{
		"/Users/dev/Documents/GitHub/Qates": "qates",
		"/Users/dev/My App":                 "my-app",
		"/work/foo_bar (copy)":              "foo-bar-copy",
		"":                                  "",
	}
	for in, want := range cases {
		if got := ProjectSlug(in); got != want {
			t.Errorf("ProjectSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTestFileExt(t *testing.T) {
	cases := map[string]string{
		"/repo/e2e/login.spec.ts":       ".spec.ts",
		"/repo/src/util.test.js":        ".test.js",
		"/repo/cypress/cart.cy.ts":      ".cy.ts",
		"/repo/internal/foo_test.go":    "_test.go",
		"/repo/tests/test_login.py":     ".py",
		"/repo/playwright/helpers.json": ".json",
	}
	for in, want := range cases {
		if got := testFileExt(in); got != want {
			t.Errorf("testFileExt(%q) = %q, want %q", in, got, want)
		}
	}
}

func contains(b []byte, s string) bool {
	return strings.Contains(string(b), s)
}
