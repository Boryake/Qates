package doctor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/FacundoPasqua/qates/internal/model"
)

// MCPCheck reports whether a named MCP server appears to be configured on
// this machine. Detection is best-effort: we look at standard Claude Code
// config locations since that's the primary adapter.
type MCPCheck struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Source    string `json:"source,omitempty"`
	Path      string `json:"path,omitempty"`
}

// checkMCPServers runs detection for the MCP servers QATES cares about.
// These mirror the integrations QATES ships skills for:
//   - engram: memory for QA patterns (bug patterns, flaky tests, conventions)
//   - jira:   ticket reading + bug reporting (qa-analyst, qa-ops)
//   - azure-devops: same for ADO (qa-analyst, qa-ops)
//   - playwright: browser automation at runtime for qa-automator/ops/reviewer
//     — added conditionally: only reported when Playwright is detected in
//     the project stack. Reporting "✗ playwright-mcp" on a Go project that
//     never touches browsers would be pure noise.
//
// Other MCPs configured by the user are reported as "additional" so the
// report reflects the full integration surface without cluttering the
// "missing" signal.
func checkMCPServers(stack Stack) []MCPCheck {
	known := []string{"engram", "jira", "azure-devops"}
	if stackHasFramework(stack, model.FrameworkPlaywright) {
		known = append(known, "playwright")
	}
	checks := make([]MCPCheck, 0, len(known))
	for _, name := range known {
		checks = append(checks, detectMCP(name))
	}
	// Surface any other per-server configs that were found so PMs see the
	// complete picture (e.g. context7, postman, atlassian-all-in-one).
	for _, extra := range listAdditionalMCPs(known) {
		checks = append(checks, extra)
	}
	return checks
}

// stackHasFramework reports whether the detected project stack includes
// the given framework. Used to conditionally enable MCP checks that only
// make sense when the associated runtime is in play (e.g. the Playwright
// MCP is dead weight on a pure-Go project).
func stackHasFramework(stack Stack, fw model.FrameworkID) bool {
	for _, f := range stack.Frameworks {
		if f == fw {
			return true
		}
	}
	return false
}

// listAdditionalMCPs enumerates per-server configs in ~/.claude/mcp/ that
// aren't in the known set, so the report lists them as configured but
// non-required integrations.
func listAdditionalMCPs(exclude []string) []MCPCheck {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	mcpDir := filepath.Join(home, ".claude", "mcp")
	entries, err := os.ReadDir(mcpDir)
	if err != nil {
		return nil
	}
	skip := make(map[string]bool, len(exclude))
	for _, s := range exclude {
		skip[strings.ToLower(s)] = true
	}
	var extras []MCPCheck
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		stem := strings.TrimSuffix(strings.ToLower(name), filepath.Ext(name))
		if skip[stem] {
			continue
		}
		extras = append(extras, MCPCheck{
			Name:      stem,
			Installed: true,
			Source:    "Claude Code MCP config",
			Path:      filepath.Join(mcpDir, name),
		})
	}
	return extras
}

func detectMCP(needle string) MCPCheck {
	mc := MCPCheck{Name: needle}
	home, err := os.UserHomeDir()
	if err != nil {
		return mc
	}

	// 1. Per-server JSON files inside ~/.claude/mcp/ — Claude Code's default
	//    layout. The filename (stem) is the server name; matching by stem
	//    avoids false positives from other servers that happen to reference
	//    the needle in text.
	mcpDir := filepath.Join(home, ".claude", "mcp")
	if entries, err := os.ReadDir(mcpDir); err == nil {
		lowNeedle := strings.ToLower(needle)
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			stem := strings.TrimSuffix(strings.ToLower(name), filepath.Ext(name))
			if stem == lowNeedle {
				mc.Installed = true
				mc.Source = "Claude Code MCP config"
				mc.Path = filepath.Join(mcpDir, name)
				return mc
			}
		}
	}

	// 2. Single-file configs (legacy / alternative layouts).
	configs := []string{
		filepath.Join(home, ".claude.json"),
		filepath.Join(home, ".claude", "claude.json"),
		filepath.Join(home, ".claude", "mcp.json"),
		filepath.Join(home, ".config", "claude", "claude.json"),
	}
	for _, cfg := range configs {
		data, err := os.ReadFile(cfg)
		if err != nil {
			continue
		}
		if configMentionsMCP(data, needle) {
			mc.Installed = true
			mc.Source = "Claude Code MCP config"
			mc.Path = cfg
			return mc
		}
	}

	// 3. Plugin directories — covers both direct installs and marketplace
	//    installs (e.g. ~/.claude/plugins/marketplaces/engram).
	pluginDirs := []string{
		filepath.Join(home, ".claude", "plugins", needle),
		filepath.Join(home, ".claude", "plugins", "marketplaces", needle),
		filepath.Join(home, ".claude", "mcp", needle),
	}
	for _, d := range pluginDirs {
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			mc.Installed = true
			mc.Source = "Claude Code plugin"
			mc.Path = d
			return mc
		}
	}
	return mc
}

// configMentionsMCP returns true when the JSON config has a key that looks
// like the MCP name (structural match) or when the raw text contains it
// (fallback for odd layouts). The structural check avoids false positives
// from stray mentions in comments / other fields.
func configMentionsMCP(data []byte, needle string) bool {
	needle = strings.ToLower(needle)
	var generic map[string]any
	if err := json.Unmarshal(data, &generic); err == nil {
		if hasKeyLike(generic, needle) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(string(data)), needle)
}

func hasKeyLike(m map[string]any, needle string) bool {
	for k, v := range m {
		if strings.Contains(strings.ToLower(k), needle) {
			return true
		}
		if sub, ok := v.(map[string]any); ok {
			if hasKeyLike(sub, needle) {
				return true
			}
		}
	}
	return false
}
