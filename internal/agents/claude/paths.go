package claude

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func homeDir() string {
	home, _ := os.UserHomeDir()
	return home
}

func globalConfigDir() string {
	return filepath.Join(homeDir(), ".claude")
}

func systemPromptPath() string {
	return filepath.Join(globalConfigDir(), "CLAUDE.md")
}

func skillsDir() string {
	return filepath.Join(globalConfigDir(), "skills")
}

// agentsDir is where Claude Code reads agent files to register
// invocable subagent_types at session start. Files in this directory
// must be `<name>.md` with YAML frontmatter declaring the agent name,
// description, and (optional) model.
func agentsDir() string {
	return filepath.Join(globalConfigDir(), "agents")
}

func settingsPath() string {
	return filepath.Join(globalConfigDir(), "settings.json")
}

func mcpConfigPath() string {
	return filepath.Join(globalConfigDir(), "mcp.json")
}

func detectBinary() string {
	name := "claude"
	if runtime.GOOS == "windows" {
		name = "claude.exe"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return path
}
