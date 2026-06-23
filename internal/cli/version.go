package cli

import (
	"fmt"

	"github.com/FacundoPasqua/qates/internal/version"
	"github.com/spf13/cobra"
)

// versionCmd surfaces the build identification of the running binary.
//
// The pre-2026-04-27 build flow had no version stamping at all — `go
// install ./cmd/qates` produced a binary that reported `0.0.0.0` (the
// Windows file-properties default) with no commit attribution. This
// made support conversations frustrating: "what version do you have?"
// was unanswerable. The version package now derives an answer from
// either ldflags (release) or runtime/debug.ReadBuildInfo (go install
// from the module path).
//
// Both `qates version` and `qates --version` are supported. cobra's
// PersistentFlags handle the latter via rootCmd; the dedicated subcommand
// keeps the output stable for scripts that pipe it into release notes.
var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the QATES binary version and commit",
	Long: `Print the version of this QATES binary.

When the binary was built via 'go install', the version is derived from
the module path and the commit hash embedded by the Go toolchain. When
the binary was built via the release pipeline, ldflags inject an explicit
semver tag.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Fprintln(cmd.OutOrStdout(), version.String())
		return nil
	},
}
