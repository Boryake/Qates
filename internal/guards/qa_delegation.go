package guards

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// BypassEnv is the environment variable that, when set to "1", disables
// the guard and emits a warning instead of blocking. Exposed as a
// constant so tests can reference it without drifting from the live
// value.
const BypassEnv = "QATES_BYPASS_GUARD"

// MaintenancePragma is the file-level marker that opts an existing
// test file out of the delegation gate for Edit operations. Added
// 2026-04-27 because env-var bypass is operationally useless for the
// most common test-maintenance case: an in-session agent updating a
// count assertion after a feature change. The agent has no way to set
// env vars on the parent process, so the bypass requires the user to
// restart their session — too much friction for routine maintenance.
//
// The pragma is placed BY A HUMAN once, in the header of files that
// genuinely need ongoing maintenance (count-based assertions, golden
// fixtures, version pins). Once placed, future Edits to that file
// skip the gate. Write operations (creating new files) are NEVER
// covered by the pragma — those still need delegation.
//
// Both `//` and `#` comment styles are recognised so Go/JS/TS and
// Python files share the same surface.
const MaintenancePragma = "qates: maintenance-window"

// maintenancePragmaScanBytes is the cap on how much of a file we read
// looking for the pragma. The pragma must be in the file header, not
// hidden 2KB down — that constraint makes it easy to spot in code
// review and bounds the IO cost.
const maintenancePragmaScanBytes = 1024

// QADelegationGuard is the PreToolUse guard that enforces the orchestrator
// contract: test files may only be written after a qa-* sub-agent was
// delegated to in the current turn.
//
// Decision matrix:
//
//	tool is not Write/Edit                 -> Allow (not in scope)
//	file_path is not a test file           -> Allow (not in scope)
//	$QATES_BYPASS_GUARD=1                  -> Allow (explicit opt-out)
//	transcript unreadable                  -> Allow (fail open — never
//	                                         block because of an IO bug)
//	qa-* sub-agent called in current turn  -> Allow
//	otherwise                              -> Block with actionable hint
func QADelegationGuard(in HookInput) Decision {
	// Only Write/Edit carry file_path in their tool_input. Other tools
	// (Bash, Read, etc.) are out of scope for this specific guard —
	// future guards will handle Bash-level test execution separately.
	if in.ToolName != "Write" && in.ToolName != "Edit" {
		return Allow()
	}

	filePath, _ := in.ToolInput["file_path"].(string)
	if !IsTestFilePath(filePath) {
		return Allow()
	}

	if os.Getenv(BypassEnv) == "1" {
		// We still allow, but leave a breadcrumb in stderr. Claude
		// Code shows stderr when the exit code is non-zero; at 0 the
		// message is only seen if the hook is being debugged manually.
		// That's fine — bypass is a developer-facing escape hatch, not
		// a runtime-visible signal.
		fmt.Fprintf(os.Stderr, "qates guard: bypass active (%s=1) — delegation gate skipped for %s\n",
			BypassEnv, filePath)
		return Allow()
	}

	// File-level pragma — only applies to Edit, never Write. Creating a
	// new test file ALWAYS requires delegation; only ongoing maintenance
	// of an existing file can opt out via the pragma in its header.
	if in.ToolName == "Edit" && fileHasMaintenancePragma(filePath) {
		fmt.Fprintf(os.Stderr, "qates guard: maintenance pragma honoured for %s\n", filePath)
		return Allow()
	}

	delegated, err := HasQADelegationInCurrentTurn(in.TranscriptPath)
	if err != nil {
		// Fail open. A broken guard that blocks real work is worse
		// than a guard that misses an occasional violation — the gate
		// is one layer of defence, not the only one.
		fmt.Fprintf(os.Stderr, "qates guard: failed to read transcript (%v) — failing open\n", err)
		return Allow()
	}
	if delegated {
		return Allow()
	}

	return Block(blockMessage(filePath))
}

// blockMessage produces the stderr text the model reads when the guard
// fires. The phrasing is deliberately instructive ("here's exactly what
// to do next") because the model is the consumer — a vague "blocked"
// just causes the agent to retry the same action.
func blockMessage(filePath string) string {
	var b strings.Builder
	b.WriteString("QATES QA-delegation gate blocked this Write/Edit.\n\n")
	fmt.Fprintf(&b, "You tried to write %s — a test file — without delegating to a qa-* sub-agent in this turn.\n", filePath)
	b.WriteString("\nRequired action: launch the appropriate QATES sub-agent via the Task tool BEFORE writing tests:\n")
	b.WriteString("  • qa-automator  — to generate unit / integration / e2e / mobile tests\n")
	b.WriteString("  • qa-test-designer — to design test cases before automating them\n")
	b.WriteString("  • qa-ops — to generate smoke tests or maintain existing suites\n")
	b.WriteString("\nThe sub-agent writes the file itself. See the orchestrator system prompt for the full delegation contract.\n")
	b.WriteString("\nIf this is intentional test maintenance (e.g. updating count assertions after a feature change), there are two opt-out channels:\n")
	b.WriteString("  • Per-file: add the comment `// qates: maintenance-window` (or `# qates: maintenance-window` for Python) within the first ~1KB of the file. Only honoured for Edit, never Write.\n")
	b.WriteString("  • Per-session: the user restarts Claude Code with QATES_BYPASS_GUARD=1 in the environment. The agent cannot set this itself.\n")
	return b.String()
}

// fileHasMaintenancePragma reads up to maintenancePragmaScanBytes from
// path and reports whether it contains the maintenance pragma marker.
// Returns false on any read error (file not found, permission denied,
// etc.) — the pragma is opt-in, so absence = locked.
func fileHasMaintenancePragma(path string) bool {
	if path == "" {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, maintenancePragmaScanBytes)
	n, _ := f.Read(buf)
	if n <= 0 {
		return false
	}
	return strings.Contains(string(buf[:n]), MaintenancePragma)
}

// testFilePatterns are path fragments / extensions that identify a
// file as "test code" with high enough confidence to gate on. We err
// toward the agent's conventional output (spec.*, test.*, _test.go,
// cypress/, playwright/, __tests__/, e2e/, tests/) rather than trying
// to exhaustively enumerate every project's layout.
//
// Each entry is compiled once at init — the guard runs in the hot path
// of every Write/Edit, so regex compile cost cannot be paid per call.
var testFilePatterns = mustCompileAll([]string{
	// JS/TS conventions — jest, vitest, mocha, playwright, cypress
	`(?i)\.(?:test|spec)\.(?:[jt]sx?)$`,
	`(?i)\.cy\.[jt]sx?$`,
	// Go convention
	`_test\.go$`,
	// Python conventions — pytest / unittest
	`(?i)(^|[/\\])test_[^/\\]+\.py$`,
	`(?i)[^/\\]+_test\.py$`,
	// Directory-based conventions — match any file under these roots
	`(?i)(^|[/\\])__tests__[/\\]`,
	`(?i)(^|[/\\])tests?[/\\]`,
	`(?i)(^|[/\\])e2e[/\\]`,
	`(?i)(^|[/\\])cypress[/\\]`,
	`(?i)(^|[/\\])playwright[/\\]`,
	`(?i)(^|[/\\])__specs__[/\\]`,
})

// IsTestFilePath reports whether the given path looks like a test file
// by any of the supported language conventions. Exposed so the CLI and
// tests can share the exact same classification.
func IsTestFilePath(path string) bool {
	if path == "" {
		return false
	}
	// Normalise separators so Windows paths (C:\…\foo.test.ts) match
	// the same patterns POSIX paths do.
	normalised := filepath.ToSlash(path)
	for _, re := range testFilePatterns {
		if re.MatchString(normalised) {
			return true
		}
	}
	return false
}

func mustCompileAll(patterns []string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(patterns))
	for _, p := range patterns {
		out = append(out, regexp.MustCompile(p))
	}
	return out
}
