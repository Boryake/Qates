package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/version"
)

// TestVersionCmd_PrintsVersionString pins that 'qates version' surfaces
// whatever version.String() returns, with a trailing newline. The
// integration is trivial today but the test exists so a future
// refactor (e.g. adding a banner, switching to JSON output) catches
// the contract change before it lands in user terminals.
func TestVersionCmd_PrintsVersionString(t *testing.T) {
	saved := version.Version
	t.Cleanup(func() { version.Version = saved })
	version.Version = "v0.7.7"

	var buf bytes.Buffer
	versionCmd.SetOut(&buf)
	if err := versionCmd.RunE(versionCmd, nil); err != nil {
		t.Fatalf("versionCmd.RunE: %v", err)
	}
	got := buf.String()
	if !strings.Contains(got, "v0.7.7") {
		t.Errorf("expected output to include %q, got %q", "v0.7.7", got)
	}
	if !strings.HasSuffix(got, "\n") {
		t.Errorf("output should end with newline for terminal-friendliness, got %q", got)
	}
}
