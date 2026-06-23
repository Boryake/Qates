package frameworks

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/FacundoPasqua/qates/internal/model"
)

// Detect scans a project directory and returns detected test frameworks.
func Detect(projectPath string) []model.FrameworkID {
	var found []model.FrameworkID

	// Check package.json for JS/TS frameworks
	if deps := readJSONDeps(filepath.Join(projectPath, "package.json")); len(deps) > 0 {
		jsFrameworks := map[string]model.FrameworkID{
			"playwright":       model.FrameworkPlaywright,
			"@playwright/test": model.FrameworkPlaywright,
			"cypress":          model.FrameworkCypress,
			"jest":             model.FrameworkJest,
			"vitest":           model.FrameworkVitest,
			"appium":           model.FrameworkAppium,
			"detox":            model.FrameworkDetox,
			// Mobile app frameworks — surfaced so downstream (doctor,
			// workflows) can recommend Detox-first mobile testing.
			"react-native": model.FrameworkReactNative,
			"expo":         model.FrameworkExpo,
		}
		for dep, fw := range jsFrameworks {
			if _, ok := deps[dep]; ok {
				found = append(found, fw)
			}
		}
	}

	// Check go.mod for Go test frameworks
	if content := readFile(filepath.Join(projectPath, "go.mod")); content != "" {
		if strings.Contains(content, "github.com/stretchr/testify") ||
			strings.Contains(content, "module ") {
			found = append(found, model.FrameworkGoTest)
		}
	}

	// Check for Python test frameworks
	for _, pyFile := range []string{"pyproject.toml", "requirements.txt", "setup.cfg"} {
		if content := readFile(filepath.Join(projectPath, pyFile)); content != "" {
			if strings.Contains(content, "pytest") {
				found = append(found, model.FrameworkPytest)
				break
			}
		}
	}

	// Check for Postman collections. filepath.Glob does not support a
	// recursive ** on every platform, so walk explicitly.
	if hasPostmanCollection(projectPath) {
		found = append(found, model.FrameworkPostman)
	}
	// Also check for newman in package.json deps
	if deps := readJSONDeps(filepath.Join(projectPath, "package.json")); len(deps) > 0 {
		if _, ok := deps["newman"]; ok {
			found = append(found, model.FrameworkPostman)
		}
	}

	return dedupe(found)
}

func hasPostmanCollection(projectPath string) bool {
	found := false
	_ = filepath.WalkDir(projectPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil || found {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == ".git" || d.Name() == "dist" || d.Name() == "build" {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".postman_collection.json") {
			found = true
		}
		return nil
	})
	return found
}

func readFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

// readJSONDeps is a simplified dependency reader for package.json.
// It looks for both dependencies and devDependencies keys.
func readJSONDeps(path string) map[string]bool {
	content := readFile(path)
	if content == "" {
		return nil
	}

	deps := make(map[string]bool)
	// Simple string-based detection (avoids JSON parsing dependency)
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "\"") {
			// Extract package name from "package-name": "version"
			parts := strings.SplitN(line, "\"", 3)
			if len(parts) >= 2 {
				deps[parts[1]] = true
			}
		}
	}
	return deps
}

func dedupe(ids []model.FrameworkID) []model.FrameworkID {
	seen := make(map[model.FrameworkID]bool)
	var result []model.FrameworkID
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	return result
}
