package cli

import (
	"context"
	"os"

	"github.com/FacundoPasqua/qates/internal/components/doctor"
	"github.com/spf13/cobra"
)

var (
	doctorJSON    bool
	doctorProject string
)

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Diagnose project readiness for agentic QA",
	Long: `Runs a readiness diagnostic:

  • Detects the project's stack (languages + test frameworks)
  • Probes the tool chain (node, tsc, eslint, playwright, git)
  • Reads QATES install state (preset, agents, skill count)
  • Checks configured MCP servers (engram for memory)
  • Derives the deepest 'qates verify' level achievable
  • Produces a 0/10 readiness score

Doctor never fails on missing tools — the report shows gaps so you can fix
them. Use --json for machine-readable output (CI dashboards, scripts).`,
	RunE: runDoctor,
}

func init() {
	doctorCmd.Flags().BoolVar(&doctorJSON, "json", false, "emit JSON instead of human-readable output")
	doctorCmd.Flags().StringVar(&doctorProject, "project", ".", "project path to diagnose")
}

func runDoctor(cmd *cobra.Command, args []string) error {
	report, err := doctor.Run(context.Background(), doctor.Options{
		ProjectPath: doctorProject,
	})
	if err != nil {
		return err
	}

	if doctorJSON {
		return report.WriteJSON(os.Stdout)
	}
	report.WriteHuman(os.Stdout)
	return nil
}
