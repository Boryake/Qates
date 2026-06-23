package cli

import (
	"fmt"
	"os"

	"github.com/FacundoPasqua/qates/internal/tui"
	"github.com/FacundoPasqua/qates/internal/version"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "qates",
	Short: "QATES — QA Agentic Testing Ecosystem",
	Long: `One command. Any agent. QA agentic configured and ready.

QATES transforms manual QA teams into agentic testing powerhouses
by injecting QA skills, workflows, and configurations into AI coding agents.`,
	// Version is set via the version package so cobra's --version flag
	// reflects the same identification as the explicit `qates version`
	// subcommand. Both paths must agree — a divergence would be the
	// same kind of "what version do I have" confusion the version
	// package exists to prevent.
	Version: version.String(),
}

var tuiCmd = &cobra.Command{
	Use:   "tui",
	Short: "Launch interactive TUI for guided installation",
	RunE: func(cmd *cobra.Command, args []string) error {
		return tui.Run()
	},
}

func Execute() error {
	// If `qates install` is called with no flags, launch the TUI.
	// Check if the user typed exactly "install" with no extra flags.
	if len(os.Args) == 2 && os.Args[1] == "install" {
		if err := tui.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "TUI error: %v\n", err)
			os.Exit(1)
		}
		return nil
	}
	return rootCmd.Execute()
}

func init() {
	rootCmd.AddCommand(installCmd)
	rootCmd.AddCommand(uninstallCmd)
	rootCmd.AddCommand(detectCmd)
	rootCmd.AddCommand(syncCmd)
	rootCmd.AddCommand(setupCmd)
	rootCmd.AddCommand(verifyCmd)
	rootCmd.AddCommand(doctorCmd)
	rootCmd.AddCommand(reportCmd)
	rootCmd.AddCommand(exportCmd)
	rootCmd.AddCommand(memoryCmd)
	rootCmd.AddCommand(hookCmd)
	rootCmd.AddCommand(guardCmd)
	rootCmd.AddCommand(trackCmd)
	rootCmd.AddCommand(tuiCmd)
	rootCmd.AddCommand(versionCmd)
}
