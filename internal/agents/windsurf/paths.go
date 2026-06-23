package windsurf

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
	return filepath.Join(homeDir(), ".windsurf")
}

func systemPromptPath() string {
	return filepath.Join(globalConfigDir(), "rules", "qates.md")
}

func skillsDir() string {
	return filepath.Join(globalConfigDir(), "rules")
}

func settingsPath() string {
	return filepath.Join(globalConfigDir(), "settings.json")
}

func mcpConfigPath() string {
	return filepath.Join(globalConfigDir(), "mcp.json")
}

func detectBinary() string {
	name := "windsurf"
	if runtime.GOOS == "windows" {
		name = "windsurf.exe"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return path
}
