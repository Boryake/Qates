package qaagents

import (
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

func TestNewRegistryCreatesAllAgents(t *testing.T) {
	r := NewRegistry()

	allIDs := model.AllQAAgents()
	if len(allIDs) != 5 {
		t.Fatalf("expected 5 QA agent IDs, got %d", len(allIDs))
	}

	for _, id := range allIDs {
		if r.GetAgent(id) == nil {
			t.Errorf("registry missing agent %q", id)
		}
	}
}

// TestAllAgentsPinAModel pins that every registered agent declares its
// Claude Code frontmatter model explicitly. The injection layer falls
// back to sonnet on empty, but the registry is where the choice should
// be visible and tunable — an empty value here means someone added an
// agent without deciding its model.
func TestAllAgentsPinAModel(t *testing.T) {
	r := NewRegistry()
	for _, id := range model.AllQAAgents() {
		a := r.GetAgent(id)
		if a == nil {
			t.Fatalf("registry missing agent %q", id)
		}
		if a.Model != "sonnet" {
			t.Errorf("agent %q Model = %q, want \"sonnet\"", id, a.Model)
		}
	}
}

func TestGetAgentReturnsCorrectAgent(t *testing.T) {
	r := NewRegistry()

	tests := []struct {
		id   model.QAAgentID
		name string
	}{
		{model.QAAgentAnalyst, "QA Analyst"},
		{model.QAAgentTestDesigner, "QA Test Designer"},
		{model.QAAgentAutomator, "QA Automator"},
		{model.QAAgentReviewer, "QA Reviewer"},
		{model.QAAgentOps, "QA Ops"},
	}

	for _, tt := range tests {
		t.Run(string(tt.id), func(t *testing.T) {
			a := r.GetAgent(tt.id)
			if a == nil {
				t.Fatalf("GetAgent(%q) returned nil", tt.id)
			}
			if a.Name != tt.name {
				t.Errorf("agent name = %q, want %q", a.Name, tt.name)
			}
		})
	}
}

func TestGetAgentUnknownReturnsNil(t *testing.T) {
	r := NewRegistry()
	if a := r.GetAgent("nonexistent"); a != nil {
		t.Errorf("expected nil for unknown agent, got %+v", a)
	}
}

func TestGetWorkflowReturnsCorrectWorkflow(t *testing.T) {
	r := NewRegistry()

	tests := []struct {
		id   model.WorkflowID
		name string
	}{
		{model.WorkflowPRGuardian, "PR Guardian"},
		{model.WorkflowSpecToTest, "Spec-to-Test"},
		{model.WorkflowRegressionShield, "Regression Shield"},
		{model.WorkflowBugHunter, "Bug Hunter"},
	}

	for _, tt := range tests {
		t.Run(string(tt.id), func(t *testing.T) {
			w := r.GetWorkflow(tt.id)
			if w == nil {
				t.Fatalf("GetWorkflow(%q) returned nil", tt.id)
			}
			if w.Name != tt.name {
				t.Errorf("workflow name = %q, want %q", w.Name, tt.name)
			}
		})
	}
}

func TestAgentsForPresetFoundation(t *testing.T) {
	r := NewRegistry()
	agents := r.AgentsForPreset(model.PresetFoundation)

	if len(agents) != 2 {
		t.Fatalf("Foundation preset: got %d agents, want 2", len(agents))
	}

	ids := agentIDs(agents)
	assertContains(t, ids, model.QAAgentAnalyst)
	assertContains(t, ids, model.QAAgentAutomator)
}

func TestAgentsForPresetAcceleration(t *testing.T) {
	r := NewRegistry()
	agents := r.AgentsForPreset(model.PresetAcceleration)

	if len(agents) != 4 {
		t.Fatalf("Acceleration preset: got %d agents, want 4", len(agents))
	}

	ids := agentIDs(agents)
	assertContains(t, ids, model.QAAgentAnalyst)
	assertContains(t, ids, model.QAAgentTestDesigner)
	assertContains(t, ids, model.QAAgentAutomator)
	assertContains(t, ids, model.QAAgentReviewer)
}

func TestAgentsForPresetOptimization(t *testing.T) {
	r := NewRegistry()
	agents := r.AgentsForPreset(model.PresetOptimization)

	if len(agents) != 5 {
		t.Fatalf("Optimization preset: got %d agents, want 5", len(agents))
	}
}

func TestWorkflowsForPresetFoundation(t *testing.T) {
	r := NewRegistry()
	wfs := r.WorkflowsForPreset(model.PresetFoundation)

	if len(wfs) != 1 {
		t.Fatalf("Foundation preset: got %d workflows, want 1", len(wfs))
	}
	if wfs[0].ID != model.WorkflowSpecToTest {
		t.Errorf("expected spec-to-test, got %q", wfs[0].ID)
	}
}

func TestWorkflowsForPresetAcceleration(t *testing.T) {
	r := NewRegistry()
	wfs := r.WorkflowsForPreset(model.PresetAcceleration)

	if len(wfs) != 3 {
		t.Fatalf("Acceleration preset: got %d workflows, want 3", len(wfs))
	}
}

func TestWorkflowsForPresetOptimization(t *testing.T) {
	r := NewRegistry()
	wfs := r.WorkflowsForPreset(model.PresetOptimization)

	if len(wfs) != 4 {
		t.Fatalf("Optimization preset: got %d workflows, want 4", len(wfs))
	}
}

func TestAgentSkillAssignments(t *testing.T) {
	r := NewRegistry()

	tests := []struct {
		id        model.QAAgentID
		wantCount int
		mustHave  model.SkillID
	}{
		// Counts include the format layer (2026-04-21) and the Playwright
		// MCP runtime skill (2026-04-21). When moving a skill into or out
		// of an agent's Skills slice, update the count AND document the
		// delta here so the next reviewer sees WHY.
		{model.QAAgentAnalyst, 8, model.SkillPRDAnalyzer},
		{model.QAAgentTestDesigner, 13, model.SkillE2ETestGen},  // +3 format +1 thin-batch (2026-04-27)
		{model.QAAgentAutomator, 19, model.SkillUnitTestGen},    // +3 format +1 mcp-runtime
		{model.QAAgentReviewer, 6, model.SkillCoverageAnalyzer}, // +1 mcp-runtime
		{model.QAAgentOps, 15, model.SkillBugTriage},            // +3 format +1 mcp-runtime +2 token-savers (bug-thin, thin-batch) 2026-04-27
	}

	for _, tt := range tests {
		t.Run(string(tt.id), func(t *testing.T) {
			a := r.GetAgent(tt.id)
			if a == nil {
				t.Fatalf("agent %q not found", tt.id)
			}
			if len(a.Skills) != tt.wantCount {
				t.Errorf("skill count = %d, want %d", len(a.Skills), tt.wantCount)
			}

			found := false
			for _, s := range a.Skills {
				if s == tt.mustHave {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("agent %q missing skill %q", tt.id, tt.mustHave)
			}
		})
	}
}

// --- helpers ---

func agentIDs(agents []*QAAgent) []model.QAAgentID {
	ids := make([]model.QAAgentID, len(agents))
	for i, a := range agents {
		ids[i] = a.ID
	}
	return ids
}

func assertContains(t *testing.T, ids []model.QAAgentID, want model.QAAgentID) {
	t.Helper()
	for _, id := range ids {
		if id == want {
			return
		}
	}
	t.Errorf("expected %q in %v", want, ids)
}
