package report

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/FacundoPasqua/qates/internal/components/doctor"
)

type AdoptionOptions struct {
	ProjectPath string
	Doctor      *doctor.Report
	Now         time.Time
}

type AdoptionReport struct {
	GeneratedAt    time.Time           `json:"generated_at"`
	ProjectPath    string              `json:"project_path"`
	Installed      bool                `json:"installed"`
	Preset         string              `json:"preset,omitempty"`
	Agents         []string            `json:"agents,omitempty"`
	SkillsCount    int                 `json:"skills_count,omitempty"`
	WorkflowsCount int                 `json:"workflows_count,omitempty"`
	VerifyLevel    string              `json:"verify_level"`
	DoctorScore    int                 `json:"doctor_score"`
	Enforcement    EnforcementAdoption `json:"enforcement"`
	MCP            MCPAdoption         `json:"mcp"`
	Violations     ViolationsSummary   `json:"violations"`
	// Usage is the aggregated opt-in usage metrics (delegations,
	// artifacts, measured durations). Nil — and omitted from JSON —
	// when tracking is off or the log holds no events.
	Usage              *UsageSummary           `json:"usage,omitempty"`
	Recommendations    []doctor.Recommendation `json:"recommendations,omitempty"`
	AdoptionLevel      string                  `json:"adoption_level"`
	AdoptionConfidence string                  `json:"adoption_confidence"`
}

type EnforcementAdoption struct {
	Checked bool `json:"checked"`
	InSync  bool `json:"in_sync"`
	Drift   int  `json:"drift"`
}

type MCPAdoption struct {
	Installed []string `json:"installed,omitempty"`
	Missing   []string `json:"missing,omitempty"`
}

type ViolationsSummary struct {
	Path       string `json:"path"`
	Total      int    `json:"total"`
	Last7Days  int    `json:"last_7_days"`
	Last30Days int    `json:"last_30_days"`
}

func RunAdoption(opts AdoptionOptions) (*AdoptionReport, error) {
	if opts.Doctor == nil {
		return nil, fmt.Errorf("doctor report is required")
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	projectPath := opts.ProjectPath
	if projectPath == "" {
		projectPath = opts.Doctor.ProjectPath
	}

	q := opts.Doctor.QATES
	agents := make([]string, 0, len(q.Agents))
	for _, a := range q.Agents {
		agents = append(agents, string(a))
	}

	rep := &AdoptionReport{
		GeneratedAt:     opts.Now,
		ProjectPath:     projectPath,
		Installed:       q.Installed,
		Preset:          string(q.Preset),
		Agents:          agents,
		SkillsCount:     q.SkillsCount,
		WorkflowsCount:  q.WorkflowsCount,
		VerifyLevel:     opts.Doctor.VerifyLevel,
		DoctorScore:     opts.Doctor.Score,
		Enforcement:     enforcementAdoption(opts.Doctor.Enforcement),
		MCP:             mcpAdoption(opts.Doctor.MCP),
		Violations:      readViolations(opts.Now),
		Recommendations: opts.Doctor.Recommendations,
	}
	rep.Usage = ReadUsage(opts.Now, rep.Violations)
	rep.AdoptionLevel = classifyAdoption(rep)
	rep.AdoptionConfidence = classifyConfidence(rep)
	return rep, nil
}

func enforcementAdoption(e doctor.EnforcementSection) EnforcementAdoption {
	out := EnforcementAdoption{Checked: e.Checked, InSync: e.AllInSync()}
	for _, s := range e.Statuses {
		out.Drift += len(s.MissingCommands) + len(s.ExtraCommands)
	}
	return out
}

func mcpAdoption(checks []doctor.MCPCheck) MCPAdoption {
	var out MCPAdoption
	for _, c := range checks {
		if c.Installed {
			out.Installed = append(out.Installed, c.Name)
		} else {
			out.Missing = append(out.Missing, c.Name)
		}
	}
	return out
}

func classifyAdoption(r *AdoptionReport) string {
	switch {
	case !r.Installed:
		return "not-installed"
	case r.DoctorScore >= 8 && r.VerifyLevel == "full" && r.Enforcement.InSync && r.Violations.Last7Days == 0:
		return "operational"
	case r.DoctorScore >= 6:
		return "active"
	default:
		return "partial"
	}
}

func classifyConfidence(r *AdoptionReport) string {
	switch {
	case !r.Installed:
		return "low"
	case r.VerifyLevel == "full" && r.Enforcement.Checked:
		return "high"
	case r.VerifyLevel == "medium" || r.Enforcement.Checked:
		return "medium"
	default:
		return "low"
	}
}

func readViolations(now time.Time) ViolationsSummary {
	path := violationsLogPath()
	data, err := os.ReadFile(path)
	out := ViolationsSummary{Path: path}
	if err != nil {
		return out
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		out.Total++
		ts, err := time.Parse(time.RFC3339, strings.TrimSpace(strings.Split(line, "|")[0]))
		if err != nil {
			continue
		}
		age := now.Sub(ts)
		if age <= 7*24*time.Hour {
			out.Last7Days++
		}
		if age <= 30*24*time.Hour {
			out.Last30Days++
		}
	}
	return out
}

func violationsLogPath() string {
	if override := os.Getenv("QATES_VIOLATIONS_LOG"); override != "" {
		return override
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".qates-violations.log"
	}
	return filepath.Join(home, ".qates", "violations.log")
}

func (r *AdoptionReport) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func (r *AdoptionReport) WriteHuman(w io.Writer) {
	fmt.Fprintln(w, "QATES Adoption Report")
	fmt.Fprintln(w, strings.Repeat("-", 21))
	fmt.Fprintf(w, "Project path:        %s\n", r.ProjectPath)
	fmt.Fprintf(w, "Adoption level:      %s\n", r.AdoptionLevel)
	fmt.Fprintf(w, "Confidence:          %s\n", r.AdoptionConfidence)
	fmt.Fprintf(w, "Doctor score:        %d/10\n", r.DoctorScore)
	fmt.Fprintf(w, "Verify readiness:    %s\n", r.VerifyLevel)

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Installation:")
	if !r.Installed {
		fmt.Fprintln(w, "  ✗ QATES not installed")
	} else {
		fmt.Fprintf(w, "  ✓ preset=%s agents=%d skills=%d workflows=%d\n",
			r.Preset, len(r.Agents), r.SkillsCount, r.WorkflowsCount)
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Enforcement:")
	if !r.Enforcement.Checked {
		fmt.Fprintln(w, "  • not checked")
	} else if r.Enforcement.InSync {
		fmt.Fprintln(w, "  ✓ in sync")
	} else {
		fmt.Fprintf(w, "  ✗ drift detected (%d item(s))\n", r.Enforcement.Drift)
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "MCP:")
	fmt.Fprintf(w, "  Installed: %s\n", joinOrNone(r.MCP.Installed))
	fmt.Fprintf(w, "  Missing:   %s\n", joinOrNone(r.MCP.Missing))

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Violations:")
	fmt.Fprintf(w, "  Total:      %d\n", r.Violations.Total)
	fmt.Fprintf(w, "  Last 7d:    %d\n", r.Violations.Last7Days)
	fmt.Fprintf(w, "  Last 30d:   %d\n", r.Violations.Last30Days)

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage (opt-in tracking):")
	if r.Usage == nil {
		fmt.Fprintln(w, "  • no usage data — enable with `qates install --usage-tracking`")
	} else {
		fmt.Fprintf(w, "  Events:           %d (%s)\n", r.Usage.EventsTotal, r.Usage.Path)
		fmt.Fprintf(w, "  Delegations 7d:   %d   30d: %d\n", r.Usage.Last7Days.Delegations, r.Usage.Last30Days.Delegations)
		fmt.Fprintf(w, "  Artifacts   7d:   %d   30d: %d\n", r.Usage.Last7Days.Artifacts, r.Usage.Last30Days.Artifacts)
		fmt.Fprintf(w, "  Test runs   7d:   %d   30d: %d\n", r.Usage.Last7Days.TestRuns, r.Usage.Last30Days.TestRuns)
		if rate := r.Usage.Last30Days.DelegationRate; rate != nil {
			fmt.Fprintf(w, "  Delegation rate (30d): %.0f%%\n", *rate*100)
		}
		for _, a := range r.Usage.Last30Days.Agents {
			line := fmt.Sprintf("  %-18s tasks=%d artifacts=%d", a.Agent, a.Delegations, a.Artifacts)
			if a.DurationsMeasured > 0 {
				line += fmt.Sprintf(" mean=%.0fs median=%.0fs (measured)", a.MeanDurationSeconds, a.MedianDurationSeconds)
			}
			fmt.Fprintln(w, line)
		}
	}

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
}

func joinOrNone(xs []string) string {
	if len(xs) == 0 {
		return "(none)"
	}
	return strings.Join(xs, ", ")
}
