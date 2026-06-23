// Package installer contains the single source of truth for "install QATES
// into an AI agent". Both the CLI (`qates install`) and the TUI wizard must
// go through Run — diverging those paths is what caused P0 #1 in the
// 2026-04-18 deep analysis (TUI was missing workflows, persona, memory gate,
// ActiveWorkflows persistence, and the memory status line).
//
// Run is deliberately procedural and prints progress to opts.Out so the TUI
// and CLI can both show the same narrative. Callers that want a quiet run
// should pass io.Discard.
package installer

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/components/enforcement"
	"github.com/FacundoPasqua/qates/internal/components/frameworks"
	"github.com/FacundoPasqua/qates/internal/components/mcp"
	"github.com/FacundoPasqua/qates/internal/components/memory"
	"github.com/FacundoPasqua/qates/internal/components/persona"
	"github.com/FacundoPasqua/qates/internal/components/profile"
	"github.com/FacundoPasqua/qates/internal/components/skills"
	"github.com/FacundoPasqua/qates/internal/components/subagents"
	"github.com/FacundoPasqua/qates/internal/components/workflows"
	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/qaagents"
	"github.com/FacundoPasqua/qates/internal/state"
)

// Options controls a single install invocation.
type Options struct {
	// AgentID is the target AI coding agent (claude-code, cursor, ...).
	AgentID model.AgentID
	// PresetID is the skill preset (foundation, acceleration, optimization).
	PresetID model.PresetID
	// Profile scopes the preset to the concrete project/tooling context. Nil
	// preserves legacy preset behaviour.
	Profile *model.ProjectProfile
	// SkipMemoryGate bypasses the Acceleration+ memory requirement. Useful
	// for CI and air-gapped runs. CLI exposes this as --skip-memory-gate.
	SkipMemoryGate bool
	// SkipEnforcement disables installation of the PreToolUse guards that
	// block non-delegated test writes. Off by default so enforcement ships
	// whenever the preset opts into it. CLI exposes this as --no-enforcement.
	//
	// Intended for: CI/air-gapped runs, debugging the guard itself, and
	// users who explicitly do not want agent-side hooks. Adapters that
	// silently no-op (Cursor, Windsurf, Gemini) ignore the flag.
	SkipEnforcement bool
	// UsageTracking enables the opt-in usage-metrics hooks: PreToolUse +
	// PostToolUse hooks that append privacy-safe events (qa-* delegations,
	// test artifacts, test runs — no paths, no commands, no content) to
	// ~/.qates/usage.jsonl. Off by default; CLI exposes this as
	// --usage-tracking. Claude Code only — adapters without the hook
	// model skip silently.
	UsageTracking bool
	// SkipMCPAutoInstall disables automatic install of MCP servers
	// (Playwright today). Off by default in Acceleration+ because those
	// tiers assume the agent will drive browser automation end-to-end.
	// CLI exposes this as --no-mcp-autoinstall. Foundation always skips
	// regardless of this flag.
	SkipMCPAutoInstall bool
	// Out receives human-readable progress messages. Pass os.Stdout for CLI,
	// a bytes.Buffer or similar for TUI capture, or io.Discard to silence.
	Out io.Writer
}

// Result summarises what a successful install produced. Useful for the TUI
// to render the final summary screen without having to re-derive anything.
type Result struct {
	Adapter               agents.Adapter
	SkillIDs              []model.SkillID
	WorkflowIDs           []model.WorkflowID
	MemoryStatus          memory.Status
	MemoryStatusLine      string
	EnforcementStatusLine string
	UsageStatusLine       string
	MCPStatusLine         string
	Profile               *model.ProjectProfile
	PrunedSkillIDs        []model.SkillID
}

// ErrMemoryGate is returned when the memory backend requirement fails and
// --skip-memory-gate is not set. Callers can type-assert to surface the gate
// message prominently (TUI shows a dedicated screen).
var ErrMemoryGate = errors.New("memory gate failed")

// Run performs the full install pipeline. See package doc for why this is
// the single entry point.
func Run(opts Options) (*Result, error) {
	if opts.Out == nil {
		opts.Out = io.Discard
	}

	// Reject unknown presets at the boundary so the install doesn't
	// silently produce a garbage state (e.g. preset "custom" used to fall
	// through to AllSkills with a misleading label — see Sprint 1 fixes).
	if !model.IsValidPreset(opts.PresetID) {
		return nil, fmt.Errorf("unsupported preset %q (want one of: foundation, acceleration, optimization)",
			opts.PresetID)
	}

	adapter, err := agents.NewAdapter(opts.AgentID)
	if err != nil {
		return nil, fmt.Errorf("unsupported agent %q: %w", opts.AgentID, err)
	}

	if _, _, found := adapter.Detect(); !found {
		return nil, fmt.Errorf("agent %q not found on system — install it first", adapter.Name())
	}

	// Memory gate — blocks at Acceleration+ unless skipped.
	memStatus := memory.Detect()
	if !opts.SkipMemoryGate {
		if ok, msg := memory.Gate(opts.PresetID, memStatus); !ok {
			return nil, fmt.Errorf("%w:\n\n%s", ErrMemoryGate, msg)
		}
	}

	// Materialize the Layer 2 file store ahead of time so agents don't race
	// on mkdir during parallel workflow steps. Re-detect afterwards so the
	// status line reflects the post-materialize state.
	if home, herr := os.UserHomeDir(); herr == nil {
		if _, err := memory.EnsureFileStore(home); err != nil {
			fmt.Fprintf(opts.Out, "⚠ could not create ~/.qates/memory/: %v\n", err)
		} else {
			memStatus = memory.Detect()
		}
	}

	effectiveProfile := model.ProjectProfile{}
	if opts.Profile != nil {
		effectiveProfile = *opts.Profile
	}
	var profileForState *model.ProjectProfile
	if opts.Profile != nil && !effectiveProfile.IsZero() {
		profileCopy := effectiveProfile
		profileForState = &profileCopy
	}
	resolved := profile.ResolveSkills(opts.PresetID, effectiveProfile)
	profileLabel := "standard preset"
	if profileForState != nil {
		profileLabel = "project profile"
	}

	fmt.Fprintln(opts.Out, "QATES install")
	fmt.Fprintf(opts.Out, "  Agent:   %s\n", adapter.Name())
	fmt.Fprintf(opts.Out, "  Preset:  %s\n", opts.PresetID)
	fmt.Fprintf(opts.Out, "  Profile: %s\n", profileLabel)

	// 1. Skills
	if err := skills.InjectSkillIDs(adapter, resolved.Skills); err != nil {
		return nil, fmt.Errorf("skill injection failed: %w", err)
	}
	skillIDs := resolved.Skills
	fmt.Fprintf(opts.Out, "  ✓ Skills: %d injected", len(skillIDs))
	if len(resolved.Pruned) > 0 {
		fmt.Fprintf(opts.Out, " (%d pruned by profile)", len(resolved.Pruned))
	}
	fmt.Fprintln(opts.Out)

	// 2. Workflows
	if err := workflows.Inject(adapter, opts.PresetID); err != nil {
		return nil, fmt.Errorf("workflow injection failed: %w", err)
	}
	fmt.Fprintln(opts.Out, "  ✓ Workflows injected")

	// 2b. Sub-agent files — what makes qa-* invocable as subagent_type
	// via the Agent tool. Without this step, the orchestrator prompt
	// advertises agents the host harness cannot resolve. Adapters that
	// don't expose an AgentsDir (Cursor/Windsurf/Gemini) short-circuit
	// inside the component; we report the count only when something
	// was actually written.
	if err := subagents.Inject(adapter, opts.PresetID); err != nil {
		return nil, fmt.Errorf("subagent injection failed: %w", err)
	}
	if adapter.AgentsDir() != "" {
		fmt.Fprintln(opts.Out, "  ✓ Sub-agent files registered (qa-* invocable via Agent tool)")
	}

	// 3. Persona (QA agents + orchestrator into system prompt)
	if err := persona.InjectWithSkills(adapter, opts.PresetID, skillIDs); err != nil {
		return nil, fmt.Errorf("persona injection failed: %w", err)
	}
	fmt.Fprintln(opts.Out, "  ✓ QA agents injected into system prompt")

	// 4. Memory status line — surfaces which backend the agents will use.
	statusLine := MemoryStatusLine(memStatus)
	fmt.Fprintln(opts.Out, "  ✓ "+statusLine)

	// 5. Enforcement — agent-side PreToolUse hooks that mechanically block
	// non-delegated test writes. The orchestrator persona ASKS the agent to
	// delegate; enforcement makes non-delegation actually fail. For Foundation
	// the component returns empty guards and only runs Remove() internally,
	// so teams learning the habit are not gated. Unsupported adapters
	// (Cursor/Windsurf/Gemini) short-circuit inside the component — we
	// don't branch here on agent ID.
	enforcementLine := "Enforcement: skipped (--no-enforcement)"
	if !opts.SkipEnforcement {
		if err := enforcement.Inject(adapter, opts.PresetID); err != nil {
			return nil, fmt.Errorf("enforcement injection failed: %w", err)
		}
		enforcementLine = enforcement.StatusLine(adapter, opts.PresetID)
	}
	fmt.Fprintln(opts.Out, "  ✓ "+enforcementLine)

	// 5b. Usage tracking — opt-in telemetry hooks (`qates track …`).
	// When enabled we inject; when disabled we actively remove, so
	// re-installing without the flag is the documented way to turn
	// tracking off. Idempotent either way. CRITICAL CONTRACT: sync
	// (internal/cli/sync.go) must mirror this injection — see the
	// contract note there.
	if opts.UsageTracking {
		if err := enforcement.InjectTracking(adapter); err != nil {
			return nil, fmt.Errorf("usage tracking injection failed: %w", err)
		}
	} else {
		if err := enforcement.RemoveTracking(adapter); err != nil {
			return nil, fmt.Errorf("usage tracking removal failed: %w", err)
		}
	}
	usageLine := enforcement.TrackingStatusLine(adapter, opts.UsageTracking)
	fmt.Fprintln(opts.Out, "  ✓ "+usageLine)

	// 6. MCP auto-install — Playwright MCP is fetched for Acceleration+
	// so the qa-automator can call browser_snapshot / browser_click during
	// test design instead of flying blind on selectors. Foundation users
	// still get the detect-only doctor row, but we never touch their
	// machine without an explicit opt-in. Errors here downgrade to a
	// warning — we don't want a network hiccup to fail the whole install.
	mcpLine := "Playwright MCP: skipped (--no-mcp-autoinstall)"
	if !opts.SkipMCPAutoInstall {
		outcome, mcpErr := mcp.EnsurePlaywright(adapter, opts.PresetID, opts.Out)
		if mcpErr != nil {
			fmt.Fprintf(opts.Out, "  ⚠ Playwright MCP install failed: %v\n", mcpErr)
			mcpLine = "Playwright MCP: install failed (see warning above)"
		} else {
			mcpLine = mcp.StatusLine(outcome)
		}
	}
	fmt.Fprintln(opts.Out, "  ✓ "+mcpLine)

	// 7. Persist state with ActiveWorkflows populated (doctor/sync rely on it).
	reg := qaagents.NewRegistry()
	activeWorkflows := reg.WorkflowsForPreset(opts.PresetID)
	workflowIDs := make([]model.WorkflowID, len(activeWorkflows))
	for i, w := range activeWorkflows {
		workflowIDs[i] = w.ID
	}

	// Accumulate installed agents across reinstalls and multi-agent setups.
	// Previous behaviour (Sprint 1 fix): InstalledAgents was clobbered to a
	// singleton slice on every install, so installing claude-code then cursor
	// left state.json with only cursor — the first install became orphaned
	// and `qates doctor` reported stale data. Dedupe to keep reinstalls
	// idempotent.
	installedAgents := []model.AgentID{opts.AgentID}
	if prior, rerr := state.Read(); rerr == nil && prior != nil {
		seen := map[model.AgentID]bool{opts.AgentID: true}
		for _, id := range prior.InstalledAgents {
			if !seen[id] {
				installedAgents = append(installedAgents, id)
				seen[id] = true
			}
		}
	}

	// Detect frameworks in the project so doctor / future scoping (chip 3 —
	// project discovery) can work off persisted state instead of re-running
	// detection every check. Pre-2026-04-27 the field was hardcoded to nil
	// in the install path: doctor recomputed it fresh every time, but the
	// state.json that downstream tools (sync, future qates report) read was
	// stuck at "detected_frameworks: null". Cheap to populate at install
	// time — frameworks.Detect is just file reads.
	var detectedFrameworks []model.FrameworkID
	if cwd, werr := os.Getwd(); werr == nil {
		detectedFrameworks = frameworks.Detect(cwd)
	}

	st := &state.State{
		InstalledAgents:    installedAgents,
		Preset:             opts.PresetID,
		Profile:            profileForState,
		ActiveSkills:       skillIDs,
		ActiveWorkflows:    workflowIDs,
		DetectedFrameworks: detectedFrameworks,
		UsageTracking:      opts.UsageTracking,
	}
	if err := state.Write(st); err != nil {
		return nil, fmt.Errorf("failed to save state: %w", err)
	}

	return &Result{
		Adapter:               adapter,
		SkillIDs:              skillIDs,
		WorkflowIDs:           workflowIDs,
		MemoryStatus:          memStatus,
		MemoryStatusLine:      statusLine,
		EnforcementStatusLine: enforcementLine,
		UsageStatusLine:       usageLine,
		MCPStatusLine:         mcpLine,
		Profile:               profileForState,
		PrunedSkillIDs:        resolved.Pruned,
	}, nil
}

// MemoryStatusLine renders a one-line human summary of the active memory
// backend. Lives here (not in the memory package) because the wording is
// install-specific — the memory package stays framework-agnostic.
func MemoryStatusLine(s memory.Status) string {
	switch s.Active() {
	case memory.BackendEngram:
		return "Memory: engram MCP (semantic search enabled)"
	case memory.BackendFile:
		return "Memory: file store at " + s.FilePath + " (install engram MCP for semantic search)"
	default:
		return "Memory: unavailable — agents will run without persistence"
	}
}
