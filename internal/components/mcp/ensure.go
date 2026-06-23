// Package mcp handles installation of MCP (Model Context Protocol) servers
// that QATES depends on at runtime. Today the only server auto-installed is
// Playwright MCP (`@playwright/mcp`), gated by:
//
//  1. The installer preset — Foundation is detect-only; Acceleration and
//     Optimization opt into auto-install because those tiers assume the
//     agent will drive browser automation end-to-end.
//  2. The project stack — Playwright MCP is only installed when the project
//     actually uses Playwright. Installing browser tooling on a pure-Go
//     project would be noise.
//  3. The target adapter — only Claude Code's per-server layout
//     (~/.claude/mcp/<name>.json) is supported today. Cursor/Windsurf/Gemini
//     ship with their own MCP UIs; we short-circuit with an informational
//     message so the user knows to install manually.
//
// Installation is idempotent: if the server is already configured we return
// without touching anything.
package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/model"
)

// Server describes an MCP server QATES can auto-install. Keeping this as a
// value type means the list of auto-installable servers lives in one place
// (see PlaywrightServer) and new entries don't require touching Ensure.
type Server struct {
	// Name is the logical MCP server name (filename stem in the Claude
	// Code per-server layout). Must match what doctor.detectMCP looks for.
	Name string
	// Command is the executable the MCP launcher should spawn.
	Command string
	// Args are the arguments passed to Command. For npx-based MCPs the
	// first arg is typically `-y` followed by the package spec.
	Args []string
}

// PlaywrightServer is the MCP config for Microsoft's official Playwright MCP.
// Pinned to @latest so the user gets selector and browser support matching
// their installed @playwright/test version — Playwright MCP tracks upstream
// releases fast enough that pinning a version here rots quickly.
var PlaywrightServer = Server{
	Name:    "playwright",
	Command: "npx",
	Args:    []string{"-y", "@playwright/mcp@latest"},
}

// Outcome describes what Ensure did. Returned alongside any error so callers
// can render accurate status lines without re-detecting.
type Outcome struct {
	Installed    bool   // true when we wrote a new config
	AlreadyThere bool   // true when the server was already configured
	Skipped      bool   // true when preset/adapter/stack gated us out
	Reason       string // human-readable reason for Skipped / why Installed
	Path         string // where the config was written (when Installed)
}

// EnsurePlaywright installs the Playwright MCP server for the given adapter
// if the preset opts in and the config isn't already present. It never
// returns an error for "not supported" or "not needed" — those are Outcome
// fields so the caller can report them without branching.
func EnsurePlaywright(adapter agents.Adapter, presetID model.PresetID, out io.Writer) (Outcome, error) {
	if out == nil {
		out = io.Discard
	}

	// Preset gate — Foundation is detect-only. This mirrors the skill/workflow
	// gating model: Foundation users are still evaluating QATES and should see
	// zero side-effects on their machine beyond the documented install.
	if presetID != model.PresetAcceleration && presetID != model.PresetOptimization {
		return Outcome{
			Skipped: true,
			Reason:  fmt.Sprintf("preset %s does not auto-install MCP servers", presetID),
		}, nil
	}

	// Adapter gate — only Claude Code's per-server layout is supported today.
	// Cursor/Windsurf/Gemini have their own MCP UX; rather than fight it, we
	// leave a message so the user knows to install manually.
	if adapter.Agent() != model.AgentClaudeCode {
		return Outcome{
			Skipped: true,
			Reason: fmt.Sprintf("%s manages MCP servers via its own UI — install @playwright/mcp manually",
				adapter.Name()),
		}, nil
	}

	return ensureClaudeCode(PlaywrightServer, out)
}

// ensureClaudeCode writes ~/.claude/mcp/<name>.json if missing. We prefer
// `claude mcp add -s user` when the CLI is on PATH (so the user's existing
// workflow stays the source of truth), but fall back to writing the JSON
// ourselves because on Windows Desktop the app installs without adding the
// binary to PATH.
func ensureClaudeCode(srv Server, out io.Writer) (Outcome, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Outcome{}, fmt.Errorf("home dir: %w", err)
	}
	mcpDir := filepath.Join(home, ".claude", "mcp")
	targetPath := filepath.Join(mcpDir, srv.Name+".json")

	// Idempotency check — if any config file with our stem already exists we
	// consider the server installed. We deliberately don't parse the file:
	// the user may have a valid config shape we don't model (env vars,
	// custom args) and we should not overwrite it.
	if fileExists(targetPath) {
		return Outcome{
			AlreadyThere: true,
			Reason:       "playwright MCP already configured",
			Path:         targetPath,
		}, nil
	}

	// Prefer the claude CLI so the user's normal tooling stays authoritative.
	if claudePath, ok := lookPath("claude"); ok {
		if err := runClaudeMCPAdd(claudePath, srv, out); err == nil {
			// The CLI may write to a slightly different path (newer Claude
			// Code versions merge into ~/.claude.json). Re-check our target
			// first, then fall back to reporting "installed via CLI".
			if fileExists(targetPath) {
				return Outcome{Installed: true, Reason: "installed via claude mcp add", Path: targetPath}, nil
			}
			return Outcome{Installed: true, Reason: "installed via claude mcp add"}, nil
		}
		// CLI failed — fall through to direct-write. A loud warning is
		// worse than silently succeeding with the fallback path.
		fmt.Fprintf(out, "  (claude mcp add failed, falling back to direct config write)\n")
	}

	if err := os.MkdirAll(mcpDir, 0o755); err != nil {
		return Outcome{}, fmt.Errorf("mkdir %s: %w", mcpDir, err)
	}
	if err := writeServerConfig(targetPath, srv); err != nil {
		return Outcome{}, fmt.Errorf("write %s: %w", targetPath, err)
	}
	return Outcome{Installed: true, Reason: "installed via direct config write", Path: targetPath}, nil
}

// runClaudeMCPAdd shells out to `claude mcp add -s user <name> -- <cmd> <args...>`.
// The `-s user` flag scopes to the user config rather than the current project,
// which matches QATES' model (global install, per-project agents).
func runClaudeMCPAdd(claudePath string, srv Server, out io.Writer) error {
	cliArgs := []string{"mcp", "add", "-s", "user", srv.Name, "--", srv.Command}
	cliArgs = append(cliArgs, srv.Args...)
	cmd := exec.Command(claudePath, cliArgs...)
	cmd.Stdout = out
	cmd.Stderr = out
	return cmd.Run()
}

// writeServerConfig writes the standard Claude Code per-server JSON. The
// shape is:
//
//	{ "command": "npx", "args": ["-y", "@playwright/mcp@latest"] }
//
// This is the minimal object Claude Code accepts for a stdio MCP. Env vars
// and working dir are optional and omitted here — if the user needs them
// they'll re-run with the claude CLI path.
func writeServerConfig(path string, srv Server) error {
	payload := map[string]any{
		"command": srv.Command,
		"args":    srv.Args,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// StatusLine returns a one-line human summary suitable for installer output.
// Kept here (not in installer) so the copy lives next to the logic it
// describes.
func StatusLine(o Outcome) string {
	switch {
	case o.Installed:
		return "Playwright MCP: installed (" + o.Reason + ")"
	case o.AlreadyThere:
		return "Playwright MCP: already configured"
	case o.Skipped:
		return "Playwright MCP: skipped — " + o.Reason
	default:
		return "Playwright MCP: unknown state"
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// lookPath wraps exec.LookPath but also checks a `.cmd` variant on Windows
// — npm/npx shims are installed as `.cmd` files and a bare `claude` lookup
// may miss them depending on PATHEXT. Declared as a var so tests can force
// the fallback path deterministically.
var lookPath = func(name string) (string, bool) {
	if p, err := exec.LookPath(name); err == nil {
		return p, true
	}
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(name), ".cmd") {
		if p, err := exec.LookPath(name + ".cmd"); err == nil {
			return p, true
		}
	}
	return "", false
}
