package doctor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FacundoPasqua/qates/internal/model"
)

// --- deriveVerifyLevel --------------------------------------------------

func TestDeriveVerifyLevel(t *testing.T) {
	cases := []struct {
		name  string
		stack Stack
		tools []ToolCheck
		want  string
	}{
		{name: "nothing", tools: []ToolCheck{}, want: "none"},
		{name: "only node", tools: []ToolCheck{{Name: "node", Found: true}}, want: "light"},
		{name: "node+tsc only", tools: []ToolCheck{
			{Name: "node", Found: true},
			{Name: "tsc", Found: true},
		}, want: "light"}, // missing eslint gates medium
		{name: "medium set", tools: []ToolCheck{
			{Name: "node", Found: true},
			{Name: "tsc", Found: true},
			{Name: "eslint", Found: true},
		}, want: "medium"},
		{name: "full set", tools: []ToolCheck{
			{Name: "node", Found: true},
			{Name: "tsc", Found: true},
			{Name: "eslint", Found: true},
			{Name: "playwright", Found: true},
		}, want: "full"},
		{name: "unfound tools ignored", tools: []ToolCheck{
			{Name: "node", Found: true},
			{Name: "tsc", Found: false},
			{Name: "eslint", Found: false},
		}, want: "light"},
		{name: "go project with go tool", stack: Stack{Languages: []string{"Go"}, Frameworks: []model.FrameworkID{model.FrameworkGoTest}}, tools: []ToolCheck{
			{Name: "go", Found: true},
			{Name: "gofmt", Found: true},
		}, want: "full"},
		{name: "go project with gofmt only", stack: Stack{Languages: []string{"Go"}, Frameworks: []model.FrameworkID{model.FrameworkGoTest}}, tools: []ToolCheck{
			{Name: "gofmt", Found: true},
		}, want: "medium"},
		{name: "python project with python only", stack: Stack{Languages: []string{"Python"}, Frameworks: []model.FrameworkID{model.FrameworkPytest}}, tools: []ToolCheck{
			{Name: "python", Found: true},
		}, want: "light"},
		{name: "python project with pytest", stack: Stack{Languages: []string{"Python"}, Frameworks: []model.FrameworkID{model.FrameworkPytest}}, tools: []ToolCheck{
			{Name: "python", Found: true},
			{Name: "pytest", Found: true},
		}, want: "full"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := deriveVerifyLevel(c.stack, c.tools)
			if got != c.want {
				t.Errorf("deriveVerifyLevel = %q, want %q", got, c.want)
			}
		})
	}
}

// --- computeScore -------------------------------------------------------

func TestComputeScore_MaxReady(t *testing.T) {
	r := &Report{
		Stack: Stack{Languages: []string{"TypeScript"}},
		Tools: []ToolCheck{
			{Name: "go", Found: true},
			{Name: "gofmt", Found: true},
			{Name: "node", Found: true},
			{Name: "tsc", Found: true},
			{Name: "eslint", Found: true},
			{Name: "playwright", Found: true},
			{Name: "git", Found: true},
		},
		QATES: QATESState{Installed: true},
		MCP:   []MCPCheck{{Name: "engram", Installed: true}},
	}
	// 2 (stack) + 3 (medium tools) + 1 (playwright) + 2 (QATES) + 1 (engram) + 1 (git) = 10
	if s := computeScore(r); s != 10 {
		t.Errorf("score = %d, want 10", s)
	}
}

func TestComputeScore_Empty(t *testing.T) {
	r := &Report{}
	if s := computeScore(r); s != 0 {
		t.Errorf("empty score = %d, want 0", s)
	}
}

func TestComputeScore_Capped(t *testing.T) {
	// Stack + full tools + QATES + engram + git = 10 — never exceeds
	r := &Report{
		Stack: Stack{Languages: []string{"Go"}, Frameworks: []model.FrameworkID{}},
		Tools: []ToolCheck{
			{Name: "go", Found: true},
			{Name: "gofmt", Found: true},
			{Name: "node", Found: true},
			{Name: "tsc", Found: true},
			{Name: "eslint", Found: true},
			{Name: "playwright", Found: true},
			{Name: "git", Found: true},
			{Name: "extra", Found: true},
		},
		QATES: QATESState{Installed: true},
		MCP:   []MCPCheck{{Name: "engram", Installed: true}},
	}
	if s := computeScore(r); s > 10 {
		t.Errorf("score = %d, should be capped at 10", s)
	}
}

// TestComputeScore_EnforcementDriftPenalty guards the new behavior:
// when a supported adapter has drift, the report loses a point so the
// number visibly reacts to `qates sync` being needed. We start from the
// 10/10 happy case to make the "-1" isolation explicit.
func TestComputeScore_EnforcementDriftPenalty(t *testing.T) {
	base := func() *Report {
		return &Report{
			Stack: Stack{Languages: []string{"TypeScript"}},
			Tools: []ToolCheck{
				{Name: "node", Found: true},
				{Name: "tsc", Found: true},
				{Name: "eslint", Found: true},
				{Name: "playwright", Found: true},
				{Name: "git", Found: true},
			},
			QATES: QATESState{Installed: true},
			MCP:   []MCPCheck{{Name: "engram", Installed: true}},
		}
	}

	t.Run("in sync → no penalty", func(t *testing.T) {
		r := base()
		r.Enforcement = EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{Agent: "claude-code", Supported: true, InSync: true},
			},
		}
		if s := computeScore(r); s != 10 {
			t.Errorf("in-sync score = %d, want 10", s)
		}
	})

	t.Run("supported + drift → -1", func(t *testing.T) {
		r := base()
		r.Enforcement = EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{Agent: "claude-code", Supported: true, InSync: false,
					MissingCommands: []string{"qates enforcement guard-test-write"}},
			},
		}
		if s := computeScore(r); s != 9 {
			t.Errorf("drift score = %d, want 9", s)
		}
	})

	t.Run("unsupported adapter → no penalty", func(t *testing.T) {
		// Cursor/Windsurf/Gemini can't have drift because they don't
		// support PreToolUse hooks. The penalty must not fire for them.
		r := base()
		r.Enforcement = EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{Agent: "cursor", Supported: false},
			},
		}
		if s := computeScore(r); s != 10 {
			t.Errorf("unsupported-only score = %d, want 10", s)
		}
	})
}

// --- detectStack --------------------------------------------------------

func TestDetectStack_Languages(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "package.json"), `{"dependencies":{"jest":"^29"}}`)
	mustWrite(t, filepath.Join(dir, "go.mod"), "module example.com/foo\n")

	s := detectStack(dir)
	if !containsString(s.Languages, "JavaScript/TypeScript") {
		t.Errorf("expected JS/TS in languages, got %v", s.Languages)
	}
	if !containsString(s.Languages, "Go") {
		t.Errorf("expected Go in languages, got %v", s.Languages)
	}
}

func TestDetectStack_Empty(t *testing.T) {
	dir := t.TempDir()
	s := detectStack(dir)
	if len(s.Languages) != 0 {
		t.Errorf("expected 0 languages in empty dir, got %v", s.Languages)
	}
}

// --- resolveToolPath ----------------------------------------------------

func TestResolveToolPath_ProjectLocal(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "node_modules", ".bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a fake executable. Extension doesn't matter on non-Windows,
	// and on Windows exec.LookPath needs a .cmd/.exe.
	toolName := "fake-tool"
	fakePath := filepath.Join(binDir, toolName)
	if err := os.WriteFile(fakePath, []byte("#!/bin/sh\necho fake"), 0o755); err != nil {
		t.Fatal(err)
	}

	// On non-Windows this should resolve via project. On Windows the lookup
	// needs the right extension; we still assert the function returned
	// something sensible when available.
	path, source := resolveToolPath(dir, toolName)
	if path == "" {
		t.Skip("project-local resolution not found on this OS — PATH-independent test skipped")
	}
	if source != "project" {
		t.Errorf("source = %q, want 'project'", source)
	}
}

// --- Run integration ----------------------------------------------------

func TestRun_ReturnsReportWithTimestamps(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "package.json"), `{"dependencies":{}}`)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	r, err := Run(ctx, Options{ProjectPath: dir, Tools: []string{"node", "tsc"}, Timeout: 500 * time.Millisecond})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if r.StartedAt.IsZero() || r.FinishedAt.IsZero() {
		t.Error("timestamps should be populated")
	}
	if r.ProjectPath == "" {
		t.Error("project path should be populated")
	}
	if r.VerifyLevel == "" {
		t.Error("verify level should be derived")
	}
	if len(r.Tools) != 2 {
		t.Errorf("expected 2 tool checks, got %d", len(r.Tools))
	}
}

func TestDefaultToolsIncludeGoAndPythonValidationTools(t *testing.T) {
	tools := defaultTools()
	for _, want := range []string{"go", "gofmt", "python", "pytest", "ruff", "newman"} {
		if !containsString(tools, want) {
			t.Errorf("defaultTools missing %q: %v", want, tools)
		}
	}
}

func TestRun_MissingProjectPath(t *testing.T) {
	// Doctor is a diagnostic — a missing project path is REPORTED, not fatal.
	// Before this change doctor returned an error on a bad path, which broke
	// CI dashboards that called doctor on a temp/cloned workspace that
	// hadn't been set up yet.
	r, err := Run(context.Background(), Options{ProjectPath: "/does/not/exist/qates-doctor-test"})
	if err != nil {
		t.Fatalf("Run on missing path: err = %v, want nil (gap, not failure)", err)
	}
	if r == nil {
		t.Fatal("Run returned nil report")
	}
	if r.ProjectExists {
		t.Error("ProjectExists should be false for missing path")
	}
}

// --- helpers ------------------------------------------------------------

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func containsString(xs []string, needle string) bool {
	for _, x := range xs {
		if strings.Contains(x, needle) {
			return true
		}
	}
	return false
}

// TestRun_PlaywrightProjectListsPlaywrightInMCPSection is the end-to-end
// regression test for the bug observed 2026-04-27 on a Mac install:
// "Stack detected" said "Frameworks: playwright" but "MCP servers" did
// not list playwright at all. Function-level tests for checkMCPServers
// (mcp_test.go) already pin the conditional-append logic. This test
// adds a higher-level assertion that the full Run() pipeline produces
// a Report whose MCP slice includes "playwright" when the project has
// Playwright in its package.json.
func TestRun_PlaywrightProjectListsPlaywrightInMCPSection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	project := t.TempDir()
	mustWrite(t, filepath.Join(project, "package.json"),
		`{
"devDependencies": {
  "@playwright/test": "^1.50.0"
}
}`)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	r, err := Run(ctx, Options{ProjectPath: project, Tools: []string{"node"}, Timeout: 500 * time.Millisecond})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	var stackHasPW bool
	for _, fw := range r.Stack.Frameworks {
		if fw == model.FrameworkPlaywright {
			stackHasPW = true
			break
		}
	}
	if !stackHasPW {
		t.Fatalf("setup: stack should have FrameworkPlaywright, got %+v", r.Stack.Frameworks)
	}

	var mcpHasPW bool
	for _, m := range r.MCP {
		if m.Name == "playwright" {
			mcpHasPW = true
			break
		}
	}
	if !mcpHasPW {
		t.Errorf("Run() Report.MCP missing playwright entry. Got: %+v", r.MCP)
	}
}
