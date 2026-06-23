package enforcement

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInjectTracking_IsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	if err := mergeHooksIntoSettings(path, TrackingHooks(), trackCommandPrefix); err != nil {
		t.Fatalf("first inject: %v", err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read after first inject: %v", err)
	}
	if err := mergeHooksIntoSettings(path, TrackingHooks(), trackCommandPrefix); err != nil {
		t.Fatalf("second inject: %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read after second inject: %v", err)
	}
	if string(first) != string(second) {
		t.Errorf("tracking inject not idempotent:\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}
}

func TestInjectTracking_RegistersPreAndPostHooks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := mergeHooksIntoSettings(path, TrackingHooks(), trackCommandPrefix); err != nil {
		t.Fatalf("inject: %v", err)
	}
	doc := readSettingsDoc(t, path)
	if !hasHookCommand(doc, "PreToolUse", "qates track pre-tool-use") {
		t.Error("PreToolUse tracking hook not registered")
	}
	if !hasHookCommand(doc, "PostToolUse", "qates track post-tool-use") {
		t.Error("PostToolUse tracking hook not registered")
	}
}

func TestRemoveTracking_LeavesUserAndGuardHooksAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	// Seed: a user hook, the enforcement guards, and the tracking hooks.
	seed := map[string]any{
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"matcher": "Bash",
					"hooks": []any{
						map[string]any{"type": "command", "command": "my-custom-linter --check"},
					},
				},
			},
		},
		"otherSetting": "untouched",
	}
	writeSettingsDoc(t, path, seed)

	if err := mergeHooksIntoSettings(path, guardsForPreset("acceleration"), hookCommandPrefix); err != nil {
		t.Fatalf("inject guards: %v", err)
	}
	if err := mergeHooksIntoSettings(path, TrackingHooks(), trackCommandPrefix); err != nil {
		t.Fatalf("inject tracking: %v", err)
	}

	if err := removeHooksFromSettings(path, trackCommandPrefix); err != nil {
		t.Fatalf("remove tracking: %v", err)
	}

	doc := readSettingsDoc(t, path)
	if hasHookCommandPrefix(doc, "qates track") {
		t.Error("tracking hooks still present after RemoveTracking")
	}
	if !hasHookCommandPrefix(doc, "qates guard") {
		t.Error("RemoveTracking stripped enforcement guards — families must be isolated")
	}
	if !hasHookCommand(doc, "PreToolUse", "my-custom-linter --check") {
		t.Error("RemoveTracking stripped a user-authored hook")
	}
	if doc["otherSetting"] != "untouched" {
		t.Error("RemoveTracking disturbed unrelated settings")
	}
}

func TestRemoveGuards_LeavesTrackingHooksAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := mergeHooksIntoSettings(path, guardsForPreset("acceleration"), hookCommandPrefix); err != nil {
		t.Fatalf("inject guards: %v", err)
	}
	if err := mergeHooksIntoSettings(path, TrackingHooks(), trackCommandPrefix); err != nil {
		t.Fatalf("inject tracking: %v", err)
	}

	if err := removeGuardsFromSettings(path); err != nil {
		t.Fatalf("remove guards: %v", err)
	}

	doc := readSettingsDoc(t, path)
	if hasHookCommandPrefix(doc, "qates guard") {
		t.Error("guards still present after removeGuardsFromSettings")
	}
	if !hasHookCommandPrefix(doc, "qates track") {
		t.Error("removing guards stripped tracking hooks — families must be isolated")
	}
}

func TestRemoveTracking_MissingFileIsFine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := removeHooksFromSettings(path, trackCommandPrefix); err != nil {
		t.Fatalf("remove on missing file: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("remove on missing file created the file")
	}
}

func TestTrackingStatusLine(t *testing.T) {
	if got := TrackingStatusLine(nil, false); !strings.Contains(got, "disabled") {
		t.Errorf("disabled status line = %q", got)
	}
}

// --- helpers ----------------------------------------------------------

func readSettingsDoc(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("settings not valid JSON: %v", err)
	}
	return doc
}

func writeSettingsDoc(t *testing.T, path string, doc map[string]any) {
	t.Helper()
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatalf("marshal seed: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write seed: %v", err)
	}
}

func hasHookCommand(doc map[string]any, event, command string) bool {
	return findHookCommand(doc, event, func(cmd string) bool { return cmd == command })
}

func hasHookCommandPrefix(doc map[string]any, prefix string) bool {
	hooks, _ := doc["hooks"].(map[string]any)
	for event := range hooks {
		if findHookCommand(doc, event, func(cmd string) bool { return strings.HasPrefix(cmd, prefix) }) {
			return true
		}
	}
	return false
}

func findHookCommand(doc map[string]any, event string, match func(string) bool) bool {
	hooks, _ := doc["hooks"].(map[string]any)
	arr, _ := hooks[event].([]any)
	for _, rawEntry := range arr {
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			continue
		}
		inner, _ := entry["hooks"].([]any)
		for _, rawHook := range inner {
			h, ok := rawHook.(map[string]any)
			if !ok {
				continue
			}
			cmd, _ := h["command"].(string)
			if match(cmd) {
				return true
			}
		}
	}
	return false
}
