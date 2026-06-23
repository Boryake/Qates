package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

// setFakeHome points os.UserHomeDir() at a tempdir for the duration of the
// test. Handles both the POSIX (HOME) and Windows (USERPROFILE) conventions.
func setFakeHome(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}

// TestDetectMCP_PerServerJSON covers the real-world Claude Code layout where
// each MCP server is a standalone file under ~/.claude/mcp/<name>.json. This
// used to miss detection — doctor looked for a single ~/.claude/mcp.json
// file or a ~/.claude/mcp/<name>/ directory and never scanned the folder.
func TestDetectMCP_PerServerJSON(t *testing.T) {
	home := t.TempDir()
	setFakeHome(t, home)

	mcpDir := filepath.Join(home, ".claude", "mcp")
	if err := os.MkdirAll(mcpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Drop an engram.json — any contents, detection is by filename stem.
	if err := os.WriteFile(filepath.Join(mcpDir, "engram.json"), []byte(`{"command":"npx"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	got := detectMCP("engram")
	if !got.Installed {
		t.Fatalf("expected engram to be detected, got %+v", got)
	}
	if got.Source == "" {
		t.Error("Source should be populated when Installed=true")
	}
	if !filepath.IsAbs(got.Path) || filepath.Base(got.Path) != "engram.json" {
		t.Errorf("Path should point at engram.json, got %q", got.Path)
	}
}

// TestDetectMCP_NotInstalled — fresh HOME with no Claude dirs should return
// Installed=false without erroring.
func TestDetectMCP_NotInstalled(t *testing.T) {
	home := t.TempDir()
	setFakeHome(t, home)

	got := detectMCP("engram")
	if got.Installed {
		t.Errorf("expected not installed in empty home, got %+v", got)
	}
}

// TestDetectMCP_MarketplacePlugin — plugins installed via marketplace live
// under ~/.claude/plugins/marketplaces/<name>.
func TestDetectMCP_MarketplacePlugin(t *testing.T) {
	home := t.TempDir()
	setFakeHome(t, home)

	mp := filepath.Join(home, ".claude", "plugins", "marketplaces", "engram")
	if err := os.MkdirAll(mp, 0o755); err != nil {
		t.Fatal(err)
	}

	got := detectMCP("engram")
	if !got.Installed {
		t.Fatalf("expected marketplace plugin to be detected, got %+v", got)
	}
	if got.Source != "Claude Code plugin" {
		t.Errorf("expected plugin source, got %q", got.Source)
	}
}

// TestDetectMCP_DifferentServerDoesNotFalseMatch — engram.json shouldn't
// match a query for "jira" just because both files sit in ~/.claude/mcp/.
func TestDetectMCP_DifferentServerDoesNotFalseMatch(t *testing.T) {
	home := t.TempDir()
	setFakeHome(t, home)

	mcpDir := filepath.Join(home, ".claude", "mcp")
	if err := os.MkdirAll(mcpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Only jira.json exists.
	if err := os.WriteFile(filepath.Join(mcpDir, "jira.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	got := detectMCP("engram")
	if got.Installed {
		t.Errorf("should not detect engram when only jira.json exists: %+v", got)
	}
}

// TestCheckMCPServers_IncludesPlaywrightWhenStackDetectsIt is the regression
// test for the doctor display bug observed 2026-04-27 on a real Mac install:
// the Stack section of qates doctor reported "Frameworks: playwright" but
// the MCP servers section did NOT list "playwright" at all (only engram,
// jira, azure-devops, context7). Per checkMCPServers in mcp.go:36-39, the
// "playwright" entry must be conditionally appended to the known list when
// stackHasFramework(stack, FrameworkPlaywright) returns true. This test
// pins that contract end-to-end at the function level â€” separate from the
// detectMCP unit tests above which only cover individual servers.
func TestCheckMCPServers_IncludesPlaywrightWhenStackDetectsIt(t *testing.T) {
	home := t.TempDir()
	setFakeHome(t, home)

	stack := Stack{
		Frameworks: []model.FrameworkID{model.FrameworkPlaywright},
	}

	checks := checkMCPServers(stack)

	var found bool
	for _, c := range checks {
		if c.Name == "playwright" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("checkMCPServers did not include 'playwright' even though stack has FrameworkPlaywright. Got entries: %+v", checks)
	}
}

// TestCheckMCPServers_DoesNotListPlaywrightOnNonPlaywrightStack pins the
// inverse: a Go project (or any project without Playwright) should NOT see
// "playwright" in the MCP report. Listing "âœ— playwright not detected" on a
// pure Go project would be pure noise. Comment in mcp.go:29 explicitly calls
// this out as a non-goal.
func TestCheckMCPServers_DoesNotListPlaywrightOnNonPlaywrightStack(t *testing.T) {
	home := t.TempDir()
	setFakeHome(t, home)

	stack := Stack{Frameworks: nil}

	checks := checkMCPServers(stack)
	for _, c := range checks {
		if c.Name == "playwright" {
			t.Errorf("checkMCPServers should not list 'playwright' on a non-Playwright stack, but found: %+v", c)
		}
	}
}
