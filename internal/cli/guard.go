package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/FacundoPasqua/qates/internal/guards"
	"github.com/spf13/cobra"
)

// guardCmd exposes the PreToolUse hooks Claude Code invokes via
// settings.json. Each subcommand reads the hook JSON payload from
// stdin, runs the corresponding guard, writes any feedback to stderr,
// and exits with the guard's decision code.
//
// This is deliberately separate from `qates hook` (git pre-commit
// installer / runner for `qates verify`). Two different hook worlds,
// two different subcommands — conflating them would be confusing both
// in the UX and in the codebase.
var guardCmd = &cobra.Command{
	Use:   "guard",
	Short: "Run QATES PreToolUse hooks (invoked by Claude Code, not by humans)",
	Long: `Subcommands of 'qates guard' are invoked by Claude Code PreToolUse hooks
configured in ~/.claude/settings.json by 'qates install' (Acceleration+).

Humans rarely call these directly. Each guard reads the hook JSON from
stdin and exits with code 0 (allow) or 2 (block + feedback to the model
via stderr).

Escape hatch: set QATES_BYPASS_GUARD=1 in the environment to force all
guards to allow with a stderr warning. Use sparingly — the point of
the gate is that it's hard to bypass.`,
}

var guardQADelegationCmd = &cobra.Command{
	Use:   "qa-delegation",
	Short: "Block Write/Edit on test files unless a qa-* sub-agent was delegated to",
	Long: `qa-delegation is the PreToolUse guard that enforces the QATES orchestrator
contract: test files may only be written after the agent delegated to a
qa-* sub-agent (qa-analyst, qa-test-designer, qa-automator, qa-reviewer,
qa-ops) in the current turn.

Reads the hook JSON from stdin. Emits no output on allow; emits an
actionable hint to stderr on block.`,
	RunE: runGuardQADelegation,
}

var guardBashTestExecutionCmd = &cobra.Command{
	Use:   "bash-test-execution",
	Short: "Log (but do not block) test-runner Bash commands that skip qa-* delegation",
	Long: `bash-test-execution is the soft PreToolUse guard for Bash commands that
look like test execution ("npm test", "go test", "pytest", "playwright
test", "cypress run", ...).

Unlike qa-delegation, this guard never blocks — test runs are too common
in legitimate debugging to gate. Instead it appends an audit line to
~/.qates/violations.log whenever tests are run without any qa-* agent
call in the current turn, giving operators visibility into how often
QATES is being ignored on the Bash surface.`,
	RunE: runGuardBashTestExecution,
}

var guardStopAuditCmd = &cobra.Command{
	Use:   "stop-audit",
	Short: "Audit turn-close for non-delegated test writes (bypass / drift catch)",
	Long: `stop-audit is the Stop-hook guard that runs after the assistant finishes
a turn. It scans the full turn's transcript for Write/Edit calls on test
files that skipped qa-* delegation — the exact failure mode the live
PreToolUse guard exists to block.

Value beyond PreToolUse:
  • catches QATES_BYPASS_GUARD=1 uses (the escape hatch leaves a trail)
  • catches drift (PreToolUse guard missing / disabled but install says Acc+)
  • catches test-file classifier misses (feeds back into pattern tuning)

Never blocks — the Stop event is audit-only. Result is appended to
~/.qates/violations.log.`,
	RunE: runGuardStopAudit,
}

func init() {
	guardCmd.AddCommand(guardQADelegationCmd)
	guardCmd.AddCommand(guardBashTestExecutionCmd)
	guardCmd.AddCommand(guardStopAuditCmd)
}

// runGuardQADelegation wires stdin -> guard -> stderr+exit. Keeping
// the wiring in cobra's RunE (rather than directly in main) lets us
// test the flow via cobra's SetIn/SetErr helpers without spawning a
// subprocess.
func runGuardQADelegation(cmd *cobra.Command, args []string) error {
	return runGuard(cmd, guards.QADelegationGuard)
}

func runGuardBashTestExecution(cmd *cobra.Command, args []string) error {
	return runGuard(cmd, guards.BashTestExecutionGuard)
}

func runGuardStopAudit(cmd *cobra.Command, args []string) error {
	return runGuard(cmd, guards.StopAuditGuard)
}

// runGuard is the shared dispatch for every guard subcommand: parse
// stdin, run the guard, print any feedback, exit. Extracted so future
// guards (Bash test execution, Stop-time audit) can plug in without
// duplicating the plumbing.
func runGuard(cmd *cobra.Command, guard func(guards.HookInput) guards.Decision) error {
	raw, err := io.ReadAll(cmd.InOrStdin())
	if err != nil {
		// Fail open on IO error: printing a warning and allowing the
		// tool call is safer than blocking productive work because
		// stdin hiccupped.
		fmt.Fprintf(cmd.ErrOrStderr(), "qates guard: could not read hook input (%v) — failing open\n", err)
		os.Exit(0)
	}
	var in guards.HookInput
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "qates guard: hook input not valid JSON (%v) — failing open\n", err)
			os.Exit(0)
		}
	}
	decision := guard(in)
	if decision.Message != "" {
		fmt.Fprint(cmd.ErrOrStderr(), decision.Message)
	}
	if decision.ExitCode != 0 {
		os.Exit(decision.ExitCode)
	}
	return nil
}
