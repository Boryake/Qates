package skills

import "github.com/FacundoPasqua/qates/internal/model"

// ForPreset returns the skill IDs included in a given preset. Unknown
// presets fall back to the empty slice — callers that want to reject
// unknown input outright should validate with model.IsValidPreset first
// (the installer does so before reaching here).
func ForPreset(preset model.PresetID) []model.SkillID {
	switch preset {
	case model.PresetFoundation:
		return foundationSkills()
	case model.PresetAcceleration:
		return accelerationSkills()
	case model.PresetOptimization:
		return model.AllSkills()
	default:
		return nil
	}
}

func foundationSkills() []model.SkillID {
	return []model.SkillID{
		model.SkillPRDAnalyzer,
		model.SkillTestPlanGen,
		model.SkillAPITestGen,
		model.SkillUnitTestGen,
		model.SkillPostmanScaffold,
		model.SkillTestDataGen,
		model.SkillJiraTicketReader,
		model.SkillADOWorkitemReader,
		// Core mitigation for test hallucinations (PDF §7) — validates generated output.
		model.SkillOutputValidator,
	}
}

func accelerationSkills() []model.SkillID {
	base := foundationSkills()
	extra := []model.SkillID{
		// Planning layer — completes the qa-analyst toolkit. The spec-to-test,
		// bug-hunter and regression-shield workflows (all available from this
		// preset) reference risk-matrix-gen, so it must ship here and not only
		// in Optimization.
		model.SkillRiskMatrixGen,
		model.SkillE2ETestGen,
		model.SkillIntegrationTestGen,
		model.SkillRegressionSelect,
		model.SkillCoverageAnalyzer,
		model.SkillMobileTestGen,
		model.SkillSmokeTestGen,
		model.SkillPlaywrightScaffold,
		// Runtime companion to playwright-scaffold: teaches the qa-automator
		// and qa-reviewer to use the Playwright MCP server for selector
		// discovery and flow debugging. Auto-installed by the installer at
		// this preset level, so the skill is safe to ship here.
		model.SkillPlaywrightMCPRuntime,
		model.SkillCypressScaffold,
		model.SkillAppiumScaffold,
		model.SkillDetoxScaffold,
		model.SkillPerformanceTestGen,
		model.SkillSecurityTestGen,
		model.SkillContractTestGen,
		model.SkillJiraBugReporter,
		model.SkillJiraTestcaseLinker,
		// Thin batch update — pairs with bug-thin format below. Together
		// they cut chat-output verbosity ~15x for "comment on N tickets"
		// flows that were the dominant token cost in the 2026-04-27 pilot.
		model.SkillJiraThinBatchUpdate,
		model.SkillADOBugReporter,
		model.SkillADOTestcaseLinker,
		model.SkillConfluencePublisher,
		// Format layer — the four baseline templates plus the mirror
		// protocol. Foundation intentionally opts out (no bug-reporter or
		// testcase-linker skills are active there, so templates would be
		// dead weight and format-mirror would fire MCP calls the user
		// didn't sign up for). From Acceleration onwards, templates and
		// mirror ship together — without mirror, the templates regress
		// into the same "hardcoded format wins over project reality"
		// failure mode that motivated this whole feature.
		model.SkillTestcaseFormatDefault,
		model.SkillTestcaseFormatXray,
		model.SkillBugFormatDefault,
		model.SkillBugFormatIncident,
		// bug-thin: one-line-per-ticket flavor. Default when N>5 tickets
		// touched in a single batch operation (CI run, smoke sweep, etc).
		model.SkillBugFormatThin,
		model.SkillFormatMirror,
		// Core memory skills — basic project context (stack, conventions, domain, auth)
		model.SkillProjectContextLoader,
		model.SkillProjectContextSaver,
		// Always ship the fallback protocol alongside any memory skill so
		// agents have a documented path when engram is unavailable.
		model.SkillMemoryFallbackProtocol,
	}
	return append(base, extra...)
}
