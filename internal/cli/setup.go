package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var setupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Configure optional integrations (memory, MCP servers)",
	Long: `Setup optional QATES integrations.

QATES is a configuration injector, not an installer. The 'setup' command
helps you connect QATES with optional external tools like engram (memory),
without bundling them into the binary.`,
}

var setupMemoryCmd = &cobra.Command{
	Use:   "memory",
	Short: "Configure the engram memory integration for QA agents",
	Long: `Check whether the engram MCP server is installed and show how the QA
agents will use it to persist project context across sessions.

QATES does NOT install engram for you — it's a separate tool with its own
lifecycle. This command detects your installation and explains the topic key
schema the QA agents use.`,
	RunE: runSetupMemory,
}

func init() {
	setupCmd.AddCommand(setupMemoryCmd)
}

func runSetupMemory(cmd *cobra.Command, args []string) error {
	fmt.Println("=== QATES Memory Setup (engram) ===")
	fmt.Println()

	status := detectEngram()
	printEngramStatus(status)

	fmt.Println()
	printTopicKeySchema()

	if !status.Installed {
		fmt.Println()
		printEngramInstallGuide()
	} else {
		fmt.Println()
		fmt.Println("✓ Memory integration ready.")
		fmt.Println("  QA agents will automatically use engram when launched as sub-agents.")
		fmt.Println("  No further configuration needed.")
	}

	return nil
}

type engramStatus struct {
	Installed bool
	Source    string
	Path      string
}

func detectEngram() engramStatus {
	home, err := os.UserHomeDir()
	if err != nil {
		return engramStatus{}
	}

	claudeConfigs := []string{
		filepath.Join(home, ".claude.json"),
		filepath.Join(home, ".claude", "claude.json"),
		filepath.Join(home, ".claude", "mcp.json"),
		filepath.Join(home, ".config", "claude", "claude.json"),
	}

	for _, cfg := range claudeConfigs {
		if data, err := os.ReadFile(cfg); err == nil {
			if containsEngram(data) {
				return engramStatus{Installed: true, Source: "Claude Code MCP config", Path: cfg}
			}
		}
	}

	pluginDirs := []string{
		filepath.Join(home, ".claude", "plugins", "engram"),
		filepath.Join(home, ".claude", "mcp", "engram"),
	}
	for _, dir := range pluginDirs {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return engramStatus{Installed: true, Source: "Claude Code plugin", Path: dir}
		}
	}

	return engramStatus{Installed: false}
}

func containsEngram(data []byte) bool {
	var generic map[string]any
	if err := json.Unmarshal(data, &generic); err == nil {
		if hasEngramKey(generic) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(string(data)), "engram")
}

func hasEngramKey(m map[string]any) bool {
	for k, v := range m {
		if strings.Contains(strings.ToLower(k), "engram") {
			return true
		}
		if sub, ok := v.(map[string]any); ok {
			if hasEngramKey(sub) {
				return true
			}
		}
	}
	return false
}

func printEngramStatus(s engramStatus) {
	fmt.Println("Detection:")
	if s.Installed {
		fmt.Printf("  ✓ engram detected via %s\n", s.Source)
		fmt.Printf("    %s\n", s.Path)
	} else {
		fmt.Println("  ✗ engram not detected")
		fmt.Println("    (QA agents will still work — memory features will skip silently)")
	}
}

func printTopicKeySchema() {
	fmt.Println("Topic Key Schema (used by QA agents):")
	fmt.Println("  qates/project/{name}/stack        — detected frameworks, languages, runners")
	fmt.Println("  qates/project/{name}/conventions  — naming, file structure, assertion style")
	fmt.Println("  qates/project/{name}/domain       — business rules, entities, flows")
	fmt.Println("  qates/project/{name}/auth-flow    — auth model, token handling, roles")
	fmt.Println("  qates/project/{name}/test-data    — fixtures, factories, seed patterns")
	fmt.Println("  qates/project/{name}/bug-patterns — confirmed bug recipes for triage")
	fmt.Println("  qates/project/{name}/flaky-tests  — known flaky tests + diagnosis")
	fmt.Println("  qates/project/{name}/coverage-map — living coverage map per module")
}

func printEngramInstallGuide() {
	fmt.Println("To enable memory features, install engram:")
	fmt.Println()
	fmt.Println("  Repository: https://github.com/stravu/engram")
	fmt.Println()
	fmt.Println("  Quick install (Claude Code, user scope = available in every project):")
	// IMPORTANT: do NOT pass `-y` or `--yes` here. The Claude Code CLI's
	// commander.js parser intercepts short/long flags even when they appear
	// after the `--` separator, so the flags never reach npx. Validated
	// 2026-04-17 on Windows PowerShell — the bare form below registers
	// cleanly and npx proceeds non-interactively inside the MCP process.
	fmt.Println("    claude mcp add -s user engram -- npx @stravu/engram-mcp")
	fmt.Println()
	fmt.Println("  After installing, run 'qates setup memory' again to verify.")
	fmt.Println()
	fmt.Println("Note: engram provides semantic search across sessions. If it is not")
	fmt.Println("      installed, QATES falls back to the file store under ~/.qates/memory/")
	fmt.Println("      (see the memory-fallback-protocol skill). Presets acceleration and")
	fmt.Println("      optimization require one of the two backends to be reachable.")
}
