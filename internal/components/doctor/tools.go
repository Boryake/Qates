package doctor

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ToolCheck reports whether a single CLI tool is available and (best-effort)
// its version.
type ToolCheck struct {
	Name     string `json:"name"`
	Found    bool   `json:"found"`
	Path     string `json:"path,omitempty"`
	Version  string `json:"version,omitempty"`
	Required bool   `json:"required"` // blocks a verify level when missing
	Source   string `json:"source,omitempty"`
	Notes    string `json:"notes,omitempty"`
}

// defaultTools returns the set of tools doctor inspects by default.
// Required=true means "not having this knocks verify down a level".
func defaultTools() []string {
	return []string{"git", "node", "npx", "tsc", "eslint", "playwright", "go", "gofmt", "python", "pytest", "ruff", "newman"}
}

// checkTools resolves each tool name to a path (with Windows shim support
// and project-local node_modules/.bin lookup) and, when possible, queries
// its version within the timeout budget.
func checkTools(ctx context.Context, projectRoot string, names []string, perToolTimeout time.Duration) []ToolCheck {
	var out []ToolCheck
	for _, name := range names {
		out = append(out, checkTool(ctx, projectRoot, name, perToolTimeout))
	}
	return out
}

func checkTool(ctx context.Context, projectRoot, name string, timeout time.Duration) ToolCheck {
	tc := ToolCheck{Name: name, Required: isRequired(name)}

	path, source := resolveToolPath(projectRoot, name)
	if path == "" {
		return tc
	}
	tc.Found = true
	tc.Path = path
	tc.Source = source
	tc.Version = tryVersion(ctx, path, name, timeout)
	return tc
}

// resolveToolPath looks for a tool in this order:
//  1. Project-local node_modules/.bin/<name>[.cmd|.ps1 on Windows]
//  2. System PATH
//
// Returns (path, source) where source is "project" or "global".
func resolveToolPath(projectRoot, name string) (string, string) {
	if projectRoot != "" {
		candidates := []string{filepath.Join(projectRoot, "node_modules", ".bin", name)}
		if runtime.GOOS == "windows" {
			candidates = []string{
				filepath.Join(projectRoot, "node_modules", ".bin", name+".cmd"),
				filepath.Join(projectRoot, "node_modules", ".bin", name+".ps1"),
				filepath.Join(projectRoot, "node_modules", ".bin", name),
			}
		}
		for _, c := range candidates {
			if p, err := exec.LookPath(c); err == nil {
				return p, "project"
			}
		}
	}

	if p, err := exec.LookPath(name); err == nil {
		return p, "global"
	}
	return "", ""
}

func tryVersion(ctx context.Context, path, name string, timeout time.Duration) string {
	args := versionArgs(name)
	if args == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, path, args...)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return firstLine(string(out))
}

// versionArgs returns the flags to ask a tool for its version, or nil if we
// don't want to probe it (git would be heavy, etc.).
func versionArgs(name string) []string {
	switch name {
	case "node", "npx":
		return []string{"--version"}
	case "tsc":
		return []string{"--version"}
	case "eslint":
		return []string{"--version"}
	case "playwright":
		return []string{"--version"}
	case "git":
		return []string{"--version"}
	case "go":
		return []string{"version"}
	case "python":
		return []string{"--version"}
	case "pytest":
		return []string{"--version"}
	case "ruff":
		return []string{"--version"}
	case "newman":
		return []string{"--version"}
	}
	return nil
}

func isRequired(name string) bool {
	switch name {
	case "node", "tsc", "eslint", "go", "gofmt", "python":
		return true // needed for verify --level medium
	}
	return false
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}
