package qaagents

import (
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

func TestResolveSpecToTest(t *testing.T) {
	r := NewRegistry()
	o := NewOrchestrator(r)

	plan, err := o.Resolve(model.WorkflowSpecToTest)
	if err != nil {
		t.Fatalf("Resolve(spec-to-test) error: %v", err)
	}

	if len(plan.Phases) != 4 {
		t.Fatalf("got %d phases, want 4", len(plan.Phases))
	}

	// All phases are sequential (1 agent each).
	for i, phase := range plan.Phases {
		if len(phase.Agents) != 1 {
			t.Errorf("phase %d: got %d agents, want 1", i, len(phase.Agents))
		}
	}

	// Verify agent order: analyst -> test-designer -> automator -> automator (validator).
	expected := []model.QAAgentID{
		model.QAAgentAnalyst,
		model.QAAgentTestDesigner,
		model.QAAgentAutomator,
		model.QAAgentAutomator,
	}
	for i, want := range expected {
		got := plan.Phases[i].Agents[0].ID
		if got != want {
			t.Errorf("phase %d agent = %q, want %q", i, got, want)
		}
	}
}

func TestResolvePRGuardian(t *testing.T) {
	r := NewRegistry()
	o := NewOrchestrator(r)

	plan, err := o.Resolve(model.WorkflowPRGuardian)
	if err != nil {
		t.Fatalf("Resolve(pr-guardian) error: %v", err)
	}

	// PR Guardian steps: reviewer(parallel) + automator(parallel) → reviewer(sequential)
	// The two parallel steps form one phase, then the sequential step is its own phase.
	if len(plan.Phases) != 2 {
		t.Fatalf("got %d phases, want 2", len(plan.Phases))
	}

	// First phase: 2 parallel agents.
	if len(plan.Phases[0].Agents) != 2 {
		t.Errorf("phase 0: got %d agents, want 2", len(plan.Phases[0].Agents))
	}

	// Second phase: 1 sequential agent.
	if len(plan.Phases[1].Agents) != 1 {
		t.Errorf("phase 1: got %d agents, want 1", len(plan.Phases[1].Agents))
	}
}

func TestResolveUnknownWorkflow(t *testing.T) {
	r := NewRegistry()
	o := NewOrchestrator(r)

	_, err := o.Resolve("nonexistent")
	if err == nil {
		t.Fatal("expected error for unknown workflow, got nil")
	}
}

func TestResolvePhaseParallelism(t *testing.T) {
	r := NewRegistry()
	o := NewOrchestrator(r)

	tests := []struct {
		workflow   model.WorkflowID
		phaseSizes []int
	}{
		{model.WorkflowSpecToTest, []int{1, 1, 1, 1}},
		{model.WorkflowPRGuardian, []int{2, 1}},
		{model.WorkflowRegressionShield, []int{1, 2, 1}},
		{model.WorkflowBugHunter, []int{1, 2}},
	}

	for _, tt := range tests {
		t.Run(string(tt.workflow), func(t *testing.T) {
			plan, err := o.Resolve(tt.workflow)
			if err != nil {
				t.Fatalf("Resolve(%q) error: %v", tt.workflow, err)
			}

			if len(plan.Phases) != len(tt.phaseSizes) {
				t.Fatalf("got %d phases, want %d", len(plan.Phases), len(tt.phaseSizes))
			}

			for i, wantSize := range tt.phaseSizes {
				if len(plan.Phases[i].Agents) != wantSize {
					t.Errorf("phase %d: got %d agents, want %d", i, len(plan.Phases[i].Agents), wantSize)
				}
			}
		})
	}
}
