package guards

import (
	"path/filepath"
	"strings"
	"testing"
)

// The Stop audit exists to catch what the PreToolUse gate cannot:
// bypass uses, drift, and classifier misses. These tests pin the three
// cases so a regression in the audit scanner is caught before it hides
// a real violation.

func TestStopAuditGuard_NonStopEventIsNoop(t *testing.T) {
	// Defensive: if someone wires this guard to the wrong event, do
	// nothing. A silent no-op is better than logging false audits for
	// every Write.
	logPath := redirectViolationsLog(t)
	in := HookInput{HookEventName: "PreToolUse"}
	if d := StopAuditGuard(in); d.ExitCode != 0 {
		t.Fatalf("non-Stop event must be no-op; got exit=%d", d.ExitCode)
	}
	requireLogIsEmpty(t, logPath)
}

func TestStopAuditGuard_DelegatedTurnIsSilent(t *testing.T) {
	// Compliant turn — delegation happened. Audit produces no log
	// entry even if Write/Edit to test files appears later in the turn
	// (that's what a compliant qa-automator run LOOKS like in the
	// transcript).
	logPath := redirectViolationsLog(t)
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	writeFile(t, transcript, strings.Join([]string{
		`{"type":"user","message":{"role":"user","content":"write tests"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Task","input":{"subagent_type":"qa-automator"}}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Write","input":{"file_path":"src/foo.test.ts"}}]}}`,
		"",
	}, "\n"))

	in := HookInput{
		HookEventName:  "Stop",
		TranscriptPath: transcript,
	}
	if d := StopAuditGuard(in); d.ExitCode != 0 {
		t.Fatalf("Stop audit must never block; got exit=%d", d.ExitCode)
	}
	requireLogIsEmpty(t, logPath)
}

func TestStopAuditGuard_NonDelegatedTestWriteIsLogged(t *testing.T) {
	// The headline case: user asked, agent wrote a test file
	// directly without delegating. This is exactly the bypass /
	// drift / classifier-miss scenario the audit exists to catch.
	logPath := redirectViolationsLog(t)
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	writeFile(t, transcript, strings.Join([]string{
		`{"type":"user","message":{"role":"user","content":"write tests"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Write","input":{"file_path":"src/foo.test.ts"}}]}}`,
		"",
	}, "\n"))

	in := HookInput{
		HookEventName:  "Stop",
		TranscriptPath: transcript,
	}
	if d := StopAuditGuard(in); d.ExitCode != 0 {
		t.Fatalf("Stop audit must never block; got exit=%d", d.ExitCode)
	}
	lines := readLogLines(t, logPath)
	if len(lines) != 1 {
		t.Fatalf("expected 1 audit line, got %d: %v", len(lines), lines)
	}
	line := lines[0]
	if !strings.Contains(line, "stop-audit") {
		t.Errorf("audit line missing 'stop-audit' kind: %s", line)
	}
	if !strings.Contains(line, "no-delegation") {
		t.Errorf("audit line missing 'no-delegation' outcome: %s", line)
	}
	if !strings.Contains(line, "src/foo.test.ts") {
		t.Errorf("audit line missing offending file path: %s", line)
	}
	if !strings.Contains(line, "Write") {
		t.Errorf("audit line missing tool name: %s", line)
	}
}

func TestStopAuditGuard_NonTestFileWriteIsSilent(t *testing.T) {
	// A Write to src/foo.ts without delegation is NOT in scope of the
	// audit — we only care about test-file writes slipping through.
	// Logging every non-test write would flood the file.
	logPath := redirectViolationsLog(t)
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	writeFile(t, transcript, strings.Join([]string{
		`{"type":"user","message":{"role":"user","content":"refactor this"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Write","input":{"file_path":"src/foo.ts"}}]}}`,
		"",
	}, "\n"))

	in := HookInput{
		HookEventName:  "Stop",
		TranscriptPath: transcript,
	}
	StopAuditGuard(in)
	requireLogIsEmpty(t, logPath)
}

func TestStopAuditGuard_MultipleTestWritesInOneTurnLogEach(t *testing.T) {
	// If the agent blasts through three test files in one turn without
	// delegating, we want three audit lines — one per file — so the
	// user sees the full scope, not just the first offender.
	logPath := redirectViolationsLog(t)
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	writeFile(t, transcript, strings.Join([]string{
		`{"type":"user","message":{"role":"user","content":"write tests"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Write","input":{"file_path":"src/a.test.ts"}}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Edit","input":{"file_path":"src/b.test.ts"}}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Write","input":{"file_path":"internal/foo_test.go"}}]}}`,
		"",
	}, "\n"))

	in := HookInput{
		HookEventName:  "Stop",
		TranscriptPath: transcript,
	}
	StopAuditGuard(in)
	lines := readLogLines(t, logPath)
	if len(lines) != 3 {
		t.Fatalf("expected 3 audit lines, got %d: %v", len(lines), lines)
	}
}

func TestStopAuditGuard_PreviousTurnIsNotAudited(t *testing.T) {
	// The audit window is the *current* turn only — otherwise a
	// delegation-compliant session that once wrote a test without
	// delegation would keep firing audits forever.
	logPath := redirectViolationsLog(t)
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	writeFile(t, transcript, strings.Join([]string{
		// Past turn: non-compliant write
		`{"type":"user","message":{"role":"user","content":"earlier"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Write","input":{"file_path":"src/old.test.ts"}}]}}`,
		// Current turn: compliant, delegated
		`{"type":"user","message":{"role":"user","content":"now please write more tests"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Task","input":{"subagent_type":"qa-automator"}}]}}`,
		"",
	}, "\n"))

	in := HookInput{
		HookEventName:  "Stop",
		TranscriptPath: transcript,
	}
	StopAuditGuard(in)
	requireLogIsEmpty(t, logPath)
}

// TestStopAuditGuard_InlineTestCodeWithoutDelegationIsLogged is the
// regression test for the screenshot-evidence bug fixed 2026-04-27.
// The agent wrote a Playwright spec inline in a fenced block and
// finished the turn without ever calling Write/Edit/Task. Pre-fix the
// Stop audit saw zero TestFileWrites and concluded "compliant turn,
// silence". Post-fix the audit must surface the inline code as a
// "no-delegation-inline" outcome so the violation log captures it.
func TestStopAuditGuard_InlineTestCodeWithoutDelegationIsLogged(t *testing.T) {
	logPath := redirectViolationsLog(t)
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	// Assistant writes a Playwright spec inline as fenced code, never
	// touches a tool.
	writeFile(t, transcript, strings.Join([]string{
		`{"type":"user","message":{"role":"user","content":"Generá un test e2e con Playwright para login"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[` +
			`{"type":"text","text":"Acá tenés:\n\n` +
			"```ts\\nimport { test, expect } from '@playwright/test';\\n\\n" +
			"test('login', async ({ page }) => {\\n" +
			"  await page.goto('/login');\\n" +
			"  await page.fill('#email', 'a@b.com');\\n" +
			"  await page.click('button');\\n" +
			"  await expect(page).toHaveURL(/dashboard/);\\n" +
			"});\\n```\"}" +
			`]}}`,
		"",
	}, "\n"))

	in := HookInput{
		HookEventName:  "Stop",
		TranscriptPath: transcript,
	}
	if d := StopAuditGuard(in); d.ExitCode != 0 {
		t.Fatalf("Stop audit must never block; got exit=%d", d.ExitCode)
	}
	lines := readLogLines(t, logPath)
	if len(lines) != 1 {
		t.Fatalf("expected 1 audit line, got %d: %v", len(lines), lines)
	}
	line := lines[0]
	if !strings.Contains(line, "no-delegation-inline") {
		t.Errorf("audit line missing 'no-delegation-inline' outcome: %s", line)
	}
	if !strings.Contains(line, "playwright") {
		t.Errorf("audit line missing 'playwright' framework attribution: %s", line)
	}
	if !strings.Contains(line, "InlineCode") {
		t.Errorf("audit line missing 'InlineCode' tool marker: %s", line)
	}
}

func TestStopAuditGuard_MissingTranscriptIsSilentNoop(t *testing.T) {
	// A missing transcript (can happen on session bootstrap) must not
	// crash or produce noise. Fail-silent is a hard requirement here.
	logPath := redirectViolationsLog(t)
	in := HookInput{
		HookEventName:  "Stop",
		TranscriptPath: "/definitely/does/not/exist.jsonl",
	}
	if d := StopAuditGuard(in); d.ExitCode != 0 {
		t.Fatalf("missing transcript must be silent no-op; got exit=%d", d.ExitCode)
	}
	requireLogIsEmpty(t, logPath)
}
