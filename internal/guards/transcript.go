package guards

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
)

// HasQADelegationInCurrentTurn reports whether the transcript shows an
// Agent / Task tool_use targeted at a `qa-*` sub-agent since the most
// recent *real* user message (i.e. not a tool_result echo from the
// previous turn).
//
// Returns (false, nil) when the transcript cannot be read or parsed —
// the guard must fail open, never block because of an IO hiccup.
func HasQADelegationInCurrentTurn(transcriptPath string) (bool, error) {
	if transcriptPath == "" {
		return false, nil
	}
	f, err := os.Open(transcriptPath)
	if err != nil {
		return false, err
	}
	defer f.Close()
	return scanTranscript(f)
}

// scanTranscript is the testable core of HasQADelegationInCurrentTurn.
// It streams the JSONL transcript, tracking (a) the index of the most
// recent real user message and (b) whether any qa-* Agent tool_use
// happened at or after that index.
//
// Design choice: single pass, O(n) memory for the "since last user
// message" sliding window. We don't need random access — each line is
// either a marker (user turn boundary) or a check (assistant tool_use).
func scanTranscript(r io.Reader) (bool, error) {
	scanner := bufio.NewScanner(r)
	// Transcript lines can be large (full tool_result contents). Raise
	// the buffer so we don't silently truncate long assistant outputs
	// that happen to contain the Agent call we're looking for.
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 8*1024*1024)

	sawUserBoundaryAfter := false
	hasDelegation := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			// Skip unparseable lines rather than aborting — Claude
			// Code occasionally writes partial lines during active
			// sessions.
			continue
		}

		if isRealUserTurn(ev) {
			// New user turn: reset the delegation flag. Any Agent
			// calls from previous turns don't count.
			sawUserBoundaryAfter = true
			hasDelegation = false
			continue
		}

		if !sawUserBoundaryAfter {
			continue
		}

		if isQAAgentDelegation(ev) {
			hasDelegation = true
			// Keep scanning: we want the definitive "latest turn"
			// answer, and a later user turn could reset it.
		}
	}
	if err := scanner.Err(); err != nil {
		return false, err
	}
	return hasDelegation, nil
}

// isRealUserTurn reports whether a transcript event represents a
// genuine user message (not a tool_result being echoed as role=user).
//
// Claude Code emits tool results with role=user but the content is an
// array of `tool_result` blocks. A real user turn contains text —
// either a plain string or content blocks with type=text.
func isRealUserTurn(ev map[string]any) bool {
	if typ, _ := ev["type"].(string); typ != "user" {
		return false
	}
	msg, ok := ev["message"].(map[string]any)
	if !ok {
		return false
	}
	if role, _ := msg["role"].(string); role != "user" {
		return false
	}
	content := msg["content"]
	switch c := content.(type) {
	case string:
		// Plain-text user message. Trim to avoid false positives on
		// whitespace-only echoes.
		return strings.TrimSpace(c) != ""
	case []any:
		// Block list: must contain at least one text block and NO
		// tool_result blocks for us to consider it a user turn.
		hasText := false
		for _, block := range c {
			b, ok := block.(map[string]any)
			if !ok {
				continue
			}
			t, _ := b["type"].(string)
			if t == "tool_result" {
				return false
			}
			if t == "text" {
				if s, _ := b["text"].(string); strings.TrimSpace(s) != "" {
					hasText = true
				}
			}
		}
		return hasText
	}
	return false
}

// TurnAudit is the structured result of scanning the most recent turn
// for QA-sensitive tool_use events. Consumed by the Stop-hook audit
// guard to produce the after-the-fact "did the gate actually work"
// report.
type TurnAudit struct {
	// Delegated is true iff a qa-* Task/Agent tool_use happened in the
	// current turn (same semantics as HasQADelegationInCurrentTurn).
	Delegated bool
	// TestFileWrites is the list of Write/Edit invocations that
	// targeted a test file in the current turn. Empty in the happy
	// path; one or more entries means either (a) the PreToolUse guard
	// was bypassed, (b) the guard wasn't installed, or (c) the guard's
	// path classifier missed the file.
	TestFileWrites []TestFileWrite
	// InlineTestCode is the list of fenced code blocks in assistant
	// text messages that looked like test specs. Populated even when
	// TestFileWrites is empty — captures the bypass path where the
	// model writes the spec in chat without ever touching the
	// filesystem.
	InlineTestCode []InlineTestCode
}

// TestFileWrite describes one Write/Edit to a test file in the current
// turn — just enough context for the audit log to be actionable.
type TestFileWrite struct {
	Tool     string // "Write" or "Edit"
	FilePath string
}

// InlineTestCode describes a fenced code block in an assistant text
// message that looks like a test spec. Captured by the Stop audit so
// the violation log surfaces the failure mode discovered 2026-04-27:
// the agent writes a Playwright/Cypress/Jest/pytest spec inline and
// never calls Write/Edit/Task — bypassing both the PreToolUse guard
// (which only sees tool calls) and the original Stop audit (which only
// inspected TestFileWrites).
type InlineTestCode struct {
	// Framework is the best-effort identification: "playwright",
	// "cypress", "jest", "pytest", "go", or "generic" when the block
	// has multiple weak signals but no framework-specific marker.
	Framework string
	// Lines is the number of lines inside the fenced block. Used by
	// the heuristic to suppress tiny illustrative snippets.
	Lines int
	// Excerpt is the first ~120 characters of the block, suitable for
	// the violation log without leaking long specs.
	Excerpt string
}

// AuditCurrentTurn walks the transcript and returns the structured
// audit of the most recent turn. Fails open (returns an error that
// callers must downgrade to a silent skip) — same IO contract as
// HasQADelegationInCurrentTurn.
func AuditCurrentTurn(transcriptPath string) (TurnAudit, error) {
	if transcriptPath == "" {
		return TurnAudit{}, nil
	}
	f, err := os.Open(transcriptPath)
	if err != nil {
		return TurnAudit{}, err
	}
	defer f.Close()
	return auditTranscript(f)
}

// auditTranscript is the testable core of AuditCurrentTurn. Same
// single-pass sliding-window pattern as scanTranscript: reset state on
// every real user turn, collect observations until EOF.
func auditTranscript(r io.Reader) (TurnAudit, error) {
	scanner := bufio.NewScanner(r)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 8*1024*1024)

	sawUserBoundaryAfter := false
	audit := TurnAudit{}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}

		if isRealUserTurn(ev) {
			// New turn — discard prior observations. A test write in
			// a previous turn isn't our concern any more.
			sawUserBoundaryAfter = true
			audit = TurnAudit{}
			continue
		}

		if !sawUserBoundaryAfter {
			continue
		}

		if isQAAgentDelegation(ev) {
			audit.Delegated = true
			continue
		}
		if w, ok := asTestFileWrite(ev); ok {
			audit.TestFileWrites = append(audit.TestFileWrites, w)
		}
		// Inline test code surfaces only on assistant text messages.
		// Cheap to scan every assistant turn — the text-shape check
		// is regex-light and short-circuits fast on non-fenced text.
		audit.InlineTestCode = append(audit.InlineTestCode, extractInlineTestCode(ev)...)
	}
	if err := scanner.Err(); err != nil {
		return TurnAudit{}, err
	}
	return audit, nil
}

// extractInlineTestCode pulls inline test-code matches out of an
// assistant message's text blocks. Returns nil for non-assistant events
// so the caller can append unconditionally.
func extractInlineTestCode(ev map[string]any) []InlineTestCode {
	if typ, _ := ev["type"].(string); typ != "assistant" {
		return nil
	}
	msg, ok := ev["message"].(map[string]any)
	if !ok {
		return nil
	}
	content, ok := msg["content"].([]any)
	if !ok {
		return nil
	}
	var out []InlineTestCode
	for _, block := range content {
		b, ok := block.(map[string]any)
		if !ok {
			continue
		}
		if t, _ := b["type"].(string); t != "text" {
			continue
		}
		text, _ := b["text"].(string)
		if text == "" {
			continue
		}
		out = append(out, detectInlineTestCode(text)...)
	}
	return out
}

// fencedBlockRe captures the body of every fenced code block. The
// language hint is optional. Greedy `.*?` keeps each fence isolated.
var fencedBlockRe = regexp.MustCompile("(?s)```[a-zA-Z0-9_+\\-]*\\n(.*?)```")

// strongFrameworkSignals are framework-specific tokens that, when
// present, allow attribution to that framework with one match. Order
// matters: more-specific frameworks come first so a Playwright spec
// containing `expect(` doesn't get tagged "generic".
var strongFrameworkSignals = []struct {
	Framework string
	Patterns  []*regexp.Regexp
}{
	{
		Framework: "playwright",
		Patterns: []*regexp.Regexp{
			regexp.MustCompile(`@playwright/test`),
			regexp.MustCompile(`await\s+page\.\w+\(`),
			regexp.MustCompile(`await\s+expect\(\s*page`),
		},
	},
	{
		Framework: "cypress",
		Patterns: []*regexp.Regexp{
			regexp.MustCompile(`\bcy\.\w+\(`),
		},
	},
	{
		Framework: "pytest",
		Patterns: []*regexp.Regexp{
			regexp.MustCompile(`(?m)^import\s+pytest\b`),
			regexp.MustCompile(`(?m)^from\s+pytest\b`),
			regexp.MustCompile(`(?m)^def\s+test_\w+\s*\(`),
			regexp.MustCompile(`@pytest\.\w+`),
		},
	},
	{
		Framework: "go",
		Patterns: []*regexp.Regexp{
			regexp.MustCompile(`(?m)^func\s+Test\w+\s*\(\s*t\s+\*testing\.T\s*\)`),
			regexp.MustCompile(`\bt\.Errorf\(`),
			regexp.MustCompile(`\bt\.Fatalf\(`),
		},
	},
	{
		Framework: "jest",
		Patterns: []*regexp.Regexp{
			regexp.MustCompile(`from\s+['"]vitest['"]`),
			regexp.MustCompile(`from\s+['"]@jest/`),
			regexp.MustCompile(`\.toMatchSnapshot\(`),
		},
	},
}

// weakTestSignals are framework-agnostic test patterns. A block needs
// at least two distinct weak signals AND a minimum line count to count
// as a "generic" test — without that bar, every code-talking response
// would trip the detector.
var weakTestSignals = []*regexp.Regexp{
	regexp.MustCompile(`\btest\(\s*['"\x60]`),
	regexp.MustCompile(`\bdescribe\(\s*['"\x60]`),
	regexp.MustCompile(`\bit\(\s*['"\x60]`),
	regexp.MustCompile(`\bexpect\(`),
	regexp.MustCompile(`\bbeforeEach\(`),
	regexp.MustCompile(`\bafterEach\(`),
}

// minTestBlockLinesWeak is the floor for blocks that match only via
// weak signals (test/describe/expect on their own). 4 lines because
// the "tiny snippet" failure case — a one-line `test('name', async ()
// => {})` shape demonstrating syntax — must NOT trigger.
const minTestBlockLinesWeak = 4

// minTestBlockLinesStrong is the floor for blocks that match a strong
// framework signal. 1 line is enough because the strong signals
// (@playwright/test, cy.\w+, def test_, func TestX(t *testing.T)) are
// unambiguous attributions — even a one-liner using `await page.goto`
// is a real spec, not illustration.
const minTestBlockLinesStrong = 1

// detectInlineTestCode scans a chunk of markdown text for fenced code
// blocks that look like test specs. Returns one InlineTestCode per
// matching fence. Heuristic, not a parser — false positives on
// pathological inputs are acceptable, false NEGATIVES on real test
// code are the dangerous mode (they hide the bypass we exist to catch).
func detectInlineTestCode(text string) []InlineTestCode {
	var out []InlineTestCode
	matches := fencedBlockRe.FindAllStringSubmatch(text, -1)
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		body := m[1]
		lines := strings.Count(body, "\n")
		if !strings.HasSuffix(body, "\n") {
			lines++
		}

		// Strong signal: any single match attributes the block.
		framework := ""
		for _, fw := range strongFrameworkSignals {
			for _, p := range fw.Patterns {
				if p.MatchString(body) {
					framework = fw.Framework
					break
				}
			}
			if framework != "" {
				break
			}
		}

		threshold := minTestBlockLinesStrong
		if framework == "" {
			// No strong signal — fall back to weak-signal multiplicity.
			distinctWeak := 0
			for _, p := range weakTestSignals {
				if p.MatchString(body) {
					distinctWeak++
				}
			}
			if distinctWeak < 2 {
				continue
			}
			framework = "generic"
			threshold = minTestBlockLinesWeak
		}

		if lines < threshold {
			continue
		}

		out = append(out, InlineTestCode{
			Framework: framework,
			Lines:     lines,
			Excerpt:   excerpt(body, 120),
		})
	}
	return out
}

func excerpt(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// asTestFileWrite extracts a Write/Edit-on-test-file observation from
// an assistant tool_use event, returning ok=false for anything that
// doesn't match. Uses the same IsTestFilePath classifier the live
// PreToolUse guard uses so the audit never disagrees with the gate.
func asTestFileWrite(ev map[string]any) (TestFileWrite, bool) {
	if typ, _ := ev["type"].(string); typ != "assistant" {
		return TestFileWrite{}, false
	}
	msg, ok := ev["message"].(map[string]any)
	if !ok {
		return TestFileWrite{}, false
	}
	content, ok := msg["content"].([]any)
	if !ok {
		return TestFileWrite{}, false
	}
	for _, block := range content {
		b, ok := block.(map[string]any)
		if !ok {
			continue
		}
		if t, _ := b["type"].(string); t != "tool_use" {
			continue
		}
		name, _ := b["name"].(string)
		if name != "Write" && name != "Edit" {
			continue
		}
		input, _ := b["input"].(map[string]any)
		if input == nil {
			continue
		}
		filePath, _ := input["file_path"].(string)
		if !IsTestFilePath(filePath) {
			continue
		}
		return TestFileWrite{Tool: name, FilePath: filePath}, true
	}
	return TestFileWrite{}, false
}

// isQAAgentDelegation reports whether an assistant event contains an
// Agent/Task tool_use aimed at a `qa-*` sub-agent.
//
// Both tool names are accepted:
//   - "Task" — current Claude Code name for sub-agent delegation
//   - "Agent" — historical name, still emitted by some adapters
func isQAAgentDelegation(ev map[string]any) bool {
	if typ, _ := ev["type"].(string); typ != "assistant" {
		return false
	}
	msg, ok := ev["message"].(map[string]any)
	if !ok {
		return false
	}
	content, ok := msg["content"].([]any)
	if !ok {
		return false
	}
	for _, block := range content {
		b, ok := block.(map[string]any)
		if !ok {
			continue
		}
		if t, _ := b["type"].(string); t != "tool_use" {
			continue
		}
		name, _ := b["name"].(string)
		if name != "Task" && name != "Agent" {
			continue
		}
		input, _ := b["input"].(map[string]any)
		if input == nil {
			continue
		}
		sub, _ := input["subagent_type"].(string)
		if strings.HasPrefix(sub, "qa-") {
			return true
		}
	}
	return false
}
