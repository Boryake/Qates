package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/FacundoPasqua/qates/internal/components/doctor"
	"github.com/FacundoPasqua/qates/internal/components/memory"
	qreport "github.com/FacundoPasqua/qates/internal/components/report"
	"github.com/spf13/cobra"
)

var reportCmd = &cobra.Command{
	Use:   "report",
	Short: "Generate QATES operational reports",
}

var (
	reportAdoptionJSON    bool
	reportAdoptionProject string
	reportAdoptionHTML    string
	reportMemoryJSON      bool
	reportMemoryProject   string
)

var reportAdoptionCmd = &cobra.Command{
	Use:   "adoption",
	Short: "Report QATES adoption signals without estimating ROI",
	Long: `Summarises observable adoption signals:
  • install state and preset
  • doctor score and verify readiness
  • enforcement sync/drift
  • MCP coverage
  • QATES guard violations
  • actionable recommendations

This command deliberately does NOT estimate monetary ROI. It reports the
adoption/readiness foundation needed before a savings model is meaningful.`,
	RunE: runReportAdoption,
}

func init() {
	reportAdoptionCmd.Flags().BoolVar(&reportAdoptionJSON, "json", false, "emit JSON instead of human-readable output")
	reportAdoptionCmd.Flags().StringVar(&reportAdoptionProject, "project", ".", "project path to report")
	reportAdoptionCmd.Flags().StringVar(&reportAdoptionHTML, "html", "", "write a self-contained HTML report (inline CSS + SVG, no JavaScript) to this path")
	reportCmd.AddCommand(reportAdoptionCmd)

	reportMemoryCmd.Flags().BoolVar(&reportMemoryJSON, "json", false, "emit JSON instead of human-readable output")
	reportMemoryCmd.Flags().StringVar(&reportMemoryProject, "project", ".", "project path to report")
	reportCmd.AddCommand(reportMemoryCmd)
}

func runReportAdoption(cmd *cobra.Command, args []string) error {
	dr, err := doctor.Run(context.Background(), doctor.Options{ProjectPath: reportAdoptionProject})
	if err != nil {
		return err
	}
	rep, err := qreport.RunAdoption(qreport.AdoptionOptions{
		ProjectPath: reportAdoptionProject,
		Doctor:      dr,
	})
	if err != nil {
		return err
	}
	if reportAdoptionHTML != "" {
		f, err := os.Create(reportAdoptionHTML)
		if err != nil {
			return fmt.Errorf("create HTML report: %w", err)
		}
		defer f.Close()
		if err := rep.WriteHTML(f); err != nil {
			return fmt.Errorf("render HTML report: %w", err)
		}
		fmt.Printf("HTML report written to %s\n", reportAdoptionHTML)
		return nil
	}
	if reportAdoptionJSON {
		return rep.WriteJSON(os.Stdout)
	}
	rep.WriteHuman(os.Stdout)
	return nil
}

var reportMemoryCmd = &cobra.Command{
	Use:   "memory",
	Short: "Report QATES persistent-memory status",
	Long: `Summarises the memory backend QATES agents should use:
  - active backend (Engram, file fallback, or none)
  - Engram config source when detected
  - file fallback path
  - saved memory topics for this project
  - recommendations for reliability`,
	RunE: runReportMemory,
}

func runReportMemory(cmd *cobra.Command, args []string) error {
	rep, err := memory.RunReport(memory.ReportOptions{ProjectPath: reportMemoryProject})
	if err != nil {
		return err
	}
	if reportMemoryJSON {
		return rep.WriteJSON(os.Stdout)
	}
	rep.WriteHuman(os.Stdout)
	return nil
}
