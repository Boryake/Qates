package enforcement

import (
	"sort"
	"strings"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/model"
)

// DriftReport compares what the preset expects to be installed against
// what is actually present in the adapter's settings.json. Consumed by
// `qates doctor` to answer "is enforcement actually wired up, or did
// something drift?".
//
// Two sources of drift we care about:
//
//   - Missing: the user installed with Acceleration+ but someone
//     hand-edited settings.json and removed a guard. The protection
//     the user thought they had is silently gone.
//
//   - Extra: the user downgraded from Acceleration to Foundation but
//     the uninstall path didn't clean up a guard. The user's agent
//     is being blocked by a gate the installer no longer knows about.
//
// Both cases are recoverable by `qates sync` / re-install; drift
// detection just tells the user they need to.
type DriftReport struct {
	// Supported indicates whether this adapter can host enforcement.
	// Cursor / Windsurf / Gemini return Supported=false and empty
	// slices — the rest of the report is meaningless for them.
	Supported bool
	// Expected is what guardsForPreset(preset) returns right now.
	Expected []Guard
	// Installed is what QATES-authored guards we found in settings.
	Installed []Guard
	// Missing is Expected \ Installed (same Command string).
	Missing []Guard
	// Extra is Installed \ Expected.
	Extra []Guard
}

// InSync reports whether the installed guards match the preset exactly.
// A true here is the only outcome the doctor should paint green.
func (d DriftReport) InSync() bool {
	return d.Supported && len(d.Missing) == 0 && len(d.Extra) == 0
}

// ComputeDrift gathers the preset's expected guards and the adapter's
// actual guards, and returns the diff. Safe to call on unsupported
// adapters (returns DriftReport{Supported: false}).
func ComputeDrift(adapter agents.Adapter, preset model.PresetID) (DriftReport, error) {
	if !supportsEnforcement(adapter) {
		return DriftReport{Supported: false}, nil
	}
	expected := guardsForPreset(preset)
	installed, err := readInstalledGuards(adapter.SettingsPath())
	if err != nil {
		return DriftReport{}, err
	}
	return diffGuards(expected, installed), nil
}

// ComputeTrackingDrift compares the opt-in usage-tracking hooks
// ("qates track …") against what is actually installed in the
// adapter's settings file. Callers must only invoke this when
// state.UsageTracking is true: when tracking is disabled, installed
// track hooks are NOT drift — the uninstall path owns their removal,
// and flagging them would tell the user to "fix" something healthy.
func ComputeTrackingDrift(adapter agents.Adapter) (DriftReport, error) {
	if !supportsEnforcement(adapter) {
		return DriftReport{Supported: false}, nil
	}
	installed, err := readInstalledHooks(adapter.SettingsPath(), trackCommandPrefix)
	if err != nil {
		return DriftReport{}, err
	}
	return diffGuards(TrackingHooks(), installed), nil
}

// diffGuards is the pure-function core of ComputeDrift — extracted so
// tests can exercise the set-math without filesystem setup.
func diffGuards(expected, installed []Guard) DriftReport {
	rep := DriftReport{
		Supported: true,
		Expected:  expected,
		Installed: installed,
	}

	// We key on Command because it's the stable identity marker we
	// control: every QATES guard has a unique "qates guard <name>"
	// command. Matcher and description can drift in harmless ways
	// (e.g. we edit a description); Command is the contract.
	expectedByCmd := map[string]Guard{}
	for _, g := range expected {
		expectedByCmd[g.Command] = g
	}
	installedByCmd := map[string]Guard{}
	for _, g := range installed {
		installedByCmd[g.Command] = g
	}

	for _, g := range expected {
		if _, ok := installedByCmd[g.Command]; !ok {
			rep.Missing = append(rep.Missing, g)
		}
	}
	// Sort Extra by Command so the doctor output is deterministic —
	// readInstalledGuards iterates a map internally and can emit in
	// any order on different runs.
	for _, g := range installed {
		if _, ok := expectedByCmd[g.Command]; !ok {
			rep.Extra = append(rep.Extra, g)
		}
	}
	sort.SliceStable(rep.Extra, func(i, j int) bool {
		return rep.Extra[i].Command < rep.Extra[j].Command
	})
	sort.SliceStable(rep.Missing, func(i, j int) bool {
		return rep.Missing[i].Command < rep.Missing[j].Command
	})
	return rep
}

// readInstalledGuards pulls every QATES-authored guard out of the
// given settings file. Missing file is fine (empty slice, nil error)
// — that's the normal "fresh box" case.
func readInstalledGuards(path string) ([]Guard, error) {
	return readInstalledHooks(path, hookCommandPrefix)
}

// readInstalledHooks is the prefix-parameterized core shared by the
// guard ("qates guard") and tracking ("qates track") drift readers.
func readInstalledHooks(path, prefix string) ([]Guard, error) {
	doc, err := loadSettings(path)
	if err != nil {
		return nil, err
	}
	return extractHooksWithPrefix(doc, prefix), nil
}

// extractQATESGuards walks the hooks map and returns only entries
// whose command starts with hookCommandPrefix.
func extractQATESGuards(doc map[string]any) []Guard {
	return extractHooksWithPrefix(doc, hookCommandPrefix)
}

// extractHooksWithPrefix walks the hooks map and returns only entries
// whose command starts with the given prefix. Pure function of the
// parsed doc — no filesystem access — so tests can seed a doc in
// memory and assert on the extraction logic.
func extractHooksWithPrefix(doc map[string]any, prefix string) []Guard {
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok {
		return nil
	}
	// Collect keys first and sort so the output order is deterministic
	// (map iteration order is randomised).
	events := make([]string, 0, len(hooks))
	for ev := range hooks {
		events = append(events, ev)
	}
	sort.Strings(events)

	var out []Guard
	for _, ev := range events {
		arr := asArray(hooks[ev])
		for _, rawEntry := range arr {
			entry, ok := rawEntry.(map[string]any)
			if !ok {
				continue
			}
			matcher, _ := entry["matcher"].(string)
			inner := asArray(entry["hooks"])
			for _, rawHook := range inner {
				h, ok := rawHook.(map[string]any)
				if !ok {
					continue
				}
				cmd, _ := h["command"].(string)
				if !strings.HasPrefix(cmd, prefix) {
					continue
				}
				desc, _ := h["_qates_description"].(string)
				out = append(out, Guard{
					Event:       ev,
					Matcher:     matcher,
					Command:     cmd,
					Description: desc,
				})
			}
		}
	}
	return out
}
