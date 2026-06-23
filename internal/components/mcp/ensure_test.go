package mcp

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

// claudeFake is the minimal agents.Adapter implementation the mcp package
// needs: just the Agent() and Name() identity. All the other methods return
// zero values — the production code path in EnsurePlaywright only calls
// these two.
type claudeFake struct{}

func (claudeFake) Agent() model.AgentID                             { return model.AgentClaudeCode }
func (claudeFake) Tier() model.Tier                                 { return model.Tier1 }
func (claudeFake) Name() string                                     { return "Claude Code" }
func (claudeFake) Detect() (string, string, bool)                   { return "", "", true }
func (claudeFake) GlobalConfigDir() string                          { return "" }
func (claudeFake) SystemPromptPath() string                         { return "" }
func (claudeFake) SkillsDir() string                                { return "" }
func (claudeFake) AgentsDir() string                                { return "" }
func (claudeFake) SettingsPath() string                             { return "" }
func (claudeFake) MCPConfigPath() string                            { return "" }
func (claudeFake) SystemPromptStrategy() model.SystemPromptStrategy { return 0 }
func (claudeFake) MCPStrategy() model.MCPStrategy                   { return model.MCPStrategySeparateFiles }
func (claudeFake) SupportsSkills() bool                             { return true }
func (claudeFake) SupportsMCP() bool                                { return true }
func (claudeFake) SupportsWorkflows() bool                          { return true }

type cursorFake struct{ claudeFake }

func (cursorFake) Agent() model.AgentID { return model.AgentCursor }
func (cursorFake) Name() string         { return "Cursor" }

// withTempHome redirects os.UserHomeDir to a fresh temp dir for the duration
// of the test by setting HOME (Unix) and USERPROFILE (Windows).
func withTempHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", dir)
	}
	t.Setenv("HOME", dir)
	return dir
}

// forceFallback overrides lookPath to return "not found" so EnsurePlaywright
// takes the direct-write branch. Restores the original on test teardown.
func forceFallback(t *testing.T) {
	t.Helper()
	orig := lookPath
	lookPath = func(string) (string, bool) { return "", false }
	t.Cleanup(func() { lookPath = orig })
}

func TestEnsurePlaywright_FoundationSkips(t *testing.T) {
	withTempHome(t)
	forceFallback(t)

	out := &bytes.Buffer{}
	o, err := EnsurePlaywright(claudeFake{}, model.PresetFoundation, out)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !o.Skipped {
		t.Errorf("Foundation must not install; got outcome %+v", o)
	}
	if o.Installed || o.AlreadyThere {
		t.Errorf("Foundation must not touch disk; got %+v", o)
	}
}

func TestEnsurePlaywright_AccelerationInstalls(t *testing.T) {
	home := withTempHome(t)
	forceFallback(t)

	o, err := EnsurePlaywright(claudeFake{}, model.PresetAcceleration, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !o.Installed {
		t.Fatalf("expected Installed=true, got %+v", o)
	}

	// Verify the config file exists and has the expected shape.
	want := filepath.Join(home, ".claude", "mcp", "playwright.json")
	if o.Path != want {
		t.Errorf("Path = %q, want %q", o.Path, want)
	}
	data, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("config not written: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("config not valid JSON: %v", err)
	}
	if cfg["command"] != "npx" {
		t.Errorf("command = %v, want npx", cfg["command"])
	}
	args, ok := cfg["args"].([]any)
	if !ok || len(args) != 2 || args[0] != "-y" || args[1] != "@playwright/mcp@latest" {
		t.Errorf("args = %v, want [-y @playwright/mcp@latest]", cfg["args"])
	}
}

func TestEnsurePlaywright_Idempotent(t *testing.T) {
	home := withTempHome(t)
	forceFallback(t)

	// Pre-seed a config with a different shape to verify we don't overwrite.
	mcpDir := filepath.Join(home, ".claude", "mcp")
	if err := os.MkdirAll(mcpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := `{"command":"custom","args":["user-edited"]}`
	cfgPath := filepath.Join(mcpDir, "playwright.json")
	if err := os.WriteFile(cfgPath, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	o, err := EnsurePlaywright(claudeFake{}, model.PresetOptimization, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !o.AlreadyThere {
		t.Errorf("expected AlreadyThere=true, got %+v", o)
	}

	// User-edited file must survive.
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != existing {
		t.Errorf("config was modified!\n got: %s\nwant: %s", data, existing)
	}
}

func TestEnsurePlaywright_NonClaudeAdapterSkips(t *testing.T) {
	withTempHome(t)
	forceFallback(t)

	o, err := EnsurePlaywright(cursorFake{}, model.PresetAcceleration, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !o.Skipped {
		t.Errorf("Cursor must be skipped; got %+v", o)
	}
	if o.Reason == "" {
		t.Errorf("Skipped outcome must carry a Reason")
	}
}

func TestStatusLine(t *testing.T) {
	cases := []struct {
		name    string
		outcome Outcome
		want    string
	}{
		{"installed", Outcome{Installed: true, Reason: "direct-write"}, "Playwright MCP: installed (direct-write)"},
		{"already", Outcome{AlreadyThere: true}, "Playwright MCP: already configured"},
		{"skipped", Outcome{Skipped: true, Reason: "preset foundation does not auto-install MCP servers"}, "Playwright MCP: skipped — preset foundation does not auto-install MCP servers"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := StatusLine(tc.outcome); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
