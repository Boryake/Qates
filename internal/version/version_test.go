package version

import (
	"strings"
	"testing"
)

// TestString_LdflagsTakesPrecedence pins that an explicit ldflags-set
// Version always wins over runtime/debug â€” that is the contract release
// builds depend on. If we ever flip the precedence, goreleaser builds
// would silently get overridden by whatever the toolchain claims about
// the build, which defeats the whole point of stamping a release.
func TestString_LdflagsTakesPrecedence(t *testing.T) {
	saved := Version
	t.Cleanup(func() { Version = saved })
	savedC := Commit
	t.Cleanup(func() { Commit = savedC })

	Version = "v0.5.0"
	Commit = ""
	if got := String(); got != "v0.5.0" {
		t.Errorf("String() = %q, want exactly %q", got, "v0.5.0")
	}

	Commit = "abc1234"
	if got := String(); got != "v0.5.0 (abc1234)" {
		t.Errorf("String() with Commit set = %q, want %q", got, "v0.5.0 (abc1234)")
	}
}

// TestString_FallbackIsNeverEmpty pins the operational invariant: even
// the worst-case build (no ldflags, no module info, no VCS) must
// produce a non-empty string. Anything else makes "qates version"
// print a blank line, which is worse than printing "dev".
func TestString_FallbackIsNeverEmpty(t *testing.T) {
	saved := Version
	t.Cleanup(func() { Version = saved })
	Version = ""

	got := String()
	if strings.TrimSpace(got) == "" {
		t.Errorf("String() must never be empty, got %q", got)
	}
}

// TestIsPseudoVersion pins the toolchain-pseudo-version detector. The Go
// toolchain fabricates a v0.0.0-YYYYMMDDHHMMSS-COMMIT shape when there is
// no real release tag â€” printing it verbatim + appending our own (rev)
// duplicates the commit hash, which reads as a bug. The detector lets
// String() collapse to the (devel) path for these cases.
func TestIsPseudoVersion(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want bool
	}{
		{"clean pseudo-version", "v0.0.0-20260504133247-d1a7fd19d7ce", true},
		{"pseudo-version with +dirty", "v0.0.0-20260504133247-d1a7fd19d7ce+dirty", true},
		{"clean release tag", "v0.2.0", false},
		{"empty", "", false},
		{"devel marker", "(devel)", false},
		{"short commit only", "d1a7fd1", false},
		{"semver with build metadata", "v0.2.0+build123", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pseudoVersionRe.MatchString(tt.s)
			if got != tt.want {
				t.Errorf("pseudoVersionRe.MatchString(%q) = %v, want %v", tt.s, got, tt.want)
			}
		})
	}
}
