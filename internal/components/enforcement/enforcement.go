// Package enforcement installs Claude Code PreToolUse hooks that give
// QATES a mechanical gate over QA-sensitive tool calls (writing test
// files without delegating to a qa-* sub-agent, etc.).
//
// This is the "fourth pillar" of a QATES install — after skills,
// workflows, and persona. Those three layers ASK the agent to
// delegate; enforcement makes non-delegation actually fail. It is the
// difference between a suggestion and a contract.
//
// Scope & limits:
//
//   - Only Claude Code has the PreToolUse hook model we rely on.
//     Cursor, Windsurf, and Gemini get a silent no-op: their adapters
//     do not expose a SettingsPath that maps to this hook format, and
//     attempting to force it would produce configs that never fire.
//
//   - Only Acceleration+ installs enable enforcement by default.
//     Foundation is intentionally low-friction so teams can learn the
//     delegation habit before a gate slaps their hand for not doing it.
//     The installer decides; this package just installs.
//
//   - Every hook QATES emits has a `command` that starts with
//     "qates guard ". That prefix is the uniqueness marker: Remove()
//     strips exactly those entries and leaves user-authored hooks
//     alone. No metadata file, no external state to drift from.
package enforcement

import (
	"errors"
	"fmt"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/model"
)

// ErrUnsupportedAgent is returned (and swallowed by Inject) when the
// target adapter does not support PreToolUse hooks. Exposed so callers
// that want to discriminate (e.g. the doctor command) can.
var ErrUnsupportedAgent = errors.New("agent does not support PreToolUse hooks")

// hookCommandPrefix is the marker every QATES-authored hook command
// starts with. Changing it is a breaking change for existing installs
// — Remove() identifies our hooks by this prefix. Keep in sync with
// the `qates guard` CLI in internal/cli/guard.go.
const hookCommandPrefix = "qates guard"

// Guard describes one Claude Code hook QATES wants to install. Each
// becomes an entry under hooks.<Event>[] in settings.json.
type Guard struct {
	// Event is the Claude Code hook event name — today "PreToolUse" or
	// "Stop". Empty defaults to "PreToolUse" so older internal call
	// sites (and tests) continue to compile unchanged.
	Event string
	// Matcher is the Claude Code tool-name matcher (regex-ish) used by
	// PreToolUse. Empty for Stop (the event has no matcher field).
	// We use simple alternations like "Write|Edit".
	Matcher string
	// Command is the full shell command Claude Code runs. Must start
	// with hookCommandPrefix so Remove() can find it later.
	Command string
	// Description is a human-readable note. Not used by Claude Code;
	// emitted into the JSON as "_qates_description" so anyone reading
	// settings.json by hand can see what QATES put there and why.
	Description string
}

// eventName returns the event key this guard installs under, defaulting
// to "PreToolUse" so zero-value and pre-Sprint-2 Guard literals keep
// working without a migration.
func (g Guard) eventName() string {
	if g.Event == "" {
		return "PreToolUse"
	}
	return g.Event
}

// guardsForPreset returns the guards that should be active for a given
// preset. Foundation returns nil — teams learning the habit shouldn't
// be gated. Acceleration+ enables the qa-delegation guard.
//
// Kept as a pure function of preset so the installer's dry-run and
// the doctor command can both ask "what would be installed for X"
// without side effects.
func guardsForPreset(preset model.PresetID) []Guard {
	switch preset {
	case model.PresetAcceleration, model.PresetOptimization:
		return []Guard{
			// Hard gate — Write/Edit on test files without delegation
			// blocks the tool call. Exit 2 + actionable stderr message.
			{
				Event:       "PreToolUse",
				Matcher:     "Write|Edit",
				Command:     hookCommandPrefix + " qa-delegation",
				Description: "Block writing test files without delegating to a qa-* sub-agent first",
			},
			// Soft audit — Bash test commands are too common during
			// legitimate debugging to block, but running them without
			// any qa-* context this turn is worth recording. Never
			// blocks; appends to ~/.qates/violations.log.
			{
				Event:       "PreToolUse",
				Matcher:     "Bash",
				Command:     hookCommandPrefix + " bash-test-execution",
				Description: "Log (but do not block) test-runner Bash commands that skip qa-* delegation",
			},
			// Post-hoc audit — fires on every turn-close, scans the
			// transcript for Write/Edit to test files that slipped
			// past the PreToolUse gate (bypass, drift, missed regex).
			{
				Event:       "Stop",
				Command:     hookCommandPrefix + " stop-audit",
				Description: "Audit every turn for non-delegated test-file writes (bypass / drift catch)",
			},
		}
	default:
		return nil
	}
}

// GuardsForPreset is the public view of the preset → guards mapping.
// `qates doctor` uses it to compute the expected-vs-actual drift
// report without reaching into the enforcement package's internals.
func GuardsForPreset(preset model.PresetID) []Guard {
	return guardsForPreset(preset)
}

// supportsEnforcement reports whether this adapter has a settings
// file that maps to Claude Code's PreToolUse hook schema. Today only
// the Claude Code adapter qualifies. When Cursor/Windsurf add an
// equivalent hook surface, extend this list (not the caller logic).
func supportsEnforcement(adapter agents.Adapter) bool {
	return adapter.Agent() == model.AgentClaudeCode
}

// Inject installs the QATES guards appropriate for the given preset
// into the adapter's settings file. Idempotent: re-running Inject with
// the same preset produces the same settings.json byte-for-byte.
//
// Returns nil for adapters that do not support enforcement — the
// installer prints a preset-appropriate message instead of surfacing
// an error, because "your agent doesn't support hooks" is not a
// failure of the install.
func Inject(adapter agents.Adapter, preset model.PresetID) error {
	if !supportsEnforcement(adapter) {
		return nil
	}
	guards := guardsForPreset(preset)
	if len(guards) == 0 {
		// Preset opted out of enforcement. Still run the removal step
		// so an upgrade path (Acceleration -> Foundation is unusual
		// but possible) cleans up any previously-installed guards.
		return Remove(adapter)
	}
	return mergeGuardsIntoSettings(adapter.SettingsPath(), guards)
}

// Remove strips every QATES-authored guard from the adapter's settings
// file, leaving user-authored hooks untouched. Safe to call even when
// no guards are installed — missing file is treated as success.
func Remove(adapter agents.Adapter) error {
	if !supportsEnforcement(adapter) {
		return nil
	}
	return removeGuardsFromSettings(adapter.SettingsPath())
}

// StatusLine produces a one-liner the installer can surface. Kept here
// (not in the installer) so the exact phrasing is owned by the
// component and nobody has to re-derive what was installed.
func StatusLine(adapter agents.Adapter, preset model.PresetID) string {
	if !supportsEnforcement(adapter) {
		return fmt.Sprintf("Enforcement: not supported by %s (no PreToolUse hooks)", adapter.Name())
	}
	guards := guardsForPreset(preset)
	if len(guards) == 0 {
		return "Enforcement: disabled for this preset (Foundation is intentionally un-gated)"
	}
	// Count block-level guards vs audit-only so the status line
	// reflects the mix: the user needs to know that Bash tests are
	// logged, not blocked.
	var blockers, auditors int
	for _, g := range guards {
		if g.Event == "Stop" || g.Matcher == "Bash" {
			auditors++
		} else {
			blockers++
		}
	}
	return fmt.Sprintf("Enforcement: %d block + %d audit guard(s) active (~/.qates/violations.log)", blockers, auditors)
}
