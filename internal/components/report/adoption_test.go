package report

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FacundoPasqua/qates/internal/components/doctor"
	"github.com/FacundoPasqua/qates/internal/model"
)

func TestRunAdoption_Operational(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	logPath := filepath.Join(t.TempDir(), "violations.log")
	t.Setenv("QATES_VIOLATIONS_LOG", logPath)

	dr := &doctor.Report{
		ProjectPath:     "/repo",
		VerifyLevel:     "full",
		Score:           9,
		QATES:           doctor.QATESState{Installed: true, Preset: model.PresetAcceleration, Agents: []model.AgentID{model.AgentClaudeCode}, SkillsCount: 38, WorkflowsCount: 3},
		Enforcement:     doctor.EnforcementSection{Checked: true, Statuses: []doctor.EnforcementStatus{{Agent: model.AgentClaudeCode, Supported: true, InSync: true}}},
		MCP:             []doctor.MCPCheck{{Name: "engram", Installed: true}, {Name: "playwright", Installed: true}},
		Recommendations: nil,
	}

	rep, err := RunAdoption(AdoptionOptions{Doctor: dr, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if rep.AdoptionLevel != "operational" {
		t.Errorf("AdoptionLevel = %q, want operational", rep.AdoptionLevel)
	}
	if rep.AdoptionConfidence != "high" {
		t.Errorf("AdoptionConfidence = %q, want high", rep.AdoptionConfidence)
	}
	if rep.SkillsCount != 38 || rep.WorkflowsCount != 3 {
		t.Errorf("counts not copied from doctor report: %+v", rep)
	}
}

func TestRunAdoption_WithViolations(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	logPath := filepath.Join(t.TempDir(), "violations.log")
	t.Setenv("QATES_VIOLATIONS_LOG", logPath)
	content := strings.Join([]string{
		now.Add(-2*24*time.Hour).Format(time.RFC3339) + " | bash-test-execution | no-delegation | Bash | go test ./... | skipped qa-*",
		now.Add(-20*24*time.Hour).Format(time.RFC3339) + " | stop-audit | no-delegation | Write | foo_test.go | skipped qa-*",
		now.Add(-40*24*time.Hour).Format(time.RFC3339) + " | stop-audit | no-delegation | Write | old_test.go | skipped qa-*",
	}, "\n")
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := RunAdoption(AdoptionOptions{
		Now: now,
		Doctor: &doctor.Report{
			ProjectPath: "/repo",
			VerifyLevel: "full",
			Score:       9,
			QATES:       doctor.QATESState{Installed: true},
			Enforcement: doctor.EnforcementSection{Checked: true, Statuses: []doctor.EnforcementStatus{{Supported: true, InSync: true}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Violations.Total != 3 || rep.Violations.Last7Days != 1 || rep.Violations.Last30Days != 2 {
		t.Fatalf("unexpected violations summary: %+v", rep.Violations)
	}
	if rep.AdoptionLevel == "operational" {
		t.Error("recent violations should prevent operational adoption classification")
	}
}

func TestAdoptionReport_WriteHumanAndJSON(t *testing.T) {
	rep := &AdoptionReport{
		GeneratedAt:        time.Unix(0, 0),
		ProjectPath:        "/repo",
		Installed:          true,
		Preset:             "acceleration",
		Agents:             []string{"claude-code"},
		SkillsCount:        38,
		WorkflowsCount:     3,
		VerifyLevel:        "full",
		DoctorScore:        8,
		AdoptionLevel:      "active",
		AdoptionConfidence: "high",
		Enforcement:        EnforcementAdoption{Checked: true, InSync: true},
		MCP:                MCPAdoption{Installed: []string{"engram"}, Missing: []string{"jira"}},
		Violations:         ViolationsSummary{Total: 2, Last7Days: 1, Last30Days: 2},
		Recommendations:    []doctor.Recommendation{{Severity: "warn", Message: "Configure Jira MCP", Command: "qates doctor"}},
	}

	var human bytes.Buffer
	rep.WriteHuman(&human)
	out := human.String()
	for _, want := range []string{"QATES Adoption Report", "active", "preset=acceleration", "Last 7d:    1", "Configure Jira MCP"} {
		if !strings.Contains(out, want) {
			t.Fatalf("human output missing %q:\n%s", want, out)
		}
	}

	var js bytes.Buffer
	if err := rep.WriteJSON(&js); err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(js.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, js.String())
	}
	if parsed["adoption_level"] != "active" {
		t.Errorf("adoption_level = %v, want active", parsed["adoption_level"])
	}
}
