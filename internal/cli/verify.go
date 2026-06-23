package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/FacundoPasqua/qates/internal/components/verify"
	"github.com/spf13/cobra"
)

var (
	verifyLevelFlag   string
	verifyJSONFlag    bool
	verifyProjectFlag string
)

var verifyCmd = &cobra.Command{
	Use:   "verify [paths...]",
	Short: "Validate QA-agent-generated test code",
	Long: `Run syntax, lint, and (optionally) framework dry-run checks on test files
produced by QATES QA agents.

Levels:
  light    Syntax-only checks (node/tsc light, gofmt, python py_compile).
  medium   Syntax + lint/tooling (tsc, eslint, gofmt, py_compile). Default.
  full     Everything + framework discovery (playwright --list, go test --list, pytest --collect-only).

The command exits with a non-zero status if any file fails validation,
making it CI-friendly. Missing tools (e.g. eslint not installed) are
reported but do NOT fail the run — they're treated as environmental
gaps, not code defects.

Examples:
  qates verify ./tests
  qates verify --level full ./e2e
  qates verify --json ./tests > report.json`,
	Args: cobra.MinimumNArgs(1),
	RunE: runVerify,
}

func init() {
	verifyCmd.Flags().StringVarP(&verifyLevelFlag, "level", "l", "medium",
		"Validation depth: light, medium, or full")
	verifyCmd.Flags().BoolVar(&verifyJSONFlag, "json", false,
		"Emit JSON report to stdout (disables human-readable output)")
	verifyCmd.Flags().StringVar(&verifyProjectFlag, "project", "",
		"Project root (for resolving node_modules/.bin tools). Defaults to CWD.")
}

func runVerify(cmd *cobra.Command, args []string) error {
	level, err := verify.ParseLevel(verifyLevelFlag)
	if err != nil {
		return err
	}

	projectRoot := verifyProjectFlag
	if projectRoot == "" {
		if cwd, err := os.Getwd(); err == nil {
			projectRoot = cwd
		}
	}

	svc := verify.NewService(verify.Options{
		Level:       level,
		ProjectRoot: projectRoot,
	})

	report, err := svc.Run(context.Background(), args)
	if err != nil {
		return err
	}

	if verifyJSONFlag {
		if err := report.WriteJSON(os.Stdout); err != nil {
			return fmt.Errorf("write json report: %w", err)
		}
	} else {
		report.WriteHuman(os.Stdout)
	}

	if report.HasFailures() {
		// Non-zero exit for CI. Cobra prints the error so we return a silent one
		// by using SilenceUsage + a custom message.
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		os.Exit(1)
	}
	return nil
}
