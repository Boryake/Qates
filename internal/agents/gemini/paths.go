package gemini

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
	if runtime.GOOS == "linux" {
		return filepath.Join(homeDir(), ".local", "share", "gemini")
	}
	// macOS and Windows
	return filepath.Join(homeDir(), ".gemini")
}

func systemPromptPath() string {
	return filepath.Join(globalConfigDir(), "GEMINI.md")
}

func skillsDir() string {
	return filepath.Join(globalConfigDir(), "skills")
}

func settingsPath() string {
	return filepath.Join(globalConfigDir(), "settings.json")
}

func mcpConfigPath() string {
	return filepath.Join(globalConfigDir(), "mcp.json")
}

func detectBinary() string {
	name := "gemini"
	if runtime.GOOS == "windows" {
		name = "gemini.exe"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return path
}
