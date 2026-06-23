package guards

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsTestFilePath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		// Positive — JS/TS conventions
		{"src/foo.test.ts", true},
		{"src/foo.test.tsx", true},
		{"src/foo.spec.js", true},
		{"cypress/e2e/login.cy.ts", true},
		{"cypress/e2e/login.cy.js", true},
		// Positive — Go
		{"internal/foo/bar_test.go", true},
		// Positive — Python
		{"tests/test_login.py", true},
		{"tests/login_test.py", true},
		// Positive — directory-based
		{"__tests__/foo.js", true},
		{"src/__tests__/bar.ts", true},
		{"e2e/login.ts", true},
		{"playwright/login.spec.ts", true},
		// Positive — Windows paths (raw backslashes; normalised internally)
		{`C:\proj\cypress\e2e\login.cy.ts`, true},
		{`C:\proj\internal\foo\bar_test.go`, true},
		// Negative — non-test files
		{"src/foo.ts", false},
		{"internal/foo/bar.go", false},
		{"README.md", false},
		{"src/foo.test-helper.ts", false},
		{"", false},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			if got := IsTestFilePath(tc.path); got != tc.want {
				t.Errorf("IsTestFilePath(%q) = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}

func TestQADelegationGuard_NonWriteToolIsAlwaysAllowed(t *testing.T) {
	// Bash, Read, Grep, etc. are out of scope — this guard only
	// handles Write/Edit. The Bash-specific guard is a separate
	// component (Sprint 2 in the plan).
	in := HookInput{
		ToolName:  "Bash",
		ToolInput: map[string]any{"command": "go test ./..."},
	}
	if d := QADelegationGuard(in); d.ExitCode != 0 {
		t.Fatalf("Bash tool must be allowed; got exit=%d msg=%q", d.ExitCode, d.Message)
	}
}

func TestQADelegationGuard_NonTestFileIsAllowed(t *testing.T) {
	in := HookInput{
		ToolName:  "Write",
		ToolInput: map[string]any{"file_path": "src/foo.ts"},
	}
	if d := QADelegationGuard(in); d.ExitCode != 0 {
		t.Fatalf("non-test file must be allowed; got exit=%d msg=%q", d.ExitCode, d.Message)
	}
}

func TestQADelegationGuard_BypassEnvAllows(t *testing.T) {
	t.Setenv(BypassEnv, "1")
	in := HookInput{
		ToolName:  "Write",
		ToolInput: map[string]any{"file_path": "src/foo.test.ts"},
	}
	if d := QADelegationGuard(in); d.ExitCode != 0 {
		t.Fatalf("bypass env must allow; got exit=%d msg=%q", d.ExitCode, d.Message)
	}
}

func TestQADelegationGuard_MissingTranscriptFailsOpen(t *testing.T) {
	// If the transcript file isn't readable for any reason, the guard
	// must allow — blocking productive work because of an IO hiccup
	// is a strictly worse failure mode than missing one violation.
	in := HookInput{
		ToolName:       "Write",
		ToolInput:      map[string]any{"file_path": "src/foo.test.ts"},
		TranscriptPath: "/definitely/does/not/exist.jsonl",
	}
	if d := QADelegationGuard(in); d.ExitCode != 0 {
		t.Fatalf("missing transcript must fail open; got exit=%d msg=%q", d.ExitCode, d.Message)
	}
}

func TestQADelegationGuard_TestFileWithoutDelegationBlocks(t *testing.T) {
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	// User turn only — no Task/Agent call to qa-*. This is the
	// exact failure mode the gate exists to catch.
	content := `{"type":"user","message":{"role":"user","content":"write tests"}}` + "\n"
	if err := os.WriteFile(transcript, []byte(content), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	in := HookInput{
		ToolName:       "Write",
		ToolInput:      map[string]any{"file_path": "src/foo.test.ts"},
		TranscriptPath: transcript,
	}
	d := QADelegationGuard(in)
	if d.ExitCode != 2 {
		t.Fatalf("expected block (exit 2), got exit=%d", d.ExitCode)
	}
	if !strings.Contains(d.Message, "qa-automator") {
		t.Fatalf("block message should mention qa-automator hint; got: %s", d.Message)
	}
	if !strings.Contains(d.Message, BypassEnv) {
		t.Fatalf("block message should mention the bypass env var; got: %s", d.Message)
	}
}

func TestQADelegationGuard_TestFileWithDelegationAllows(t *testing.T) {
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	content := `{"type":"user","message":{"role":"user","content":"write tests"}}` + "\n" +
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Task","input":{"subagent_type":"qa-automator"}}]}}` + "\n"
	if err := os.WriteFile(transcript, []byte(content), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	in := HookInput{
		ToolName:       "Write",
		ToolInput:      map[string]any{"file_path": "src/foo.test.ts"},
		TranscriptPath: transcript,
	}
	if d := QADelegationGuard(in); d.ExitCode != 0 {
		t.Fatalf("delegation present must allow; got exit=%d msg=%q", d.ExitCode, d.Message)
	}
}

// TestQADelegationGuard_MaintenancePragmaAllowsEdit pins the file-level
// opt-out added 2026-04-27. Without the pragma, an Edit to a test file
// without delegation is blocked â€” that's the headline contract. With
// the pragma in the file header, the same Edit is allowed. This is
// the only path that lets in-session agents do legitimate maintenance
// (count updates, fixture refreshes) without restarting the session
// to set QATES_BYPASS_GUARD=1.
func TestQADelegationGuard_MaintenancePragmaAllowsEdit(t *testing.T) {
	dir := t.TempDir()
	testFile := filepath.Join(dir, "presets_test.go")
	body := "// qates: maintenance-window\n// auto-updated count assertions\npackage skills\n\nfunc TestX(t *testing.T) {}\n"
	if err := os.WriteFile(testFile, []byte(body), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	in := HookInput{
		HookEventName: "PreToolUse",
		ToolName:      "Edit",
		ToolInput: map[string]any{
			"file_path":  testFile,
			"old_string": "len(got) != 36",
			"new_string": "len(got) != 38",
		},
		TranscriptPath: "",
	}
	d := QADelegationGuard(in)
	if d.ExitCode != 0 {
		t.Errorf("Edit on file with maintenance-window pragma was blocked, want allowed (exit=%d, msg=%q)",
			d.ExitCode, d.Message)
	}
}

// TestQADelegationGuard_MaintenancePragmaDoesNotApplyToWrite pins the
// asymmetry: pragma honours Edit on EXISTING files only. Write creates
// new files (the path may or may not exist) and creating a new test
// without delegation is exactly the failure mode this guard exists to
// prevent. A pragma sitting in some existing file does not unlock the
// path for new test creation elsewhere.
func TestQADelegationGuard_MaintenancePragmaDoesNotApplyToWrite(t *testing.T) {
	dir := t.TempDir()
	testFile := filepath.Join(dir, "new_test.go")
	body := "// qates: maintenance-window\npackage x\n"
	if err := os.WriteFile(testFile, []byte(body), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	in := HookInput{
		HookEventName: "PreToolUse",
		ToolName:      "Write",
		ToolInput: map[string]any{
			"file_path": testFile,
			"content":   "package x\n\nfunc TestNewThing(t *testing.T) {}\n",
		},
		TranscriptPath: "",
	}
	d := QADelegationGuard(in)
	if d.ExitCode == 0 {
		t.Errorf("Write to a test file with maintenance-window pragma was allowed, want blocked (Write must always require delegation)")
	}
}

// TestFileHasMaintenancePragma_AbsentByDefault is the negative-case
// foundation for the pragma: missing files, empty files, files without
// the marker â€” all must return false. If absence ever becomes "true",
// the gate is silently disarmed for everything that came up missing
// (e.g. a path the agent invented and was about to Write).
func TestFileHasMaintenancePragma_AbsentByDefault(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		if fileHasMaintenancePragma(filepath.Join(t.TempDir(), "no-such-file.go")) {
			t.Error("missing file reports pragma true")
		}
	})
	t.Run("empty file", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "empty.go")
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if fileHasMaintenancePragma(p) {
			t.Error("empty file reports pragma true")
		}
	})
	t.Run("file without pragma", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "regular.go")
		if err := os.WriteFile(p, []byte("package x\nfunc Foo() {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if fileHasMaintenancePragma(p) {
			t.Error("file without marker reports pragma true")
		}
	})
}

// TestFileHasMaintenancePragma_LineCommentStyle pins that both `//` and
// `#` styles are recognised â€” the same pragma must work for Go/JS/TS
// (`//`) and Python (`#`).
func TestFileHasMaintenancePragma_LineCommentStyle(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"go-style", "// qates: maintenance-window\npackage x\n"},
		{"python-style", "# qates: maintenance-window\nimport pytest\n"},
		{"after-some-context", "package x\n\n// qates: maintenance-window\n// updated by hand for count assertions\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "f"+c.name+".x")
			if err := os.WriteFile(p, []byte(c.body), 0o644); err != nil {
				t.Fatal(err)
			}
			if !fileHasMaintenancePragma(p) {
				t.Errorf("expected pragma to be detected in %s body, got false", c.name)
			}
		})
	}
}
