package cli

import (
	"fmt"

	"github.com/FacundoPasqua/qates/internal/components/hook"
	"github.com/spf13/cobra"
)

var hookCmd = &cobra.Command{
	Use:   "hook",
	Short: "Manage Git hooks that run 'qates verify' automatically",
	Long: `Install or remove a pre-commit hook that runs 'qates verify' against
staged test files, blocking any commit that introduces hallucinated or
broken generated tests.

Flavours:
  husky   — writes .husky/pre-commit (for repos that use Husky)
  native  — writes .git/hooks/pre-commit (plain Git, no tooling needed)
  auto    — pick husky when .husky/ exists, else native (default)`,
}

var (
	hookFlavour string
	hookLevel   string
	hookProject string
	hookForce   bool
)

var hookInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Install the QATES pre-commit hook",
	RunE:  runHookInstall,
}

var hookUninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Remove the QATES pre-commit hook (leaves user-authored hooks alone)",
	RunE:  runHookUninstall,
}

func init() {
	hookInstallCmd.Flags().StringVar(&hookFlavour, "flavour", "auto", "hook flavour: auto|husky|native")
	hookInstallCmd.Flags().StringVar(&hookLevel, "level", "medium", "qates verify level: light|medium|full")
	hookInstallCmd.Flags().StringVar(&hookProject, "project", ".", "repo root")
	hookInstallCmd.Flags().BoolVar(&hookForce, "force", false, "overwrite an existing pre-commit hook")

	hookUninstallCmd.Flags().StringVar(&hookProject, "project", ".", "repo root")

	hookCmd.AddCommand(hookInstallCmd)
	hookCmd.AddCommand(hookUninstallCmd)
}

func runHookInstall(cmd *cobra.Command, args []string) error {
	res, err := hook.Install(hook.Options{
		ProjectPath: hookProject,
		Flavour:     hook.Flavour(hookFlavour),
		Level:       hookLevel,
		Force:       hookForce,
	})
	if err != nil {
		return err
	}

	verb := "Installed"
	if res.Overwrote {
		verb = "Updated"
	}
	fmt.Printf("%s %s hook → %s\n", verb, res.Flavour, res.Path)
	fmt.Printf("Will run: qates verify --level %s <staged files>\n", hookLevel)
	fmt.Println("\nTry it: stage a .ts/.js file and run `git commit`.")
	return nil
}

func runHookUninstall(cmd *cobra.Command, args []string) error {
	if err := hook.Uninstall(hook.Options{ProjectPath: hookProject}); err != nil {
		return err
	}
	fmt.Println("QATES pre-commit hook removed (user-authored hooks left untouched).")
	return nil
}
