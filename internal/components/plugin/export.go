// Package plugin exports the embedded QATES assets as a Claude Code
// plugin directory — the second distribution channel next to direct
// config injection (`qates install`).
//
// Layout produced (verified against the official plugin docs,
// https://code.claude.com/docs/en/plugins and
// https://code.claude.com/docs/en/plugins-reference, 2026-06-11):
//
//	<out>/
//	├── .claude-plugin/
//	│   └── plugin.json          # manifest; only `name` is required
//	├── agents/
//	│   └── qa-*.md              # 5 sub-agents, same renderer as `qates install`
//	└── skills/
//	    ├── qa-orchestrator/     # routing brain — see note below
//	    │   └── SKILL.md
//	    └── <skill-id>/SKILL.md  # all Optimization-set skills
//
// Why the orchestrator is a SKILL and not persistent context: the docs
// are explicit that "A CLAUDE.md file at the plugin root is not loaded
// as project context. Plugins contribute context through skills,
// agents, and hooks rather than CLAUDE.md"
// (plugins-reference, file-locations section). So the routing prompt
// ships as a model-invoked skill whose description fires on QA-work
// requests. The DELEGATION variant of the orchestrator is used (not
// the inline one): plugins only run inside Claude Code, which has
// sub-agent support, and the plugin itself ships the qa-* agents the
// orchestrator delegates to.
//
// Why NO hooks/ directory: the QATES enforcement hooks
// (internal/components/enforcement) shell out to the qates binary
// (`qates guard`, `qates hook`). A plugin user installs via
// `/plugin install` and may not have the binary on PATH, so shipping
// those hooks would produce a broken PreToolUse pipeline on every
// session. Enforcement remains exclusive to the `qates install`
// channel until the guards are self-contained.
//
// Determinism contract: Export writes byte-identical trees for
// identical inputs — no timestamps, no environment-dependent content,
// stable iteration order. CI re-runs the export against the committed
// claude-plugin/qates tree and fails on any diff, which is what keeps
// the published plugin from drifting away from the embedded assets.
package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/FacundoPasqua/qates/internal/assets"
	"github.com/FacundoPasqua/qates/internal/components/subagents"
	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/qaagents"
)

// DefaultVersion is the version stamped into plugin.json when the
// caller does not pin one. It is intentionally a constant (not the
// build's ldflags version, which is "dev" in CI and a tag locally) so
// that the export is deterministic: CI re-exports the committed tree
// and diffs it, and any env-dependent content would make that gate
// flap. Releases pin a real version with --plugin-version.
const DefaultVersion = "0.0.0-dev"

// Options configures an Export run.
type Options struct {
	// OutDir is the directory the plugin tree is materialized into.
	// It is created if missing and fully replaced if it already holds
	// a plugin (stale files from a previous export are removed).
	OutDir string

	// Version is written to plugin.json. Empty means DefaultVersion.
	Version string
}

// Summary reports what an Export run produced.
type Summary struct {
	OutDir  string
	Version string
	// Skills counts every exported skill INCLUDING qa-orchestrator.
	Skills int
	Agents int
}

// manifest mirrors the plugin.json schema fields QATES uses. Field
// order here is the serialization order — keep `name` first to match
// the documented examples.
//
// No displayName: the current docs allow it (v2.1.143+) but
// `claude plugin validate` on older CLIs rejects it as an
// unrecognized key, and the field buys us nothing over `name`.
type manifest struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Author      author   `json:"author"`
	Homepage    string   `json:"homepage,omitempty"`
	Repository  string   `json:"repository,omitempty"`
	License     string   `json:"license,omitempty"`
	Keywords    []string `json:"keywords,omitempty"`
}

type author struct {
	Name string `json:"name"`
}

// Export materializes the QATES Claude Code plugin into opts.OutDir.
func Export(opts Options) (*Summary, error) {
	if opts.OutDir == "" {
		return nil, fmt.Errorf("plugin export: OutDir is required")
	}
	version := opts.Version
	if version == "" {
		version = DefaultVersion
	}

	out := filepath.Clean(opts.OutDir)
	if err := guardOutDir(out); err != nil {
		return nil, err
	}

	// Stage in a sibling directory, then swap — same pattern as
	// skills.Inject. A failed export must never leave a half-written
	// plugin where a previously good one existed.
	staging := out + ".qates-staging"
	_ = os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return nil, fmt.Errorf("plugin export: create staging dir: %w", err)
	}
	defer os.RemoveAll(staging) // no-op after a successful rename

	sum := &Summary{OutDir: out, Version: version}

	if err := writeManifest(staging, version); err != nil {
		return nil, err
	}

	n, err := writeAgents(staging)
	if err != nil {
		return nil, err
	}
	sum.Agents = n

	n, err = writeSkills(staging)
	if err != nil {
		return nil, err
	}
	sum.Skills = n

	if err := writeOrchestratorSkill(staging); err != nil {
		return nil, err
	}
	sum.Skills++ // qa-orchestrator

	// Swap into place. Ensure the parent exists (first export into
	// claude-plugin/qates creates claude-plugin/ on the fly), then
	// RemoveAll because os.Rename does not replace non-empty
	// directories.
	if parent := filepath.Dir(out); parent != "" && parent != "." {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return nil, fmt.Errorf("plugin export: create out parent dir: %w", err)
		}
	}
	if err := os.RemoveAll(out); err != nil {
		return nil, fmt.Errorf("plugin export: clear previous plugin dir: %w", err)
	}
	if err := os.Rename(staging, out); err != nil {
		return nil, fmt.Errorf("plugin export: swap staging into place: %w", err)
	}
	return sum, nil
}

// guardOutDir refuses targets we should never blow away: the
// filesystem root, the current directory, and any existing non-empty
// directory that is not already a plugin export (no
// .claude-plugin/plugin.json marker). Without this check a typo like
// `--out .` would delete the user's working tree on the swap step.
func guardOutDir(out string) error {
	if out == "." || out == string(filepath.Separator) {
		return fmt.Errorf("plugin export: refusing to export over %q", out)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // fresh target — fine
		}
		return fmt.Errorf("plugin export: inspect out dir: %w", err)
	}
	if len(entries) == 0 {
		return nil
	}
	if _, err := os.Stat(filepath.Join(out, ".claude-plugin", "plugin.json")); err != nil {
		return fmt.Errorf(
			"plugin export: %q is non-empty and does not look like a previous plugin export (missing .claude-plugin/plugin.json) — refusing to overwrite",
			out)
	}
	return nil
}

func writeManifest(root, version string) error {
	m := manifest{
		Name:        "qates",
		Version:     version,
		Description: "5 specialized QA sub-agents (analyst, test designer, automator, reviewer, ops), an orchestrator skill that routes QA work to them, and the full QATES skill set for test planning, test design, automation, review, and release ops.",
		Author:      author{Name: "Facundo Pasqua"},
		Homepage:    "https://github.com/FacundoPasqua/qates",
		Repository:  "https://github.com/FacundoPasqua/qates",
		License:     "MIT",
		Keywords:    []string{"qa", "testing", "test-automation", "test-design", "playwright", "agents"},
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("plugin export: marshal plugin.json: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Join(root, ".claude-plugin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("plugin export: create .claude-plugin: %w", err)
	}
	return os.WriteFile(filepath.Join(dir, "plugin.json"), data, 0o644)
}

// writeAgents renders the 5 QA sub-agents into agents/ using the SAME
// renderer as `qates install` (subagents.RenderAgentFile), so the two
// distribution channels can never disagree on frontmatter shape or
// model pinning.
func writeAgents(root string) (int, error) {
	dir := filepath.Join(root, "agents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, fmt.Errorf("plugin export: create agents dir: %w", err)
	}

	reg := qaagents.NewRegistry()
	count := 0
	// model.AllQAAgents() has a stable order — determinism contract.
	for _, id := range model.AllQAAgents() {
		a := reg.GetAgent(id)
		if a == nil {
			return count, fmt.Errorf("plugin export: agent %q not in registry", id)
		}
		filename := subagents.AgentFilename(id)
		if filename == "" {
			return count, fmt.Errorf("plugin export: no filename for agent %q", id)
		}
		body, err := subagents.RenderAgentFile(a)
		if err != nil {
			return count, fmt.Errorf("plugin export: render agent %q: %w", id, err)
		}
		if err := os.WriteFile(filepath.Join(dir, filename), body, 0o644); err != nil {
			return count, fmt.Errorf("plugin export: write agent %q: %w", id, err)
		}
		count++
	}
	return count, nil
}

// writeSkills copies every Optimization-set skill (model.AllSkills())
// into skills/<id>/SKILL.md — the documented plugin skills layout.
func writeSkills(root string) (int, error) {
	count := 0
	// model.AllSkills() has a stable order — determinism contract.
	for _, id := range model.AllSkills() {
		src := "skills/" + id.Path() + "/SKILL.md"
		content, err := assets.Skills.ReadFile(src)
		if err != nil {
			return count, fmt.Errorf("plugin export: skill asset %q: %w", src, err)
		}
		dir := filepath.Join(root, "skills", string(id))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return count, fmt.Errorf("plugin export: create skill dir %q: %w", id, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), content, 0o644); err != nil {
			return count, fmt.Errorf("plugin export: write skill %q: %w", id, err)
		}
		count++
	}
	return count, nil
}

// orchestratorFrontmatter is the trigger surface for the routing
// brain. Plugins cannot inject persistent context (see package doc),
// so this description is what makes Claude pull the orchestrator in
// when QA work shows up — it must enumerate the concrete QA intents
// rather than describe the skill abstractly.
const orchestratorFrontmatter = `---
name: qa-orchestrator
description: Routes QA work to the specialized qa-* sub-agents shipped by this plugin. Use for ANY QA request - analyzing a ticket, PRD, or requirement; writing a test plan or risk matrix; designing test cases; generating tests (unit, integration, e2e, API, Playwright, Cypress, Jest, pytest); reviewing a PR for testability or coverage; selecting regression tests; triaging bugs; generating smoke tests or release reports.
---

`

// writeOrchestratorSkill renders the orchestrator routing prompt as a
// skill. Body = the delegation variant of the orchestrator prompt +
// the shared routing tables, exactly the assets `qates install`
// composes into the system prompt.
func writeOrchestratorSkill(root string) error {
	orch, err := assets.QAAgentPrompts.ReadFile("qaagents/orchestrator.md")
	if err != nil {
		return fmt.Errorf("plugin export: orchestrator prompt: %w", err)
	}
	routing, err := assets.QAAgentPrompts.ReadFile("qaagents/orchestrator_routing.md")
	if err != nil {
		return fmt.Errorf("plugin export: orchestrator routing tables: %w", err)
	}

	var b strings.Builder
	b.WriteString(orchestratorFrontmatter)
	b.Write(orch)
	if !strings.HasSuffix(string(orch), "\n") {
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.Write(routing)
	if !strings.HasSuffix(string(routing), "\n") {
		b.WriteString("\n")
	}

	dir := filepath.Join(root, "skills", "qa-orchestrator")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("plugin export: create qa-orchestrator dir: %w", err)
	}
	return os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(b.String()), 0o644)
}
