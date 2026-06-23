package verify

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// Status is the outcome of a single validator run on a single file.
type Status string

const (
	StatusPass    Status = "pass"
	StatusFail    Status = "fail"
	StatusSkipped Status = "skipped"
	// StatusToolMissing means the external tool wasn't found on PATH. We treat
	// this as a soft failure — the user needs to install the tool, but the
	// QATES-generated code itself might be fine.
	StatusToolMissing Status = "tool-missing"
)

// Result is the outcome of one validator running against one file.
type Result struct {
	Validator string        `json:"validator"`
	File      string        `json:"file"`
	Status    Status        `json:"status"`
	Message   string        `json:"message,omitempty"`
	Issues    []Issue       `json:"issues,omitempty"`
	Duration  time.Duration `json:"duration_ns"`
}

// Issue is a single finding reported by a validator (e.g. a syntax error).
type Issue struct {
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
	Rule    string `json:"rule,omitempty"`
	Message string `json:"message"`
}

// SkippedFile is a file that was collected but no validator matched.
type SkippedFile struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Report is the aggregated result of a verification run.
type Report struct {
	Level      Level         `json:"-"`
	LevelName  string        `json:"level"`
	StartedAt  time.Time     `json:"started_at"`
	FinishedAt time.Time     `json:"finished_at"`
	Results    []Result      `json:"results"`
	Skipped    []SkippedFile `json:"skipped,omitempty"`
	Summary    Summary       `json:"summary"`
}

// Summary aggregates counts across Results.
type Summary struct {
	Total        int `json:"total"`
	Passed       int `json:"passed"`
	Failed       int `json:"failed"`
	Skipped      int `json:"skipped"`
	ToolMissing  int `json:"tool_missing"`
	FilesChecked int `json:"files_checked"`
}

func (r *Report) computeSummary() {
	r.LevelName = r.Level.String()
	s := Summary{Total: len(r.Results)}
	files := make(map[string]bool)
	for _, res := range r.Results {
		files[res.File] = true
		switch res.Status {
		case StatusPass:
			s.Passed++
		case StatusFail:
			s.Failed++
		case StatusSkipped:
			s.Skipped++
		case StatusToolMissing:
			s.ToolMissing++
		}
	}
	s.FilesChecked = len(files)
	r.Summary = s
}

// HasFailures returns true if any validator reported a hard failure.
// Tool-missing is NOT considered a failure — it means the user's environment
// is incomplete, not that the generated code is wrong.
func (r *Report) HasFailures() bool {
	return r.Summary.Failed > 0
}

// WriteHuman writes a human-readable report to w.
func (r *Report) WriteHuman(w io.Writer) {
	fmt.Fprintf(w, "=== QATES Verify Report (level=%s) ===\n", r.LevelName)
	fmt.Fprintf(w, "Files checked: %d\n", r.Summary.FilesChecked)
	fmt.Fprintf(w, "Validator runs: %d (pass=%d, fail=%d, skipped=%d, tool-missing=%d)\n\n",
		r.Summary.Total, r.Summary.Passed, r.Summary.Failed, r.Summary.Skipped, r.Summary.ToolMissing)

	// Group failures and tool-missing by file for readability.
	failures := filterByStatus(r.Results, StatusFail)
	missing := filterByStatus(r.Results, StatusToolMissing)

	if len(failures) > 0 {
		fmt.Fprintln(w, "FAILURES")
		fmt.Fprintln(w, "--------")
		for _, res := range failures {
			fmt.Fprintf(w, "  [%s] %s\n", res.Validator, res.File)
			if res.Message != "" {
				fmt.Fprintf(w, "    %s\n", strings.TrimSpace(res.Message))
			}
			for _, iss := range res.Issues {
				loc := ""
				if iss.Line > 0 {
					loc = fmt.Sprintf("L%d", iss.Line)
					if iss.Column > 0 {
						loc += fmt.Sprintf(":%d", iss.Column)
					}
					loc = " " + loc
				}
				rule := ""
				if iss.Rule != "" {
					rule = " [" + iss.Rule + "]"
				}
				fmt.Fprintf(w, "    -%s%s %s\n", loc, rule, iss.Message)
			}
		}
		fmt.Fprintln(w)
	}

	if len(missing) > 0 {
		fmt.Fprintln(w, "TOOLS MISSING (install these to get full coverage)")
		fmt.Fprintln(w, "---------------------------------------------------")
		tools := make(map[string]bool)
		for _, res := range missing {
			tools[res.Validator] = true
		}
		names := make([]string, 0, len(tools))
		for t := range tools {
			names = append(names, t)
		}
		sort.Strings(names)
		for _, t := range names {
			fmt.Fprintf(w, "  - %s\n", t)
		}
		fmt.Fprintln(w)
	}

	if len(r.Skipped) > 0 {
		fmt.Fprintln(w, "SKIPPED FILES")
		fmt.Fprintln(w, "-------------")
		for _, sf := range r.Skipped {
			fmt.Fprintf(w, "  %s — %s\n", sf.Path, sf.Reason)
		}
		fmt.Fprintln(w)
	}

	if r.HasFailures() {
		fmt.Fprintln(w, "Result: FAIL")
	} else {
		fmt.Fprintln(w, "Result: OK")
	}
}

// WriteJSON writes the report as indented JSON.
func (r *Report) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func filterByStatus(results []Result, status Status) []Result {
	var out []Result
	for _, r := range results {
		if r.Status == status {
			out = append(out, r)
		}
	}
	return out
}
