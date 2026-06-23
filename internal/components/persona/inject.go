package persona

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

const (
	markerStart = "<!-- qates:system-prompt -->"
	markerEnd   = "<!-- /qates:system-prompt -->"
)

// Inject writes the QATES QA agent system into the agent's system prompt file.
// It inserts a marked section with the orchestrator prompt, active QA agents,
// and workflow descriptions so the AI coding agent knows how to delegate QA work.
func Inject(adapter agents.Adapter, preset model.PresetID) error {
	return InjectWithSkills(adapter, preset, nil)
}

// InjectWithSkills writes the QATES persona while rendering each active
// sub-agent's skill list through the effective skill set. A nil/empty list
// preserves legacy preset behaviour.
func InjectWithSkills(adapter agents.Adapter, preset model.PresetID, activeSkills []model.SkillID) error {
	promptPath := adapter.SystemPromptPath()

	// Read existing content (may not exist yet)
	existing, _ := os.ReadFile(promptPath)
	content := string(existing)

	// Remove any previous QATES section
	content = removeSection(content)

	// Adapters without an agents dir (Cursor, Windsurf, Gemini) cannot
	// spawn sub-agents — handing them the delegation orchestrator would
	// instruct Agent tool calls that can never resolve. They get the
	// inline variant: adopt the QA role instead of delegating to it.
	delegation := adapter.AgentsDir() != ""

	// Build the new QATES section
	section, err := buildSectionWithSkills(preset, activeSkills, delegation)
	if err != nil {
		return fmt.Errorf("failed to build system prompt section: %w", err)
	}

	// Append the section
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += "\n" + section + "\n"

	// Ensure the REAL parent directory of the prompt file exists — not just
	// the top-level GlobalConfigDir. For Cursor/Windsurf the prompt lives
	// at ~/.cursor/rules/qates.mdc but GlobalConfigDir is ~/.cursor, so
	// MkdirAll on the config dir alone would leave rules/ missing and the
	// subsequent WriteFile would fail on a fresh install.
	if parent := filepath.Dir(promptPath); parent != "" && parent != "." {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return fmt.Errorf("failed to create prompt parent dir %q: %w", parent, err)
		}
	}

	return os.WriteFile(promptPath, []byte(content), 0o644)
}

// Remove removes the QATES section from the system prompt.
func Remove(adapter agents.Adapter) error {
	promptPath := adapter.SystemPromptPath()
	existing, err := os.ReadFile(promptPath)
	if err != nil {
		return nil // nothing to remove
	}
	content := removeSection(string(existing))
	return os.WriteFile(promptPath, []byte(content), 0o644)
}

func removeSection(content string) string {
	startIdx := strings.Index(content, markerStart)
	if startIdx == -1 {
		return content
	}
	endIdx := strings.Index(content, markerEnd)
	if endIdx == -1 {
		return content
	}
	endIdx += len(markerEnd)

	// Remove trailing newlines after the section
	for endIdx < len(content) && content[endIdx] == '\n' {
		endIdx++
	}

	return content[:startIdx] + content[endIdx:]
}

func buildSection(preset model.PresetID) (string, error) {
	return buildSectionWithSkills(preset, nil, true)
}

// buildSectionWithSkills assembles the QATES persona. delegation selects
// the orchestrator variant: true renders the Agent-tool delegation prompt,
// false the inline role-adoption prompt for adapters without sub-agent
// support. Both share the routing tables, embedded once from
// orchestrator_routing.md.
func buildSectionWithSkills(preset model.PresetID, activeSkills []model.SkillID, delegation bool) (string, error) {
	variant := "qaagents/orchestrator.md"
	if !delegation {
		variant = "qaagents/orchestrator_inline.md"
	}
	orchestrator, err := assets.QAAgentPrompts.ReadFile(variant)
	if err != nil {
		return "", fmt.Errorf("orchestrator prompt not found: %w", err)
	}
	routing, err := assets.QAAgentPrompts.ReadFile("qaagents/orchestrator_routing.md")
	if err != nil {
		return "", fmt.Errorf("orchestrator routing tables not found: %w", err)
	}

	reg := qaagents.NewRegistry()
	activeAgents := reg.AgentsForPreset(preset)
	activeWorkflows := reg.WorkflowsForPreset(preset)

	var b strings.Builder

	b.WriteString(markerStart + "\n")
	b.WriteString("# QATES — QA Agentic Testing Ecosystem\n\n")
	b.WriteString(string(orchestrator))
	b.WriteString("\n")
	b.Write(routing)
	b.WriteString("\n")

	// Active agents with their skills
	b.WriteString("## Active QA Agents (preset: " + string(preset) + ")\n\n")
	for _, a := range activeAgents {
		b.WriteString("### " + a.Name + " (`" + string(a.ID) + "`)\n")
		b.WriteString(a.Description + "\n\n")
		b.WriteString("**Skills**: ")
		agentSkills := filterAgentSkills(a.Skills, activeSkills)
		skillNames := make([]string, len(agentSkills))
		for i, s := range agentSkills {
			skillNames[i] = string(s)
		}
		b.WriteString(strings.Join(skillNames, ", "))
		b.WriteString("\n\n")

		// Include the agent's system prompt
		promptFile := agentPromptFile(a.ID)
		if promptFile != "" {
			prompt, err := assets.QAAgentPrompts.ReadFile("qaagents/" + promptFile)
			if err == nil {
				summary := "System prompt for sub-agent delegation"
				if !delegation {
					summary = "System prompt to adopt for this QA role"
				}
				b.WriteString("<details><summary>" + summary + "</summary>\n\n")
				b.WriteString(string(prompt))
				b.WriteString("\n</details>\n\n")
			}
		}
	}

	// Active workflows
	b.WriteString("## Available Workflows\n\n")
	b.WriteString("Invoke these by name (e.g., \"run spec-to-test for this ticket\"):\n\n")
	for _, w := range activeWorkflows {
		b.WriteString("- **" + w.Name + "** (`" + string(w.ID) + "`): " + w.Description + "\n")
	}
	b.WriteString("\n")

	// Usage instructions — the delegation flavour instructs Agent tool
	// calls; the inline flavour must not (those targets cannot resolve
	// a subagent_type, so the instruction would always dead-end).
	b.WriteString("## How to Use QATES\n\n")
	if delegation {
		b.WriteString("When the user asks for QA work, use the **Agent tool** to delegate to the appropriate QA sub-agent.\n")
		b.WriteString("Each sub-agent has its own skills in `qates/` within your skills directory.\n\n")
		b.WriteString("**Example**: If the user says \"analyze this ticket and create tests\", run the `spec-to-test` workflow:\n")
		b.WriteString("1. Launch `qa-analyst` sub-agent with the ticket content\n")
		b.WriteString("2. Pass analyst output to `qa-test-designer` sub-agent\n")
		b.WriteString("3. Pass designer output to `qa-automator` sub-agent\n")
		b.WriteString("4. Synthesize all results into a single report\n\n")
	} else {
		b.WriteString("When the user asks for QA work, adopt the matching QA role from the routing table and produce that role's structured artifact yourself.\n")
		b.WriteString("Each role has its own skills in `qates/` within your skills directory.\n\n")
		b.WriteString("**Example**: If the user says \"analyze this ticket and create tests\", run the `spec-to-test` workflow phases in order:\n")
		b.WriteString("1. As `qa-analyst`, analyze the ticket\n")
		b.WriteString("2. As `qa-test-designer`, design test cases from the analysis\n")
		b.WriteString("3. As `qa-automator`, generate the test code\n")
		b.WriteString("4. Synthesize all results into a single report\n\n")
	}
	b.WriteString("See the workflow SKILL.md files in your skills directory for detailed orchestration instructions.\n")

	b.WriteString(markerEnd + "\n")

	return b.String(), nil
}

func agentPromptFile(id model.QAAgentID) string {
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
	default:
		return ""
	}
}

func filterAgentSkills(agentSkills []model.SkillID, activeSkills []model.SkillID) []model.SkillID {
	if len(activeSkills) == 0 {
		return agentSkills
	}
	active := make(map[model.SkillID]bool, len(activeSkills))
	for _, id := range activeSkills {
		active[id] = true
	}
	filtered := make([]model.SkillID, 0, len(agentSkills))
	for _, id := range agentSkills {
		if active[id] {
			filtered = append(filtered, id)
		}
	}
	return filtered
}
