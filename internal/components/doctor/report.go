package doctor

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/FacundoPasqua/qates/internal/model"
)

// Report is the full diagnostic output produced by Run.
type Report struct {
	ProjectPath     string             `json:"project_path"`
	ProjectExists   bool               `json:"project_exists"`
	Stack           Stack              `json:"stack"`
	Tools           []ToolCheck        `json:"tools"`
	QATES           QATESState         `json:"qates"`
	MCP             []MCPCheck         `json:"mcp"`
	Enforcement     EnforcementSection `json:"enforcement"`
	Recommendations []Recommendation   `json:"recommendations,omitempty"`
	VerifyLevel     string             `json:"verify_level"`
	Score           int                `json:"score"`
	StartedAt       time.Time          `json:"started_at"`
	FinishedAt      time.Time          `json:"finished_at"`
}

// Recommendation is an actionable next step surfaced by qates doctor.
// Severity is intentionally coarse: "info", "warn", or "critical".
type Recommendation struct {
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Command  string `json:"command,omitempty"`
}

// EnforcementSection captures the QATES enforcement guards state per
// installed agent. The doctor reports drift between the preset's
// expected guards and what's actually in the adapter's settings file.
//
// Why per-agent: different adapters have different settings paths and
// support levels (Claude Code ships PreToolUse hooks; Cursor/Windsurf/
// Gemini don't today). A single aggregate line would hide that.
type EnforcementSection struct {
	// Checked is true iff we actually performed the drift computation.
	// False when QATES is not installed — there's no "expected" baseline.
	Checked bool `json:"checked"`
	// Statuses holds one entry per installed agent, even unsupported
	// ones (so the report visibly explains why Cursor has no guards).
	Statuses []EnforcementStatus `json:"statuses,omitempty"`
}

// EnforcementStatus is the per-agent drift view. Supported=false means
// the adapter doesn't implement PreToolUse hooks today (not a bug —
// documented limit of the target platform).
type EnforcementStatus struct {
	Agent             model.AgentID `json:"agent"`
	Supported         bool          `json:"supported"`
	InSync            bool          `json:"in_sync"`
	ExpectedCommands  []string      `json:"expected_commands,omitempty"`
	InstalledCommands []string      `json:"installed_commands,omitempty"`
	MissingCommands   []string      `json:"missing_commands,omitempty"`
	ExtraCommands     []string      `json:"extra_commands,omitempty"`
	// Note is a one-line human summary — "in sync", "drift: 2 missing",
	// "not supported", "preset opted out". Duplicates what the JSON
	// carries but keeps the human output clean.
	Note string `json:"note"`

	// Usage-tracking hook drift ("qates track …"). TrackingChecked is
	// true only when state.json has usage_tracking=true — when the
	// opt-in is off, installed track hooks belong to the uninstall
	// path and are deliberately NOT reported as drift.
	TrackingChecked         bool     `json:"tracking_checked,omitempty"`
	TrackingInSync          bool     `json:"tracking_in_sync,omitempty"`
	MissingTrackingCommands []string `json:"missing_tracking_commands,omitempty"`
	TrackingNote            string   `json:"tracking_note,omitempty"`
}

// AllInSync reports whether every supported agent is in sync. Used by
// computeScore to decide whether to subtract points for drift without
// penalising unsupported adapters.
func (e EnforcementSection) AllInSync() bool {
	if !e.Checked {
		return true // nothing to compare against — not a failure
	}
	for _, s := range e.Statuses {
		if s.Supported && !s.InSync {
			return false
		}
	}
	return true
}

// TrackingAllInSync reports whether every agent whose tracking hooks
// were checked (usage_tracking=true in state.json) has them installed.
// Mirrors AllInSync: unchecked agents — tracking disabled or adapter
// unsupported — never count as failures.
func (e EnforcementSection) TrackingAllInSync() bool {
	if !e.Checked {
		return true
	}
	for _, s := range e.Statuses {
		if s.TrackingChecked && !s.TrackingInSync {
			return false
		}
	}
	return true
}

// WriteJSON emits the report as indented JSON.
func (r *Report) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// WriteHuman writes a PM-friendly textual report. The layout matches the
// shape we pitched in the v2 plan: checklist lines, a score, and a single
// line recommendation at the bottom.
func (r *Report) WriteHuman(w io.Writer) {
	fmt.Fprintln(w, "QATES Doctor Report")
	fmt.Fprintln(w, strings.Repeat("-", 19))
	fmt.Fprintf(w, "Project path:     %s\n", r.ProjectPath)
	if !r.ProjectExists {
		fmt.Fprintln(w, "  ⚠ path does not exist — report is limited to global tooling")
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Stack detected:")
	if len(r.Stack.Languages) == 0 && len(r.Stack.Frameworks) == 0 {
		fmt.Fprintln(w, "  (nothing recognised — is this the right directory?)")
	} else {
		if len(r.Stack.Languages) > 0 {
			fmt.Fprintf(w, "  Languages:  %s\n", strings.Join(r.Stack.Languages, ", "))
		}
		if len(r.Stack.Frameworks) > 0 {
			fmt.Fprintf(w, "  Frameworks: %s\n", joinFrameworks(r.Stack.Frameworks))
		}
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Tools available:")
	for _, t := range r.Tools {
		mark := "✗"
		if t.Found {
			mark = "✓"
		}
		line := fmt.Sprintf("  %s %-10s", mark, t.Name)
		if t.Found {
			if t.Version != "" {
				line += " " + t.Version
			}
			if t.Source == "project" {
				line += "  (project-local)"
			}
		} else if t.Required {
			line += "  — required for verify --level medium"
		}
		fmt.Fprintln(w, line)
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "QATES installation:")
	if !r.QATES.Installed {
		fmt.Fprintln(w, "  ✗ not installed (run `qates install --agent <id> --preset foundation`)")
	} else {
		fmt.Fprintf(w, "  ✓ installed — preset: %s\n", r.QATES.Preset)
		if len(r.QATES.Agents) > 0 {
			var agents []string
			for _, a := range r.QATES.Agents {
				agents = append(agents, string(a))
			}
			fmt.Fprintf(w, "    Agents:     %s\n", strings.Join(agents, ", "))
		}
		fmt.Fprintf(w, "    Skills:     %d active\n", r.QATES.SkillsCount)
		fmt.Fprintf(w, "    Workflows:  %d active\n", r.QATES.WorkflowsCount)
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Enforcement (QATES guards):")
	writeEnforcementSection(w, r.Enforcement)

	fmt.Fprintln(w)
	fmt.Fprintln(w, "MCP servers:")
	for _, m := range r.MCP {
		mark := "✗"
		detail := "not detected"
		if m.Installed {
			mark = "✓"
			detail = m.Source
		}
		fmt.Fprintf(w, "  %s %-10s %s\n", mark, m.Name, detail)
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "Verify readiness: %s\n", levelDescription(r.VerifyLevel))

	if len(r.Recommendations) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Recommended actions:")
		for _, rec := range r.Recommendations {
			if rec.Command != "" {
				fmt.Fprintf(w, "  - [%s] %s — `%s`\n", rec.Severity, rec.Message, rec.Command)
			} else {
				fmt.Fprintf(w, "  - [%s] %s\n", rec.Severity, rec.Message)
			}
		}
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "Score: %d/10 — %s\n", r.Score, recommendation(r))
}

// writeEnforcementSection renders the per-agent drift lines. We
// deliberately keep the output compact — one line per agent for the
// headline, nested bullets only when drift exists — because the
// common case is "in sync" and a verbose dump there buries the signal.
func writeEnforcementSection(w io.Writer, e EnforcementSection) {
	if !e.Checked {
		fmt.Fprintln(w, "  (not applicable — QATES is not installed)")
		return
	}
	if len(e.Statuses) == 0 {
		fmt.Fprintln(w, "  (no agents registered to check)")
		return
	}
	for _, s := range e.Statuses {
		mark := "✓"
		if s.Supported && (!s.InSync || (s.TrackingChecked && !s.TrackingInSync)) {
			mark = "✗"
		} else if !s.Supported {
			// Neutral mark for "this agent just doesn't support it" —
			// not a failure, not a success, just an informational.
			mark = "•"
		}
		fmt.Fprintf(w, "  %s %-14s %s\n", mark, s.Agent, s.Note)

		if len(s.MissingCommands) > 0 {
			fmt.Fprintf(w, "      missing: %s\n", strings.Join(s.MissingCommands, ", "))
		}
		if len(s.ExtraCommands) > 0 {
			fmt.Fprintf(w, "      extra:   %s\n", strings.Join(s.ExtraCommands, ", "))
		}
		if s.TrackingChecked {
			fmt.Fprintf(w, "      usage tracking: %s\n", s.TrackingNote)
			if len(s.MissingTrackingCommands) > 0 {
				fmt.Fprintf(w, "        missing: %s\n", strings.Join(s.MissingTrackingCommands, ", "))
			}
		}
	}
}

func joinFrameworks(fws []model.FrameworkID) string {
	out := make([]string, len(fws))
	for i, f := range fws {
		out[i] = string(f)
	}
	return strings.Join(out, ", ")
}

func levelDescription(level string) string {
	switch level {
	case "full":
		return "FULL (syntax + lint/tooling + framework discovery)"
	case "medium":
		return "MEDIUM (syntax + lint/tooling)"
	case "light":
		return "LIGHT (syntax only — install stack tooling for deeper validation)"
	default:
		return "NONE — install stack tooling to enable output validation"
	}
}

// recommendation translates the numeric score into a short human line.
// The advice adapts to whether QATES is already installed — it used to
// always say "run qates install" even when the report clearly showed it
// was installed, which was a credibility hit during demos.
func recommendation(r *Report) string {
	installHint := "run `qates install`"
	if r.QATES.Installed {
		installHint = "run `qates sync` to refresh"
	}
	switch {
	case r.Score >= 9:
		return "ready for agentic QA"
	case r.Score >= 6:
		return "mostly ready — see missing items above"
	case r.Score >= 3:
		return "partial — install tooling and " + installHint
	default:
		return "not ready — review the checklist"
	}
}
