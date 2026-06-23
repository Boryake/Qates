package profile

import (
	"github.com/FacundoPasqua/qates/internal/components/skills"
	"github.com/FacundoPasqua/qates/internal/model"
)

// Resolved is the effective QATES surface after applying a project profile to
// a maturity preset.
type Resolved struct {
	Preset  model.PresetID
	Profile model.ProjectProfile
	Skills  []model.SkillID
	Pruned  []model.SkillID
}

// ResolveSkills keeps the preset as the maturity axis and uses profile as the
// project/tooling axis. An empty profile preserves legacy preset behaviour.
func ResolveSkills(preset model.PresetID, project model.ProjectProfile) Resolved {
	base := skills.ForPreset(preset)
	if project.IsZero() {
		return Resolved{Preset: preset, Profile: project, Skills: append([]model.SkillID(nil), base...)}
	}

	keep := make(map[model.SkillID]bool, len(base))
	for _, id := range base {
		keep[id] = true
	}

	pruneFrameworks(keep, project.Frameworks, project.FrameworksSpecified)
	pruneTrackers(keep, project.Trackers, project.TrackersSpecified)
	pruneDocs(keep, project.Docs, project.DocsSpecified)
	pruneConcerns(keep, project.Concerns, project.ConcernsSpecified)

	resolved := Resolved{Preset: preset, Profile: project}
	for _, id := range base {
		if keep[id] {
			resolved.Skills = append(resolved.Skills, id)
		} else {
			resolved.Pruned = append(resolved.Pruned, id)
		}
	}
	return resolved
}

func pruneFrameworks(keep map[model.SkillID]bool, frameworks []model.FrameworkID, specified bool) {
	if !specified && len(frameworks) == 0 {
		return
	}
	selected := frameworkSet(frameworks)

	pruneUnless(keep, model.SkillPlaywrightScaffold, selected[model.FrameworkPlaywright])
	pruneUnless(keep, model.SkillPlaywrightMCPRuntime, selected[model.FrameworkPlaywright])
	pruneUnless(keep, model.SkillCypressScaffold, selected[model.FrameworkCypress])
	pruneUnless(keep, model.SkillPostmanScaffold, selected[model.FrameworkPostman])

	mobile := selected[model.FrameworkAppium] || selected[model.FrameworkDetox] || selected[model.FrameworkReactNative] || selected[model.FrameworkExpo]
	pruneUnless(keep, model.SkillMobileTestGen, mobile)
	pruneUnless(keep, model.SkillAppiumScaffold, selected[model.FrameworkAppium])
	pruneUnless(keep, model.SkillDetoxScaffold, selected[model.FrameworkDetox] || selected[model.FrameworkReactNative] || selected[model.FrameworkExpo])
}

func pruneTrackers(keep map[model.SkillID]bool, trackers []model.TrackerID, specified bool) {
	if !specified && len(trackers) == 0 {
		return
	}
	selected := trackerSet(trackers)
	jira := selected[model.TrackerJira]
	ado := selected[model.TrackerADO]

	for _, id := range []model.SkillID{model.SkillJiraTicketReader, model.SkillJiraBugReporter, model.SkillJiraTestcaseLinker, model.SkillJiraThinBatchUpdate, model.SkillTestcaseFormatXray} {
		pruneUnless(keep, id, jira)
	}
	for _, id := range []model.SkillID{model.SkillADOWorkitemReader, model.SkillADOBugReporter, model.SkillADOTestcaseLinker} {
		pruneUnless(keep, id, ado)
	}
}

func pruneDocs(keep map[model.SkillID]bool, docs []model.DocsID, specified bool) {
	if !specified && len(docs) == 0 {
		return
	}
	selected := docsSet(docs)
	pruneUnless(keep, model.SkillConfluencePublisher, selected[model.DocsConfluence])
}

func pruneConcerns(keep map[model.SkillID]bool, concerns []model.ConcernID, specified bool) {
	if !specified && len(concerns) == 0 {
		return
	}
	selected := concernSet(concerns)
	pruneUnless(keep, model.SkillSecurityTestGen, selected[model.ConcernSecurity])
	pruneUnless(keep, model.SkillPerformanceTestGen, selected[model.ConcernPerformance])
	pruneUnless(keep, model.SkillAccessibilityTestGen, selected[model.ConcernAccessibility])
	pruneUnless(keep, model.SkillVisualRegressionGen, selected[model.ConcernVisual])
	pruneUnless(keep, model.SkillContractTestGen, selected[model.ConcernContract])
}

func pruneUnless(keep map[model.SkillID]bool, id model.SkillID, condition bool) {
	if !condition {
		delete(keep, id)
	}
}

func frameworkSet(ids []model.FrameworkID) map[model.FrameworkID]bool {
	set := make(map[model.FrameworkID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func trackerSet(ids []model.TrackerID) map[model.TrackerID]bool {
	set := make(map[model.TrackerID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func docsSet(ids []model.DocsID) map[model.DocsID]bool {
	set := make(map[model.DocsID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func concernSet(ids []model.ConcernID) map[model.ConcernID]bool {
	set := make(map[model.ConcernID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}
