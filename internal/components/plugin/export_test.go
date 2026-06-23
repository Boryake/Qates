package plugin

import (
	"crypto/sha256"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/qaagents"
)

func exportTo(t *testing.T, dir string, version string) *Summary {
	t.Helper()
	sum, err := Export(Options{OutDir: dir, Version: version})
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	return sum
}

// TestExport_ManifestIsValid pins the plugin.json location and the
// fields the official schema documents: .claude-plugin/plugin.json
// with `name` (the only required field) plus our metadata.
func TestExport_ManifestIsValid(t *testing.T) {
	out := filepath.Join(t.TempDir(), "plugin")
	exportTo(t, out, "")

	data, err := os.ReadFile(filepath.Join(out, ".claude-plugin", "plugin.json"))
	if err != nil {
		t.Fatalf("plugin.json not at .claude-plugin/plugin.json: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("plugin.json is not valid JSON: %v", err)
	}

	if m["name"] != "qates" {
		t.Errorf("plugin.json name = %v, want qates", m["name"])
	}
	if m["version"] != DefaultVersion {
		t.Errorf("plugin.json version = %v, want default %q", m["version"], DefaultVersion)
	}
	if desc, _ := m["description"].(string); desc == "" {
		t.Error("plugin.json description is empty")
	}
	author, ok := m["author"].(map[string]any)
	if !ok || author["name"] == "" {
		t.Errorf("plugin.json author.name missing: %v", m["author"])
	}
}

// TestExport_VersionFlagIsRespected pins the --plugin-version path.
func TestExport_VersionFlagIsRespected(t *testing.T) {
	out := filepath.Join(t.TempDir(), "plugin")
	sum := exportTo(t, out, "1.2.3")
	if sum.Version != "1.2.3" {
		t.Errorf("Summary.Version = %q, want 1.2.3", sum.Version)
	}
	data, _ := os.ReadFile(filepath.Join(out, ".claude-plugin", "plugin.json"))
	if !strings.Contains(string(data), `"version": "1.2.3"`) {
		t.Error("plugin.json does not carry the pinned version")
	}
}

// TestExport_AllSkillsPresent verifies every Optimization-set skill
// lands in the documented skills/<name>/SKILL.md layout.
func TestExport_AllSkillsPresent(t *testing.T) {
	out := filepath.Join(t.TempDir(), "plugin")
	sum := exportTo(t, out, "")

	all := model.AllSkills()
	for _, id := range all {
		p := filepath.Join(out, "skills", string(id), "SKILL.md")
		if _, err := os.Stat(p); err != nil {
			t.Errorf("skill %s missing from plugin: %v", id, err)
		}
	}

	wantSkills := len(all) + 1 // + qa-orchestrator
	if sum.Skills != wantSkills {
		t.Errorf("Summary.Skills = %d, want %d", sum.Skills, wantSkills)
	}

	entries, err := os.ReadDir(filepath.Join(out, "skills"))
	if err != nil {
		t.Fatalf("read skills dir: %v", err)
	}
	if len(entries) != wantSkills {
		t.Errorf("skills/ holds %d entries, want %d", len(entries), wantSkills)
	}
}

// TestExport_AgentsHaveInstallFrontmatter pins that the plugin's
// agents/ files use the exact frontmatter `qates install` writes:
// name, description (from the registry), and model.
func TestExport_AgentsHaveInstallFrontmatter(t *testing.T) {
	out := filepath.Join(t.TempDir(), "plugin")
	sum := exportTo(t, out, "")

	if sum.Agents != len(model.AllQAAgents()) {
		t.Errorf("Summary.Agents = %d, want %d", sum.Agents, len(model.AllQAAgents()))
	}

	reg := qaagents.NewRegistry()
	for _, id := range model.AllQAAgents() {
		p := filepath.Join(out, "agents", string(id)+".md")
		data, err := os.ReadFile(p)
		if err != nil {
			t.Errorf("agent file for %s missing: %v", id, err)
			continue
		}
		content := string(data)
		if !strings.HasPrefix(content, "---\nname: "+string(id)+"\n") {
			t.Errorf("agent %s frontmatter does not start with name field", id)
		}
		a := reg.GetAgent(id)
		if !strings.Contains(content, a.Description) {
			t.Errorf("agent %s frontmatter lacks registry description", id)
		}
		wantModel := a.Model
		if wantModel == "" {
			wantModel = "sonnet"
		}
		if !strings.Contains(content, "model: "+wantModel+"\n") {
			t.Errorf("agent %s frontmatter lacks model pin %q", id, wantModel)
		}
		// The frontmatter must be followed by the actual system prompt.
		if strings.Count(content, "---\n") < 2 || len(content) < 500 {
			t.Errorf("agent %s file looks truncated (no body after frontmatter)", id)
		}
	}
}

// TestExport_OrchestratorSkill verifies the routing brain ships as a
// skill (plugins cannot inject CLAUDE.md-style context) with a
// description that triggers on QA-work requests, and that its body is
// the delegation orchestrator + the shared routing tables.
func TestExport_OrchestratorSkill(t *testing.T) {
	out := filepath.Join(t.TempDir(), "plugin")
	exportTo(t, out, "")

	data, err := os.ReadFile(filepath.Join(out, "skills", "qa-orchestrator", "SKILL.md"))
	if err != nil {
		t.Fatalf("qa-orchestrator skill missing: %v", err)
	}
	content := string(data)

	if !strings.HasPrefix(content, "---\nname: qa-orchestrator\n") {
		t.Error("orchestrator skill lacks name frontmatter")
	}
	for _, trigger := range []string{"test plan", "test cases", "PR", "triaging bugs", "smoke tests"} {
		if !strings.Contains(content, trigger) {
			t.Errorf("orchestrator skill description/body lacks trigger %q", trigger)
		}
	}
	// Delegation variant, not the inline one: it must instruct Agent
	// tool calls and carry the shared routing table.
	if !strings.Contains(content, "Agent tool") {
		t.Error("orchestrator skill is not the delegation variant (no Agent tool instruction)")
	}
	if !strings.Contains(content, "## Routing Table") {
		t.Error("orchestrator skill lacks the shared routing tables")
	}
}

// TestExport_IsDeterministic runs the export twice and requires
// byte-identical trees — the contract the CI drift gate depends on.
func TestExport_IsDeterministic(t *testing.T) {
	a := filepath.Join(t.TempDir(), "a")
	b := filepath.Join(t.TempDir(), "b")
	exportTo(t, a, "")
	exportTo(t, b, "")

	hashesA := treeHashes(t, a)
	hashesB := treeHashes(t, b)

	if len(hashesA) != len(hashesB) {
		t.Fatalf("tree sizes differ: %d vs %d files", len(hashesA), len(hashesB))
	}
	for rel, h := range hashesA {
		if hashesB[rel] != h {
			t.Errorf("file %s differs between two exports", rel)
		}
	}
}

// TestExport_ReplacesPreviousExport pins the stale-file cleanup: a
// file from an older export that no longer exists in the asset set
// must not survive a re-export.
func TestExport_ReplacesPreviousExport(t *testing.T) {
	out := filepath.Join(t.TempDir(), "plugin")
	exportTo(t, out, "")

	stale := filepath.Join(out, "skills", "removed-skill", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	exportTo(t, out, "")
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("stale skill from previous export survived re-export")
	}
}

// TestExport_RefusesForeignNonEmptyDir pins the safety guard: a
// non-empty directory without a .claude-plugin/plugin.json marker is
// never overwritten.
func TestExport_RefusesForeignNonEmptyDir(t *testing.T) {
	out := t.TempDir() // non-empty after we drop a file in
	if err := os.WriteFile(filepath.Join(out, "precious.txt"), []byte("user data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Export(Options{OutDir: out}); err == nil {
		t.Fatal("Export overwrote a non-plugin directory without complaint")
	}
	if _, err := os.Stat(filepath.Join(out, "precious.txt")); err != nil {
		t.Error("guard failed: user file was destroyed")
	}
}

func treeHashes(t *testing.T, root string) map[string][32]byte {
	t.Helper()
	hashes := make(map[string][32]byte)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		hashes[rel] = sha256.Sum256(data)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return hashes
}
