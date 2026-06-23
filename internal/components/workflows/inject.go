package workflows

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/assets"
	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/qaagents"
)

// Inject copies the workflow orchestration prompts for the given preset
// into the agent's skills directory as invocable skills.
func Inject(adapter agents.Adapter, preset model.PresetID) error {
	if !adapter.SupportsWorkflows() {
		return nil // silently skip agents that don't support workflows
	}

	reg := qaagents.NewRegistry()
	wfs := reg.WorkflowsForPreset(preset)
	targetDir := filepath.Join(adapter.SkillsDir(), "qates")

	for _, wf := range wfs {
		if err := injectWorkflow(wf.ID, targetDir); err != nil {
			return fmt.Errorf("failed to inject workflow %s: %w", wf.ID, err)
		}
	}

	return nil
}

func injectWorkflow(id model.WorkflowID, targetDir string) error {
	// Workflow files in the embedded FS are flat: workflows/{id}.md
	srcPath := "workflows/" + string(id) + ".md"

	content, err := assets.Workflows.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("workflow file not found: %s: %w", srcPath, err)
	}

	destDir := filepath.Join(targetDir, string(id))
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}

	// Write as SKILL.md so Claude Code picks it up as an invocable skill
	destPath := filepath.Join(destDir, "SKILL.md")
	return os.WriteFile(destPath, content, 0o644)
}
