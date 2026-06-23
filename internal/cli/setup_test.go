package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectEngram_CleanHome_NotInstalled(t *testing.T) {
	withFakeClaudeHome(t)

	got := detectEngram()
	if got.Installed {
		t.Errorf("detectEngram on clean home: Installed=true, want false")
	}
}

func TestDetectEngram_MCPConfigWithEngramKey_Detected(t *testing.T) {
	home := withFakeClaudeHome(t)
	// Claude Code MCP config with an engram entry — the most common case.
	cfg := filepath.Join(home, ".claude.json")
	payload := `{"mcpServers":{"engram":{"command":"npx","args":["-y","@stravu/engram-mcp"]}}}`
	if err := os.WriteFile(cfg, []byte(payload), 0o644); err != nil {
		t.Fatalf("write .claude.json: %v", err)
	}

	got := detectEngram()
	if !got.Installed {
		t.Fatal("detectEngram: Installed=false, want true when .claude.json mentions engram")
	}
	if got.Path != cfg {
		t.Errorf("detectEngram.Path = %q, want %q", got.Path, cfg)
	}
}

func TestDetectEngram_PluginDirectory_Detected(t *testing.T) {
	// The other install shape: engram as a plugin directory.
	home := withFakeClaudeHome(t)
	pluginDir := filepath.Join(home, ".claude", "plugins", "engram")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("mkdir plugin dir: %v", err)
	}

	got := detectEngram()
	if !got.Installed {
		t.Fatal("detectEngram: Installed=false, want true when plugin dir exists")
	}
	if got.Source != "Claude Code plugin" {
		t.Errorf("Source = %q, want 'Claude Code plugin'", got.Source)
	}
}

func TestContainsEngram_LiteralStringMatch(t *testing.T) {
	// containsEngram falls back to a substring match when JSON parsing
	// doesn't turn up an engram key — this covers configs that store the
	// server under a generic list ("servers":[{"name":"engram"...}]).
	data := []byte(`{"servers":[{"name":"engram"}]}`)
	if !containsEngram(data) {
		t.Error("containsEngram should match via substring fallback")
	}
}

func TestContainsEngram_NoEngram_False(t *testing.T) {
	data := []byte(`{"mcpServers":{"other":{}}}`)
	if containsEngram(data) {
		t.Error("containsEngram should be false when no engram reference")
	}
}

func TestHasEngramKey_NestedMap(t *testing.T) {
	m := map[string]any{
		"mcpServers": map[string]any{
			"engram-memory": map[string]any{"command": "npx"},
		},
	}
	if !hasEngramKey(m) {
		t.Error("hasEngramKey should find nested engram key")
	}
}

func TestRunSetupMemory_CleanHome_PrintsInstallGuide(t *testing.T) {
	withFakeClaudeHome(t)

	out := captureStdout(t, func() {
		if err := runSetupMemory(setupMemoryCmd, nil); err != nil {
			t.Fatalf("runSetupMemory: %v", err)
		}
	})

	// On a clean home (engram NOT installed), the install guide must be
	// printed so the user knows how to enable memory.
	if !strings.Contains(out, "engram not detected") {
		t.Errorf("output should report engram not detected, got:\n%s", out)
	}
	if !strings.Contains(out, "stravu/engram") {
		t.Errorf("output should include install guide (engram repo link), got:\n%s", out)
	}
	// Topic key schema is always printed.
	if !strings.Contains(out, "qates/project/") {
		t.Errorf("output should include topic key schema, got:\n%s", out)
	}
}

func TestRunSetupMemory_Installed_PrintsReady(t *testing.T) {
	home := withFakeClaudeHome(t)
	// Simulate an install.
	cfg := filepath.Join(home, ".claude.json")
	if err := os.WriteFile(cfg, []byte(`{"mcpServers":{"engram":{}}}`), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runSetupMemory(setupMemoryCmd, nil); err != nil {
			t.Fatalf("runSetupMemory: %v", err)
		}
	})

	if !strings.Contains(out, "Memory integration ready") {
		t.Errorf("output should confirm ready state, got:\n%s", out)
	}
}
