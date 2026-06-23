package docsync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQAAAgentsUseMandatoryMemoryCheckpoint(t *testing.T) {
	root := repoRoot(t)
	agentsDir := filepath.Join(root, "internal", "assets", "qaagents")
	entries, err := os.ReadDir(agentsDir)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		// Orchestrator variants route work; only the five sub-agent
		// prompts carry the memory protocol.
		if entry.IsDir() || strings.HasPrefix(entry.Name(), "orchestrator") {
			continue
		}
		path := filepath.Join(agentsDir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if strings.Contains(text, "Memory Protocol (engram MCP") {
			t.Fatalf("%s still frames memory as optional", path)
		}
		for _, want := range []string{
			"## Memory Protocol",
			"Memory Checkpoint",
			// The checkpoint fires before handoff, not "before finishing" —
			// sub-agents must save while they still hold the full detail.
			"Before returning your final result to the orchestrator",
			// Mechanics are de-duplicated into the canonical skill; each
			// prompt only points at it plus the file-store fallback.
			"qates/memory-fallback-protocol/SKILL.md",
			"~/.qates/memory/",
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("%s missing %q", path, want)
			}
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find repo root")
		}
		dir = parent
	}
}
