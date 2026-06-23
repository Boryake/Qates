package cli

import (
	"fmt"
	"os"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/components/enforcement"
	"github.com/FacundoPasqua/qates/internal/components/frameworks"
	"github.com/FacundoPasqua/qates/internal/components/persona"
	"github.com/FacundoPasqua/qates/internal/components/profile"
	"github.com/FacundoPasqua/qates/internal/components/skills"
	"github.com/FacundoPasqua/qates/internal/components/subagents"
	"github.com/FacundoPasqua/qates/internal/components/workflows"
	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/qaagents"
	"github.com/FacundoPasqua/qates/internal/state"
	"github.com/spf13/cobra"
)

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Re-sync installed skills, workflows, and orchestrator prompt (after QATES update)",
	RunE:  runSync,
}

// applySync refreshes every file injection `qates install` performs for a
// single adapter. State persistence is handled by runSync after all adapters
// are refreshed so state.json stays in lockstep with the current QATES binary.
//
// Keeping this in sync with install's injection set is critical: if
// install adds a fourth injection (e.g. MCP config) and sync is not
// updated, users running `qates sync` after an upgrade will silently
// miss the new piece and report "my console is stale". We learned this
// the hard way — pre-fix sync only called skills.Inject, so orchestrator
// prompt changes never propagated.
func applySync(adapter agents.Adapter, preset model.PresetID) error {
	return applySyncWithSkills(adapter, preset, skills.ForPreset(preset), false)
}

func applySyncWithSkills(adapter agents.Adapter, preset model.PresetID, skillIDs []model.SkillID, usageTracking bool) error {
	if err := skills.InjectSkillIDs(adapter, skillIDs); err != nil {
		return fmt.Errorf("skill injection failed: %w", err)
	}
	if err := workflows.Inject(adapter, preset); err != nil {
		return fmt.Errorf("workflow injection failed: %w", err)
	}
	// Sub-agent files — no-op for adapters without AgentsDir().
	// Required for Claude Code so `subagent_type: qa-*` resolves.
	if err := subagents.Inject(adapter, preset); err != nil {
		return fmt.Errorf("subagent injection failed: %w", err)
	}
	if err := persona.InjectWithSkills(adapter, preset, skillIDs); err != nil {
		return fmt.Errorf("persona injection failed: %w", err)
	}
	// Enforcement: refresh PreToolUse/Stop hooks so a QATES upgrade
	// that adds/removes guards propagates without a full reinstall.
	// Idempotent — same input produces the same settings.json.
	if err := enforcement.Inject(adapter, preset); err != nil {
		return fmt.Errorf("enforcement injection failed: %w", err)
	}
	// Usage tracking: mirror the install-time injection (CRITICAL
	// CONTRACT — every injection install does, sync must also do).
	// Enabled state comes from state.json; when disabled we actively
	// remove so a stale hook from an older install can't linger.
	if usageTracking {
		if err := enforcement.InjectTracking(adapter); err != nil {
			return fmt.Errorf("usage tracking injection failed: %w", err)
		}
	} else {
		if err := enforcement.RemoveTracking(adapter); err != nil {
			return fmt.Errorf("usage tracking removal failed: %w", err)
		}
	}
	return nil
}

func refreshSyncState(st *state.State, projectPath string) {
	effectiveProfile := model.ProjectProfile{}
	if st.Profile != nil {
		effectiveProfile = *st.Profile
	}
	st.ActiveSkills = profile.ResolveSkills(st.Preset, effectiveProfile).Skills

	reg := qaagents.NewRegistry()
	wfs := reg.WorkflowsForPreset(st.Preset)
	st.ActiveWorkflows = make([]model.WorkflowID, 0, len(wfs))
	for _, wf := range wfs {
		st.ActiveWorkflows = append(st.ActiveWorkflows, wf.ID)
	}

	if projectPath != "" {
		st.DetectedFrameworks = frameworks.Detect(projectPath)
	}
}

func runSync(cmd *cobra.Command, args []string) error {
	st, err := state.Read()
	if err != nil {
		return fmt.Errorf("failed to read state: %w", err)
	}
	if len(st.InstalledAgents) == 0 {
		return fmt.Errorf("no agents installed — run 'qates install' first")
	}

	for _, agentID := range st.InstalledAgents {
		adapter, err := agents.NewAdapter(agentID)
		if err != nil {
			fmt.Printf("  skipping %s: %v\n", agentID, err)
			continue
		}

		fmt.Printf("Syncing %s with [%s] preset...\n", adapter.Name(), st.Preset)
		effectiveProfile := model.ProjectProfile{}
		if st.Profile != nil {
			effectiveProfile = *st.Profile
		}
		skillIDs := profile.ResolveSkills(st.Preset, effectiveProfile).Skills
		if err := applySyncWithSkills(adapter, st.Preset, skillIDs, st.UsageTracking); err != nil {
			return fmt.Errorf("sync failed for %s: %w", adapter.Name(), err)
		}
		fmt.Printf("  ✓ %s synced (skills + workflows + orchestrator + enforcement).\n", adapter.Name())
	}

	cwd, _ := os.Getwd()
	refreshSyncState(st, cwd)
	if err := state.Write(st); err != nil {
		return fmt.Errorf("failed to update state after sync: %w", err)
	}

	return nil
}
