package enforcement

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
)

// Drift detection is the doctor's early-warning system. If the math is
// wrong here, a user who thinks enforcement is live ships with a
// silently-uninstalled gate — the exact failure mode the feature was
// built to prevent. These tests pin the set-math and the extraction.

func TestDiffGuards_InSync(t *testing.T) {
	g := Guard{Event: "PreToolUse", Matcher: "Write|Edit",
		Command: "qates guard qa-delegation", Description: "x"}
	rep := diffGuards([]Guard{g}, []Guard{g})
	if !rep.InSync() {
		t.Fatalf("identical lists should be in sync; got Missing=%v Extra=%v", rep.Missing, rep.Extra)
	}
}

func TestDiffGuards_MissingAndExtra(t *testing.T) {
	expected := []Guard{
		{Command: "qates guard qa-delegation"},
		{Command: "qates guard bash-test-execution"},
	}
	installed := []Guard{
		{Command: "qates guard qa-delegation"},     // matches
		{Command: "qates guard stop-audit"},        // extra
		{Command: "qates guard some-old-leftover"}, // extra
	}
	rep := diffGuards(expected, installed)
	if rep.InSync() {
		t.Fatalf("expected drift, got InSync=true")
	}
	if len(rep.Missing) != 1 || rep.Missing[0].Command != "qates guard bash-test-execution" {
		t.Errorf("Missing wrong: %v", rep.Missing)
	}
	if len(rep.Extra) != 2 {
		t.Errorf("expected 2 extras, got: %v", rep.Extra)
	}
	// Extras must be sorted for determinism so the doctor output is
	// stable across runs (map iteration elsewhere is non-deterministic).
	if rep.Extra[0].Command > rep.Extra[1].Command {
		t.Errorf("Extras not sorted: %v", rep.Extra)
	}
}

func TestDiffGuards_EmptyPresetWithNothingInstalled(t *testing.T) {
	// Foundation scenario — preset opted out, nothing installed.
	// This should NOT be reported as drift; the system IS in sync.
	rep := diffGuards(nil, nil)
	if !rep.InSync() {
		t.Fatalf("Foundation-style zero/zero should be in sync, got Missing=%v Extra=%v",
			rep.Missing, rep.Extra)
	}
}

func TestExtractQATESGuards_IgnoresUserHooks(t *testing.T) {
	// A user hook that happens to sit next to our guard must NOT be
	// returned as a QATES guard — extract is the single source of
	// truth for "what's ours vs. theirs".
	doc := map[string]any{
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"matcher": "Write|Edit",
					"hooks": []any{
						map[string]any{"type": "command", "command": "my-own-linter --check"},
						map[string]any{"type": "command", "command": "qates guard qa-delegation",
							"_qates_description": "block test writes"},
					},
				},
			},
		},
	}
	got := extractQATESGuards(doc)
	if len(got) != 1 {
		t.Fatalf("expected exactly 1 QATES guard, got %d: %+v", len(got), got)
	}
	if got[0].Command != "qates guard qa-delegation" {
		t.Errorf("wrong command extracted: %q", got[0].Command)
	}
	if got[0].Matcher != "Write|Edit" || got[0].Event != "PreToolUse" {
		t.Errorf("wrong event/matcher: event=%q matcher=%q", got[0].Event, got[0].Matcher)
	}
}

func TestExtractQATESGuards_HandlesStopEventWithoutMatcher(t *testing.T) {
	// Stop entries have no matcher field. Extraction must not crash
	// and must return the guard with Matcher="" so the diff math
	// identifies it by Command alone.
	doc := map[string]any{
		"hooks": map[string]any{
			"Stop": []any{
				map[string]any{
					"hooks": []any{
						map[string]any{"type": "command", "command": "qates guard stop-audit"},
					},
				},
			},
		},
	}
	got := extractQATESGuards(doc)
	if len(got) != 1 {
		t.Fatalf("expected 1 guard, got %d", len(got))
	}
	if got[0].Event != "Stop" || got[0].Matcher != "" {
		t.Errorf("Stop extraction wrong: event=%q matcher=%q", got[0].Event, got[0].Matcher)
	}
}

func TestExtractQATESGuards_MissingHooksKeyIsEmpty(t *testing.T) {
	// A fresh settings.json without any hooks.* key should extract to
	// zero guards — NOT an error, NOT a panic.
	got := extractQATESGuards(map[string]any{"theme": "dark"})
	if len(got) != 0 {
		t.Fatalf("expected 0 guards from hookless doc, got %d", len(got))
	}
}

// End-to-end: seed a settings.json on disk, read it back, and confirm
// the drift view matches what we'd expect.

func TestReadInstalledGuards_FromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	doc := map[string]any{
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"matcher": "Write|Edit",
					"hooks": []any{
						map[string]any{"type": "command", "command": "qates guard qa-delegation"},
					},
				},
			},
		},
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := readInstalledGuards(path)
	if err != nil {
		t.Fatalf("readInstalledGuards: %v", err)
	}
	if len(got) != 1 || got[0].Command != "qates guard qa-delegation" {
		t.Fatalf("unexpected installed guards: %+v", got)
	}
}

func TestReadInstalledGuards_MissingFileIsEmpty(t *testing.T) {
	got, err := readInstalledGuards(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil {
		t.Fatalf("missing file should be nil error, got: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("missing file should return empty slice, got: %v", got)
	}
}

// --- Sprint 2 preset expectations -----------------------------------

func TestGuardsForPreset_AccelerationIncludesSprint2Guards(t *testing.T) {
	// Sprint 2 added bash-test-execution (soft, PreToolUse) and
	// stop-audit (Stop). If a refactor drops either one, the Sprint 2
	// value proposition (bypass trail + drift catch) disappears
	// silently. Pin the commands here.
	guards := guardsForPreset(model.PresetAcceleration)

	wantCommands := map[string]bool{
		"qates guard qa-delegation":       false,
		"qates guard bash-test-execution": false,
		"qates guard stop-audit":          false,
	}
	for _, g := range guards {
		if _, ok := wantCommands[g.Command]; ok {
			wantCommands[g.Command] = true
		}
	}
	for cmd, seen := range wantCommands {
		if !seen {
			t.Errorf("Acceleration preset is missing guard: %s", cmd)
		}
	}
}

// --- Usage-tracking drift --------------------------------------------
//
// Doctor only watches the "qates track" family when state.json says
// usage tracking is enabled. These tests pin the two invariants that
// make that safe: prefix extraction never crosses hook families, and
// the diff math reports missing track hooks exactly like guard drift.

func TestExtractHooksWithPrefix_TrackIgnoresGuardsAndUserHooks(t *testing.T) {
	doc := map[string]any{
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"matcher": "Task|Agent",
					"hooks": []any{
						map[string]any{"type": "command", "command": "my-own-hook --x"},
						map[string]any{"type": "command", "command": "qates guard qa-delegation"},
						map[string]any{"type": "command", "command": "qates track pre-tool-use"},
					},
				},
			},
		},
	}
	got := extractHooksWithPrefix(doc, trackCommandPrefix)
	if len(got) != 1 || got[0].Command != "qates track pre-tool-use" {
		t.Fatalf("expected exactly the track hook, got %+v", got)
	}
	// And the guard view must not pick up track hooks either.
	guards := extractQATESGuards(doc)
	if len(guards) != 1 || guards[0].Command != "qates guard qa-delegation" {
		t.Fatalf("guard extraction crossed families: %+v", guards)
	}
}

func TestDiffTrackingHooks_MissingWhenNotInstalled(t *testing.T) {
	// Tracking enabled in state but hooks hand-deleted from settings —
	// the exact drift doctor must surface.
	rep := diffGuards(TrackingHooks(), nil)
	if rep.InSync() {
		t.Fatal("expected drift when no track hooks installed")
	}
	if len(rep.Missing) != len(TrackingHooks()) {
		t.Errorf("Missing = %d, want %d", len(rep.Missing), len(TrackingHooks()))
	}
}

func TestDiffTrackingHooks_InSyncWhenInstalled(t *testing.T) {
	rep := diffGuards(TrackingHooks(), TrackingHooks())
	if !rep.InSync() {
		t.Fatalf("expected in sync, got Missing=%v Extra=%v", rep.Missing, rep.Extra)
	}
}

func TestReadInstalledHooks_SeparatesFamiliesOnDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := mergeHooksIntoSettings(path, guardsForPreset(model.PresetAcceleration), hookCommandPrefix); err != nil {
		t.Fatalf("inject guards: %v", err)
	}
	if err := mergeHooksIntoSettings(path, TrackingHooks(), trackCommandPrefix); err != nil {
		t.Fatalf("inject tracking: %v", err)
	}

	track, err := readInstalledHooks(path, trackCommandPrefix)
	if err != nil {
		t.Fatalf("readInstalledHooks: %v", err)
	}
	if len(track) != len(TrackingHooks()) {
		t.Errorf("track hooks = %d, want %d: %+v", len(track), len(TrackingHooks()), track)
	}
	guards, err := readInstalledGuards(path)
	if err != nil {
		t.Fatalf("readInstalledGuards: %v", err)
	}
	if len(guards) != len(guardsForPreset(model.PresetAcceleration)) {
		t.Errorf("guards = %d, want %d: %+v", len(guards), len(guardsForPreset(model.PresetAcceleration)), guards)
	}
}

func TestGuardsForPreset_StopEventHasNoMatcher(t *testing.T) {
	// Sanity: the Stop guard must NOT declare a matcher, because
	// Claude Code's Stop event schema doesn't carry one. If a dev
	// accidentally gives Stop a matcher, settings.json will look
	// schema-odd and the hook behavior is implementation-defined.
	for _, g := range guardsForPreset(model.PresetAcceleration) {
		if g.Event == "Stop" && g.Matcher != "" {
			t.Errorf("Stop guard must have empty matcher; got %q", g.Matcher)
		}
	}
}
