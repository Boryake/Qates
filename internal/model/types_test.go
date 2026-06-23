package model

import "testing"

func TestAllAgents(t *testing.T) {
	agents := AllAgents()
	if len(agents) != 4 {
		t.Fatalf("got %d agents, want 4", len(agents))
	}

	expected := []AgentID{AgentClaudeCode, AgentCursor, AgentWindsurf, AgentGemini}
	for i, id := range expected {
		if agents[i] != id {
			t.Errorf("agents[%d] = %q, want %q", i, agents[i], id)
		}
	}
}

func TestAllSkills(t *testing.T) {
	skills := AllSkills()
	// 43 classic skills + 5 format-layer skills + 1 playwright-mcp-runtime
	// (added 2026-04-21 when the format templates + format-mirror protocol
	// and the Playwright MCP runtime skill landed). If this count drifts,
	// update both the constant and AllSkills() — we've been bitten before
	// by adding a skill and forgetting the list.
	if len(skills) != 51 {
		t.Fatalf("got %d skills, want 51", len(skills))
	}
}

func TestAllWorkflows(t *testing.T) {
	workflows := AllWorkflows()
	if len(workflows) != 4 {
		t.Fatalf("got %d workflows, want 4", len(workflows))
	}
}

func TestAllPresets(t *testing.T) {
	presets := AllPresets()
	if len(presets) != 3 {
		t.Fatalf("got %d presets, want 3", len(presets))
	}
}

// TestIsValidPreset pins the boundary check callers use to reject unknown
// preset IDs (see installer.Run). It also guards against accidentally
// re-introducing PresetCustom without wiring real filtering.
func TestIsValidPreset(t *testing.T) {
	valid := []PresetID{PresetFoundation, PresetAcceleration, PresetOptimization}
	for _, p := range valid {
		if !IsValidPreset(p) {
			t.Errorf("IsValidPreset(%q) = false, want true", p)
		}
	}

	invalid := []PresetID{"", "custom", "CUSTOM", "acceleration ", "optimizaton"}
	for _, p := range invalid {
		if IsValidPreset(p) {
			t.Errorf("IsValidPreset(%q) = true, want false", p)
		}
	}
}

func TestAllQAAgents(t *testing.T) {
	agents := AllQAAgents()
	if len(agents) != 5 {
		t.Fatalf("got %d QA agents, want 5", len(agents))
	}

	// Orchestrator must NOT be included.
	for _, id := range agents {
		if id == QAAgentOrchestrator {
			t.Error("AllQAAgents() must not include the orchestrator")
		}
	}
}

func TestAllFrameworks(t *testing.T) {
	frameworks := AllFrameworks()
	if len(frameworks) != 11 {
		t.Fatalf("got %d frameworks, want 11", len(frameworks))
	}
}

func TestSkillIDPath(t *testing.T) {
	tests := []struct {
		skill SkillID
		want  string
	}{
		{SkillPRDAnalyzer, "planning/prd-analyzer"},
		{SkillUnitTestGen, "development/unit-test-gen"},
		{SkillE2ETestGen, "testing/e2e-test-gen"},
		{SkillBugTriage, "release/bug-triage"},
		{SkillPlaywrightScaffold, "frameworks/playwright-scaffold"},
		{SkillCoverageAnalyzer, "testing/coverage-analyzer"},
		{SkillReleaseReport, "release/release-report-gen"},
		{SkillPerformanceTestGen, "advanced/performance-test-gen"},
		{SkillSecurityTestGen, "advanced/security-test-gen"},
		{SkillJiraTicketReader, "integrations/jira-ticket-reader"},
		{SkillConfluencePublisher, "integrations/confluence-publisher"},
		{SkillProjectContextLoader, "memory/project-context-loader"},
		{SkillBugPatternMemory, "memory/bug-pattern-memory"},
		{SkillFlakyTestMemory, "memory/flaky-test-memory"},
		{SkillCoverageGapTracker, "memory/coverage-gap-tracker"},
	}

	for _, tt := range tests {
		t.Run(string(tt.skill), func(t *testing.T) {
			got := tt.skill.Path()
			if got != tt.want {
				t.Errorf("SkillID(%q).Path() = %q, want %q", tt.skill, got, tt.want)
			}
		})
	}
}

func TestSkillIDPathUnknown(t *testing.T) {
	unknown := SkillID("does-not-exist")
	if got := unknown.Path(); got != "" {
		t.Errorf("unknown skill path = %q, want empty string", got)
	}
}
