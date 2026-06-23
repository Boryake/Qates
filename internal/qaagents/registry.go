package qaagents

import "github.com/FacundoPasqua/qates/internal/model"

// Registry holds all QA agent definitions.
type Registry struct {
	agents    map[model.QAAgentID]*QAAgent
	workflows map[model.WorkflowID]*Workflow
}

// NewRegistry creates a registry with all QA agents and workflows.
func NewRegistry() *Registry {
	r := &Registry{
		agents:    make(map[model.QAAgentID]*QAAgent),
		workflows: make(map[model.WorkflowID]*Workflow),
	}
	r.registerAgents()
	r.registerWorkflows()
	return r
}

func (r *Registry) registerAgents() {
	// Model pins the Claude Code agent frontmatter per agent. All five
	// run on sonnet today; the field exists so a single agent can be
	// moved to a different model without touching the injection layer.
	agents := []*QAAgent{
		{
			ID:          model.QAAgentAnalyst,
			Name:        "QA Analyst",
			Description: "Analyzes requirements, generates test plans and risk matrices",
			Model:       "sonnet",
			Skills: []model.SkillID{
				model.SkillPRDAnalyzer, model.SkillTestPlanGen, model.SkillRiskMatrixGen,
				model.SkillJiraTicketReader, model.SkillADOWorkitemReader,
				model.SkillConfluencePublisher,
				model.SkillProjectContextLoader, model.SkillProjectContextSaver,
			},
		},
		{
			ID:          model.QAAgentTestDesigner,
			Name:        "QA Test Designer",
			Description: "Designs test cases: functional, edge, negative, exploratory, contract, data-driven",
			Model:       "sonnet",
			Skills: []model.SkillID{
				model.SkillE2ETestGen, model.SkillAPITestGen,
				model.SkillDataDrivenGen, model.SkillExploratoryGuide,
				model.SkillContractTestGen, model.SkillTestDataGen,
				model.SkillJiraTestcaseLinker, model.SkillADOTestcaseLinker,
				// Format layer — the designer consumes these when producing
				// TCs that the automator will later push to the tracker.
				// format-mirror is the "read before write" protocol; the
				// two testcase templates are the fallbacks it selects
				// between when no mirror target exists.
				model.SkillFormatMirror,
				model.SkillTestcaseFormatDefault, model.SkillTestcaseFormatXray,
				// Thin batch update — when the designer needs to push N
				// linked TCs to Jira after a batch design session, this
				// keeps the agent's chat output aggregated instead of
				// echoing each linked TC verbosely.
				model.SkillJiraThinBatchUpdate,
				model.SkillProjectContextLoader,
			},
		},
		{
			ID:          model.QAAgentAutomator,
			Name:        "QA Automator",
			Description: "Generates automation scripts: unit, integration, e2e, performance, security, a11y",
			Model:       "sonnet",
			Skills: []model.SkillID{
				model.SkillUnitTestGen, model.SkillIntegrationTestGen, model.SkillMobileTestGen,
				model.SkillPlaywrightScaffold, model.SkillCypressScaffold,
				model.SkillAppiumScaffold, model.SkillPostmanScaffold,
				model.SkillPerformanceTestGen, model.SkillSecurityTestGen,
				model.SkillAccessibilityTestGen, model.SkillVisualRegressionGen,
				model.SkillOutputValidator, model.SkillValidationMemory,
				// Playwright MCP runtime — selector discovery and flow
				// debugging via @playwright/mcp. Pairs with playwright-scaffold:
				// scaffold builds the structure, mcp-runtime populates it with
				// selectors that actually resolve against the live app.
				model.SkillPlaywrightMCPRuntime,
				// Format layer — the automator pushes TCs to Jira/ADO as
				// part of Spec-to-Test and Regression Shield. Without
				// format-mirror, it regressively uses hardcoded templates
				// that don't match the project's Xray / custom-field setup.
				model.SkillFormatMirror,
				model.SkillTestcaseFormatDefault, model.SkillTestcaseFormatXray,
				model.SkillProjectContextLoader, model.SkillProjectContextSaver,
			},
		},
		{
			ID:          model.QAAgentReviewer,
			Name:        "QA Reviewer",
			Description: "Reviews PRs for testability, analyzes coverage, selects regression tests",
			Model:       "sonnet",
			Skills: []model.SkillID{
				model.SkillTestabilityReview, model.SkillCoverageAnalyzer, model.SkillRegressionSelect,
				model.SkillCoverageGapTracker, model.SkillProjectContextLoader,
				// Reviewer uses the Playwright MCP to verify that selectors
				// introduced in a PR resolve to exactly one element on the
				// live preview — catches ambiguous getByRole calls before
				// they ship as flaky tests.
				model.SkillPlaywrightMCPRuntime,
			},
		},
		{
			ID:          model.QAAgentOps,
			Name:        "QA Ops",
			Description: "Bug triage, smoke tests, release reports, test maintenance, bug reporting",
			Model:       "sonnet",
			Skills: []model.SkillID{
				model.SkillBugTriage, model.SkillSmokeTestGen,
				model.SkillTestMaintenance, model.SkillReleaseReport,
				model.SkillJiraBugReporter, model.SkillADOBugReporter,
				// Ops uses the Playwright MCP to reproduce failing e2e
				// tests interactively — capture the snapshot + console +
				// network state to attach to the bug report.
				model.SkillPlaywrightMCPRuntime,
				// Format layer — ops files bugs; without format-mirror it
				// applies the default template even when the project uses
				// SEV-style incident bugs with postmortem links. This
				// three-way binding (mirror + default + incident) lets
				// the agent pick correctly per project.
				model.SkillFormatMirror,
				model.SkillBugFormatDefault, model.SkillBugFormatIncident,
				// bug-thin: one-line-per-ticket flavor for batch comments.
				// Default for N>5 ticket updates from a CI / smoke run.
				// Pairs with jira-thin-batch-update below.
				model.SkillBugFormatThin,
				// Thin batch update — for "comment on these 6 tickets with
				// the smoke result". Reduces chat-output verbosity ~15x vs
				// using jira-bug-reporter per ticket. Atlassian Cloud has
				// no bulk API; the optimization is in the agent's chat
				// output, not in the underlying MCP calls.
				model.SkillJiraThinBatchUpdate,
				model.SkillBugPatternMemory, model.SkillFlakyTestMemory,
				model.SkillProjectContextLoader,
			},
		},
	}

	for _, a := range agents {
		r.agents[a.ID] = a
	}
}

func (r *Registry) registerWorkflows() {
	workflows := []*Workflow{
		{
			ID:          model.WorkflowPRGuardian,
			Name:        "PR Guardian",
			Description: "Auto-testing on every PR: review, generate tests, coverage report",
			Steps: []Step{
				{Agent: model.QAAgentReviewer, Parallel: true},
				{Agent: model.QAAgentAutomator, Parallel: true},
				{Agent: model.QAAgentReviewer, Parallel: false}, // coverage after tests
			},
		},
		{
			ID:          model.WorkflowSpecToTest,
			Name:        "Spec-to-Test",
			Description: "From requirements to test cases, automation scripts, and validated output",
			Steps: []Step{
				{Agent: model.QAAgentAnalyst, Parallel: false},
				{Agent: model.QAAgentTestDesigner, Parallel: false},
				{Agent: model.QAAgentAutomator, Parallel: false},
				{Agent: model.QAAgentAutomator, Parallel: false}, // output-validator step
			},
		},
		{
			ID:          model.WorkflowRegressionShield,
			Name:        "Regression Shield",
			Description: "Smart regression: analyze changes, select tests, generate release report",
			Steps: []Step{
				{Agent: model.QAAgentReviewer, Parallel: false},
				{Agent: model.QAAgentAutomator, Parallel: true},
				{Agent: model.QAAgentOps, Parallel: true},
				{Agent: model.QAAgentOps, Parallel: false}, // final report
			},
		},
		{
			ID:          model.WorkflowBugHunter,
			Name:        "Bug Hunter",
			Description: "Proactive bug analysis: triage logs, correlate changes, suggest tests",
			Steps: []Step{
				{Agent: model.QAAgentOps, Parallel: false},
				{Agent: model.QAAgentAnalyst, Parallel: true},
				{Agent: model.QAAgentAutomator, Parallel: true},
			},
		},
	}

	for _, w := range workflows {
		r.workflows[w.ID] = w
	}
}

// GetAgent returns a QA agent by ID.
func (r *Registry) GetAgent(id model.QAAgentID) *QAAgent {
	return r.agents[id]
}

// GetWorkflow returns a workflow by ID.
func (r *Registry) GetWorkflow(id model.WorkflowID) *Workflow {
	return r.workflows[id]
}

// AgentsForPreset returns which QA agents are active for a given preset.
func (r *Registry) AgentsForPreset(preset model.PresetID) []*QAAgent {
	ids := agentIDsForPreset(preset)
	var result []*QAAgent
	for _, id := range ids {
		if a := r.agents[id]; a != nil {
			result = append(result, a)
		}
	}
	return result
}

func agentIDsForPreset(preset model.PresetID) []model.QAAgentID {
	switch preset {
	case model.PresetFoundation:
		return []model.QAAgentID{model.QAAgentAnalyst, model.QAAgentAutomator}
	case model.PresetAcceleration:
		return []model.QAAgentID{
			model.QAAgentAnalyst, model.QAAgentTestDesigner,
			model.QAAgentAutomator, model.QAAgentReviewer,
		}
	case model.PresetOptimization:
		return model.AllQAAgents()
	default:
		// Unknown presets fall back to all agents so downstream consumers
		// never crash on a nil slice. Validation happens at the install
		// boundary via model.IsValidPreset.
		return model.AllQAAgents()
	}
}

// WorkflowsForPreset returns which workflows are active for a given preset.
func (r *Registry) WorkflowsForPreset(preset model.PresetID) []*Workflow {
	var ids []model.WorkflowID
	switch preset {
	case model.PresetFoundation:
		ids = []model.WorkflowID{model.WorkflowSpecToTest}
	case model.PresetAcceleration:
		ids = []model.WorkflowID{
			model.WorkflowSpecToTest, model.WorkflowPRGuardian, model.WorkflowRegressionShield,
		}
	default:
		ids = model.AllWorkflows()
	}

	var result []*Workflow
	for _, id := range ids {
		if w := r.workflows[id]; w != nil {
			result = append(result, w)
		}
	}
	return result
}
