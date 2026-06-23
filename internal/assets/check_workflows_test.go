package assets

import (
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/qaagents"
)

// TestAllWorkflowsResolveToEmbeddedFiles is the workflow twin of
// TestAllSkillsResolveToEmbeddedFiles: every WorkflowID the registry
// hands out must resolve to a non-empty embedded file at the path
// convention components/workflows/inject.go uses ("workflows/{id}.md"),
// and the file's frontmatter name must match the registry ID. Run this
// any time a new workflow is added.
func TestAllWorkflowsResolveToEmbeddedFiles(t *testing.T) {
	reg := qaagents.NewRegistry()

	for _, id := range model.AllWorkflows() {
		t.Run(string(id), func(t *testing.T) {
			if reg.GetWorkflow(id) == nil {
				t.Fatalf("workflow %q is in model.AllWorkflows() but not registered in qaagents.NewRegistry()", id)
			}

			// Same path convention as components/workflows/inject.go —
			// if that file changes its layout, this must change with it.
			full := "workflows/" + string(id) + ".md"
			data, err := Workflows.ReadFile(full)
			if err != nil {
				t.Fatalf("workflow %q: cannot read %q: %v", id, full, err)
			}
			if len(data) == 0 {
				t.Fatalf("workflow %q: %q is empty", id, full)
			}

			name, ok := frontmatterField(string(data), "name")
			if !ok {
				t.Fatalf("workflow %q: %q has no YAML frontmatter %q field", id, full, "name")
			}
			if name != string(id) {
				t.Errorf("workflow %q: frontmatter name = %q, want %q (must match the registry ID)",
					id, name, id)
			}
		})
	}
}

// TestNoOrphanEmbeddedWorkflows is the reverse check: every file under
// internal/assets/workflows/ must correspond to a registered WorkflowID.
// An orphan means either a workflow was removed from the registry without
// deleting its asset, or a new asset was added without registering it —
// both ship dead weight in the binary and confuse `qates sync`.
func TestNoOrphanEmbeddedWorkflows(t *testing.T) {
	registered := make(map[string]bool, len(model.AllWorkflows()))
	for _, id := range model.AllWorkflows() {
		registered[string(id)] = true
	}

	entries, err := Workflows.ReadDir("workflows")
	if err != nil {
		t.Fatalf("cannot read embedded workflows dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("embedded workflows dir is empty — go:embed all:workflows matched nothing")
	}

	for _, entry := range entries {
		if entry.IsDir() {
			t.Errorf("unexpected directory %q in embedded workflows — layout is flat workflows/{id}.md", entry.Name())
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".md")
		if id == entry.Name() {
			t.Errorf("embedded workflow %q is not a .md file", entry.Name())
			continue
		}
		if !registered[id] {
			t.Errorf("embedded workflow %q has no matching WorkflowID in model.AllWorkflows() — orphan asset", entry.Name())
		}
	}
}

// frontmatterField extracts a top-level scalar field from a YAML
// frontmatter block ("---\n...\n---"). The repo has no YAML dependency
// and the workflow frontmatter is flat, so a line scan is enough —
// matching how check_skills_test.go keeps things dependency-free.
func frontmatterField(content, field string) (string, bool) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(content, "---\n") {
		return "", false
	}
	rest := content[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return "", false
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		// Top-level fields only: nested keys (under metadata:) are indented.
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		key, value, found := strings.Cut(line, ":")
		if !found || strings.TrimSpace(key) != field {
			continue
		}
		return strings.TrimSpace(value), true
	}
	return "", false
}
