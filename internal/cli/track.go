package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/FacundoPasqua/qates/internal/components/usage"
	"github.com/FacundoPasqua/qates/internal/state"
	"github.com/spf13/cobra"
)

// trackCmd exposes the usage-metrics hooks Claude Code invokes via
// settings.json when usage tracking is enabled (`qates install
// --usage-tracking`). Deliberately separate from `qates guard` —
// guards gate tool calls (exit 2 blocks); track is pure telemetry and
// MUST always exit 0, write nothing to stdout, and swallow every
// error. A telemetry hook that breaks or pollutes a session is worse
// than no telemetry at all.
var trackCmd = &cobra.Command{
	Use:   "track",
	Short: "Record QATES usage events (invoked by Claude Code hooks, not by humans)",
	Long: `Subcommands of 'qates track' are invoked by Claude Code PreToolUse and
PostToolUse hooks configured by 'qates install --usage-tracking'.

Each subcommand reads the hook JSON from stdin and appends privacy-safe
event lines to ~/.qates/usage.jsonl (override: QATES_USAGE_LOG). They
always exit 0 and never write to stdout — telemetry must never break or
pollute a session.

Use 'qates track status' to see whether tracking is enabled and exactly
what is (and is not) collected.`,
}

var trackPreToolUseCmd = &cobra.Command{
	Use:   "pre-tool-use",
	Short: "Record qa-* delegation start events (PreToolUse hook)",
	RunE:  func(cmd *cobra.Command, args []string) error { return runTrack(cmd, "PreToolUse") },
}

var trackPostToolUseCmd = &cobra.Command{
	Use:   "post-tool-use",
	Short: "Record qa-* delegation end, test artifact, and test-run events (PostToolUse hook)",
	RunE:  func(cmd *cobra.Command, args []string) error { return runTrack(cmd, "PostToolUse") },
}

var trackStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show whether usage tracking is enabled and what is collected",
	RunE:  runTrackStatus,
}

func init() {
	trackCmd.AddCommand(trackPreToolUseCmd)
	trackCmd.AddCommand(trackPostToolUseCmd)
	trackCmd.AddCommand(trackStatusCmd)
}

// runTrack wires stdin → capture → append. Every failure path returns
// nil (exit 0): an unreadable stdin, junk JSON, or an unwritable log
// are all silently swallowed per the telemetry contract.
func runTrack(cmd *cobra.Command, hookEvent string) error {
	raw, err := io.ReadAll(cmd.InOrStdin())
	if err != nil {
		return nil
	}
	usage.Append(usage.CaptureFromHook(hookEvent, raw, time.Now()))
	return nil
}

// runTrackStatus prints the transparency report: enabled state, log
// location, event count, and the exact collect / don't-collect lists.
// This is the human-facing side of the privacy contract documented in
// internal/components/usage.
func runTrackStatus(cmd *cobra.Command, args []string) error {
	st, err := state.Read()
	if err != nil {
		return fmt.Errorf("failed to read state: %w", err)
	}

	out := cmd.OutOrStdout()
	enabled := "disabled"
	if st.UsageTracking {
		enabled = "enabled"
	}
	fmt.Fprintf(out, "Usage tracking: %s\n", enabled)
	fmt.Fprintf(out, "Event log:      %s\n", usage.LogPath())
	fmt.Fprintf(out, "Events stored:  %d\n", usage.CountEvents())
	fmt.Fprintln(out)
	fmt.Fprintln(out, "What IS collected (privacy-safe, local-only):")
	fmt.Fprintln(out, "  • qa-* sub-agent delegation start/end (agent name, tool_use_id, timestamps)")
	fmt.Fprintln(out, "  • test-file artifact events (file EXTENSION only, e.g. .spec.ts)")
	fmt.Fprintln(out, "  • test-run events (runner NAME only, e.g. playwright, go test, pytest)")
	fmt.Fprintln(out, "  • session id and project slug (cwd basename, e.g. my-app)")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "What is NOT collected:")
	fmt.Fprintln(out, "  • file paths or file contents")
	fmt.Fprintln(out, "  • command strings or their output")
	fmt.Fprintln(out, "  • prompts, transcripts, or any conversation content")
	fmt.Fprintln(out, "  • anything sent over the network — the log never leaves this machine")
	fmt.Fprintln(out)
	if st.UsageTracking {
		fmt.Fprintln(out, "Disable: qates install --agent claude-code --preset", presetOrDefault(string(st.Preset)), "(without --usage-tracking)")
	} else {
		fmt.Fprintln(out, "Enable:  qates install --agent claude-code --preset", presetOrDefault(string(st.Preset)), "--usage-tracking")
	}
	fmt.Fprintln(out, "Report:  qates report adoption --html report.html")
	return nil
}

func presetOrDefault(preset string) string {
	if preset == "" {
		return "foundation"
	}
	return preset
}
