// Package usage implements QATES's opt-in usage-metrics capture: the
// `qates track` hook subcommands append privacy-safe JSON lines to
// ~/.qates/usage.jsonl, and the report aggregator reads them back.
//
// Privacy contract (enforced here, documented in `qates track status`):
//
//   - NO file paths (only the extension of test files)
//   - NO command strings (only the detected runner name, e.g. "pytest")
//   - NO prompt or file content
//   - project is the slugified basename of the cwd, never the full path
//
// A telemetry hook must never break or pollute a session: every entry
// point in this package swallows errors and writes nothing to stdout.
package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Hook payload ground truth — verified 2026-06-11 against the official
// Claude Code hooks reference (https://code.claude.com/docs/en/hooks,
// fetched as https://code.claude.com/docs/en/hooks.md):
//
// Common input fields (stdin JSON, all events): session_id,
// transcript_path, cwd, permission_mode, hook_event_name. When the hook
// fires INSIDE a subagent call, two extra fields are present: agent_id
// and agent_type (the subagent's name, e.g. "qa-automator") — this is
// how artifact events get attributed to the qa-* agent that wrote them.
//
// PreToolUse input: common fields + tool_name, tool_input, tool_use_id.
// tool_use_id EXISTS on PreToolUse (confirmed verbatim in the docs:
// "PreToolUse hooks receive `tool_name`, `tool_input`, and
// `tool_use_id`").
//
// PostToolUse input: common fields + tool_name, tool_input,
// tool_response, tool_use_id, and an optional duration_ms. Verbatim
// example from the docs:
//
//	{
//	  "session_id": "abc123",
//	  "hook_event_name": "PostToolUse",
//	  "tool_name": "Write",
//	  "tool_input": {"file_path": "/path/to/file.txt", "content": "..."},
//	  "tool_response": {"filePath": "/path/to/file.txt", "success": true},
//	  "tool_use_id": "toolu_01ABC123...",
//	  "duration_ms": 12
//	}
//
// Subagent spawner tool: documented as "Agent" (historically "Task" —
// the QATES transcript guard already accepts both, see
// internal/guards/transcript.go). Its tool_input carries
// subagent_type ("Explore", "qa-automator", ...), so Pre/PostToolUse on
// the "Task|Agent" matcher is sufficient for delegation events, paired
// at aggregation time via tool_use_id. We therefore do NOT use
// SubagentStop (its payload does name the agent via agent_type, but the
// Pre/Post pair gives us start+end+correlation in one mechanism).
//
// Bash tool_response: documented shape is {stdout, stderr, interrupted,
// isImage} — NO exit code and NO success field. PostToolUse also only
// fires on tool success (failures go to PostToolUseFailure), so a
// test-run's pass/fail outcome is NOT determinable from the payload.
// Per the design rule ("include success only if determinable"), the
// test_run event omits the success field.

// SchemaVersion is the value of the "v" field on every event line.
// Bump only with a migration story for the aggregator.
const SchemaVersion = 1

// LogEnv is the environment variable that overrides the usage log
// location. Same pattern as QATES_VIOLATIONS_LOG — tests and sandboxes
// redirect, production installs never set it.
const LogEnv = "QATES_USAGE_LOG"

// Event is one JSON line in ~/.qates/usage.jsonl.
//
// Event kinds:
//
//	tool_start — a qa-* subagent delegation began (PreToolUse Task/Agent)
//	tool_end   — that delegation completed (PostToolUse Task/Agent)
//	artifact   — a qa test artifact was written (PostToolUse Write/Edit)
//	test_run   — a test command executed (PostToolUse Bash)
type Event struct {
	V         int    `json:"v"`
	TS        string `json:"ts"` // RFC3339
	Event     string `json:"event"`
	ToolUseID string `json:"tool_use_id,omitempty"`
	Agent     string `json:"agent,omitempty"`
	Kind      string `json:"kind,omitempty"`    // artifact: "test_file"
	Ext       string `json:"ext,omitempty"`     // artifact: ".spec.ts"
	Runner    string `json:"runner,omitempty"`  // test_run: "pytest"
	Success   *bool  `json:"success,omitempty"` // test_run: omitted when not determinable (see schema notes)
	Session   string `json:"session,omitempty"`
	Project   string `json:"project,omitempty"`
}

// LogPath returns the absolute path of the usage log, honouring the
// QATES_USAGE_LOG override.
func LogPath() string {
	if override := os.Getenv(LogEnv); override != "" {
		return override
	}
	home, err := os.UserHomeDir()
	if err != nil {
		// Same last-resort behaviour as violations.log: a misplaced
		// line beats a silently dropped one.
		return ".qates-usage.jsonl"
	}
	return filepath.Join(home, ".qates", "usage.jsonl")
}

// Append writes the given events as JSON lines to the usage log,
// creating the parent directory and file (0600 — the log is per-user
// telemetry, nobody else needs to read it) as needed. All errors are
// swallowed: the caller is a hook that must never fail the session.
func Append(events []Event) {
	if len(events) == 0 {
		return
	}
	path := LogPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	for _, ev := range events {
		line, err := json.Marshal(ev)
		if err != nil {
			continue
		}
		line = append(line, '\n')
		_, _ = f.Write(line)
	}
}

// CountEvents returns the number of non-empty lines in the usage log.
// Used by `qates track status`; returns 0 when the log is missing.
func CountEvents() int {
	data, err := os.ReadFile(LogPath())
	if err != nil {
		return 0
	}
	n := 0
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

// ProjectSlug converts a cwd into the privacy-safe project identifier:
// the basename only, lowercased, with every non-alphanumeric run
// collapsed to a single '-'. "/Users/x/Documents/GitHub/My App" →
// "my-app". Empty cwd yields "".
func ProjectSlug(cwd string) string {
	base := filepath.Base(strings.TrimRight(cwd, "/\\"))
	if base == "." || base == string(filepath.Separator) || base == "" {
		return ""
	}
	var b strings.Builder
	lastDash := true // suppress leading dash
	for _, r := range strings.ToLower(base) {
		isAlnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isAlnum {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// nowRFC3339 formats t for the event TS field. UTC keeps the log
// timezone-stable across machines.
func nowRFC3339(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
