package model

// AgentID identifies a supported AI coding agent.
type AgentID string

const (
	AgentClaudeCode AgentID = "claude-code"
	AgentCursor     AgentID = "cursor"
	AgentWindsurf   AgentID = "windsurf"
	AgentGemini     AgentID = "gemini"
)

func AllAgents() []AgentID {
	return []AgentID{AgentClaudeCode, AgentCursor, AgentWindsurf, AgentGemini}
}

// Tier indicates the support level for an agent.
type Tier int

const (
	Tier1 Tier = iota + 1 // Full support
	Tier2                 // Partial support
)

// SkillID identifies an atomic QA skill.
type SkillID string

const (
	// Planning phase
	SkillPRDAnalyzer   SkillID = "prd-analyzer"
	SkillTestPlanGen   SkillID = "test-plan-gen"
	SkillRiskMatrixGen SkillID = "risk-matrix-gen"

	// Development phase
	SkillUnitTestGen        SkillID = "unit-test-gen"
	SkillIntegrationTestGen SkillID = "integration-test-gen"
	SkillTestabilityReview  SkillID = "testability-review"
	SkillOutputValidator    SkillID = "output-validator"

	// Testing phase
	SkillE2ETestGen       SkillID = "e2e-test-gen"
	SkillAPITestGen       SkillID = "api-test-gen"
	SkillRegressionSelect SkillID = "regression-selector"
	SkillExploratoryGuide SkillID = "exploratory-guide"
	SkillCoverageAnalyzer SkillID = "coverage-analyzer"
	SkillMobileTestGen    SkillID = "mobile-test-gen"
	SkillDataDrivenGen    SkillID = "data-driven-test-gen"

	// Release phase
	SkillSmokeTestGen    SkillID = "smoke-test-gen"
	SkillBugTriage       SkillID = "bug-triage"
	SkillTestMaintenance SkillID = "test-maintenance"
	SkillReleaseReport   SkillID = "release-report-gen"

	// Framework scaffolds
	SkillPlaywrightScaffold   SkillID = "playwright-scaffold"
	SkillPlaywrightMCPRuntime SkillID = "playwright-mcp-runtime"
	SkillCypressScaffold      SkillID = "cypress-scaffold"
	SkillAppiumScaffold       SkillID = "appium-scaffold"
	SkillDetoxScaffold        SkillID = "detox-scaffold"
	SkillPostmanScaffold      SkillID = "postman-scaffold"

	// Advanced testing
	SkillPerformanceTestGen   SkillID = "performance-test-gen"
	SkillSecurityTestGen      SkillID = "security-test-gen"
	SkillAccessibilityTestGen SkillID = "accessibility-test-gen"
	SkillVisualRegressionGen  SkillID = "visual-regression-gen"
	SkillContractTestGen      SkillID = "contract-test-gen"
	SkillTestDataGen          SkillID = "test-data-gen"

	// Integrations
	SkillJiraTicketReader    SkillID = "jira-ticket-reader"
	SkillJiraBugReporter     SkillID = "jira-bug-reporter"
	SkillJiraTestcaseLinker  SkillID = "jira-testcase-linker"
	SkillJiraThinBatchUpdate SkillID = "jira-thin-batch-update"
	SkillADOWorkitemReader   SkillID = "ado-workitem-reader"
	SkillADOBugReporter      SkillID = "ado-bug-reporter"
	SkillADOTestcaseLinker   SkillID = "ado-testcase-linker"
	SkillConfluencePublisher SkillID = "confluence-publisher"

	// Format templates (Acceleration+ only) — neutral + platform-specific
	// templates for test cases and bug reports, plus the format-mirror
	// protocol that teaches sub-agents to read existing artifacts before
	// creating new ones. This layer exists to prevent the "QATES template
	// vs project convention" mismatch that required manual TC/bug
	// reformatting after every run.
	SkillTestcaseFormatDefault SkillID = "testcase-format-default"
	SkillTestcaseFormatXray    SkillID = "testcase-format-xray"
	SkillBugFormatDefault      SkillID = "bug-format-default"
	SkillBugFormatIncident     SkillID = "bug-format-incident-style"
	SkillBugFormatThin         SkillID = "bug-thin"
	SkillFormatMirror          SkillID = "format-mirror"

	// Memory (requires engram MCP — graceful degradation when unavailable)
	SkillProjectContextLoader SkillID = "project-context-loader"
	SkillProjectContextSaver  SkillID = "project-context-saver"
	SkillBugPatternMemory     SkillID = "bug-pattern-memory"
	SkillFlakyTestMemory      SkillID = "flaky-test-memory"
	SkillCoverageGapTracker   SkillID = "coverage-gap-tracker"
	SkillValidationMemory     SkillID = "validation-memory"
	// Fallback protocol — referenced by every memory skill as the
	// engram-unavailable path. Ships alongside any memory skill.
	SkillMemoryFallbackProtocol SkillID = "memory-fallback-protocol"
)

func AllSkills() []SkillID {
	return []SkillID{
		SkillPRDAnalyzer, SkillTestPlanGen, SkillRiskMatrixGen,
		SkillUnitTestGen, SkillIntegrationTestGen, SkillTestabilityReview, SkillOutputValidator,
		SkillE2ETestGen, SkillAPITestGen, SkillRegressionSelect,
		SkillExploratoryGuide, SkillCoverageAnalyzer, SkillMobileTestGen, SkillDataDrivenGen,
		SkillSmokeTestGen, SkillBugTriage, SkillTestMaintenance, SkillReleaseReport,
		SkillPlaywrightScaffold, SkillPlaywrightMCPRuntime,
		SkillCypressScaffold, SkillAppiumScaffold, SkillDetoxScaffold, SkillPostmanScaffold,
		SkillPerformanceTestGen, SkillSecurityTestGen, SkillAccessibilityTestGen,
		SkillVisualRegressionGen, SkillContractTestGen, SkillTestDataGen,
		SkillJiraTicketReader, SkillJiraBugReporter, SkillJiraTestcaseLinker,
		SkillJiraThinBatchUpdate,
		SkillADOWorkitemReader, SkillADOBugReporter, SkillADOTestcaseLinker,
		SkillConfluencePublisher,
		SkillTestcaseFormatDefault, SkillTestcaseFormatXray,
		SkillBugFormatDefault, SkillBugFormatIncident, SkillBugFormatThin, SkillFormatMirror,
		SkillProjectContextLoader, SkillProjectContextSaver,
		SkillBugPatternMemory, SkillFlakyTestMemory, SkillCoverageGapTracker,
		SkillValidationMemory, SkillMemoryFallbackProtocol,
	}
}

// SkillPath maps a skill ID to its relative path under the skills/ directory.
func (s SkillID) Path() string {
	paths := map[SkillID]string{
		SkillPRDAnalyzer:            "planning/prd-analyzer",
		SkillTestPlanGen:            "planning/test-plan-gen",
		SkillRiskMatrixGen:          "planning/risk-matrix-gen",
		SkillUnitTestGen:            "development/unit-test-gen",
		SkillIntegrationTestGen:     "development/integration-test-gen",
		SkillTestabilityReview:      "development/testability-review",
		SkillOutputValidator:        "development/output-validator",
		SkillE2ETestGen:             "testing/e2e-test-gen",
		SkillAPITestGen:             "testing/api-test-gen",
		SkillRegressionSelect:       "testing/regression-selector",
		SkillExploratoryGuide:       "testing/exploratory-guide",
		SkillCoverageAnalyzer:       "testing/coverage-analyzer",
		SkillMobileTestGen:          "testing/mobile-test-gen",
		SkillDataDrivenGen:          "testing/data-driven-test-gen",
		SkillSmokeTestGen:           "release/smoke-test-gen",
		SkillBugTriage:              "release/bug-triage",
		SkillTestMaintenance:        "release/test-maintenance",
		SkillReleaseReport:          "release/release-report-gen",
		SkillPlaywrightScaffold:     "frameworks/playwright-scaffold",
		SkillPlaywrightMCPRuntime:   "frameworks/playwright-mcp-runtime",
		SkillCypressScaffold:        "frameworks/cypress-scaffold",
		SkillAppiumScaffold:         "frameworks/appium-scaffold",
		SkillDetoxScaffold:          "frameworks/detox-scaffold",
		SkillPostmanScaffold:        "frameworks/postman-scaffold",
		SkillPerformanceTestGen:     "advanced/performance-test-gen",
		SkillSecurityTestGen:        "advanced/security-test-gen",
		SkillAccessibilityTestGen:   "advanced/accessibility-test-gen",
		SkillVisualRegressionGen:    "advanced/visual-regression-gen",
		SkillContractTestGen:        "advanced/contract-test-gen",
		SkillTestDataGen:            "advanced/test-data-gen",
		SkillJiraTicketReader:       "integrations/jira-ticket-reader",
		SkillJiraBugReporter:        "integrations/jira-bug-reporter",
		SkillJiraTestcaseLinker:     "integrations/jira-testcase-linker",
		SkillJiraThinBatchUpdate:    "integrations/jira-thin-batch-update",
		SkillADOWorkitemReader:      "integrations/ado-workitem-reader",
		SkillADOBugReporter:         "integrations/ado-bug-reporter",
		SkillADOTestcaseLinker:      "integrations/ado-testcase-linker",
		SkillConfluencePublisher:    "integrations/confluence-publisher",
		SkillTestcaseFormatDefault:  "formats/testcase-default",
		SkillTestcaseFormatXray:     "formats/testcase-xray",
		SkillBugFormatDefault:       "formats/bug-default",
		SkillBugFormatIncident:      "formats/bug-incident-style",
		SkillBugFormatThin:          "formats/bug-thin",
		SkillFormatMirror:           "formats/format-mirror",
		SkillProjectContextLoader:   "memory/project-context-loader",
		SkillProjectContextSaver:    "memory/project-context-saver",
		SkillBugPatternMemory:       "memory/bug-pattern-memory",
		SkillFlakyTestMemory:        "memory/flaky-test-memory",
		SkillCoverageGapTracker:     "memory/coverage-gap-tracker",
		SkillValidationMemory:       "memory/validation-memory",
		SkillMemoryFallbackProtocol: "memory/memory-fallback-protocol",
	}
	return paths[s]
}

// WorkflowID identifies a compound QA workflow.
type WorkflowID string

const (
	WorkflowPRGuardian       WorkflowID = "pr-guardian"
	WorkflowSpecToTest       WorkflowID = "spec-to-test"
	WorkflowRegressionShield WorkflowID = "regression-shield"
	WorkflowBugHunter        WorkflowID = "bug-hunter"
)

func AllWorkflows() []WorkflowID {
	return []WorkflowID{WorkflowPRGuardian, WorkflowSpecToTest, WorkflowRegressionShield, WorkflowBugHunter}
}

// PresetID identifies a named skill/workflow bundle mapped to transformation phases.
type PresetID string

const (
	PresetFoundation   PresetID = "foundation"   // Mes 1-2: Quick Wins
	PresetAcceleration PresetID = "acceleration" // Mes 3-4: Build the Engine
	PresetOptimization PresetID = "optimization" // Mes 5-6: New Operating Model
)

// AllPresets returns every supported preset. PresetCustom was intentionally
// removed in Sprint 1 (2026-04-18) — the code never implemented the
// user-filtering it promised, so it silently behaved like Optimization with
// a misleading label. Reintroduce it only when we ship a real
// `--skills a,b,c` flag or a ~/.qates/config.yml filter.
func AllPresets() []PresetID {
	return []PresetID{PresetFoundation, PresetAcceleration, PresetOptimization}
}

// IsValidPreset reports whether id is one of the supported presets. Use
// this at command boundaries (install, sync, doctor) to reject garbage
// input with a clear error instead of falling into a permissive default.
func IsValidPreset(id PresetID) bool {
	for _, p := range AllPresets() {
		if p == id {
			return true
		}
	}
	return false
}

// FrameworkID identifies a test framework that QATES can detect and target.
type FrameworkID string

const (
	FrameworkPlaywright FrameworkID = "playwright"
	FrameworkCypress    FrameworkID = "cypress"
	FrameworkAppium     FrameworkID = "appium"
	FrameworkDetox      FrameworkID = "detox"
	// React Native / Expo are app frameworks, not test frameworks — but we
	// surface them in `qates detect` because they imply a mobile testing
	// context (Detox-first recommendation, Appium fallback).
	FrameworkReactNative FrameworkID = "react-native"
	FrameworkExpo        FrameworkID = "expo"
	FrameworkPostman     FrameworkID = "postman"
	FrameworkJest        FrameworkID = "jest"
	FrameworkVitest      FrameworkID = "vitest"
	FrameworkPytest      FrameworkID = "pytest"
	FrameworkGoTest      FrameworkID = "go-test"
)

func AllFrameworks() []FrameworkID {
	return []FrameworkID{
		FrameworkPlaywright, FrameworkCypress, FrameworkAppium, FrameworkDetox,
		FrameworkReactNative, FrameworkExpo,
		FrameworkPostman, FrameworkJest, FrameworkVitest, FrameworkPytest, FrameworkGoTest,
	}
}

// TrackerID identifies a work item / test management provider the project uses.
type TrackerID string

const (
	TrackerJira TrackerID = "jira"
	TrackerADO  TrackerID = "ado"
)

// DocsID identifies documentation/publishing integrations the project uses.
type DocsID string

const (
	DocsConfluence DocsID = "confluence"
)

// ConcernID identifies optional advanced QA concerns. Presets decide how much
// QATES power to expose; project profiles decide which concerns are relevant
// to this repository.
type ConcernID string

const (
	ConcernSecurity      ConcernID = "security"
	ConcernPerformance   ConcernID = "performance"
	ConcernAccessibility ConcernID = "accessibility"
	ConcernVisual        ConcernID = "visual"
	ConcernContract      ConcernID = "contract"
)

// ProjectProfile scopes a preset to the concrete project/tooling context.
// Empty slices mean "unspecified" and must preserve legacy preset behaviour.
// Non-empty slices mean "the user/detector made an explicit choice", so
// profile-aware resolution can prune irrelevant skills.
type ProjectProfile struct {
	Frameworks []FrameworkID `json:"frameworks,omitempty"`
	Trackers   []TrackerID   `json:"trackers,omitempty"`
	Docs       []DocsID      `json:"docs,omitempty"`
	Concerns   []ConcernID   `json:"concerns,omitempty"`

	FrameworksSpecified bool `json:"frameworks_specified,omitempty"`
	TrackersSpecified   bool `json:"trackers_specified,omitempty"`
	DocsSpecified       bool `json:"docs_specified,omitempty"`
	ConcernsSpecified   bool `json:"concerns_specified,omitempty"`
}

// IsZero reports whether no project-specific choices were made.
func (p ProjectProfile) IsZero() bool {
	return !p.FrameworksSpecified && !p.TrackersSpecified && !p.DocsSpecified && !p.ConcernsSpecified &&
		len(p.Frameworks) == 0 && len(p.Trackers) == 0 && len(p.Docs) == 0 && len(p.Concerns) == 0
}

// QAAgentID identifies a specialized QA sub-agent.
type QAAgentID string

const (
	QAAgentAnalyst      QAAgentID = "qa-analyst"
	QAAgentTestDesigner QAAgentID = "qa-test-designer"
	QAAgentAutomator    QAAgentID = "qa-automator"
	QAAgentReviewer     QAAgentID = "qa-reviewer"
	QAAgentOps          QAAgentID = "qa-ops"
	QAAgentOrchestrator QAAgentID = "qa-orchestrator"
)

func AllQAAgents() []QAAgentID {
	return []QAAgentID{
		QAAgentAnalyst, QAAgentTestDesigner, QAAgentAutomator,
		QAAgentReviewer, QAAgentOps,
	}
}

// ComponentID identifies a QATES component that can be injected.
type ComponentID string

const (
	ComponentPersona    ComponentID = "persona"
	ComponentFrameworks ComponentID = "frameworks"
	ComponentMCP        ComponentID = "mcp"
	ComponentSkills     ComponentID = "skills"
	ComponentWorkflows  ComponentID = "workflows"
)

// SystemPromptStrategy determines how config is injected into the agent's system prompt.
type SystemPromptStrategy int

const (
	StrategyMarkdownSections SystemPromptStrategy = iota // Claude Code: marked sections in CLAUDE.md
	StrategyFileReplace                                  // Replace entire file
	StrategyInstructionsFile                             // Separate instructions file
	StrategyAppendToFile                                 // Append to existing file
)

// MCPStrategy determines how MCP server configs are injected.
type MCPStrategy int

const (
	MCPStrategySeparateFiles     MCPStrategy = iota // One JSON per server (Claude Code)
	MCPStrategyMergeIntoSettings                    // Merge into settings.json (Cursor)
	MCPStrategyDedicatedFile                        // Standalone mcp.json
)
