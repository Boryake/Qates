// Package version centralises QATES build identification.
//
// Three sources of truth, in priority order:
//
//  1. The `Version` variable, set via `-ldflags="-X
//     github.com/FacundoPasqua/qates/internal/version.Version=v0.2.0"`
//     at release time (goreleaser will produce these).
//  2. The Go module info embedded by the toolchain when the user runs
//     `go install github.com/FacundoPasqua/qates/cmd/qates@latest` —
//     surfaced via `runtime/debug.ReadBuildInfo()` as
//     `bi.Main.Version` (semver tag) and the `vcs.revision` setting
//     (commit hash, even when no tag exists).
//  3. The literal string "dev" when neither is available — the
//     `go install ./cmd/qates` flow from a working tree dropped both
//     ldflags and module info pre-2026-04-27, leaving the binary
//     stamped as "0.0.0.0" with no commit attribution. Now we at
//     least print "dev" so users know they're on an unreleased build.
//
// The function String() is the single entry point all callers must
// use — never read Version directly. That keeps the fallback chain
// in one place when goreleaser ships and we move to ldflags-only.
package version

import (
	"regexp"
	"runtime/debug"
	"strings"
)

// pseudoVersionRe matches the synthetic semver the Go toolchain fabricates
// when a binary is built from a module path that has no real release tag
// (the `go install github.com/owner/repo@latest` flow, or `go install
// ./cmd/foo` from a fresh clone). Shape: v0.0.0-YYYYMMDDHHMMSS-12HEXCHARS,
// optionally suffixed with "+dirty" when the working tree had changes.
//
// We detect this shape so we DON'T treat it as a release version — printing
// "v0.0.0-20260504133247-d1a7fd19d7ce+dirty (d1a7fd1)" duplicates the
// commit hash and reads as a bug to anyone who notices.
var pseudoVersionRe = regexp.MustCompile(`^v\d+\.\d+\.\d+-\d{14}-[0-9a-f]{12}(\+dirty)?$`)

// Version is overridden at link time by `-ldflags="-X
// github.com/FacundoPasqua/qates/internal/version.Version=..."`.
// Empty means "use the runtime/debug fallback".
var Version = ""

// Commit is overridden at link time the same way Version is. Empty
// means "ask runtime/debug.ReadBuildInfo() for vcs.revision".
var Commit = ""

// String returns the best identification of this build.
//
// Format:
//
//	v0.2.0                 (clean release, ldflags-stamped)
//	v0.2.0 (abc1234)       (release with explicit commit)
//	(devel) abc1234        (go install from main, no tag yet)
//	(devel) abc1234-dirty  (working-tree had uncommitted changes at install)
//	dev                    (go install ./cmd/qates from a build with no
//	                        VCS info — e.g. a tarball without .git)
func String() string {
	if Version != "" {
		if Commit != "" {
			return Version + " (" + Commit + ")"
		}
		return Version
	}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	semver := bi.Main.Version
	rev, modified := vcsInfo(bi)

	// A pseudo-version from the Go toolchain already encodes the commit
	// hash. Collapse it to the (devel) path so we don't print the hash
	// twice. The "+dirty" suffix the toolchain may append is redundant
	// with our own `modified` flag from vcs.modified — we render dirty
	// once, in our own format.
	if pseudoVersionRe.MatchString(semver) {
		semver = ""
	}

	switch {
	case semver != "" && semver != "(devel)" && rev != "":
		return semver + " (" + rev + ")"
	case semver != "" && semver != "(devel)":
		return semver
	case rev != "":
		out := "(devel) " + rev
		if modified {
			out += "-dirty"
		}
		return out
	}
	return "dev"
}

// vcsInfo extracts the short commit hash and dirty-tree flag from the
// build info, when available. Returns ("", false) on any input we
// don't recognise — fail-soft, never panic; this is identification
// only, not correctness.
func vcsInfo(bi *debug.BuildInfo) (string, bool) {
	if bi == nil {
		return "", false
	}
	var rev string
	var modified bool
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = strings.EqualFold(s.Value, "true")
		}
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	return rev, modified
}
