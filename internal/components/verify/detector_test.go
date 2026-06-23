package verify

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCollectFiles_SingleFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "foo.ts")
	if err := os.WriteFile(path, []byte("const x: number = 1"), 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := collectFiles([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	if files[0].Ext != ".ts" {
		t.Errorf("expected .ts ext, got %q", files[0].Ext)
	}
}

func TestCollectFiles_RecursiveDir(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.ts"), "")
	writeFile(t, filepath.Join(dir, "sub", "b.js"), "")
	writeFile(t, filepath.Join(dir, "api_test.go"), "")
	writeFile(t, filepath.Join(dir, "test_login.py"), "")
	writeFile(t, filepath.Join(dir, "api.postman_collection.json"), `{"info":{"name":"api","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},"item":[]}`)
	writeFile(t, filepath.Join(dir, "c.md"), "") // ignored (not validatable)

	files, err := collectFiles([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 5 {
		t.Fatalf("expected 5 validatable files, got %d: %v", len(files), files)
	}
}

func TestCollectFiles_SkipsIgnoredDirs(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "good.ts"), "")
	writeFile(t, filepath.Join(dir, "node_modules", "pkg", "bad.ts"), "")
	writeFile(t, filepath.Join(dir, "dist", "bundle.js"), "")
	writeFile(t, filepath.Join(dir, ".git", "hooks", "pre.js"), "")

	files, err := collectFiles([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file (ignored dirs skipped), got %d: %v", len(files), pathList(files))
	}
	if filepath.Base(files[0].Path) != "good.ts" {
		t.Errorf("expected good.ts, got %s", files[0].Path)
	}
}

func TestCollectFiles_Dedupes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.ts")
	writeFile(t, path, "")

	files, err := collectFiles([]string{path, path, dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file after dedup, got %d", len(files))
	}
}

func TestCollectFiles_MissingPath(t *testing.T) {
	_, err := collectFiles([]string{"/does/not/exist"})
	if err == nil {
		t.Fatal("expected error for missing path")
	}
}

func TestCollectFiles_EmptyInput(t *testing.T) {
	_, err := collectFiles(nil)
	if err == nil {
		t.Fatal("expected error for empty paths")
	}
}

func TestIsTypeScript(t *testing.T) {
	yes := []string{".ts", ".tsx", ".mts", ".cts"}
	no := []string{".js", ".jsx", ".md", ""}

	for _, ext := range yes {
		if !IsTypeScript(File{Ext: ext}) {
			t.Errorf("IsTypeScript(%q) = false, want true", ext)
		}
	}
	for _, ext := range no {
		if IsTypeScript(File{Ext: ext}) {
			t.Errorf("IsTypeScript(%q) = true, want false", ext)
		}
	}
}

func TestIsJavaScript(t *testing.T) {
	yes := []string{".js", ".jsx", ".mjs", ".cjs"}
	no := []string{".ts", ".md", ""}

	for _, ext := range yes {
		if !IsJavaScript(File{Ext: ext}) {
			t.Errorf("IsJavaScript(%q) = false, want true", ext)
		}
	}
	for _, ext := range no {
		if IsJavaScript(File{Ext: ext}) {
			t.Errorf("IsJavaScript(%q) = true, want false", ext)
		}
	}
}

func TestLooksLikePlaywrightSpec(t *testing.T) {
	cases := []struct {
		path string
		ext  string
		want bool
	}{
		{"tests/login.spec.ts", ".ts", true},
		{"e2e/flow.test.ts", ".ts", true},
		{"src/utils.ts", ".ts", false},
		{"playwright/auth.ts", ".ts", true},
		{"spec/foo.spec.js", ".js", true},
		{"src/component.tsx", ".tsx", false},
		{"README.md", ".md", false}, // not TS/JS
	}

	for _, c := range cases {
		got := LooksLikePlaywrightSpec(File{Path: c.path, Ext: c.ext})
		if got != c.want {
			t.Errorf("LooksLikePlaywrightSpec(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestIsGoAndPython(t *testing.T) {
	if !IsGo(File{Ext: ".go"}) {
		t.Error("IsGo(.go) = false, want true")
	}
	if IsGo(File{Ext: ".ts"}) {
		t.Error("IsGo(.ts) = true, want false")
	}
	if !IsPython(File{Ext: ".py"}) {
		t.Error("IsPython(.py) = false, want true")
	}
	if IsPython(File{Ext: ".js"}) {
		t.Error("IsPython(.js) = true, want false")
	}
}

func TestLooksLikeGoTest(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"internal/foo_test.go", true},
		{"internal/foo.go", false},
		{"tests/foo_test.go", true},
	}
	for _, c := range cases {
		if got := LooksLikeGoTest(File{Path: c.path, Ext: ".go"}); got != c.want {
			t.Errorf("LooksLikeGoTest(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestLooksLikePytest(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"tests/test_login.py", true},
		{"tests/login_test.py", true},
		{"src/login.py", false},
	}
	for _, c := range cases {
		if got := LooksLikePytest(File{Path: c.path, Ext: ".py"}); got != c.want {
			t.Errorf("LooksLikePytest(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestIsPostmanCollection(t *testing.T) {
	cases := []struct {
		path string
		ext  string
		want bool
	}{
		{"api.postman_collection.json", ".json", true},
		{"nested/api.postman_collection.json", ".json", true},
		{"postman_environment.json", ".json", false},
		{"collection.json", ".json", false},
		{"api.postman_collection.json", ".txt", false},
	}
	for _, c := range cases {
		if got := IsPostmanCollection(File{Path: c.path, Ext: c.ext}); got != c.want {
			t.Errorf("IsPostmanCollection(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

// Helpers

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pathList(files []File) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Path
	}
	return out
}
