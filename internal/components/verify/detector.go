package verify

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// collectFiles walks the given paths and returns every file we might want to
// validate. Directories are walked recursively; files are added directly.
// Files inside common output directories (node_modules, dist, build, .git) are
// skipped.
func collectFiles(paths []string) ([]File, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("no paths provided")
	}

	var out []File
	seen := make(map[string]bool)

	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", p, err)
		}

		if !info.IsDir() {
			abs, _ := filepath.Abs(p)
			if seen[abs] {
				continue
			}
			seen[abs] = true
			if f := makeFile(p); f != nil {
				out = append(out, *f)
			}
			continue
		}

		// Directory — walk it.
		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if isIgnoredDir(d.Name()) {
					return fs.SkipDir
				}
				return nil
			}
			abs, _ := filepath.Abs(path)
			if seen[abs] {
				return nil
			}
			seen[abs] = true
			if f := makeFile(path); f != nil {
				out = append(out, *f)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk %s: %w", p, err)
		}
	}

	return out, nil
}

// makeFile constructs a File struct for validatable extensions. Returns nil
// for files we don't care about so the caller can skip them.
func makeFile(path string) *File {
	ext := strings.ToLower(filepath.Ext(path))
	if !isValidatableExt(ext) {
		return nil
	}
	if ext == ".json" && !IsPostmanCollection(File{Path: path, Ext: ext}) {
		return nil
	}
	return &File{
		Path: path,
		Ext:  ext,
	}
}

// isValidatableExt returns true for extensions our validators know about.
// We keep this list tight to avoid walking irrelevant files; adding a new
// language means adding to this list AND creating a validator.
func isValidatableExt(ext string) bool {
	switch ext {
	case ".ts", ".tsx", ".mts", ".cts":
		return true
	case ".js", ".jsx", ".mjs", ".cjs":
		return true
	case ".go", ".py", ".json":
		return true
	}
	return false
}

// isIgnoredDir returns true for directories we never descend into.
func isIgnoredDir(name string) bool {
	switch name {
	case "node_modules", "dist", "build", ".git",
		"coverage", ".next", ".nuxt", "out", ".svelte-kit",
		"playwright-report", "test-results", ".cache",
		"__pycache__", "venv", ".venv":
		return true
	}
	return false
}

// IsTypeScript reports whether a file is TypeScript (including .tsx).
func IsTypeScript(f File) bool {
	switch f.Ext {
	case ".ts", ".tsx", ".mts", ".cts":
		return true
	}
	return false
}

// IsJavaScript reports whether a file is plain JavaScript.
func IsJavaScript(f File) bool {
	switch f.Ext {
	case ".js", ".jsx", ".mjs", ".cjs":
		return true
	}
	return false
}

// IsGo reports whether a file is Go source.
func IsGo(f File) bool {
	return f.Ext == ".go"
}

// IsPython reports whether a file is Python source.
func IsPython(f File) bool {
	return f.Ext == ".py"
}

// LooksLikeGoTest reports whether a Go file is a test file.
func LooksLikeGoTest(f File) bool {
	return IsGo(f) && strings.HasSuffix(strings.ToLower(filepath.Base(f.Path)), "_test.go")
}

// LooksLikePytest reports whether a Python file follows pytest's common test
// naming conventions. We keep this narrow so ordinary source files still get
// py_compile checks without forcing pytest collection.
func LooksLikePytest(f File) bool {
	if !IsPython(f) {
		return false
	}
	base := strings.ToLower(filepath.Base(f.Path))
	return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")
}

// IsPostmanCollection reports whether a JSON file follows Postman's exported
// collection naming convention.
func IsPostmanCollection(f File) bool {
	return f.Ext == ".json" &&
		strings.HasSuffix(strings.ToLower(filepath.Base(f.Path)), ".postman_collection.json")
}

// LooksLikePlaywrightSpec returns true for files that match Playwright's
// default test naming convention (*.spec.ts, *.test.ts, tests/** or e2e/**).
// This is a heuristic — Playwright config can override it, but it's a
// reasonable default.
func LooksLikePlaywrightSpec(f File) bool {
	if !IsTypeScript(f) && !IsJavaScript(f) {
		return false
	}
	base := strings.ToLower(filepath.Base(f.Path))
	if strings.Contains(base, ".spec.") || strings.Contains(base, ".test.") {
		return true
	}
	// Path-based hints.
	segs := strings.Split(filepath.ToSlash(f.Path), "/")
	for _, s := range segs {
		if s == "e2e" || s == "tests" || s == "playwright" {
			return true
		}
	}
	return false
}
