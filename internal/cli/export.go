package cli

import (
	"fmt"

	"github.com/FacundoPasqua/qates/internal/components/plugin"
	"github.com/spf13/cobra"
)

var exportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export QATES assets to distribution formats",
}

var (
	exportPluginOut     string
	exportPluginVersion string
)

var exportPluginCmd = &cobra.Command{
	Use:   "plugin",
	Short: "Export the embedded QA agents and skills as a Claude Code plugin",
	Long: `Materializes a Claude Code plugin directory from the embedded QATES assets:
  - .claude-plugin/plugin.json manifest
  - agents/   — the 5 QA sub-agents (same rendering as qates install)
  - skills/   — every Optimization-set skill plus the qa-orchestrator
                routing skill (plugins cannot inject persistent context,
                so the orchestrator ships as a model-invoked skill)

The export is deterministic: identical inputs produce a byte-identical
tree, which lets CI diff the committed claude-plugin/qates copy against
a fresh export. Enforcement hooks are intentionally NOT exported — they
shell out to the qates binary, which plugin users may not have.`,
	RunE: runExportPlugin,
}

func init() {
	exportPluginCmd.Flags().StringVar(&exportPluginOut, "out", "./qates-plugin", "output directory for the plugin tree")
	exportPluginCmd.Flags().StringVar(&exportPluginVersion, "plugin-version", plugin.DefaultVersion, "version written to plugin.json")
	exportCmd.AddCommand(exportPluginCmd)
}

func runExportPlugin(cmd *cobra.Command, args []string) error {
	sum, err := plugin.Export(plugin.Options{
		OutDir:  exportPluginOut,
		Version: exportPluginVersion,
	})
	if err != nil {
		return err
	}
	fmt.Printf("Claude Code plugin exported to %s\n", sum.OutDir)
	fmt.Printf("  version: %s\n", sum.Version)
	fmt.Printf("  skills:  %d (incl. qa-orchestrator)\n", sum.Skills)
	fmt.Printf("  agents:  %d\n", sum.Agents)
	return nil
}
