package profile

import (
	"testing"

	"github.com/FacundoPasqua/qates/internal/components/skills"
	"github.com/FacundoPasqua/qates/internal/model"
)

func TestResolveSkills_EmptyProfilePreservesPreset(t *testing.T) {
	got := ResolveSkills(model.PresetOptimization, model.ProjectProfile{})
	want := skills.ForPreset(model.PresetOptimization)

	if len(got.Skills) != len(want) {
		t.Fatalf("skills len = %d, want %d", len(got.Skills), len(want))
	}
	if len(got.Pruned) != 0 {
		t.Fatalf("Pruned = %v, want empty for legacy empty profile", got.Pruned)
	}
}

func TestResolveSkills_PrunesUnusedToolingButKeepsCore(t *testing.T) {
	got := ResolveSkills(model.PresetOptimization, model.ProjectProfile{
		Frameworks:          []model.FrameworkID{model.FrameworkPlaywright, model.FrameworkPostman},
		Trackers:            []model.TrackerID{model.TrackerJira},
		Docs:                []model.DocsID{},
		Concerns:            []model.ConcernID{model.ConcernSecurity},
		FrameworksSpecified: true,
		TrackersSpecified:   true,
		DocsSpecified:       true,
		ConcernsSpecified:   true,
	})

	mustHave := []model.SkillID{
		model.SkillUnitTestGen,
		model.SkillAPITestGen,
		model.SkillOutputValidator,
		model.SkillPlaywrightScaffold,
		model.SkillPlaywrightMCPRuntime,
		model.SkillPostmanScaffold,
		model.SkillJiraTicketReader,
		model.SkillJiraThinBatchUpdate,
		model.SkillSecurityTestGen,
		model.SkillFormatMirror,
	}
	for _, id := range mustHave {
		if !containsSkill(got.Skills, id) {
			t.Fatalf("resolved skills missing %s", id)
		}
	}

	mustPrune := []model.SkillID{
		model.SkillCypressScaffold,
		model.SkillAppiumScaffold,
		model.SkillDetoxScaffold,
		model.SkillADOWorkitemReader,
		model.SkillADOBugReporter,
		model.SkillADOTestcaseLinker,
		model.SkillPerformanceTestGen,
		model.SkillAccessibilityTestGen,
		model.SkillVisualRegressionGen,
	}
	for _, id := range mustPrune {
		if containsSkill(got.Skills, id) {
			t.Fatalf("resolved skills kept irrelevant skill %s", id)
		}
		if !containsSkill(got.Pruned, id) {
			t.Fatalf("pruned list missing %s", id)
		}
	}
}

func TestResolveSkills_ProfileOnlyPrunesExplicitAxes(t *testing.T) {
	got := ResolveSkills(model.PresetOptimization, model.ProjectProfile{
		Frameworks:          []model.FrameworkID{model.FrameworkPlaywright},
		FrameworksSpecified: true,
	})

	if !containsSkill(got.Skills, model.SkillJiraTicketReader) {
		t.Fatal("tracker skills should remain when Trackers axis is unspecified")
	}
	if containsSkill(got.Skills, model.SkillCypressScaffold) {
		t.Fatal("framework axis should prune unselected Cypress")
	}
}

func TestResolveSkills_ExplicitEmptyAxisPrunesAllAxisSkills(t *testing.T) {
	got := ResolveSkills(model.PresetOptimization, model.ProjectProfile{
		TrackersSpecified: true,
	})

	for _, id := range []model.SkillID{model.SkillJiraTicketReader, model.SkillADOWorkitemReader} {
		if containsSkill(got.Skills, id) {
			t.Fatalf("explicit empty tracker axis kept %s", id)
		}
	}
	if !containsSkill(got.Skills, model.SkillUnitTestGen) {
		t.Fatal("explicit empty tracker axis should not prune core unit testing")
	}
}

func containsSkill(ids []model.SkillID, want model.SkillID) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}
