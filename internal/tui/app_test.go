package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/components/installer"
	"github.com/FacundoPasqua/qates/internal/model"

	tea "github.com/charmbracelet/bubbletea"
)

// Baseline TUI tests. These anchor the BEHAVIOUR WE HAVE TODAY so the
// upcoming Sprint A changes (state refactor + memory screen) show up as
// intentional diffs in this file. No teatest dependency — exercising
// Update/View directly covers the state machine at negligible cost.

// TestNew_BuildsRegistryBackedModel checks that New() wires the
// adapter/qaagent registries correctly. The counts (4 agents, 3 presets)
// are mechanical invariants — if either changes, the TUI's preset table
// and the README must change together.
func TestNew_BuildsRegistryBackedModel(t *testing.T) {
	m := New()

	if m.step != stepAgent {
		t.Errorf("initial step = %d, want stepAgent (%d)", m.step, stepAgent)
	}
	// The initial cursor preselects the most sensible default agent (first
	// detected Tier 1, else first detected, else 0). The exact index depends
	// on what's installed on the machine running the test, so assert against
	// the rule rather than a literal — the rule itself is pinned by
	// TestDefaultAgentCursor with synthetic data.
	if want := defaultAgentCursor(m.agents); m.cursor != want {
		t.Errorf("initial cursor = %d, want %d (defaultAgentCursor)", m.cursor, want)
	}

	if got := len(m.agents); got != 4 {
		t.Errorf("agents = %d, want 4 (claude, cursor, windsurf, gemini)", got)
	}
	if got := len(m.presets); got != 3 {
		t.Errorf("presets = %d, want 3 (foundation, acceleration, optimization)", got)
	}

	// Every agent item must carry a non-empty name — Render() fans out
	// styles.Normal.Render(a.name) and an empty string would ship a
	// blank row to the user.
	for i, a := range m.agents {
		if a.name == "" {
			t.Errorf("agents[%d].name is empty (id=%q)", i, a.id)
		}
	}

	// Preset skill counts must match the registry. This is the TUI-
	// side mirror of the README sync test in internal/docsync.
	for _, p := range m.presets {
		if p.skills <= 0 {
			t.Errorf("preset %q has skills=%d, want > 0", p.id, p.skills)
		}
	}
}

// TestDefaultAgentCursor pins the agent-picker preselection rule: first
// detected Tier 1 agent wins (in list order), else the first detected
// agent of any tier, else index 0. The list is never reordered — only the
// starting cursor moves. Detection is synchronous (agents.Registry.Detect
// runs inside New() before the model exists), so there is no async
// "results arrive after the user moved the cursor" case to guard against:
// the user cannot have touched the cursor before New() returns.
func TestDefaultAgentCursor(t *testing.T) {
	t1d := func(name string) agentItem { return agentItem{name: name, tier: model.Tier1, detected: true} }
	t1 := func(name string) agentItem { return agentItem{name: name, tier: model.Tier1} }
	t2d := func(name string) agentItem { return agentItem{name: name, tier: model.Tier2, detected: true} }
	t2 := func(name string) agentItem { return agentItem{name: name, tier: model.Tier2} }

	tests := []struct {
		name  string
		items []agentItem
		want  int
	}{
		{
			name:  "tier-1 detected wins over earlier tier-2 detected",
			items: []agentItem{t2d("cursor"), t2("windsurf"), t1d("claude-code"), t1("gemini")},
			want:  2,
		},
		{
			name:  "first of multiple detected tier-1 agents wins",
			items: []agentItem{t2("cursor"), t1d("claude-code"), t1d("gemini")},
			want:  1,
		},
		{
			name:  "only tier-2 detected falls back to it",
			items: []agentItem{t1("claude-code"), t2d("windsurf"), t2d("cursor")},
			want:  1,
		},
		{
			name:  "no detection keeps index 0",
			items: []agentItem{t1("claude-code"), t2("cursor"), t2("windsurf")},
			want:  0,
		},
		{
			name:  "empty list keeps index 0",
			items: nil,
			want:  0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := defaultAgentCursor(tc.items); got != tc.want {
				t.Errorf("defaultAgentCursor() = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestUpdate_Navigation covers cursor movement with all four keybindings
// (up/down arrows + vim k/j) and the boundary clamping.
func TestUpdate_Navigation(t *testing.T) {
	// Each case builds a fresh model via New() — we rely on the real
	// agent/preset counts so the boundary tests reflect reality.
	type args struct {
		step     step
		startPos int
		msg      tea.KeyMsg
	}
	down := tea.KeyMsg{Type: tea.KeyDown}
	up := tea.KeyMsg{Type: tea.KeyUp}
	j := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}
	k := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}}

	tests := []struct {
		name    string
		in      args
		wantPos int
	}{
		{"down moves cursor on agent step", args{stepAgent, 0, down}, 1},
		{"j moves cursor down (vim binding)", args{stepAgent, 0, j}, 1},
		{"down clamps at last agent", args{stepAgent, 3, down}, 3},
		{"up moves cursor on preset step", args{stepPreset, 2, up}, 1},
		{"k moves cursor up (vim binding)", args{stepPreset, 2, k}, 1},
		{"up clamps at 0", args{stepAgent, 0, up}, 0},
		// On stepFramework the cursor shouldn't move — it's a read-only
		// screen. Asserting here catches an accidental fallthrough in a
		// future refactor of the Update switch.
		{"down is ignored on framework step", args{stepFramework, 0, down}, 0},
		{"down moves cursor on profile step", args{stepProfile, 0, down}, 1},
		{"up is ignored on summary step", args{stepSummary, 0, up}, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := New()
			m.step = tc.in.step
			m.cursor = tc.in.startPos
			if m.step == stepProfile {
				m.profile = defaultProfileOptions(nil)
			}

			updated, _ := m.Update(tc.in.msg)
			got := updated.(Model).cursor

			if got != tc.wantPos {
				t.Errorf("cursor = %d, want %d", got, tc.wantPos)
			}
		})
	}
}

// TestUpdate_ScreenTransitions walks the wizard from stepAgent through
// stepSummary using enter. We deliberately STOP before stepInstalling
// because that step fires doInstall which would execute installer.Run
// against the real filesystem. The install path is covered separately
// by the installer package's own tests; here we just prove the state
// machine reaches the pre-install screen correctly.
//
// The walk now includes stepMemory (inserted between stepPreset and
// stepFramework). Tests that construct a Model by hand must set
// memGateOK=true for the transition out of stepMemory to work — the
// gate screen blocks enter when the real memory.Detect returned
// BackendNone for a gating preset. See TestUpdate_MemoryGateBlocksEnter.
func TestUpdate_ScreenTransitions(t *testing.T) {
	m := New()
	enter := tea.KeyMsg{Type: tea.KeyEnter}

	// stepAgent → stepPreset: select the first agent.
	updated, _ := m.Update(enter)
	m = updated.(Model)
	if m.step != stepPreset {
		t.Fatalf("after 1 enter, step = %d, want stepPreset (%d)", m.step, stepPreset)
	}
	if m.cursor != 0 {
		t.Errorf("cursor after transition to stepPreset = %d, want 0", m.cursor)
	}

	// Force cursor onto Foundation so the memory gate passes regardless
	// of the runtime environment — Foundation never gates on memory.
	m.cursor = presetIndex(t, m, model.PresetFoundation)

	// stepPreset → stepMemory.
	updated, _ = m.Update(enter)
	m = updated.(Model)
	if m.step != stepMemory {
		t.Fatalf("after 2 enters, step = %d, want stepMemory (%d)", m.step, stepMemory)
	}
	if !m.memGateOK {
		t.Fatalf("Foundation preset should never fail the memory gate, got memGateOK=false (msg=%q)", m.memGateMsg)
	}

	// stepMemory → stepFramework.
	updated, _ = m.Update(enter)
	m = updated.(Model)
	if m.step != stepFramework {
		t.Fatalf("after 3 enters, step = %d, want stepFramework (%d)", m.step, stepFramework)
	}

	// stepFramework → stepProfile.
	updated, _ = m.Update(enter)
	m = updated.(Model)
	if m.step != stepProfile {
		t.Fatalf("after 4 enters, step = %d, want stepProfile (%d)", m.step, stepProfile)
	}
	if len(m.profile) == 0 {
		t.Fatal("profile options were not initialized")
	}

	// stepProfile → stepSummary.
	updated, _ = m.Update(enter)
	m = updated.(Model)
	if m.step != stepSummary {
		t.Fatalf("after 5 enters, step = %d, want stepSummary (%d)", m.step, stepSummary)
	}

	// stepSummary → stepInstalling fires doInstall. We assert the step
	// flips and a Cmd is returned, without invoking the Cmd.
	updated, cmd := m.Update(enter)
	m = updated.(Model)
	if m.step != stepInstalling {
		t.Errorf("after final enter, step = %d, want stepInstalling", m.step)
	}
	if cmd == nil {
		t.Error("expected a Cmd returned with stepInstalling transition, got nil")
	}
}

// TestUpdate_MemoryGateBlocksEnter pins the contract that stepMemory
// refuses to advance when the gate failed. Without this, a user with no
// memory backend could walk past the warning screen by mashing enter —
// exactly the bug the TUI/CLI parity work is meant to fix.
func TestUpdate_MemoryGateBlocksEnter(t *testing.T) {
	m := New()
	m.step = stepMemory
	m.memGateOK = false
	m.memGateMsg = "preset 'acceleration' requires a working memory backend"

	enter := tea.KeyMsg{Type: tea.KeyEnter}
	updated, _ := m.Update(enter)
	got := updated.(Model)

	if got.step != stepMemory {
		t.Errorf("enter on failed memory gate advanced to step %d, want stepMemory (%d)", got.step, stepMemory)
	}
}

// TestUpdate_MemoryGateBackKey pins "b" as the escape hatch: when the
// user is stuck on a failing gate, pressing b returns them to the preset
// picker with the cursor positioned on whatever preset they had picked,
// so they can downgrade to Foundation without losing context.
func TestUpdate_MemoryGateBackKey(t *testing.T) {
	m := New()
	m.step = stepMemory
	m.memGateOK = false
	m.selectedPreset = presetIndex(t, m, model.PresetAcceleration)

	b := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}}
	updated, _ := m.Update(b)
	got := updated.(Model)

	if got.step != stepPreset {
		t.Errorf("b on memory step went to %d, want stepPreset (%d)", got.step, stepPreset)
	}
	if got.cursor != m.selectedPreset {
		t.Errorf("cursor = %d, want %d (restored to previously selected preset)", got.cursor, m.selectedPreset)
	}

	// "b" must be scoped to stepMemory — on any other step it's free
	// for future features (e.g. a custom-skills text entry). Assert
	// that the binding is inert on stepPreset.
	m2 := New()
	m2.step = stepPreset
	m2.cursor = 1
	updated2, _ := m2.Update(b)
	got2 := updated2.(Model)
	if got2.step != stepPreset || got2.cursor != 1 {
		t.Errorf("b on stepPreset mutated state: step=%d cursor=%d; want no-op (1/1)", got2.step, got2.cursor)
	}
}

// TestUpdate_QuitKeys covers q and ctrl+c. Both must return a tea.Quit
// command regardless of which step we're on — the user must always be
// able to bail out.
func TestUpdate_QuitKeys(t *testing.T) {
	keys := []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune{'q'}},
		{Type: tea.KeyCtrlC},
	}
	for _, key := range keys {
		t.Run(key.String(), func(t *testing.T) {
			for _, s := range []step{stepAgent, stepPreset, stepMemory, stepFramework, stepProfile, stepSummary, stepDone} {
				m := New()
				m.step = s
				_, cmd := m.Update(key)
				if cmd == nil {
					t.Errorf("step %d: %s returned nil cmd, want tea.Quit", s, key.String())
				}
			}
		})
	}
}

// TestView_RendersEachStepWithoutPanic is the cheapest safety net we can
// write for the View function. Any step whose View tries to deref a
// selection the user hasn't made (nil map, out-of-range index) will
// panic here. It has caught one such regression already in other Bubble
// Tea projects and it pays for itself immediately.
func TestView_RendersEachStepWithoutPanic(t *testing.T) {
	cases := []struct {
		name     string
		step     step
		wantKeys []string // substrings the rendered output must contain
	}{
		// Selection-free screens first. The agent screen renders the
		// ASCII logo (art, not the literal "QATES" string) so we assert
		// on the tagline + title copy instead.
		{"agent picker shows title", stepAgent, []string{"QA Agentic Testing Ecosystem", "AI agent"}},
		{"preset picker shows navigation help", stepPreset, []string{"↑/↓", "enter"}},
		{"framework screen shows detection cue", stepFramework, []string{"framework"}},
		{"profile screen shows tools", stepProfile, []string{"profile", "Playwright"}},
		// Screens that read selections — we set selectedAgent/Preset
		// explicitly so View can't index out of bounds.
		{"memory screen names the backend", stepMemory, []string{"memory", "backend"}},
		{"summary shows chosen agent", stepSummary, []string{"Agent", "Preset"}},
		{"installing shows progress copy", stepInstalling, []string{"Installing"}},
		{"done shows completion copy", stepDone, []string{"complete"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := New()
			m.step = tc.step
			// Pre-populate selections so Summary/Done screens don't
			// crash reading m.agents[m.selectedAgent] etc.
			m.selectedAgent = 0
			m.selectedPreset = 0
			m.profile = defaultProfileOptions(nil)

			var out string
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("View() panicked on step %d: %v", tc.step, r)
					}
				}()
				out = m.View()
			}()

			// Case-insensitive substring check — lipgloss may add ANSI
			// escape sequences around the text but the raw runes still
			// appear.
			lower := strings.ToLower(out)
			for _, want := range tc.wantKeys {
				if !strings.Contains(lower, strings.ToLower(want)) {
					t.Errorf("step %d View() missing %q.\nGot:\n%s", tc.step, want, out)
				}
			}
		})
	}
}

// TestInstallOptions_RespectsMemoryGate pins the post-A1b invariant: the
// TUI no longer hardcodes SkipMemoryGate=true. The stepMemory screen
// shows the gate result before installOptions is ever read, and then
// installer.Run re-validates for defense in depth. If this assertion
// ever flips back to true, a future "hotfix" has reintroduced the
// original P0 divergence where TUI installs bypass the memory gate
// while CLI installs honour it.
//
// The prior form of this test (TestInstallOptions_SkipMemoryGateHardcoded)
// asserted the opposite — true — precisely because the plan was to
// fail on purpose once A1b shipped. That worked: this is the diff.
func TestInstallOptions_RespectsMemoryGate(t *testing.T) {
	m := New()

	// IMPORTANT: agents come from a map-backed registry whose iteration
	// order is randomised per process — we can't assume m.agents[0] is
	// claude-code. Resolve indices by ID so the test is robust across
	// `go test` and `go test -cover` runs (which exposed this exact
	// flakiness when the assertion was index-based).
	m.selectedAgent = agentIndex(t, m, model.AgentClaudeCode)
	m.selectedPreset = presetIndex(t, m, model.PresetFoundation)

	opts := m.installOptions()

	if opts.SkipMemoryGate {
		t.Fatal("SkipMemoryGate = true — TUI install would bypass the memory gate, " +
			"diverging from `qates install --agent ... --preset ...` on the CLI. " +
			"This is the exact P0 the stepMemory screen was added to close: " +
			"if you need to re-add a skip option, wire it to an explicit user " +
			"choice in the TUI, not a hardcoded default.")
	}

	// The rest of the options must be faithful to the selection — if
	// AgentID or PresetID ever ends up as the empty string, installer.Run
	// would silently use defaults and the user gets a mystery install.
	if opts.AgentID != model.AgentClaudeCode {
		t.Errorf("AgentID = %q, want %q", opts.AgentID, model.AgentClaudeCode)
	}
	if opts.PresetID != model.PresetFoundation {
		t.Errorf("PresetID = %q, want %q", opts.PresetID, model.PresetFoundation)
	}
	if opts.Out == nil {
		t.Error("Out is nil — installer.Run would panic writing progress")
	}
}

func TestProfileToggleFeedsInstallOptions(t *testing.T) {
	m := New()
	m.selectedAgent = agentIndex(t, m, model.AgentClaudeCode)
	m.selectedPreset = presetIndex(t, m, model.PresetOptimization)
	m.profile = defaultProfileOptions([]model.FrameworkID{model.FrameworkPlaywright})

	// Toggle Jira on.
	for i := range m.profile {
		if m.profile[i].kind == "tracker" && m.profile[i].value == string(model.TrackerJira) {
			m.profile[i].selected = true
		}
	}

	opts := m.installOptions()
	if opts.Profile == nil {
		t.Fatal("installOptions Profile = nil")
	}
	if !opts.Profile.FrameworksSpecified || !opts.Profile.TrackersSpecified {
		t.Fatalf("profile axes not marked specified: %+v", opts.Profile)
	}
	if !profileHasFramework(*opts.Profile, model.FrameworkPlaywright) {
		t.Fatalf("profile missing detected Playwright: %+v", opts.Profile)
	}
	if !profileHasTracker(*opts.Profile, model.TrackerJira) {
		t.Fatalf("profile missing selected Jira: %+v", opts.Profile)
	}
}

// TestUpdate_InstallDoneCarriesResult pins the new contract that the
// installDoneMsg transports the installer.Result into the model so the
// final screen can echo what installer.Run actually reported instead of
// re-deriving counts. The success panel must surface the skill/workflow
// counts and every non-empty status line.
func TestUpdate_InstallDoneCarriesResult(t *testing.T) {
	res := &installer.Result{
		SkillIDs:              []model.SkillID{"a", "b", "c"},
		WorkflowIDs:           []model.WorkflowID{"wf-1", "wf-2"},
		PrunedSkillIDs:        []model.SkillID{"z"},
		MemoryStatusLine:      "memory: engram MCP (semantic search enabled)",
		EnforcementStatusLine: "enforcement: PreToolUse guard installed",
		UsageStatusLine:       "usage tracking: disabled",
	}

	m := New()
	m.step = stepInstalling
	updated, _ := m.Update(installDoneMsg{result: res})
	m = updated.(Model)

	if m.step != stepDone {
		t.Fatalf("step = %d, want stepDone (%d)", m.step, stepDone)
	}
	if m.result != res {
		t.Fatal("installer.Result was not stored on the model")
	}

	out := m.View()
	for _, want := range []string{
		"3 skills injected (1 pruned)",
		"2 workflows injected",
		res.MemoryStatusLine,
		res.EnforcementStatusLine,
		res.UsageStatusLine,
		"Next steps",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("done screen missing %q.\nGot:\n%s", want, out)
		}
	}
}

// TestViewDone_ErrorPanelNamesFailure: failures must render the styled
// error panel with the error text and the pipeline stage that was active,
// never a stack trace or a bare string.
func TestViewDone_ErrorPanelNamesFailure(t *testing.T) {
	m := New()
	m.step = stepDone
	m.err = errors.New("agent \"cursor\" not found on system — install it first")
	m.installStep = 1

	out := m.View()
	for _, want := range []string{
		"Installation failed",
		"failed during: " + installPipeline[1],
		"not found on system",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("error screen missing %q.\nGot:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Next steps") {
		t.Error("error screen must not show the success-path next steps block")
	}
}

// agentIndex returns the position of the agent with the given ID inside
// the model's agents slice, or fails the test if it's not present. The
// helper exists because registry iteration order is non-deterministic.
func agentIndex(t *testing.T, m Model, id model.AgentID) int {
	t.Helper()
	for i, a := range m.agents {
		if a.id == id {
			return i
		}
	}
	t.Fatalf("agent %q not found in model.agents", id)
	return -1
}

// presetIndex is the preset analogue of agentIndex. Presets are added
// in a fixed slice order today, but resolving by ID keeps this test
// robust if that ever flips.
func presetIndex(t *testing.T, m Model, id model.PresetID) int {
	t.Helper()
	for i, p := range m.presets {
		if p.id == id {
			return i
		}
	}
	t.Fatalf("preset %q not found in model.presets", id)
	return -1
}

func profileHasFramework(p model.ProjectProfile, want model.FrameworkID) bool {
	for _, id := range p.Frameworks {
		if id == want {
			return true
		}
	}
	return false
}

func profileHasTracker(p model.ProjectProfile, want model.TrackerID) bool {
	for _, id := range p.Trackers {
		if id == want {
			return true
		}
	}
	return false
}
