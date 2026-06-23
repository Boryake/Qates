package qaagents

import (
	"fmt"

	"github.com/FacundoPasqua/qates/internal/model"
)

// Orchestrator manages workflow execution by delegating to QA agents.
type Orchestrator struct {
	registry *Registry
}

// NewOrchestrator creates an orchestrator backed by the given registry.
func NewOrchestrator(r *Registry) *Orchestrator {
	return &Orchestrator{registry: r}
}

// Plan represents a resolved execution plan for a workflow.
type Plan struct {
	Workflow *Workflow
	Phases   []Phase
}

// Phase is a group of agents that can execute concurrently.
type Phase struct {
	Agents []*QAAgent
}

// Resolve takes a workflow ID and returns an execution plan with parallel phases grouped.
func (o *Orchestrator) Resolve(workflowID model.WorkflowID) (*Plan, error) {
	wf := o.registry.GetWorkflow(workflowID)
	if wf == nil {
		return nil, fmt.Errorf("unknown workflow: %s", workflowID)
	}

	var phases []Phase
	var currentParallel []*QAAgent

	for _, step := range wf.Steps {
		agent := o.registry.GetAgent(step.Agent)
		if agent == nil {
			return nil, fmt.Errorf("unknown agent %s in workflow %s", step.Agent, workflowID)
		}

		if step.Parallel {
			currentParallel = append(currentParallel, agent)
		} else {
			// Flush any accumulated parallel agents as a single phase
			if len(currentParallel) > 0 {
				phases = append(phases, Phase{Agents: currentParallel})
				currentParallel = nil
			}
			// Sequential step = its own phase
			phases = append(phases, Phase{Agents: []*QAAgent{agent}})
		}
	}

	// Flush remaining parallel agents
	if len(currentParallel) > 0 {
		phases = append(phases, Phase{Agents: currentParallel})
	}

	return &Plan{Workflow: wf, Phases: phases}, nil
}
