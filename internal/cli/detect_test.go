package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captureStdout runs fn and returns whatever it wrote to os.Stdout. The CLI
// detect/doctor commands write directly to stdout; capturing is the only way
// to assert their output without rewriting the production code.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	original := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w

	done := make(chan struct{})
	var buf bytes.Buffer
	go func() {
		_, _ = io.Copy(&buf, r)
		close(done)
	}()

	fn()

	_ = w.Close()
	os.Stdout = original
	<-done
	return buf.String()
}

func TestRunDetect_EmptyDir_NoFrameworksSection(t *testing.T) {
	dir := t.TempDir()
	withFakeClaudeHome(t)

	out := captureStdout(t, func() {
		if err := runDetect(detectCmd, []string{dir}); err != nil {
			t.Fatalf("runDetect: %v", err)
		}
	})

	if !strings.Contains(out, "=== AI Agents ===") {
		t.Error("missing AI Agents header in output")
	}
	if !strings.Contains(out, "=== Test Frameworks ===") {
		t.Error("missing Test Frameworks header in output")
	}
	if !strings.Contains(out, "No test frameworks detected") {
		t.Error("empty directory should report 'No test frameworks detected'")
	}
}

func TestRunDetect_PlaywrightProject_DetectsPlaywright(t *testing.T) {
	dir := t.TempDir()
	withFakeClaudeHome(t)

	pkg := `{
  "devDependencies": {
    "@playwright/test": "^1.40.0"
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkg), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runDetect(detectCmd, []string{dir}); err != nil {
			t.Fatalf("runDetect: %v", err)
		}
	})

	if !strings.Contains(out, "playwright") {
		t.Errorf("output should mention playwright, got:\n%s", out)
	}
}

func TestRunDetect_ReactNativeProject_SurfacesMobileContext(t *testing.T) {
	// Pins the mobile-package contract: react-native + expo must surface in
	// detect output so downstream (doctor, workflows) can recommend Detox.
	dir := t.TempDir()
	withFakeClaudeHome(t)

	pkg := `{
  "dependencies": {
    "react-native": "0.74.0",
    "expo": "~50.0.0"
  },
  "devDependencies": {
    "detox": "^20.0.0"
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkg), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runDetect(detectCmd, []string{dir}); err != nil {
			t.Fatalf("runDetect: %v", err)
		}
	})

	for _, want := range []string{"react-native", "expo", "detox"} {
		if !strings.Contains(out, want) {
			t.Errorf("output should mention %q, got:\n%s", want, out)
		}
	}
}

func TestRunDetect_NoArgs_UsesCwd(t *testing.T) {
	// Without args, detect should use "." — verify it doesn't crash and
	// emits a well-formed report.
	withFakeClaudeHome(t)

	out := captureStdout(t, func() {
		if err := runDetect(detectCmd, nil); err != nil {
			t.Fatalf("runDetect: %v", err)
		}
	})

	// Structural assertions only — we don't know what's in CWD during CI.
	if !strings.Contains(out, "=== AI Agents ===") {
		t.Error("missing AI Agents header")
	}
	if !strings.Contains(out, "=== Test Frameworks ===") {
		t.Error("missing Test Frameworks header")
	}
}
