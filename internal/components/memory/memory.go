// Package memory detects which persistent-memory backend is available to
// QATES agents and enforces preset-level requirements at install time.
//
// QATES memory is 3-layered:
//   - Layer 1: engram MCP server (preferred)
//   - Layer 2: file store under ~/.qates/memory/ (fallback — always usable)
//   - Layer 3: preset gate — "acceleration" and "optimization" require that at
//     least one of the two layers is reachable, because memory is mandatory
//     for cross-session QA work at scale.
//
// This package does NOT implement the backends themselves — engram runs as
// an external MCP server and the file backend is exercised by the agent's
// own Read/Write/Glob tools. What we do here is:
//   - detect whether engram is installed for the active user
//   - detect whether ~/.qates/memory/ exists (or can be created)
//   - expose a Gate() that CLI commands call to enforce preset requirements
//
// By centralising detection here we avoid four copies of the same logic
// scattered across doctor, setup, install, and the skill injection path.
package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/FacundoPasqua/qates/internal/model"
)

// Backend identifies which memory layer is active.
type Backend string

const (
	// BackendEngram means the engram MCP server is detected for this user.
	BackendEngram Backend = "engram"
	// BackendFile means the file store under ~/.qates/memory/ is usable.
	// Either it already exists, or the ~/.qates/ root is writable so it can
	// be created on first save.
	BackendFile Backend = "file"
	// BackendNone means neither backend is reachable — a broken install at
	// Acceleration or Optimization presets.
	BackendNone Backend = "none"
)

// Status summarises what memory backends are available.
type Status struct {
	Engram     bool   `json:"engram"`
	File       bool   `json:"file"`
	FilePath   string `json:"file_path,omitempty"`
	EngramPath string `json:"engram_path,omitempty"`
	Source     string `json:"source,omitempty"` // where engram was detected
}

// Active returns the backend QATES would use right now. Engram wins over
// files when both are present; BackendNone is returned only when neither is
// reachable.
func (s Status) Active() Backend {
	switch {
	case s.Engram:
		return BackendEngram
	case s.File:
		return BackendFile
	default:
		return BackendNone
	}
}

// Detect inspects the current user's home for both memory backends. It
// never returns an error — a missing home dir just yields a zero Status,
// which Callers interpret as "no memory".
func Detect() Status {
	home, err := os.UserHomeDir()
	if err != nil {
		return Status{}
	}
	return DetectIn(home)
}

// DetectIn is the same as Detect but takes the home directory explicitly.
// Keeping this public makes memory.Detect cross-platform testable: tests
// point it at a t.TempDir() instead of the real ~/.
func DetectIn(home string) Status {
	s := Status{}

	// Engram detection mirrors the existing setup.detectEngram() logic so
	// the two code paths agree. We do NOT import cli/setup.go to avoid an
	// import cycle; the probe is small enough to duplicate.
	engramCfgs := []string{
		filepath.Join(home, ".claude.json"),
		filepath.Join(home, ".claude", "claude.json"),
		filepath.Join(home, ".claude", "mcp.json"),
		filepath.Join(home, ".config", "claude", "claude.json"),
	}
	for _, cfg := range engramCfgs {
		if data, err := os.ReadFile(cfg); err == nil && mentionsEngram(data) {
			s.Engram = true
			s.EngramPath = cfg
			s.Source = "Claude Code MCP config"
			break
		}
	}
	if !s.Engram {
		pluginDirs := []string{
			filepath.Join(home, ".claude", "plugins", "engram"),
			filepath.Join(home, ".claude", "mcp", "engram"),
		}
		for _, dir := range pluginDirs {
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				s.Engram = true
				s.EngramPath = dir
				s.Source = "Claude Code plugin"
				break
			}
		}
	}

	// File backend: the directory either exists OR its parent (~/.qates)
	// is writable. We treat "can create" as "available" because the first
	// save will materialize the tree — making it a hard requirement that
	// the directory pre-exists would punish users who installed QATES
	// from a binary that never wrote state.
	memDir := FileStoreDir(home)
	s.FilePath = memDir
	if _, err := os.Stat(memDir); err == nil {
		s.File = true
	} else if parent := filepath.Dir(memDir); canCreate(parent) {
		s.File = true
	}

	return s
}

// FileStoreDir returns the absolute path of the file-based memory store
// for a given home directory. Exposed so doctor + setup can print the same
// path the skills will actually use.
func FileStoreDir(home string) string {
	return filepath.Join(home, ".qates", "memory")
}

// EnsureFileStore creates ~/.qates/memory/ if it does not exist. Idempotent.
// Callers use this during `qates install` to materialise the directory so
// agents do not race on first save.
func EnsureFileStore(home string) (string, error) {
	dir := FileStoreDir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create memory store: %w", err)
	}
	return dir, nil
}

// Gate validates that the memory requirement for a preset is satisfied.
// Foundation is a soft warning: we want new users to try QATES without
// installing MCP servers. Acceleration and Optimization treat missing
// memory as a broken install.
//
// Returns (ok, messageForUser). When ok is false the caller MUST NOT
// proceed with the install step — emit the message and abort.
func Gate(preset model.PresetID, s Status) (bool, string) {
	switch preset {
	case model.PresetAcceleration, model.PresetOptimization:
		if s.Active() == BackendNone {
			return false, hardFailMessage(preset)
		}
		return true, ""
	case model.PresetFoundation:
		// Foundation: always OK. Callers may still print a soft hint if
		// engram is absent, but we do not block here.
		return true, ""
	default:
		// Unknown preset → do not gate; unrelated command is failing
		// for a different reason.
		return true, ""
	}
}

func hardFailMessage(preset model.PresetID) string {
	var b strings.Builder
	fmt.Fprintf(&b, "preset '%s' requires a working memory backend.\n\n", preset)
	b.WriteString("QATES memory has three layers:\n")
	b.WriteString("  1. engram MCP    — preferred, semantic search + auto-compaction\n")
	b.WriteString("  2. file store    — fallback, plain markdown under ~/.qates/memory/\n")
	b.WriteString("  3. install gate  — this check\n\n")
	b.WriteString("Neither backend is reachable from this environment.\n\n")
	b.WriteString("Fix it with ONE of:\n")
	// Drop `-y` / `--yes` — Claude Code's CLI parser intercepts them even
	// after `--`, so npx never sees them. The bare form works.
	b.WriteString("  • Install engram:  claude mcp add -s user engram -- npx @stravu/engram-mcp\n")
	b.WriteString("  • Or ensure HOME is writable so ~/.qates/memory/ can be created\n")
	b.WriteString("  • Or install with '--preset foundation' while you evaluate\n")
	return b.String()
}

// mentionsEngram walks a possibly-nested MCP config JSON blob looking for
// any key or string value mentioning "engram". Falls back to a case-
// insensitive substring search when JSON parsing fails — some Claude Code
// configs are not strictly valid JSON (stray comments, etc.).
func mentionsEngram(data []byte) bool {
	var generic map[string]any
	if err := json.Unmarshal(data, &generic); err == nil {
		if hasEngramKey(generic) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(string(data)), "engram")
}

func hasEngramKey(m map[string]any) bool {
	for k, v := range m {
		if strings.Contains(strings.ToLower(k), "engram") {
			return true
		}
		if sub, ok := v.(map[string]any); ok {
			if hasEngramKey(sub) {
				return true
			}
		}
	}
	return false
}

// canCreate reports whether a directory is writable, so the file backend
// can create its root on demand. Returns false on any error — conservative
// rather than optimistic.
func canCreate(dir string) bool {
	if info, err := os.Stat(dir); err == nil {
		if !info.IsDir() {
			return false
		}
		// Probe with a temp file. Some filesystems lie about Mode().
		f, err := os.CreateTemp(dir, ".qates-probe-*")
		if err != nil {
			return false
		}
		name := f.Name()
		_ = f.Close()
		_ = os.Remove(name)
		return true
	}
	// Directory doesn't exist yet — check whether we can create it by
	// walking up to the first existing ancestor.
	parent := filepath.Dir(dir)
	if parent == dir {
		return false
	}
	return canCreate(parent)
}
