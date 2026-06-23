package enforcement

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// mergeGuardsIntoSettings writes the given QATES guards into the
// Claude Code settings.json at path, preserving every unknown field.
//
// Contract:
//
//   - Missing file is fine — we create it with minimal content.
//   - Existing QATES guards (identified by hookCommandPrefix) are
//     replaced, not duplicated. Running Inject twice in a row yields
//     the same file.
//   - User-authored hooks at any matcher are left untouched.
//   - File is written with 2-space indentation (matches Claude Code's
//     own writes) so the diff stays readable.
func mergeGuardsIntoSettings(path string, guards []Guard) error {
	return mergeHooksIntoSettings(path, guards, hookCommandPrefix)
}

// mergeHooksIntoSettings is the prefix-parameterized core shared by the
// enforcement guards ("qates guard") and the usage-tracking hooks
// ("qates track"). Each family is identified — and idempotently
// replaced — by its own command prefix, so installing one never
// disturbs the other.
func mergeHooksIntoSettings(path string, guards []Guard, prefix string) error {
	doc, err := loadSettings(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	applyHooks(doc, guards, prefix)
	return writeSettings(path, doc)
}

// removeGuardsFromSettings strips every QATES-authored hook from the
// file at path and writes it back. No-op if the file is missing.
func removeGuardsFromSettings(path string) error {
	return removeHooksFromSettings(path, hookCommandPrefix)
}

// removeHooksFromSettings strips every hook whose command starts with
// prefix from the file at path and writes it back. No-op if the file
// is missing.
func removeHooksFromSettings(path string, prefix string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	doc, err := loadSettings(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	stripHooksWithPrefix(doc, prefix)
	return writeSettings(path, doc)
}

// loadSettings reads a JSON file into a generic map, or returns an
// empty map if the file doesn't exist. We use map[string]any rather
// than a typed struct so we preserve every field Claude Code supports
// today AND every field it adds tomorrow — a struct would silently
// drop unknown keys on write.
func loadSettings(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil
		}
		return nil, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return map[string]any{}, nil
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("settings.json is not valid JSON: %w", err)
	}
	return doc, nil
}

// writeSettings marshals doc to path, creating parent directories as
// needed. Uses 2-space indent to match Claude Code's own formatting.
func writeSettings(path string, doc map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	// Trailing newline keeps diffs clean and plays nicer with editors
	// that add one on save.
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// applyHooks is the core idempotent merge: first strip every
// pre-existing hook in this family (same command prefix), then add the
// current set. "Strip then add" is simpler than "update in place" and
// makes the outcome independent of the previous state — same input,
// same output.
//
// Guards are grouped by event (PreToolUse, Stop, …) so each event's
// array is rebuilt exactly once. We iterate the input order (not the
// map) to keep the in-array entry order deterministic for diffs.
func applyHooks(doc map[string]any, guards []Guard, prefix string) {
	stripHooksWithPrefix(doc, prefix)
	if len(guards) == 0 {
		return
	}
	hooks := ensureMap(doc, "hooks")

	// Preserve declaration order: tests and humans reading the JSON
	// expect "first guard declared" == "first entry in the array".
	eventOrder := []string{}
	byEvent := map[string][]Guard{}
	for _, g := range guards {
		ev := g.eventName()
		if _, seen := byEvent[ev]; !seen {
			eventOrder = append(eventOrder, ev)
		}
		byEvent[ev] = append(byEvent[ev], g)
	}

	for _, ev := range eventOrder {
		arr := ensureArray(hooks, ev)
		for _, g := range byEvent[ev] {
			arr = addGuard(arr, g)
		}
		hooks[ev] = arr
	}
}

// addGuard appends a QATES guard to the given event's array, merging
// into an existing entry when the matcher already exists so we don't
// create multiple entries for the same tool pattern.
//
// Matcher semantics:
//
//   - Non-empty matcher (PreToolUse case): find an entry with that
//     exact matcher and append our hook to its inner list, else add
//     a new entry with the matcher set.
//
//   - Empty matcher (Stop case): Stop entries have no matcher field.
//     We look for an entry without a matcher and merge there, or
//     create a new matcher-less entry. This keeps the output faithful
//     to Claude Code's schema (which does NOT expect `"matcher": ""`).
//
// Returns the (possibly rewritten) array.
func addGuard(arr []any, g Guard) []any {
	hookObj := map[string]any{
		"type":               "command",
		"command":            g.Command,
		"_qates_description": g.Description,
	}

	for i, raw := range arr {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		existingMatcher, _ := entry["matcher"].(string)
		if existingMatcher != g.Matcher {
			continue
		}
		inner := asArray(entry["hooks"])
		inner = append(inner, hookObj)
		entry["hooks"] = inner
		arr[i] = entry
		return arr
	}

	newEntry := map[string]any{
		"hooks": []any{hookObj},
	}
	if g.Matcher != "" {
		newEntry["matcher"] = g.Matcher
	}
	return append(arr, newEntry)
}

// stripHooksWithPrefix removes every hook whose command starts with
// the given prefix across every event (PreToolUse, Stop, …). If an
// entry's inner hook list empties out, the entry itself is removed.
// If an event's array ends up empty, the key is removed. If the whole
// hooks map ends up empty, it is removed. This keeps settings.json
// from accumulating empty scaffolding over repeated install/uninstall
// cycles.
func stripHooksWithPrefix(doc map[string]any, prefix string) {
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok {
		return
	}

	// Collect keys first — modifying a map while ranging over it is
	// allowed in Go but reads better when the mutation is explicit.
	eventKeys := make([]string, 0, len(hooks))
	for k := range hooks {
		eventKeys = append(eventKeys, k)
	}

	for _, ev := range eventKeys {
		arr := asArray(hooks[ev])
		if len(arr) == 0 {
			continue
		}

		filteredEntries := arr[:0]
		for _, raw := range arr {
			entry, ok := raw.(map[string]any)
			if !ok {
				// Unknown entry shape — leave it alone.
				filteredEntries = append(filteredEntries, raw)
				continue
			}
			inner := asArray(entry["hooks"])
			kept := inner[:0]
			for _, h := range inner {
				hm, ok := h.(map[string]any)
				if !ok {
					kept = append(kept, h)
					continue
				}
				cmd, _ := hm["command"].(string)
				if strings.HasPrefix(cmd, prefix) {
					continue // drop
				}
				kept = append(kept, h)
			}
			if len(kept) == 0 {
				// Entry is empty after stripping our hooks — drop it.
				continue
			}
			entry["hooks"] = kept
			filteredEntries = append(filteredEntries, entry)
		}

		if len(filteredEntries) == 0 {
			delete(hooks, ev)
		} else {
			hooks[ev] = filteredEntries
		}
	}

	if len(hooks) == 0 {
		delete(doc, "hooks")
	}
}

// ensureMap returns doc[key] as a map, creating it if absent.
func ensureMap(doc map[string]any, key string) map[string]any {
	if m, ok := doc[key].(map[string]any); ok {
		return m
	}
	m := map[string]any{}
	doc[key] = m
	return m
}

// ensureArray returns doc[key] as []any, creating it if absent. Any
// non-array existing value is replaced (unknown-but-wrong-shape data
// cannot be merged with).
func ensureArray(doc map[string]any, key string) []any {
	if a, ok := doc[key].([]any); ok {
		return a
	}
	a := []any{}
	doc[key] = a
	return a
}

// asArray coerces v to []any, tolerating nil.
func asArray(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}
