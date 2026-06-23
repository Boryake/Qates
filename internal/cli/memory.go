package cli

import (
	"os"

	"github.com/FacundoPasqua/qates/internal/components/memory"
	"github.com/spf13/cobra"
)

var memoryCmd = &cobra.Command{
	Use:   "memory",
	Short: "Inspect QATES persistent memory backends",
}

var (
	memoryDoctorJSON    bool
	memoryDoctorProject string
)

var memoryDoctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Diagnose QATES memory backend availability",
	Long: `Diagnoses the persistent-memory layer QATES agents should use:
  - Engram MCP detection
  - file-fallback availability under ~/.qates/memory
  - saved fallback topics for the current project
  - concrete recommendations when memory is degraded`,
	RunE: runMemoryDoctor,
}

func init() {
	memoryDoctorCmd.Flags().BoolVar(&memoryDoctorJSON, "json", false, "emit JSON instead of human-readable output")
	memoryDoctorCmd.Flags().StringVar(&memoryDoctorProject, "project", ".", "project path to diagnose")
	memoryCmd.AddCommand(memoryDoctorCmd)
}

func runMemoryDoctor(cmd *cobra.Command, args []string) error {
	rep, err := memory.RunReport(memory.ReportOptions{ProjectPath: memoryDoctorProject})
	if err != nil {
		return err
	}
	if memoryDoctorJSON {
		return rep.WriteJSON(os.Stdout)
	}
	rep.WriteHuman(os.Stdout)
	return nil
}
