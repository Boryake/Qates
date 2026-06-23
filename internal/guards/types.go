// Package guards implements Claude Code PreToolUse hooks that enforce the
// QATES QA-delegation contract at the system boundary.
//
// # Why this exists
//
// The orchestrator system prompt (see internal/components/persona) asks the
// agent to delegate QA work to sub-agents (qa-analyst, qa-automator, ...).
// That's a textual request — nothing stops the agent from writing a test
// file inline and skipping the delegation. In practice that is exactly
// what happens when the agent is "in debug mode" and the inline path
// feels cheaper (see docs/qates-analisis-profundo-2026-04-18.pdf §4 and
// the post-session reflection the user shared on 2026-04-21).
//
// This package provides a mechanical gate: when Claude Code is about to
// Write or Edit a test file, the PreToolUse hook runs `qates guard
// qa-delegation`, which inspects the current turn's transcript. If no
// Agent tool call to a `qa-*` sub-agent happened in this turn, the hook
// blocks the write and tells the model to delegate first.
//
// The guard is best-effort: it only fires on recognisable test-file
// globs, it honours a QATES_BYPASS_GUARD=1 escape hatch, and it fails
// open (allows the tool call) if the transcript can't be read — a broken
// guard must never block productive work.
package guards

// HookInput mirrors the JSON payload Claude Code sends to a PreToolUse
// hook on stdin. We decode only the fields we need; extra fields are
// ignored so we don't break when Claude Code adds new ones.
//
// Shape reference: https://docs.claude.com/en/docs/claude-code/hooks
type HookInput struct {
	SessionID      string         `json:"session_id"`
	TranscriptPath string         `json:"transcript_path"`
	CWD            string         `json:"cwd"`
	HookEventName  string         `json:"hook_event_name"`
	ToolName       string         `json:"tool_name"`
	ToolInput      map[string]any `json:"tool_input"`
	ToolResponse   map[string]any `json:"tool_response,omitempty"`
}

// Decision is what a guard returns. ExitCode follows the Claude Code
// hook contract:
//
//	0  — allow (no output required)
//	2  — block (stderr is shown to the model as feedback)
//	other non-zero — non-blocking error (stderr shown to user)
//
// We use only {0, 2} so every block path has a structured message the
// model can act on.
type Decision struct {
	ExitCode int
	Message  string
}

// Allow is the canonical "this tool call is fine" decision.
func Allow() Decision { return Decision{ExitCode: 0} }

// Block is the canonical "stop this tool call" decision. Message goes
// to stderr and the model reads it as feedback.
func Block(message string) Decision { return Decision{ExitCode: 2, Message: message} }
