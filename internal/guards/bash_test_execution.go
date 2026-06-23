package guards

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// BashTestExecutionGuard is the PreToolUse guard for Bash commands that
// look like test execution ("npm test", "go test ./...", "pytest",
// "npx cypress run", "playwright test", etc.).
//
// Philosophy — why this one is soft (log-only), unlike qa-delegation:
//
// Writing a test file without delegation is almost always a design
// shortcut: the agent is producing an artifact the qa-automator was
// supposed to produce. Blocking that is right.
//
// Running a test, on the other hand, is the single most common legit
// thing an engineer does mid-debug — `go test ./...` fifty times in a
// row is how Go works. Blocking it would make QATES unusable. But we
// still want visibility: if the agent is running tests without having
// delegated any qa-* analysis this turn, that's a signal worth logging
// so the user can see how often QATES is being ignored on the Bash
// surface (and later decide whether to harden it).
//
// Decision matrix:
//
//	tool is not Bash                        -> Allow (out of scope)
//	command isn't a known test runner       -> Allow (out of scope)
//	$QATES_BYPASS_GUARD=1                   -> Allow + log "bypass"
//	qa-* sub-agent called in current turn   -> Allow (compliant)
//	otherwise                               -> Allow + log "violation"
//
// We never block. The log file (~/.qates/violations.log) is the whole
// product of this guard — it's an audit trail, not a gate.
func BashTestExecutionGuard(in HookInput) Decision {
	if in.ToolName != "Bash" {
		return Allow()
	}
	command, _ := in.ToolInput["command"].(string)
	if !isTestExecutionCommand(command) {
		return Allow()
	}

	if os.Getenv(BypassEnv) == "1" {
		logViolation(violationRecord{
			Kind:    "bash-test-execution",
			Outcome: "bypass",
			Tool:    "Bash",
			Detail:  command,
			Reason:  fmt.Sprintf("%s=1", BypassEnv),
		})
		return Allow()
	}

	delegated, err := HasQADelegationInCurrentTurn(in.TranscriptPath)
	if err != nil {
		// Fail open AND fail silent: an IO error on the transcript file
		// is noise, not signal. Logging it would flood violations.log
		// with the same "couldn't read" line every time.
		return Allow()
	}
	if delegated {
		// Compliant path — no log. Quiet is the reward for following
		// the contract.
		return Allow()
	}

	logViolation(violationRecord{
		Kind:    "bash-test-execution",
		Outcome: "no-delegation",
		Tool:    "Bash",
		Detail:  command,
		Reason:  "Bash ran a test command without delegating to qa-* in this turn",
	})
	return Allow()
}

// testExecutionPatterns are shell-command fragments that identify a
// Bash invocation as "running tests", each tagged with the runner name
// it implies. We match on the command as a whole string — not just a
// single argv[0] — because agents frequently pipe (`go test ./... |
// tee`) or prefix with env (`CI=1 npm test`).
//
// Each regex is intentionally narrow: a false positive here mis-labels
// normal work as a violation and damages trust. When in doubt, leave
// the command unmatched; the qa-delegation guard on Write/Edit is the
// real spine of the enforcement story.
//
// Order matters for naming: framework-specific patterns (playwright,
// cypress, jest, ...) come before the generic package-manager pattern
// so `npx playwright test` reports "playwright", not "npm test".
var testExecutionPatterns = []testRunnerPattern{
	// Direct invocations of JS test runners, with or without npx/pnpx.
	{"playwright", regexp.MustCompile(`(?i)(^|[\s;&|])((npx|pnpx)\s+)?playwright\s+test\b`)},
	{"cypress", regexp.MustCompile(`(?i)(^|[\s;&|])((npx|pnpx)\s+)?cypress\s+(run|open)\b`)},
	{"jest", regexp.MustCompile(`(?i)(^|[\s;&|])((npx|pnpx)\s+)?jest\b`)},
	{"vitest", regexp.MustCompile(`(?i)(^|[\s;&|])((npx|pnpx)\s+)?vitest\b`)},
	{"mocha", regexp.MustCompile(`(?i)(^|[\s;&|])((npx|pnpx)\s+)?mocha\b`)},
	// JS/TS — npm / yarn / pnpm test, with optional workspace flags.
	{"npm test", regexp.MustCompile(`(?i)(^|[\s;&|])(npm|yarn|pnpm)\s+(run\s+)?(test|t|jest|vitest)\b`)},
	// Go — `go test`, with or without packages.
	{"go test", regexp.MustCompile(`(?i)(^|[\s;&|])go\s+test\b`)},
	// Python — pytest / unittest invocations.
	{"pytest", regexp.MustCompile(`(?i)(^|[\s;&|])pytest\b`)},
	{"pytest", regexp.MustCompile(`(?i)(^|[\s;&|])python\s+-m\s+pytest\b`)},
	{"unittest", regexp.MustCompile(`(?i)(^|[\s;&|])python\s+-m\s+unittest\b`)},
}

// testRunnerPattern pairs a runner display name with the regex that
// detects it. The name is what the usage log records — never the
// command string itself (privacy contract, see internal/components/usage).
type testRunnerPattern struct {
	runner string
	re     *regexp.Regexp
}

// DetectTestRunner returns the name of the test runner cmd invokes
// ("playwright", "go test", "pytest", ...) or "" when the command does
// not look like test execution. Shared by the bash-test-execution
// guard and the usage tracker so the two classifiers never disagree.
func DetectTestRunner(cmd string) string {
	if strings.TrimSpace(cmd) == "" {
		return ""
	}
	for _, p := range testExecutionPatterns {
		if p.re.MatchString(cmd) {
			return p.runner
		}
	}
	return ""
}

// isTestExecutionCommand reports whether cmd looks like it is running a
// test suite. Pure function of the command string — exposed package-
// private so tests can exercise the classifier directly without having
// to round-trip through stdin JSON.
func isTestExecutionCommand(cmd string) bool {
	return DetectTestRunner(cmd) != ""
}

// ensure the init doesn't race on pattern compilation with other files
// that also call mustCompileAll — the function itself is already safe,
// we just pin the dependency here as a reminder.
var _ = regexp.MustCompile

// --- audit log --------------------------------------------------------

// violationRecord is one line in ~/.qates/violations.log. Flat fields
// (no nested JSON) so tail / grep are still useful — the file is meant
// to be readable by humans, not machines.
type violationRecord struct {
	Kind    string // "bash-test-execution", "stop-audit", ...
	Outcome string // "no-delegation", "bypass", ...
	Tool    string // the hooked tool name (Bash, Write, Edit, ...)
	Detail  string // the offending command / file path / summary
	Reason  string // human-readable explanation
}

// violationsLogPath returns the absolute path to the audit log. Honours
// QATES_VIOLATIONS_LOG for tests that need to redirect the writes to a
// temp dir — production installs never set this.
func violationsLogPath() string {
	if override := os.Getenv("QATES_VIOLATIONS_LOG"); override != "" {
		return override
	}
	home, err := os.UserHomeDir()
	if err != nil {
		// Last resort: write into the current working directory so we
		// never lose the audit entry entirely. Better a misplaced log
		// than a silent drop.
		return ".qates-violations.log"
	}
	return filepath.Join(home, ".qates", "violations.log")
}

// logViolation appends a single line to the audit log. Never returns —
// any failure here is swallowed because the guard itself must not fail
// on logging. The worst-case outcome is "we missed one audit entry",
// which is strictly better than "we blocked real work".
func logViolation(rec violationRecord) {
	path := violationsLogPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()

	line := formatViolationLine(time.Now().UTC(), rec)
	_, _ = f.WriteString(line)
}

// formatViolationLine produces one trailing-newline-terminated audit
// line. Isolated so tests can assert on the exact format without
// touching the filesystem.
func formatViolationLine(now time.Time, rec violationRecord) string {
	// Pipe-delimited fields — readable, greppable, and JSON-free so a
	// single unescaped character in a command doesn't corrupt the file.
	// Replace pipes in the detail with '¦' so the parser still works.
	detail := strings.ReplaceAll(rec.Detail, "|", "¦")
	detail = strings.ReplaceAll(detail, "\n", " ")
	reason := strings.ReplaceAll(rec.Reason, "|", "¦")
	reason = strings.ReplaceAll(reason, "\n", " ")

	return fmt.Sprintf("%s | %s | %s | %s | %s | %s\n",
		now.Format(time.RFC3339),
		rec.Kind,
		rec.Outcome,
		rec.Tool,
		detail,
		reason,
	)
}
