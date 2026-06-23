package usage

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/FacundoPasqua/qates/internal/guards"
)

// hookPayload mirrors the subset of the Claude Code hook stdin JSON the
// tracker reads. See the schema ground-truth comment in usage.go for
// the verified field list. Unknown fields are ignored so new Claude
// Code releases don't break capture.
type hookPayload struct {
	SessionID     string         `json:"session_id"`
	CWD           string         `json:"cwd"`
	HookEventName string         `json:"hook_event_name"`
	ToolName      string         `json:"tool_name"`
	ToolInput     map[string]any `json:"tool_input"`
	ToolResponse  any            `json:"tool_response,omitempty"`
	ToolUseID     string         `json:"tool_use_id,omitempty"`
	// AgentType is present when the hook fires inside a subagent call —
	// it names the subagent (e.g. "qa-automator"). This is how artifact
	// and test_run events get attributed to the qa-* agent that
	// produced them.
	AgentType string `json:"agent_type,omitempty"`
}

// CaptureFromHook parses a raw hook stdin payload for the given hook
// event ("PreToolUse" or "PostToolUse") and returns the usage events
// worth recording — possibly none. It never returns an error: junk
// input yields an empty slice, because a telemetry hook has no one to
// report errors to.
func CaptureFromHook(hookEvent string, raw []byte, now time.Time) []Event {
	var p hookPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil
	}
	// Trust the payload's own event name when present — a mis-wired
	// matcher (PostToolUse payload piped into `qates track pre-tool-use`)
	// should not fabricate a tool_start with no matching end.
	if p.HookEventName != "" && p.HookEventName != hookEvent {
		return nil
	}

	switch hookEvent {
	case "PreToolUse":
		return capturePre(p, now)
	case "PostToolUse":
		return capturePost(p, now)
	default:
		return nil
	}
}

// capturePre handles PreToolUse: the only event worth recording is the
// start of a qa-* subagent delegation.
func capturePre(p hookPayload, now time.Time) []Event {
	agent, ok := qaDelegationAgent(p)
	if !ok {
		return nil
	}
	return []Event{{
		V:         SchemaVersion,
		TS:        nowRFC3339(now),
		Event:     "tool_start",
		ToolUseID: p.ToolUseID,
		Agent:     agent,
		Session:   p.SessionID,
		Project:   ProjectSlug(p.CWD),
	}}
}

// capturePost handles PostToolUse: delegation end (Task/Agent), test
// artifact (Write/Edit on a test file), or test run (Bash with a
// recognised runner). Anything else records nothing.
func capturePost(p hookPayload, now time.Time) []Event {
	base := Event{
		V:       SchemaVersion,
		TS:      nowRFC3339(now),
		Session: p.SessionID,
		Project: ProjectSlug(p.CWD),
	}

	if agent, ok := qaDelegationAgent(p); ok {
		base.Event = "tool_end"
		base.ToolUseID = p.ToolUseID
		base.Agent = agent
		return []Event{base}
	}

	switch p.ToolName {
	case "Write", "Edit":
		filePath, _ := p.ToolInput["file_path"].(string)
		if !guards.IsTestFilePath(filePath) {
			return nil
		}
		base.Event = "artifact"
		base.Kind = "test_file"
		base.Ext = testFileExt(filePath)
		base.Agent = qaAgentFromContext(p)
		return []Event{base}
	case "Bash":
		command, _ := p.ToolInput["command"].(string)
		runner := guards.DetectTestRunner(command)
		if runner == "" {
			return nil
		}
		base.Event = "test_run"
		base.Runner = runner
		base.Agent = qaAgentFromContext(p)
		// Success is deliberately omitted: the documented Bash
		// tool_response ({stdout, stderr, interrupted, isImage}) does
		// not expose an exit status. See schema notes in usage.go.
		return []Event{base}
	}
	return nil
}

// qaDelegationAgent reports whether the payload is a subagent
// invocation targeting a qa-* agent, returning the agent name. Both
// "Task" (current) and "Agent" (historical) tool names are accepted —
// same matrix as internal/guards/transcript.go.
func qaDelegationAgent(p hookPayload) (string, bool) {
	if p.ToolName != "Task" && p.ToolName != "Agent" {
		return "", false
	}
	sub, _ := p.ToolInput["subagent_type"].(string)
	if !strings.HasPrefix(sub, "qa-") {
		return "", false
	}
	return sub, true
}

// qaAgentFromContext returns the qa-* agent the hook fired inside of,
// or "" when the event happened on the main thread / inside a non-QA
// subagent. agent_type is a documented common field present only for
// in-subagent hook calls.
func qaAgentFromContext(p hookPayload) string {
	if strings.HasPrefix(p.AgentType, "qa-") {
		return p.AgentType
	}
	return ""
}

// testFileExt extracts the privacy-safe extension token for an
// artifact event. Composite test extensions (".spec.ts", ".test.js",
// ".cy.ts", "_test.go") are preserved because the plain filepath.Ext
// (".ts") would erase the most useful signal.
func testFileExt(path string) string {
	base := strings.ToLower(filepath.Base(path))
	ext := filepath.Ext(base)
	if ext == "" {
		return ""
	}
	stem := strings.TrimSuffix(base, ext)
	for _, marker := range []string{".spec", ".test", ".cy"} {
		if strings.HasSuffix(stem, marker) {
			return marker + ext
		}
	}
	if strings.HasSuffix(stem, "_test") {
		return "_test" + ext
	}
	return ext
}
