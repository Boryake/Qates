package assets

import (
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

// TestAllSkillsResolveToEmbeddedFiles catches orphans: a SkillID declared in
// model.AllSkills() but missing from the embedded filesystem (either the
// mirror was forgotten, or the Path() mapping is wrong). Run this any time
// a new skill is added.
func TestAllSkillsResolveToEmbeddedFiles(t *testing.T) {
	for _, id := range model.AllSkills() {
		t.Run(string(id), func(t *testing.T) {
			path := id.Path()
			if path == "" {
				t.Fatalf("skill %q has empty Path() — missing from the map?", id)
			}
			full := "skills/" + path + "/SKILL.md"
			data, err := Skills.ReadFile(full)
			if err != nil {
				t.Fatalf("skill %q: cannot read %q: %v", id, full, err)
			}
			if len(data) == 0 {
				t.Fatalf("skill %q: %q is empty", id, full)
			}
		})
	}
}
