package enforcement

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Settings merge is the other correctness spine of this feature: a
// buggy merger either silently drops the user's own hooks (loss of
// trust) or duplicates QATES hooks on every reinstall (noise that
// slows every tool call). These tests pin the critical invariants.

func TestMergeGuards_CreatesFileWhenMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "settings.json") // nested parent
	guards := guardsForPreset("acceleration")
	if err := mergeGuardsIntoSettings(path, guards); err != nil {
		t.Fatalf("merge: %v", err)
	}
	doc := readDoc(t, path)
	pre := firstPreToolUseEntry(t, doc)
	if pre["matcher"] != "Write|Edit" {
		t.Fatalf("unexpected matcher: %v", pre["matcher"])
	}
}

func TestMergeGuards_Idempotent(t *testing.T) {
	// Running Inject twice must produce the same file byte-for-byte.
	// Any non-determinism (duplicate entries, order flip) breaks
	// reinstall workflows and shows up as noise in user diffs.
	path := filepath.Join(t.TempDir(), "settings.json")
	guards := guardsForPreset("acceleration")
	if err := mergeGuardsIntoSettings(path, guards); err != nil {
		t.Fatalf("first merge: %v", err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read first: %v", err)
	}
	if err := mergeGuardsIntoSettings(path, guards); err != nil {
		t.Fatalf("second merge: %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read second: %v", err)
	}
	if string(first) != string(second) {
		t.Fatalf("not idempotent:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

func TestMergeGuards_PreservesUnknownTopLevelKeys(t *testing.T) {
	// The user's settings.json can contain any number of keys QATES
	// doesn't know about (theme, env, permissions, model overrides…).
	// Losing any of them on reinstall would be a brutal UX bug.
	path := filepath.Join(t.TempDir(), "settings.json")
	writeDoc(t, path, map[string]any{
		"theme": "dark",
		"env":   map[string]any{"CLAUDE_DEBUG": "true"},
	})
	if err := mergeGuardsIntoSettings(path, guardsForPreset("acceleration")); err != nil {
		t.Fatalf("merge: %v", err)
	}
	doc := readDoc(t, path)
	if doc["theme"] != "dark" {
		t.Fatalf("theme key was dropped")
	}
	if env, ok := doc["env"].(map[string]any); !ok || env["CLAUDE_DEBUG"] != "true" {
		t.Fatalf("env nested key was dropped: %v", doc["env"])
	}
}

func TestMergeGuards_PreservesUserAuthoredHooksSameMatcher(t *testing.T) {
	// The user already has a Write|Edit hook of their own. QATES must
	// add its hook alongside, not replace the entry.
	path := filepath.Join(t.TempDir(), "settings.json")
	writeDoc(t, path, map[string]any{
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"matcher": "Write|Edit",
					"hooks": []any{
						map[string]any{"type": "command", "command": "my-own-linter --check"},
					},
				},
			},
		},
	})
	if err := mergeGuardsIntoSettings(path, guardsForPreset("acceleration")); err != nil {
		t.Fatalf("merge: %v", err)
	}
	doc := readDoc(t, path)
	entry := firstPreToolUseEntry(t, doc)
	inner, _ := entry["hooks"].([]any)
	if len(inner) != 2 {
		t.Fatalf("expected 2 hooks in the matched entry, got %d: %v", len(inner), inner)
	}
	if !containsCommand(inner, "my-own-linter --check") {
		t.Fatalf("user hook was dropped: %v", inner)
	}
	if !containsCommandPrefix(inner, hookCommandPrefix) {
		t.Fatalf("qates hook was not added: %v", inner)
	}
}

func TestMergeGuards_PreservesUserAuthoredHooksOtherMatcher(t *testing.T) {
	// User hook on a DIFFERENT matcher — QATES must add a new entry
	// for Write|Edit and leave the existing entry alone.
	path := filepath.Join(t.TempDir(), "settings.json")
	writeDoc(t, path, map[string]any{
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"matcher": "Bash",
					"hooks": []any{
						map[string]any{"type": "command", "command": "audit-bash"},
					},
				},
			},
		},
	})
	if err := mergeGuardsIntoSettings(path, guardsForPreset("acceleration")); err != nil {
		t.Fatalf("merge: %v", err)
	}
	doc := readDoc(t, path)
	pre := preToolUseArray(t, doc)
	if len(pre) != 2 {
		t.Fatalf("expected 2 matcher entries, got %d: %v", len(pre), pre)
	}
}

func TestRemoveGuards_StripsOnlyQATESEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	// Pre-seed: user hook + qates hook at the same matcher.
	writeDoc(t, path, map[string]any{
		"theme": "dark",
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"matcher": "Write|Edit",
					"hooks": []any{
						map[string]any{"type": "command", "command": "my-own-linter --check"},
						map[string]any{"type": "command", "command": hookCommandPrefix + " qa-delegation"},
					},
				},
			},
		},
	})
	if err := removeGuardsFromSettings(path); err != nil {
		t.Fatalf("remove: %v", err)
	}
	doc := readDoc(t, path)
	if doc["theme"] != "dark" {
		t.Fatalf("theme key was dropped")
	}
	entry := firstPreToolUseEntry(t, doc)
	inner, _ := entry["hooks"].([]any)
	if len(inner) != 1 {
		t.Fatalf("expected 1 user hook remaining, got %d: %v", len(inner), inner)
	}
	if !containsCommand(inner, "my-own-linter --check") {
		t.Fatalf("user hook was dropped: %v", inner)
	}
}

func TestRemoveGuards_DropsEmptyScaffolding(t *testing.T) {
	// When removing the only hook in an entry, the entry itself must
	// be removed. When that empties PreToolUse, the key must be
	// removed. When hooks is empty, the whole key must be removed.
	// Otherwise we accumulate empty {} noise on every install cycle.
	path := filepath.Join(t.TempDir(), "settings.json")
	writeDoc(t, path, map[string]any{
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"matcher": "Write|Edit",
					"hooks": []any{
						map[string]any{"type": "command", "command": hookCommandPrefix + " qa-delegation"},
					},
				},
			},
		},
	})
	if err := removeGuardsFromSettings(path); err != nil {
		t.Fatalf("remove: %v", err)
	}
	doc := readDoc(t, path)
	if _, exists := doc["hooks"]; exists {
		t.Fatalf("hooks key should be gone, got: %v", doc["hooks"])
	}
}

func TestRemoveGuards_MissingFileIsNoOp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.json")
	if err := removeGuardsFromSettings(path); err != nil {
		t.Fatalf("remove on missing file should be a no-op, got: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("remove on missing file must not create it")
	}
}

func TestGuardsForPreset_FoundationIsEmpty(t *testing.T) {
	// Foundation is deliberately un-gated so teams learn the habit
	// before enforcement catches them. Regression test: if someone
	// ever flips this to non-empty, adoption will tank quietly.
	if got := guardsForPreset("foundation"); len(got) != 0 {
		t.Fatalf("Foundation must have zero guards; got %d: %v", len(got), got)
	}
}

func TestGuardsForPreset_AccelerationHasQADelegation(t *testing.T) {
	guards := guardsForPreset("acceleration")
	if len(guards) == 0 {
		t.Fatal("Acceleration must install at least the qa-delegation guard")
	}
	found := false
	for _, g := range guards {
		if g.Command == hookCommandPrefix+" qa-delegation" {
			found = true
		}
	}
	if !found {
		t.Fatalf("qa-delegation guard missing from Acceleration set: %v", guards)
	}
}

// --- helpers ---------------------------------------------------------

func readDoc(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return doc
}

func writeDoc(t *testing.T, path string, doc map[string]any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func preToolUseArray(t *testing.T, doc map[string]any) []any {
	t.Helper()
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok {
		t.Fatalf("hooks key missing or wrong shape: %v", doc["hooks"])
	}
	pre, ok := hooks["PreToolUse"].([]any)
	if !ok {
		t.Fatalf("PreToolUse missing or wrong shape: %v", hooks["PreToolUse"])
	}
	return pre
}

func firstPreToolUseEntry(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	pre := preToolUseArray(t, doc)
	if len(pre) == 0 {
		t.Fatal("PreToolUse has no entries")
	}
	m, ok := pre[0].(map[string]any)
	if !ok {
		t.Fatalf("first entry not a map: %v", pre[0])
	}
	return m
}

func containsCommand(hooks []any, want string) bool {
	for _, h := range hooks {
		m, ok := h.(map[string]any)
		if !ok {
			continue
		}
		if cmd, _ := m["command"].(string); cmd == want {
			return true
		}
	}
	return false
}

func containsCommandPrefix(hooks []any, prefix string) bool {
	for _, h := range hooks {
		m, ok := h.(map[string]any)
		if !ok {
			continue
		}
		cmd, _ := m["command"].(string)
		if len(cmd) >= len(prefix) && cmd[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}
