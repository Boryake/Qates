// Package doctor runs a readiness diagnostic across the current project:
// stack detection, tool availability, QATES install state, MCP configuration,
// and an overall verify readiness level. The goal is a single command that
// tells the user (and any observing PM) whether the environment is set up to
// run the full agentic QA loop.
package doctor

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/components/enforcement"
	"github.com/FacundoPasqua/qates/internal/components/frameworks"
	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/state"
)

// Options controls what doctor checks. The zero value is sensible: scan the
// current working directory with default tool list and a 3s per-tool timeout.
type Options struct {
	ProjectPath string
	Tools       []string      // override the default tool list
	Timeout     time.Duration // per-tool invocation cap
}

// Run executes the diagnostic and returns a Report. It never returns an error
// for missing tools or absent state — those are represented as fields in the
// report. An error is returned only for unrecoverable I/O problems (e.g. the
// project path does not exist).
func Run(ctx context.Context, opts Options) (*Report, error) {
	if opts.ProjectPath == "" {
		opts.ProjectPath = "."
	}
	if opts.Timeout == 0 {
		opts.Timeout = 3 * time.Second
	}
	if len(opts.Tools) == 0 {
		opts.Tools = defaultTools()
	}

	abs, err := absPath(opts.ProjectPath)
	if err != nil {
		return nil, err
	}
	// Missing project paths are REPORTED, not fatal — doctor is a diagnostic,
	// not a validator. A prior refactor made doctor panic on a missing
	// package.json which broke CI dashboards; we never want a gap to bubble
	// up as an error.
	projectExists := true
	if _, err := os.Stat(abs); err != nil {
		if os.IsNotExist(err) {
			projectExists = false
		} else {
			return nil, err
		}
	}

	r := &Report{
		ProjectPath:   abs,
		ProjectExists: projectExists,
		StartedAt:     time.Now(),
	}

	r.Stack = detectStack(abs)
	r.Tools = checkTools(ctx, abs, opts.Tools, opts.Timeout)
	r.QATES = readQATESState()
	r.MCP = checkMCPServers(r.Stack)
	r.Enforcement = checkEnforcement(r.QATES)
	r.VerifyLevel = deriveVerifyLevel(r.Stack, r.Tools)
	r.Score = computeScore(r)
	r.Recommendations = recommendationsForReport(r)
	r.FinishedAt = time.Now()

	return r, nil
}

// detectStack wraps frameworks.Detect and also infers languages from project files.
func detectStack(projectPath string) Stack {
	s := Stack{
		Frameworks: frameworks.Detect(projectPath),
	}
	s.Languages = detectLanguages(projectPath)
	return s
}

func detectLanguages(projectPath string) []string {
	var langs []string
	if fileExists(projectPath, "package.json") {
		langs = append(langs, "JavaScript/TypeScript")
	}
	if fileExists(projectPath, "go.mod") {
		langs = append(langs, "Go")
	}
	if fileExists(projectPath, "pyproject.toml") || fileExists(projectPath, "requirements.txt") {
		langs = append(langs, "Python")
	}
	if fileExists(projectPath, "pom.xml") || fileExists(projectPath, "build.gradle") || fileExists(projectPath, "build.gradle.kts") {
		langs = append(langs, "Java/Kotlin")
	}
	return langs
}

func readQATESState() QATESState {
	s, err := state.Read()
	if err != nil || s == nil || len(s.InstalledAgents) == 0 {
		return QATESState{Installed: false}
	}
	return QATESState{
		Installed:      true,
		Agents:         s.InstalledAgents,
		Preset:         s.Preset,
		SkillsCount:    len(s.ActiveSkills),
		WorkflowsCount: len(s.ActiveWorkflows),
		UsageTracking:  s.UsageTracking,
		InstalledAt:    s.InstalledAt,
	}
}

// checkEnforcement builds the EnforcementSection of the report. For
// every installed agent we compute a drift view against the preset
// baseline. Unsupported adapters (Cursor, Windsurf, Gemini today) emit
// an informational entry — the user sees why their agent has no
// guards, rather than wondering if something broke.
//
// QATES not installed → Checked=false; the section renders as "not
// applicable" and the score is unaffected.
func checkEnforcement(q QATESState) EnforcementSection {
	if !q.Installed {
		return EnforcementSection{Checked: false}
	}
	section := EnforcementSection{Checked: true}
	for _, agentID := range q.Agents {
		section.Statuses = append(section.Statuses, statusFor(agentID, q.Preset, q.UsageTracking))
	}
	return section
}

// statusFor produces the per-agent EnforcementStatus. Errors from the
// adapter factory or drift computation downgrade to a "could not check"
// note rather than bubbling up — the doctor is a diagnostic, not a
// validator, and a missing settings.json must not fail the command.
//
// usageTracking is the opt-in flag from state.json. Only when it is
// true do we also verify the "qates track" hooks: tracking hooks that
// exist while the flag is false are owned by the uninstall path and
// must NOT be reported as drift.
func statusFor(agentID model.AgentID, preset model.PresetID, usageTracking bool) EnforcementStatus {
	s := EnforcementStatus{Agent: agentID}

	adapter, err := agents.NewAdapter(agentID)
	if err != nil {
		s.Note = fmt.Sprintf("unknown agent (%v)", err)
		return s
	}

	drift, err := enforcement.ComputeDrift(adapter, preset)
	if err != nil {
		s.Supported = true // it would have been checkable; IO hiccup
		s.Note = fmt.Sprintf("could not read settings (%v)", err)
		return s
	}

	s.Supported = drift.Supported
	if !drift.Supported {
		s.Note = "not supported by this agent (no PreToolUse hooks)"
		return s
	}

	s.ExpectedCommands = commandList(drift.Expected)
	s.InstalledCommands = commandList(drift.Installed)
	s.MissingCommands = commandList(drift.Missing)
	s.ExtraCommands = commandList(drift.Extra)
	s.InSync = drift.InSync()

	switch {
	case len(drift.Expected) == 0 && len(drift.Installed) == 0:
		s.Note = "preset opted out — no guards to install"
	case s.InSync && len(drift.Expected) > 0:
		s.Note = fmt.Sprintf("in sync (%d guard(s) installed)", len(drift.Installed))
	case !s.InSync:
		s.Note = fmt.Sprintf("drift detected — %d missing, %d extra (run `qates sync`)",
			len(drift.Missing), len(drift.Extra))
	}

	if usageTracking {
		s.TrackingChecked = true
		td, err := enforcement.ComputeTrackingDrift(adapter)
		switch {
		case err != nil:
			s.TrackingNote = fmt.Sprintf("could not read settings (%v)", err)
		case td.InSync():
			s.TrackingInSync = true
			s.TrackingNote = fmt.Sprintf("in sync (%d hook(s) installed)", len(td.Installed))
		default:
			s.MissingTrackingCommands = commandList(td.Missing)
			s.TrackingNote = fmt.Sprintf("drift detected — %d missing, %d extra (run `qates sync`)",
				len(td.Missing), len(td.Extra))
		}
	}
	return s
}

// commandList projects guards to their Command strings so the report's
// JSON and human output don't leak internals of the Guard struct. We
// prefer short slices over nested objects — doctor output is read by
// humans and grepped by CI, not parsed into typed records.
func commandList(gs []enforcement.Guard) []string {
	if len(gs) == 0 {
		return nil
	}
	out := make([]string, len(gs))
	for i, g := range gs {
		out[i] = g.Command
	}
	return out
}

// deriveVerifyLevel returns the deepest `qates verify` level achievable for
// the detected stack. The hierarchy is intentionally stack-aware:
//   - JS/TS: light=node, medium=node+tsc+eslint, full=medium+playwright
//   - Go:    medium=gofmt, full=gofmt+go (test discovery)
//   - Python: light/medium=python py_compile, full=python+pytest
//
// When multiple stacks are present, report the deepest level any stack can
// exercise. Missing tools lower the level; they do not fail doctor.
func deriveVerifyLevel(stack Stack, tools []ToolCheck) string {
	has := make(map[string]bool, len(tools))
	for _, t := range tools {
		if t.Found {
			has[t.Name] = true
		}
	}
	best := "none"
	if has["node"] && has["tsc"] && has["eslint"] && has["playwright"] {
		best = maxLevel(best, "full")
	}
	if has["node"] && has["tsc"] && has["eslint"] {
		best = maxLevel(best, "medium")
	}
	if has["node"] {
		best = maxLevel(best, "light")
	}
	if stackHasFramework(stack, model.FrameworkGoTest) || containsLanguage(stack, "Go") {
		if has["go"] && has["gofmt"] {
			best = maxLevel(best, "full")
		} else if has["gofmt"] {
			best = maxLevel(best, "medium")
		}
	}
	if stackHasFramework(stack, model.FrameworkPytest) || containsLanguage(stack, "Python") {
		if has["python"] && has["pytest"] {
			best = maxLevel(best, "full")
		} else if has["python"] {
			best = maxLevel(best, "light")
		}
	}
	return best
}

func containsLanguage(stack Stack, needle string) bool {
	for _, lang := range stack.Languages {
		if lang == needle {
			return true
		}
	}
	return false
}

func maxLevel(a, b string) string {
	rank := map[string]int{"none": 0, "light": 1, "medium": 2, "full": 3}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// Stack summarises the project's tech stack as seen by doctor.
type Stack struct {
	Frameworks []model.FrameworkID `json:"frameworks"`
	Languages  []string            `json:"languages"`
}

// QATESState describes what QATES has done to this machine (from state.json).
type QATESState struct {
	Installed      bool            `json:"installed"`
	Agents         []model.AgentID `json:"agents,omitempty"`
	Preset         model.PresetID  `json:"preset,omitempty"`
	SkillsCount    int             `json:"skills_count,omitempty"`
	WorkflowsCount int             `json:"workflows_count,omitempty"`
	// UsageTracking mirrors state.json's opt-in usage-metrics flag.
	// When true, doctor also verifies the "qates track" hooks.
	UsageTracking bool      `json:"usage_tracking,omitempty"`
	InstalledAt   time.Time `json:"installed_at,omitempty"`
}
