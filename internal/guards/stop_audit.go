package guards

// StopAuditGuard is the post-hoc audit that runs on Claude Code's Stop
// hook event (fires when the assistant finishes a turn). It scans the
// full turn and logs every Write/Edit to a test file that happened
// without a qa-* delegation — the exact failure mode the live
// PreToolUse guard was supposed to prevent.
//
// Why a post-hoc audit when we already have a PreToolUse gate:
//
//   - The PreToolUse guard can be bypassed (QATES_BYPASS_GUARD=1).
//     We want a record of when that happens.
//
//   - A user may uninstall the PreToolUse guard (or install QATES
//     with --no-enforcement) while the Stop hook is still around from
//     a previous install. Drift between what's configured and what's
//     actually running is the exact drift `qates doctor` can then
//     surface.
//
//   - Our test-file classifier (IsTestFilePath) is a best-effort
//     regex set. If an odd project layout slips a test past the live
//     gate, the audit sees the same classifier's positive match and
//     logs it — giving us the feedback loop to extend the patterns.
//
// Never blocks. The Stop event doesn't accept a block exit code the
// same way PreToolUse does — the decision surface here is append-to-
// log, nothing more. The product is the audit trail.
func StopAuditGuard(in HookInput) Decision {
	// Claude Code sends the hook_event_name on every invocation. We
	// accept both the explicit "Stop" name and the zero-value (empty)
	// because (a) the CLI wires this guard only to the Stop event and
	// (b) tests construct HookInput without bothering to set the name.
	if in.HookEventName != "" && in.HookEventName != "Stop" {
		return Allow()
	}

	audit, err := AuditCurrentTurn(in.TranscriptPath)
	if err != nil {
		// Fail silent — as with the Bash guard, an unreadable
		// transcript is noise (common on the very first turn of a
		// session, when the file may still be opening).
		return Allow()
	}
	if audit.Delegated {
		// Compliant turn — no log. Silence is the reward.
		return Allow()
	}
	if len(audit.TestFileWrites) == 0 && len(audit.InlineTestCode) == 0 {
		// Nothing QA-sensitive happened; no audit entry needed.
		return Allow()
	}

	// Found test-file writes in a non-delegating turn. Log each one so
	// the user (or a later `qates doctor`) can see the exact files.
	for _, w := range audit.TestFileWrites {
		logViolation(violationRecord{
			Kind:    "stop-audit",
			Outcome: "no-delegation",
			Tool:    w.Tool,
			Detail:  w.FilePath,
			Reason:  "Write/Edit on test file completed without a qa-* sub-agent call in this turn (bypass, drift, or missed classifier)",
		})
	}
	// Inline test code in chat: the bypass path that skips the
	// filesystem entirely. We classify these separately so a future
	// reader of the violation log can tell at a glance whether the
	// agent wrote tests on disk (severe) or only in chat (moderate —
	// no artifact landed but the orchestrator still failed to delegate).
	for _, c := range audit.InlineTestCode {
		logViolation(violationRecord{
			Kind:    "stop-audit",
			Outcome: "no-delegation-inline",
			Tool:    "InlineCode",
			Detail:  c.Framework,
			Reason:  "assistant wrote " + c.Framework + " test code inline in chat without calling qa-automator (" + c.Excerpt + ")",
		})
	}
	return Allow()
}
