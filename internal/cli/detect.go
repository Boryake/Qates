package cli

import (
	"fmt"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/components/frameworks"
	"github.com/spf13/cobra"
)

var detectCmd = &cobra.Command{
	Use:   "detect [project-path]",
	Short: "Detect AI agents and test frameworks",
	RunE:  runDetect,
}

func runDetect(cmd *cobra.Command, args []string) error {
	projectPath := "."
	if len(args) > 0 {
		projectPath = args[0]
	}

	// Detect agents
	registry := agents.NewRegistry()
	found := registry.Detect()
	fmt.Println("=== AI Agents ===")
	if len(found) == 0 {
		fmt.Println("  No supported agents found.")
	}
	for _, a := range found {
		fmt.Printf("  ✓ %s (Tier %d)\n", a.Name(), a.Tier())
	}

	// Detect frameworks
	fws := frameworks.Detect(projectPath)
	fmt.Println("\n=== Test Frameworks ===")
	if len(fws) == 0 {
		fmt.Println("  No test frameworks detected.")
	}
	for _, fw := range fws {
		fmt.Printf("  ✓ %s\n", fw)
	}

	return nil
}
