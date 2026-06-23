package cli

import (
	"os"

	"github.com/FacundoPasqua/qates/internal/components/installer"
	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/spf13/cobra"
)

var (
	flagAgent            string
	flagPreset           string
	flagFrameworks       []string
	flagTrackers         []string
	flagDocs             []string
	flagConcerns         []string
	flagSkipMemoryGate   bool
	flagNoEnforcement    bool
	flagNoMCPAutoInstall bool
	flagUsageTracking    bool
)

var installCmd = &cobra.Command{
	Use:   "install",
	Short: "Install QATES skills and workflows into an AI agent",
	RunE:  runInstall,
}

func init() {
	installCmd.Flags().StringVar(&flagAgent, "agent", "claude-code", "Target agent (claude-code, cursor, windsurf, gemini)")
	installCmd.Flags().StringVar(&flagPreset, "preset", "foundation", "Skill preset (foundation, acceleration, optimization)")
	installCmd.Flags().StringSliceVar(&flagFrameworks, "framework", nil, "Project framework/tool to keep (repeatable: playwright,cypress,postman,appium,detox)")
	installCmd.Flags().StringSliceVar(&flagTrackers, "tracker", nil, "Tracker integration to keep (repeatable: jira,ado)")
	installCmd.Flags().StringSliceVar(&flagDocs, "docs", nil, "Docs integration to keep (repeatable: confluence)")
	installCmd.Flags().StringSliceVar(&flagConcerns, "concern", nil, "Advanced QA concern to keep (repeatable: security,performance,accessibility,visual,contract)")
	installCmd.Flags().BoolVar(&flagSkipMemoryGate, "skip-memory-gate", false,
		"Skip the Acceleration+ memory requirement (escape hatch for CI / air-gapped runs)")
	installCmd.Flags().BoolVar(&flagNoEnforcement, "no-enforcement", false,
		"Do not install PreToolUse guards (block non-delegated test writes). Off by default; enforcement ships when the preset opts in.")
	installCmd.Flags().BoolVar(&flagNoMCPAutoInstall, "no-mcp-autoinstall", false,
		"Do not auto-install MCP servers (Playwright). Acceleration+ opts in by default; Foundation always skips.")
	installCmd.Flags().BoolVar(&flagUsageTracking, "usage-tracking", false,
		"Opt in to local usage metrics: hooks record qa-* delegations, test artifacts, and test runs to ~/.qates/usage.jsonl (no paths, no commands, no content — see 'qates track status')")
}

// runInstall is a thin wrapper over installer.Run. The install pipeline
// itself lives in internal/components/installer so the TUI wizard and this
// CLI command never drift out of sync — a divergence that was the P0 #1
// finding in the 2026-04-18 deep analysis.
func runInstall(cmd *cobra.Command, args []string) error {
	profile := installProfileFromFlags(cmd)
	res, err := installer.Run(installer.Options{
		AgentID:            model.AgentID(flagAgent),
		PresetID:           model.PresetID(flagPreset),
		Profile:            profile,
		SkipMemoryGate:     flagSkipMemoryGate,
		SkipEnforcement:    flagNoEnforcement,
		SkipMCPAutoInstall: flagNoMCPAutoInstall,
		UsageTracking:      flagUsageTracking,
		Out:                os.Stdout,
	})
	if err != nil {
		return err
	}

	cmd.Printf("\nDone! QATES installed into %s:\n", res.Adapter.Name())
	cmd.Printf("  • %d skills\n", len(res.SkillIDs))
	cmd.Printf("  • %d workflows\n", len(res.WorkflowIDs))
	cmd.Printf("  • QA agents: active for %s preset\n", flagPreset)
	cmd.Printf("  • %s\n", res.MemoryStatusLine)
	cmd.Printf("  • %s\n", res.EnforcementStatusLine)
	cmd.Printf("  • %s\n", res.UsageStatusLine)
	cmd.Printf("  • %s\n", res.MCPStatusLine)
	cmd.Println("  • Open a NEW conversation to start using QATES")
	return nil
}

func installProfileFromFlags(cmd *cobra.Command) *model.ProjectProfile {
	profile := &model.ProjectProfile{}
	if cmd.Flags().Changed("framework") {
		profile.FrameworksSpecified = true
		for _, raw := range flagFrameworks {
			profile.Frameworks = append(profile.Frameworks, model.FrameworkID(raw))
		}
	}
	if cmd.Flags().Changed("tracker") {
		profile.TrackersSpecified = true
		for _, raw := range flagTrackers {
			profile.Trackers = append(profile.Trackers, model.TrackerID(raw))
		}
	}
	if cmd.Flags().Changed("docs") {
		profile.DocsSpecified = true
		for _, raw := range flagDocs {
			profile.Docs = append(profile.Docs, model.DocsID(raw))
		}
	}
	if cmd.Flags().Changed("concern") {
		profile.ConcernsSpecified = true
		for _, raw := range flagConcerns {
			profile.Concerns = append(profile.Concerns, model.ConcernID(raw))
		}
	}
	if profile.IsZero() {
		return nil
	}
	return profile
}
