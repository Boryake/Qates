// Package subagents writes the per-agent files that Claude Code reads
// at session startup to register invocable subagent_types.
//
// Without this step QATES advertises sub-agents in the orchestrator
// prompt (qa-analyst, qa-automator, ...) that the host harness cannot
// resolve — every Agent tool call with subagent_type=qa-* fails with
// "Agent type not found", and the host model rationalizes its way
// into answering inline. That was the root cause of the
// delegation-bypass bug confirmed 2026-04-27 (~/.claude/agents/ was
// empty on every QATES install in the wild).
//
// Adapters that don't have an equivalent surface (Cursor, Windsurf,
// Gemini all return AgentsDir() == "") get a silent no-op. Their
// orchestrator prompt in the system file is the only delegation
// signal those agents understand today.
//
// Concurrency / atomicity model:
//
// Unlike skills.Inject, this package CANNOT swap the whole AgentsDir
// atomically — the directory is shared with files from other plugins
// and the user's own agents. The contract is per-file atomic instead:
// each file is written to a sibling .tmp path and renamed into place
// once the content is fully on disk. A failure mid-loop leaves the
// successfully-written-up-to-here files in their NEW state and the
// rest in their OLD state — never a half-written file.
package subagents

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/assets"
	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/qaagents"
)

// readAgentPromptFile is the package-level seam test code can shadow
// to inject deterministic read failures. Production code reads from
// the embedded assets FS; tests can swap a function that fails on a
// chosen agent to verify atomic-on-failure behaviour without depending
// on filesystem permissions.
var readAgentPromptFile = func(name string) ([]byte, error) {
	return assets.QAAgentPrompts.ReadFile("qaagents/" + name)
}

// Inject writes one Markdown file per QA sub-agent the preset includes
// into adapter.AgentsDir(). Adapters that return an empty AgentsDir
// (Cursor, Windsurf, Gemini today) are a silent no-op.
//
// File format:
//
//	---
//	name: qa-<id>
//	description: <description from registry>
//	model: sonnet
//	---
//
//	<embedded system prompt body>
//
// The frontmatter shape follows what Claude Code's
// ~/.claude/agents/*.md scan expects (verified against an installed
// plugin's agent file).
func Inject(adapter agents.Adapter, preset model.PresetID) error {
	dir := adapter.AgentsDir()
	if dir == "" {
		// Adapter doesn't support this surface — silent skip.
		return nil
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create agents dir %q: %w", dir, err)
	}

	reg := qaagents.NewRegistry()
	activeAgents := reg.AgentsForPreset(preset)

	// Track which files this preset owns so we can prune stale ones at
	// the end (e.g. downgrade from Optimization → Foundation must
	// remove qa-test-designer.md).
	keep := make(map[string]bool, len(activeAgents))

	for _, a := range activeAgents {
		filename := AgentFilename(a.ID)
		if filename == "" {
			// Unknown agent ID — skip rather than fail. Forward
			// compatibility: a preset added after this code was
			// compiled won't crash the install.
			continue
		}
		keep[filename] = true

		body, err := RenderAgentFile(a)
		if err != nil {
			return fmt.Errorf("build agent file %q: %w", filename, err)
		}

		if err := writeFileAtomic(filepath.Join(dir, filename), body); err != nil {
			return fmt.Errorf("write agent file %q: %w", filename, err)
		}
	}

	// Prune QATES-owned files that no longer belong to this preset.
	// Only touch filenames matching the qa-*.md pattern — never
	// generic files in the dir, which may belong to other plugins or
	// the user.
	if err := pruneStaleQATESFiles(dir, keep); err != nil {
		return fmt.Errorf("prune stale agent files: %w", err)
	}

	return nil
}

// Remove deletes every QATES-owned agent file in adapter.AgentsDir().
// Files that don't match the qa-*.md pattern are left intact —
// uninstall must not destroy other plugins' or the user's own agents.
//
// Returns nil if the directory doesn't exist or is empty: same
// no-friction contract as the other Remove() helpers in QATES.
func Remove(adapter agents.Adapter) error {
	dir := adapter.AgentsDir()
	if dir == "" {
		return nil
	}
	return pruneStaleQATESFiles(dir, nil)
}

// AgentFilename returns the basename QATES owns for a given QA agent
// ID. Empty for unknown IDs so callers can skip cleanly.
func AgentFilename(id model.QAAgentID) string {
	switch id {
	case model.QAAgentAnalyst:
		return "qa-analyst.md"
	case model.QAAgentTestDesigner:
		return "qa-test-designer.md"
	case model.QAAgentAutomator:
		return "qa-automator.md"
	case model.QAAgentReviewer:
		return "qa-reviewer.md"
	case model.QAAgentOps:
		return "qa-ops.md"
	}
	return ""
}

// agentPromptAsset returns the filename inside the embedded
// qaagents/ asset directory for a given QA agent ID.
func agentPromptAsset(id model.QAAgentID) string {
	switch id {
	case model.QAAgentAnalyst:
		return "analyst.md"
	case model.QAAgentTestDesigner:
		return "designer.md"
	case model.QAAgentAutomator:
		return "automator.md"
	case model.QAAgentReviewer:
		return "reviewer.md"
	case model.QAAgentOps:
		return "ops.md"
	}
	return ""
}

// RenderAgentFile assembles the full contents (frontmatter + body) for
// a single QA agent file. Exported because the Claude Code plugin
// exporter (internal/components/plugin) writes the exact same agent
// file format into the plugin's agents/ directory — one renderer, two
// distribution channels, zero drift between them.
func RenderAgentFile(a *qaagents.QAAgent) ([]byte, error) {
	asset := agentPromptAsset(a.ID)
	if asset == "" {
		return nil, fmt.Errorf("no prompt asset registered for agent %q", a.ID)
	}
	body, err := readAgentPromptFile(asset)
	if err != nil {
		return nil, fmt.Errorf("read prompt asset %q: %w", asset, err)
	}

	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: ")
	b.WriteString(string(a.ID))
	b.WriteString("\n")
	b.WriteString("description: ")
	// The description is single-line in the registry — no need to
	// escape multiline YAML. Quote-strip is defensive in case a
	// future description contains a literal `:` that would confuse
	// the YAML parser.
	b.WriteString(yamlSafeDescription(a.Description))
	b.WriteString("\n")
	b.WriteString("model: ")
	// Registry value wins; sonnet is the default for agents that don't
	// pin one. No tools: field — a whitelist would exclude
	// deployment-specific MCP tools (Jira, ADO) the agents rely on.
	if a.Model != "" {
		b.WriteString(a.Model)
	} else {
		b.WriteString("sonnet")
	}
	b.WriteString("\n")
	b.WriteString("---\n\n")
	b.Write(body)
	return []byte(b.String()), nil
}

// yamlSafeDescription wraps the description in a quoted string when
// it contains a colon, so the YAML parser doesn't misread it as a
// nested mapping. Pure prose descriptions are emitted bare.
func yamlSafeDescription(s string) string {
	if strings.ContainsAny(s, ":\"\n") {
		// Single-quote and escape any embedded single quotes by
		// doubling them — YAML 1.2 single-quoted scalar.
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return s
}

// writeFileAtomic writes data to path via a sibling .tmp file +
// rename. POSIX-atomic on the target filesystem; on Windows the
// rename fails if the target exists, so we remove first. The race
// window between Remove and Rename is small (microseconds) and
// acceptable because Inject is not concurrent with agent reads.
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".qates-tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	// Best-effort cleanup of stale target. On most filesystems Rename
	// would handle this atomically, but Windows historically has
	// not, and we'd rather make the contract explicit.
	_ = os.Remove(path)
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// pruneStaleQATESFiles removes every qa-*.md file in dir whose
// basename is not in keep. When keep is nil the function removes ALL
// qa-*.md files (used by Remove()).
//
// Files outside the qa-*.md pattern are left alone: we never own them.
func pruneStaleQATESFiles(dir string, keep map[string]bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !isQATESAgentFilename(name) {
			continue
		}
		if keep != nil && keep[name] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// isQATESAgentFilename matches the exact set of filenames QATES
// authors. Hard-coded rather than glob-pattern so we never accidentally
// nuke a user file that happens to start with `qa-` (e.g. someone's
// "qa-helper.md" plugin file).
func isQATESAgentFilename(name string) bool {
	switch name {
	case "qa-analyst.md", "qa-test-designer.md", "qa-automator.md",
		"qa-reviewer.md", "qa-ops.md":
		return true
	}
	return false
}
