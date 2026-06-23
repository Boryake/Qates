// Package hook installs a Git pre-commit hook that runs `qates verify`
// against staged test files. This closes the loop on hallucination
// mitigation: the output-validator skill fires inline during generation,
// and this hook blocks any commit that still sneaks bad test code past it.
//
// Two install flavours are supported:
//
//   - husky:  write .husky/pre-commit (for repos that already use Husky).
//   - native: write .git/hooks/pre-commit (plain Git, no tooling required).
//
// The flavour is auto-detected from the project layout when not specified.
package hook

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Flavour identifies which hook system we write into.
type Flavour string

const (
	FlavourAuto   Flavour = "auto"
	FlavourHusky  Flavour = "husky"
	FlavourNative Flavour = "native"
)

// Options configures hook installation.
type Options struct {
	ProjectPath string  // repo root (defaults to CWD)
	Flavour     Flavour // "auto", "husky", or "native"
	Level       string  // qates verify --level value (default "medium")
	Force       bool    // overwrite an existing hook
}

// Result describes what Install actually did.
type Result struct {
	Flavour   Flavour `json:"flavour"`
	Path      string  `json:"path"`
	Installed bool    `json:"installed"`
	Overwrote bool    `json:"overwrote"`
}

// Install writes a pre-commit hook matching opts and returns what it did.
// It refuses to overwrite an existing hook unless Force is set.
func Install(opts Options) (*Result, error) {
	root, err := resolveRoot(opts.ProjectPath)
	if err != nil {
		return nil, err
	}
	if err := ensureGitRepo(root); err != nil {
		return nil, err
	}

	flavour := opts.Flavour
	if flavour == "" || flavour == FlavourAuto {
		flavour = detectFlavour(root)
	}

	level := opts.Level
	if level == "" {
		level = "medium"
	}
	if !validLevel(level) {
		return nil, fmt.Errorf("invalid level %q (expected light|medium|full)", level)
	}

	var (
		hookPath string
		content  string
	)
	switch flavour {
	case FlavourHusky:
		hookPath = filepath.Join(root, ".husky", "pre-commit")
		content = renderHuskyHook(level)
	case FlavourNative:
		hookPath = filepath.Join(root, ".git", "hooks", "pre-commit")
		content = renderNativeHook(level)
	default:
		return nil, fmt.Errorf("unknown flavour %q", flavour)
	}

	overwrote, err := writeHook(hookPath, content, opts.Force)
	if err != nil {
		return nil, err
	}

	return &Result{
		Flavour:   flavour,
		Path:      hookPath,
		Installed: true,
		Overwrote: overwrote,
	}, nil
}

// Uninstall removes the QATES-managed hook. It only deletes files whose
// content matches our managed marker, to avoid nuking user-authored hooks.
func Uninstall(opts Options) error {
	root, err := resolveRoot(opts.ProjectPath)
	if err != nil {
		return err
	}

	candidates := []string{
		filepath.Join(root, ".husky", "pre-commit"),
		filepath.Join(root, ".git", "hooks", "pre-commit"),
	}
	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if !isManagedHook(string(data)) {
			continue
		}
		if err := os.Remove(p); err != nil {
			return fmt.Errorf("remove %s: %w", p, err)
		}
	}
	return nil
}

func resolveRoot(p string) (string, error) {
	if p == "" {
		p = "."
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(abs); err != nil {
		return "", err
	}
	return abs, nil
}

func ensureGitRepo(root string) error {
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return fmt.Errorf("not a git repository (missing %s/.git)", root)
	}
	return nil
}

// detectFlavour picks Husky if the project already uses it, otherwise native.
func detectFlavour(root string) Flavour {
	if info, err := os.Stat(filepath.Join(root, ".husky")); err == nil && info.IsDir() {
		return FlavourHusky
	}
	return FlavourNative
}

func validLevel(l string) bool {
	return l == "light" || l == "medium" || l == "full"
}

// writeHook creates the file, respecting Force for overwrite. Returns
// (overwrote, err) where overwrote=true means an existing hook was replaced.
func writeHook(path, content string, force bool) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}

	overwrote := false
	if existing, err := os.ReadFile(path); err == nil {
		if isManagedHook(string(existing)) {
			overwrote = true
		} else if !force {
			return false, fmt.Errorf("pre-commit hook already exists at %s (use --force to overwrite)", path)
		} else {
			overwrote = true
		}
	}

	mode := os.FileMode(0o755)
	if runtime.GOOS == "windows" {
		// Permissions are largely ignored on Windows; still write as-is.
		mode = 0o644
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		return false, err
	}
	return overwrote, nil
}
