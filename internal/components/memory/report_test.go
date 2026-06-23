package memory

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunReport_EngramPreferredAndFileTopicsListed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	mustWriteMemoryTest(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"engram":{"command":"npx"}}}`)
	memPath := filepath.Join(home, ".qates", "memory", "qates", "project", "myapp", "stack.md")
	mustWriteMemoryTest(t, memPath, "---\ntopic_key: qates/project/myapp/stack\n---\n# stack\nPlaywright project\n")

	project := filepath.Join(t.TempDir(), "myapp")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)

	r, err := RunReport(ReportOptions{ProjectPath: project, Now: now})
	if err != nil {
		t.Fatalf("RunReport: %v", err)
	}

	if r.ActiveBackend != BackendEngram {
		t.Fatalf("ActiveBackend = %q, want %q", r.ActiveBackend, BackendEngram)
	}
	if !r.EngramDetected {
		t.Fatal("EngramDetected should be true")
	}
	if !r.FileAvailable {
		t.Fatal("FileAvailable should be true")
	}
	if len(r.Topics) != 1 || r.Topics[0].TopicKey != "qates/project/myapp/stack" {
		t.Fatalf("unexpected topics: %+v", r.Topics)
	}
	if len(r.Recommendations) != 0 {
		t.Fatalf("unexpected recommendations: %+v", r.Recommendations)
	}
}

func TestRunReport_FileBackendRecommendsEngram(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	project := filepath.Join(t.TempDir(), "myapp")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}

	r, err := RunReport(ReportOptions{ProjectPath: project})
	if err != nil {
		t.Fatalf("RunReport: %v", err)
	}

	if r.ActiveBackend != BackendFile {
		t.Fatalf("ActiveBackend = %q, want %q", r.ActiveBackend, BackendFile)
	}
	if len(r.Recommendations) == 0 || !strings.Contains(r.Recommendations[0], "Engram") {
		t.Fatalf("expected Engram recommendation, got %+v", r.Recommendations)
	}
}

func TestReportWriters(t *testing.T) {
	r := &Report{
		GeneratedAt:    time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC),
		ProjectPath:    "/tmp/myapp",
		ProjectName:    "myapp",
		ActiveBackend:  BackendEngram,
		EngramDetected: true,
		EngramSource:   "Claude Code MCP config",
		FileAvailable:  true,
		FilePath:       "/home/me/.qates/memory",
		Topics:         []Topic{{TopicKey: "qates/project/myapp/stack", Path: "/x/stack.md"}},
	}

	var human bytes.Buffer
	r.WriteHuman(&human)
	out := human.String()
	for _, want := range []string{"QATES Memory Report", "Active backend:  engram", "qates/project/myapp/stack"} {
		if !strings.Contains(out, want) {
			t.Fatalf("human output missing %q:\n%s", want, out)
		}
	}

	var raw bytes.Buffer
	if err := r.WriteJSON(&raw); err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, raw.String())
	}
	if parsed["active_backend"] != "engram" {
		t.Fatalf("active_backend = %v", parsed["active_backend"])
	}
}

func mustWriteMemoryTest(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
