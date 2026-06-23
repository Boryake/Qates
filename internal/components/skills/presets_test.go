package skills

import (
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

func TestForPreset(t *testing.T) {
	t.Run("Foundation returns exactly 9 skills", func(t *testing.T) {
		got := ForPreset(model.PresetFoundation)
		if len(got) != 9 {
			t.Errorf("len = %d, want 9", len(got))
		}
	})

	t.Run("Foundation contains expected skills", func(t *testing.T) {
		got := ForPreset(model.PresetFoundation)
		expected := []model.SkillID{
			model.SkillPRDAnalyzer,
			model.SkillTestPlanGen,
			model.SkillAPITestGen,
			model.SkillUnitTestGen,
			model.SkillPostmanScaffold,
			model.SkillTestDataGen,
			model.SkillJiraTicketReader,
			model.SkillADOWorkitemReader,
			model.SkillOutputValidator,
		}

		set := make(map[model.SkillID]bool, len(got))
		for _, s := range got {
			set[s] = true
		}

		for _, e := range expected {
			if !set[e] {
				t.Errorf("missing skill %q in Foundation preset", e)
			}
		}
	})

	t.Run("Acceleration returns 39 skills", func(t *testing.T) {
		// 9 Foundation + 30 Acceleration extras: 1 planning (risk-matrix-gen)
		// + 6 testing + 5 framework scaffolds (incl. playwright-mcp-runtime)
		// + 3 advanced (performance/security/contract) + 6 integrations
		// + 6 format-layer + 3 memory. Update this when you move a skill
		// into or out of accelerationSkills — the number itself is less
		// important than a reviewer noticing the delta.
		got := ForPreset(model.PresetAcceleration)
		if len(got) != 39 {
			t.Errorf("len = %d, want 39", len(got))
		}
	})

	t.Run("Acceleration is superset of Foundation", func(t *testing.T) {
		foundation := ForPreset(model.PresetFoundation)
		acceleration := ForPreset(model.PresetAcceleration)

		accelSet := make(map[model.SkillID]bool, len(acceleration))
		for _, s := range acceleration {
			accelSet[s] = true
		}

		for _, s := range foundation {
			if !accelSet[s] {
				t.Errorf("Acceleration missing Foundation skill %q", s)
			}
		}
	})

	t.Run("Optimization returns all skills", func(t *testing.T) {
		got := ForPreset(model.PresetOptimization)
		all := model.AllSkills()
		if len(got) != len(all) {
			t.Errorf("len = %d, want %d", len(got), len(all))
		}
	})

	t.Run("Optimization is superset of Acceleration", func(t *testing.T) {
		acceleration := ForPreset(model.PresetAcceleration)
		optimization := ForPreset(model.PresetOptimization)

		optSet := make(map[model.SkillID]bool, len(optimization))
		for _, s := range optimization {
			optSet[s] = true
		}

		for _, s := range acceleration {
			if !optSet[s] {
				t.Errorf("Optimization missing Acceleration skill %q", s)
			}
		}
	})

	// PresetCustom was removed in Sprint 1 (2026-04-18). Unknown presets
	// now return an empty slice instead of silently resolving to
	// AllSkills() with a misleading label.
	t.Run("unknown preset returns empty slice", func(t *testing.T) {
		got := ForPreset(model.PresetID("custom"))
		if len(got) != 0 {
			t.Errorf("len = %d, want 0 for unknown preset", len(got))
		}
	})

	t.Run("no duplicates in any preset", func(t *testing.T) {
		presets := []struct {
			name   string
			preset model.PresetID
		}{
			{"Foundation", model.PresetFoundation},
			{"Acceleration", model.PresetAcceleration},
			{"Optimization", model.PresetOptimization},
		}

		for _, p := range presets {
			t.Run(p.name, func(t *testing.T) {
				skills := ForPreset(p.preset)
				seen := make(map[model.SkillID]bool, len(skills))
				for _, s := range skills {
					if seen[s] {
						t.Errorf("duplicate skill %q in %s preset", s, p.name)
					}
					seen[s] = true
				}
			})
		}
	})
}
