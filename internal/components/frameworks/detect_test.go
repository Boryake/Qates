package frameworks

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDetect(t *testing.T) {
	t.Run("empty directory returns empty slice", func(t *testing.T) {
		dir := t.TempDir()
		got := Detect(dir)
		if len(got) != 0 {
			t.Errorf("got %v, want empty slice", got)
		}
	})

	t.Run("package.json with playwright detects Playwright", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "package.json", `{
  "devDependencies": {
    "playwright": "^1.40.0"
  }
}`)
		got := Detect(dir)
		assertContains(t, got, model.FrameworkPlaywright)
	})

	t.Run("package.json with @playwright/test detects Playwright", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "package.json", `{
  "devDependencies": {
    "@playwright/test": "^1.40.0"
  }
}`)
		got := Detect(dir)
		assertContains(t, got, model.FrameworkPlaywright)
	})

	t.Run("package.json with cypress detects Cypress", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "package.json", `{
  "devDependencies": {
    "cypress": "^13.0.0"
  }
}`)
		got := Detect(dir)
		assertContains(t, got, model.FrameworkCypress)
	})

	t.Run("package.json with jest detects Jest", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "package.json", `{
  "devDependencies": {
    "jest": "^29.0.0"
  }
}`)
		got := Detect(dir)
		assertContains(t, got, model.FrameworkJest)
	})

	t.Run("package.json with vitest detects Vitest", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "package.json", `{
  "devDependencies": {
    "vitest": "^1.0.0"
  }
}`)
		got := Detect(dir)
		assertContains(t, got, model.FrameworkVitest)
	})

	t.Run("go.mod detects GoTest", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "go.mod", `module example.com/myproject

go 1.21
`)
		got := Detect(dir)
		assertContains(t, got, model.FrameworkGoTest)
	})

	t.Run("requirements.txt with pytest detects Pytest", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "requirements.txt", `flask==3.0.0
pytest==7.4.0
requests==2.31.0
`)
		got := Detect(dir)
		assertContains(t, got, model.FrameworkPytest)
	})

	t.Run("nested postman collection detects Postman", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "api", "collections"), 0o755); err != nil {
			t.Fatal(err)
		}
		mustWrite := filepath.Join(dir, "api", "collections", "smoke.postman_collection.json")
		if err := os.WriteFile(mustWrite, []byte(`{"info":{"name":"Smoke"},"item":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		got := Detect(dir)
		assertContains(t, got, model.FrameworkPostman)
	})

	t.Run("multiple frameworks detected together", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "package.json", `{
  "devDependencies": {
    "playwright": "^1.40.0",
    "jest": "^29.0.0"
  }
}`)
		writeFile(t, dir, "go.mod", `module example.com/myproject

go 1.21
`)
		writeFile(t, dir, "requirements.txt", "pytest==7.4.0\n")

		got := Detect(dir)
		assertContains(t, got, model.FrameworkPlaywright)
		assertContains(t, got, model.FrameworkJest)
		assertContains(t, got, model.FrameworkGoTest)
		assertContains(t, got, model.FrameworkPytest)

		if len(got) != 4 {
			t.Errorf("expected 4 frameworks, got %d: %v", len(got), got)
		}
	})

	// Mobile-context detection: React Native and Expo are app frameworks,
	// not test frameworks, but QATES surfaces them so downstream consumers
	// (doctor, workflows) can recommend Detox-first.
	t.Run("package.json with react-native detects ReactNative", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "package.json", `{
  "dependencies": {
    "react-native": "0.74.0"
  }
}`)
		got := Detect(dir)
		assertContains(t, got, model.FrameworkReactNative)
	})

	t.Run("package.json with expo detects Expo", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "package.json", `{
  "dependencies": {
    "expo": "~50.0.0"
  }
}`)
		got := Detect(dir)
		assertContains(t, got, model.FrameworkExpo)
	})

	t.Run("react-native + detox surfaces both", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "package.json", `{
  "dependencies": {
    "react-native": "0.74.0"
  },
  "devDependencies": {
    "detox": "^20.0.0"
  }
}`)
		got := Detect(dir)
		assertContains(t, got, model.FrameworkReactNative)
		assertContains(t, got, model.FrameworkDetox)
	})

	t.Run("no duplicates in results", func(t *testing.T) {
		dir := t.TempDir()
		// Both "playwright" and "@playwright/test" map to the same framework
		writeFile(t, dir, "package.json", `{
  "devDependencies": {
    "playwright": "^1.40.0",
    "@playwright/test": "^1.40.0"
  }
}`)
		got := Detect(dir)

		seen := make(map[model.FrameworkID]bool, len(got))
		for _, fw := range got {
			if seen[fw] {
				t.Errorf("duplicate framework %q", fw)
			}
			seen[fw] = true
		}
	})
}

func assertContains(t *testing.T, frameworks []model.FrameworkID, want model.FrameworkID) {
	t.Helper()
	for _, fw := range frameworks {
		if fw == want {
			return
		}
	}
	t.Errorf("frameworks %v does not contain %q", frameworks, want)
}
