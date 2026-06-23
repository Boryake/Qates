package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/components/enforcement"
	"github.com/FacundoPasqua/qates/internal/components/persona"
	"github.com/FacundoPasqua/qates/internal/components/subagents"
	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/state"
	"github.com/spf13/cobra"
)

var flagUninstallAgent string

var uninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Remove QATES skills, workflows, and system prompt from an AI agent",
	RunE:  runUninstall,
}

func init() {
	uninstallCmd.Flags().StringVar(&flagUninstallAgent, "agent", "claude-code", "Target agent (claude-code, cursor, windsurf, gemini)")
}

func runUninstall(cmd *cobra.Command, args []string) error {
	agentID := model.AgentID(flagUninstallAgent)

	adapter, err := agents.NewAdapter(agentID)
	if err != nil {
		return fmt.Errorf("unsupported agent %q: %w", flagUninstallAgent, err)
	}

	fmt.Printf("Uninstalling QATES from %s...\n", adapter.Name())

	// 1. Remove QATES skills directory
	qatesDir := filepath.Join(adapter.SkillsDir(), "qates")
	if err := os.RemoveAll(qatesDir); err != nil {
		return fmt.Errorf("failed to remove skills: %w", err)
	}
	fmt.Println("  ✓ Skills removed")

	// 1b. Remove QATES sub-agent files from ~/.<agent>/agents/. Only
	// removes the qa-*.md files QATES owns — files from other plugins
	// or the user's own agents are preserved. No-op for adapters
	// without an AgentsDir (Cursor/Windsurf/Gemini).
	if err := subagents.Remove(adapter); err != nil {
		return fmt.Errorf("failed to remove sub-agent files: %w", err)
	}
	fmt.Println("  ✓ Sub-agent files removed (other agents preserved)")

	// 2. Remove QATES section from system prompt
	if err := persona.Remove(adapter); err != nil {
		return fmt.Errorf("failed to clean system prompt: %w", err)
	}
	fmt.Println("  ✓ System prompt cleaned")

	// 3. Remove QATES-authored PreToolUse hooks from settings.json, leaving
	// any user-authored hooks untouched. No-op for adapters that don't
	// support the hook model (Cursor/Windsurf/Gemini) — see enforcement
	// package for the full support matrix.
	if err := enforcement.Remove(adapter); err != nil {
		return fmt.Errorf("failed to remove enforcement hooks: %w", err)
	}
	fmt.Println("  ✓ Enforcement hooks removed (user hooks preserved)")

	// 3b. Remove QATES usage-tracking hooks (`qates track …`) — same
	// prefix-based discipline as the guards, separate family. The
	// usage.jsonl log itself is preserved, like the memory store: it's
	// the user's data, not ours to delete.
	if err := enforcement.RemoveTracking(adapter); err != nil {
		return fmt.Errorf("failed to remove usage tracking hooks: %w", err)
	}
	fmt.Println("  ✓ Usage tracking hooks removed (event log preserved at ~/.qates/usage.jsonl)")

	// 4. Remove state file. Intentionally does NOT touch ~/.qates/memory/
	// — the Layer 2 file store holds accumulated user context (months of
	// project knowledge) and uninstall must never destroy it silently.
	// Users who want a clean wipe can `rm -rf ~/.qates/memory/` themselves.
	if err := state.Remove(); err != nil {
		return fmt.Errorf("failed to remove state: %w", err)
	}
	fmt.Println("  ✓ State removed (memory preserved at ~/.qates/memory/)")

	fmt.Printf("\nDone! QATES has been removed from %s.\n", adapter.Name())
	fmt.Println("Your memory store at ~/.qates/memory/ was left untouched — reinstall will pick it up.")
	return nil
}
