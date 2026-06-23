package verify

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestReport_ComputeSummary(t *testing.T) {
	r := &Report{
		Level: LevelMedium,
		Results: []Result{
			{Validator: "tsc", File: "a.ts", Status: StatusPass},
			{Validator: "eslint", File: "a.ts", Status: StatusFail},
			{Validator: "tsc", File: "b.ts", Status: StatusPass},
			{Validator: "eslint", File: "b.ts", Status: StatusToolMissing},
		},
	}
	r.computeSummary()

	if r.LevelName != "medium" {
		t.Errorf("LevelName = %q, want medium", r.LevelName)
	}
	if r.Summary.Total != 4 {
		t.Errorf("Total = %d, want 4", r.Summary.Total)
	}
	if r.Summary.Passed != 2 {
		t.Errorf("Passed = %d, want 2", r.Summary.Passed)
	}
	if r.Summary.Failed != 1 {
		t.Errorf("Failed = %d, want 1", r.Summary.Failed)
	}
	if r.Summary.ToolMissing != 1 {
		t.Errorf("ToolMissing = %d, want 1", r.Summary.ToolMissing)
	}
	if r.Summary.FilesChecked != 2 {
		t.Errorf("FilesChecked = %d, want 2", r.Summary.FilesChecked)
	}
}

func TestReport_HasFailures(t *testing.T) {
	cases := []struct {
		name    string
		results []Result
		want    bool
	}{
		{"all pass", []Result{{Status: StatusPass}, {Status: StatusPass}}, false},
		{"one fail", []Result{{Status: StatusPass}, {Status: StatusFail}}, true},
		{"tool missing only", []Result{{Status: StatusToolMissing}}, false},
		{"empty", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := &Report{Results: c.results}
			r.computeSummary()
			if got := r.HasFailures(); got != c.want {
				t.Errorf("HasFailures = %v, want %v", got, c.want)
			}
		})
	}
}

func TestReport_WriteJSON(t *testing.T) {
	r := &Report{
		Level:      LevelMedium,
		StartedAt:  time.Unix(0, 0),
		FinishedAt: time.Unix(1, 0),
		Results: []Result{
			{Validator: "tsc", File: "a.ts", Status: StatusFail,
				Issues: []Issue{{Line: 3, Column: 5, Rule: "TS2322", Message: "type mismatch"}}},
		},
	}
	r.computeSummary()

	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}
	if parsed["level"] != "medium" {
		t.Errorf("level = %v, want medium", parsed["level"])
	}
	summary := parsed["summary"].(map[string]any)
	if summary["failed"].(float64) != 1 {
		t.Errorf("summary.failed = %v, want 1", summary["failed"])
	}
}

func TestReport_WriteHuman_FailuresSection(t *testing.T) {
	r := &Report{
		Level: LevelMedium,
		Results: []Result{
			{Validator: "tsc", File: "a.ts", Status: StatusFail,
				Message: "type errors",
				Issues:  []Issue{{Line: 3, Rule: "TS2322", Message: "type mismatch"}}},
		},
	}
	r.computeSummary()

	var buf bytes.Buffer
	r.WriteHuman(&buf)
	out := buf.String()

	wantContain := []string{
		"FAILURES",
		"[tsc] a.ts",
		"L3",
		"TS2322",
		"type mismatch",
		"Result: FAIL",
	}
	for _, s := range wantContain {
		if !strings.Contains(out, s) {
			t.Errorf("human output missing %q\n--- output ---\n%s", s, out)
		}
	}
}

func TestReport_WriteHuman_AllPass(t *testing.T) {
	r := &Report{
		Level: LevelLight,
		Results: []Result{
			{Validator: "node-check", File: "a.js", Status: StatusPass},
		},
	}
	r.computeSummary()

	var buf bytes.Buffer
	r.WriteHuman(&buf)
	out := buf.String()

	if !strings.Contains(out, "Result: OK") {
		t.Errorf("expected 'Result: OK' in output, got:\n%s", out)
	}
	if strings.Contains(out, "FAILURES") {
		t.Errorf("unexpected FAILURES section in all-pass output:\n%s", out)
	}
}

func TestReport_WriteHuman_ToolMissingSection(t *testing.T) {
	r := &Report{
		Level: LevelMedium,
		Results: []Result{
			{Validator: "eslint", File: "a.ts", Status: StatusToolMissing,
				Message: "eslint not found"},
		},
	}
	r.computeSummary()

	var buf bytes.Buffer
	r.WriteHuman(&buf)
	out := buf.String()

	if !strings.Contains(out, "TOOLS MISSING") {
		t.Errorf("expected TOOLS MISSING section, got:\n%s", out)
	}
	if !strings.Contains(out, "eslint") {
		t.Errorf("expected eslint mentioned, got:\n%s", out)
	}
	// Tool missing should NOT flip overall result to FAIL.
	if !strings.Contains(out, "Result: OK") {
		t.Errorf("tool-missing should yield OK, got:\n%s", out)
	}
}
