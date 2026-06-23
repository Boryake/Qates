package guards

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The Bash guard has two independent surfaces worth pinning down:
//
//  1. Command classification — if this is wrong, either every Bash
//     call floods the log (false positive) or real test runs slip by
//     unaudited (false negative). Both erode trust in the log file.
//
//  2. Decision path — delegated vs. not-delegated vs. bypass → what
//     ends up in the log. The guard NEVER blocks, so the only
//     observable side-effect is the log content.

func TestIsTestExecutionCommand_Positive(t *testing.T) {
	// Every command an agent or human is plausibly going to run to
	// trigger a test suite. If any of these is missed, the audit log
	// has a hole the size of the project's test runner.
	cases := []string{
		"npm test",
		"npm run test",
		"npm t",
		"yarn test",
		"pnpm test",
		"pnpm run test",
		"npx jest",
		"npx vitest",
		"npx mocha",
		"npx playwright test",
		"npx cypress run",
		"npx cypress open",
		"jest --coverage",
		"vitest run",
		"playwright test --project=chromium",
		"cypress run --spec cypress/e2e/login.cy.ts",
		"go test ./...",
		"go test -run TestFoo ./pkg",
		"pytest",
		"pytest -k test_login",
		"python -m pytest",
		"python -m unittest",
		// Env-prefixed invocations — agents love these.
		"CI=1 npm test",
		// Pipes / chains — also common.
		"go test ./... | tee out.log",
	}
	for _, cmd := range cases {
		t.Run(cmd, func(t *testing.T) {
			if !isTestExecutionCommand(cmd) {
				t.Fatalf("expected %q to classify as a test command", cmd)
			}
		})
	}
}

func TestIsTestExecutionCommand_Negative(t *testing.T) {
	// The false-positive side matters just as much — if we mark
	// ordinary builds as "test runs" the audit log becomes noise and
	// the user stops reading it.
	cases := []string{
		"",
		"ls",
		"npm install",
		"npm run build",
		"yarn build",
		"go build ./...",
		"go vet ./...",
		"python script.py",
		"cat README.md",
		"grep TODO .",
		"docker build .",
		// Substrings that should NOT match (no word boundary).
		"gotestsum", // not `go test`
		// NOTE: we accept a small false-positive rate on echo'd strings
		// containing test-runner names — shell-aware parsing isn't worth
		// the complexity, and an audit entry for `echo 'running jest'`
		// is harmless compared to the false negatives we'd introduce.
	}
	for _, cmd := range cases {
		t.Run(cmd, func(t *testing.T) {
			if isTestExecutionCommand(cmd) {
				t.Fatalf("did NOT expect %q to classify as a test command", cmd)
			}
		})
	}
}

func TestBashTestExecutionGuard_NonBashIsAllowedSilently(t *testing.T) {
	// The guard subscribes to Bash only. A spurious Write invocation
	// must never log or fail — that would double-log against
	// QADelegationGuard and confuse the audit trail.
	logPath := redirectViolationsLog(t)
	in := HookInput{
		ToolName:  "Write",
		ToolInput: map[string]any{"file_path": "src/foo.test.ts"},
	}
	if d := BashTestExecutionGuard(in); d.ExitCode != 0 {
		t.Fatalf("non-Bash must be allowed; got exit=%d", d.ExitCode)
	}
	requireLogIsEmpty(t, logPath)
}

func TestBashTestExecutionGuard_NonTestBashIsAllowedSilently(t *testing.T) {
	logPath := redirectViolationsLog(t)
	in := HookInput{
		ToolName:  "Bash",
		ToolInput: map[string]any{"command": "go build ./..."},
	}
	if d := BashTestExecutionGuard(in); d.ExitCode != 0 {
		t.Fatalf("non-test Bash must be allowed; got exit=%d", d.ExitCode)
	}
	requireLogIsEmpty(t, logPath)
}

func TestBashTestExecutionGuard_TestWithoutDelegationLogs(t *testing.T) {
	// This is the headline case: agent runs tests without any qa-*
	// delegation this turn. We allow (never block Bash) but we must
	// leave a record — that's the whole value of this guard.
	logPath := redirectViolationsLog(t)
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	writeFile(t, transcript, `{"type":"user","message":{"role":"user","content":"run the tests"}}`+"\n")

	in := HookInput{
		ToolName:       "Bash",
		ToolInput:      map[string]any{"command": "go test ./..."},
		TranscriptPath: transcript,
	}
	if d := BashTestExecutionGuard(in); d.ExitCode != 0 {
		t.Fatalf("Bash guard must always allow; got exit=%d", d.ExitCode)
	}

	logLines := readLogLines(t, logPath)
	if len(logLines) != 1 {
		t.Fatalf("expected exactly one audit line, got %d: %v", len(logLines), logLines)
	}
	line := logLines[0]
	if !strings.Contains(line, "bash-test-execution") {
		t.Errorf("log line missing 'bash-test-execution' tag: %s", line)
	}
	if !strings.Contains(line, "no-delegation") {
		t.Errorf("log line missing 'no-delegation' outcome: %s", line)
	}
	if !strings.Contains(line, "go test ./...") {
		t.Errorf("log line missing offending command: %s", line)
	}
}

func TestBashTestExecutionGuard_TestWithDelegationIsSilent(t *testing.T) {
	// Compliant path: qa-* was delegated to. Guard allows and logs
	// nothing — quiet is the reward for following the contract.
	logPath := redirectViolationsLog(t)
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	content := `{"type":"user","message":{"role":"user","content":"run the tests"}}` + "\n" +
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Task","input":{"subagent_type":"qa-automator"}}]}}` + "\n"
	writeFile(t, transcript, content)

	in := HookInput{
		ToolName:       "Bash",
		ToolInput:      map[string]any{"command": "go test ./..."},
		TranscriptPath: transcript,
	}
	if d := BashTestExecutionGuard(in); d.ExitCode != 0 {
		t.Fatalf("Bash guard must always allow; got exit=%d", d.ExitCode)
	}
	requireLogIsEmpty(t, logPath)
}

func TestBashTestExecutionGuard_BypassIsLogged(t *testing.T) {
	// QATES_BYPASS_GUARD=1 skips the delegation check but MUST leave a
	// trail — the whole point of logging bypass events is that the
	// escape hatch is not free.
	logPath := redirectViolationsLog(t)
	t.Setenv(BypassEnv, "1")
	in := HookInput{
		ToolName:  "Bash",
		ToolInput: map[string]any{"command": "npm test"},
	}
	if d := BashTestExecutionGuard(in); d.ExitCode != 0 {
		t.Fatalf("bypass must always allow; got exit=%d", d.ExitCode)
	}
	logLines := readLogLines(t, logPath)
	if len(logLines) != 1 {
		t.Fatalf("expected one audit line for bypass, got %d", len(logLines))
	}
	if !strings.Contains(logLines[0], "bypass") {
		t.Errorf("bypass line missing 'bypass' outcome: %s", logLines[0])
	}
}

func TestFormatViolationLine_PipeEscapedAndFieldCount(t *testing.T) {
	// The pipe-delimited format is parse-stable: a stray '|' in the
	// offending command must NOT split a line into more fields than
	// the producer intended. Guard against that by round-tripping a
	// command that itself contains a pipe.
	now := time.Date(2026, 4, 21, 12, 0, 0, 0, time.UTC)
	line := formatViolationLine(now, violationRecord{
		Kind:    "bash-test-execution",
		Outcome: "no-delegation",
		Tool:    "Bash",
		Detail:  "go test ./... | tee out.log",
		Reason:  "audit",
	})
	fields := strings.Split(strings.TrimRight(line, "\n"), " | ")
	if len(fields) != 6 {
		t.Fatalf("expected 6 fields, got %d from line: %q", len(fields), line)
	}
	if strings.Contains(fields[4], "|") {
		t.Errorf("pipe inside command field was not escaped: %q", fields[4])
	}
	if !strings.Contains(fields[4], "¦") {
		t.Errorf("expected '¦' replacement for pipe, got: %q", fields[4])
	}
	if fields[0] != "2026-04-21T12:00:00Z" {
		t.Errorf("expected UTC RFC3339 timestamp, got: %q", fields[0])
	}
}

// --- helpers ---------------------------------------------------------

// redirectViolationsLog points the guard's audit log at a temp file
// for the duration of the test. Returns the path so the caller can
// inspect the log afterwards.
func redirectViolationsLog(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "violations.log")
	t.Setenv("QATES_VIOLATIONS_LOG", path)
	return path
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readLogLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatalf("read log: %v", err)
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}

func requireLogIsEmpty(t *testing.T, path string) {
	t.Helper()
	if lines := readLogLines(t, path); len(lines) != 0 {
		t.Fatalf("expected empty log, got: %v", lines)
	}
}
