package enforcement

import (
	"fmt"

	"github.com/FacundoPasqua/qates/internal/agents"
)

// Usage-tracking hooks live in this package because they share the
// entire settings.json merge machinery with the enforcement guards —
// only the command prefix and the opt-in semantics differ:
//
//   - Guards ("qates guard …") are preset-driven and can block tools.
//   - Tracking hooks ("qates track …") are strictly opt-in
//     (`qates install --usage-tracking`), never block, never write to
//     stdout, and only append privacy-safe events to
//     ~/.qates/usage.jsonl. See internal/components/usage for the
//     event schema and privacy contract.
//
// The distinct prefix is the uniqueness marker: RemoveTracking strips
// exactly the "qates track" entries and leaves both user-authored
// hooks and the "qates guard" entries alone (and vice versa).

// trackCommandPrefix marks every QATES usage-tracking hook command.
// Changing it is a breaking change for existing installs — keep in
// sync with the `qates track` CLI in internal/cli/track.go.
const trackCommandPrefix = "qates track"

// TrackingHooks returns the Claude Code hooks that implement usage
// capture. Matchers follow the verified payload schemas (see the
// ground-truth comment in internal/components/usage/usage.go):
//
//   - PreToolUse on Task|Agent — the subagent spawner's tool_input
//     carries subagent_type, so qa-* delegation starts are observable
//     here, correlated by tool_use_id.
//   - PostToolUse on Task|Agent|Write|Edit|Bash — delegation ends
//     (Task/Agent), test-file artifacts (Write/Edit), and test runs
//     (Bash). The `qates track` subcommand filters; the matcher only
//     bounds how often the hook process spawns.
func TrackingHooks() []Guard {
	return []Guard{
		{
			Event:       "PreToolUse",
			Matcher:     "Task|Agent",
			Command:     trackCommandPrefix + " pre-tool-use",
			Description: "Record qa-* delegation start events to ~/.qates/usage.jsonl (opt-in usage metrics, never blocks)",
		},
		{
			Event:       "PostToolUse",
			Matcher:     "Task|Agent|Write|Edit|Bash",
			Command:     trackCommandPrefix + " post-tool-use",
			Description: "Record qa-* delegation end, test artifact, and test-run events to ~/.qates/usage.jsonl (opt-in usage metrics, never blocks)",
		},
	}
}

// InjectTracking installs the usage-tracking hooks into the adapter's
// settings file. Idempotent. Adapters without the Claude Code hook
// model silently no-op — same support matrix as the guards.
func InjectTracking(adapter agents.Adapter) error {
	if !supportsEnforcement(adapter) {
		return nil
	}
	return mergeHooksIntoSettings(adapter.SettingsPath(), TrackingHooks(), trackCommandPrefix)
}

// RemoveTracking strips every QATES usage-tracking hook from the
// adapter's settings file, leaving user hooks and enforcement guards
// untouched. Safe when nothing is installed.
func RemoveTracking(adapter agents.Adapter) error {
	if !supportsEnforcement(adapter) {
		return nil
	}
	return removeHooksFromSettings(adapter.SettingsPath(), trackCommandPrefix)
}

// TrackingStatusLine is the installer-facing one-liner for the usage
// tracking step. Owned here so install and sync print identical text.
func TrackingStatusLine(adapter agents.Adapter, enabled bool) string {
	if !enabled {
		return "Usage tracking: disabled (opt in with --usage-tracking)"
	}
	if !supportsEnforcement(adapter) {
		return fmt.Sprintf("Usage tracking: not supported by %s (no hook model)", adapter.Name())
	}
	return "Usage tracking: enabled (~/.qates/usage.jsonl — see `qates track status` for what is collected)"
}
