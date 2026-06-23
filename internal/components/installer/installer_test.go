package installer

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/state"
)

// withFakeClaudeHome redirects HOME/USERPROFILE to a tmp dir so install
// writes to an isolated location. It also pre-creates .claude/ so the
// claude-code adapter's Detect() finds the expected layout.
func withFakeClaudeHome(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	// The claude-code adapter looks for ~/.claude to decide "installed".
	if err := os.MkdirAll(filepath.Join(tmp, ".claude"), 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}
	return tmp
}

// withFakeBinaryOnPath creates an empty executable named `name` in a temp
// dir and prepends that dir to PATH. Needed for adapters like Cursor whose
// Detect() calls exec.LookPath(name) — without a binary on PATH those
// adapters report "not installed" even when the config dir exists.
//
// On Windows the file is created with the .exe suffix so exec.LookPath
// (which respects PATHEXT) finds it by short name too.
func withFakeBinaryOnPath(t *testing.T, name string) {
	t.Helper()
	dir := t.TempDir()
	binName := name
	if runtime.GOOS == "windows" {
		binName = name + ".exe"
	}
	binPath := filepath.Join(dir, binName)
	if err := os.WriteFile(binPath, nil, 0o755); err != nil {
		t.Fatalf("write fake %s binary: %v", name, err)
	}
	oldPath := os.Getenv("PATH")
	sep := string(os.PathListSeparator)
	t.Setenv("PATH", dir+sep+oldPath)
}

// TestRun_FoundationPreset_ProducesCompleteState pins the contract of a
// successful install: state includes agent, preset, skills, AND workflows.
// This is the end that was broken in the TUI path before the installer
// extraction — ActiveWorkflows was nil.
func TestRun_FoundationPreset_ProducesCompleteState(t *testing.T) {
	home := withFakeClaudeHome(t)

	res, err := Run(Options{
		AgentID:        "claude-code",
		PresetID:       model.PresetFoundation,
		SkipMemoryGate: true, // Foundation gate is soft anyway; skip for test isolation
		Out:            io.Discard,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res == nil {
		t.Fatal("Run returned nil result without error")
	}
	if res.Adapter == nil {
		t.Error("Result.Adapter is nil")
	}
	if len(res.SkillIDs) == 0 {
		t.Error("Result.SkillIDs is empty — foundation should have skills")
	}

	// State on disk must reflect what Run produced.
	st, err := state.Read()
	if err != nil {
		t.Fatalf("state.Read after install: %v", err)
	}
	if len(st.InstalledAgents) != 1 || st.InstalledAgents[0] != "claude-code" {
		t.Errorf("state.InstalledAgents = %v, want [claude-code]", st.InstalledAgents)
	}
	if st.Preset != model.PresetFoundation {
		t.Errorf("state.Preset = %q, want foundation", st.Preset)
	}
	if len(st.ActiveSkills) == 0 {
		t.Error("state.ActiveSkills is empty")
	}
	// Foundation has 1 workflow (spec-to-test). This is the check that would
	// have caught the TUI regression: pre-fix, doInstall() never populated
	// ActiveWorkflows.
	if len(st.ActiveWorkflows) == 0 {
		t.Error("state.ActiveWorkflows is empty — TUI-parity regression")
	}

	// Persona must be injected into ~/.claude/CLAUDE.md.
	prompt := filepath.Join(home, ".claude", "CLAUDE.md")
	data, err := os.ReadFile(prompt)
	if err != nil {
		t.Fatalf("CLAUDE.md not written: %v", err)
	}
	if !bytes.Contains(data, []byte("<!-- qates:system-prompt -->")) {
		t.Error("CLAUDE.md does not contain QATES system prompt markers")
	}
}

// TestRun_IsIdempotent: calling Run twice with the same inputs should land
// the system in the same state (no duplicate prompts, no error).
func TestRun_IsIdempotent(t *testing.T) {
	withFakeClaudeHome(t)

	for i := 0; i < 2; i++ {
		if _, err := Run(Options{
			AgentID:        "claude-code",
			PresetID:       model.PresetFoundation,
			SkipMemoryGate: true,
			Out:            io.Discard,
		}); err != nil {
			t.Fatalf("Run #%d: %v", i+1, err)
		}
	}

	// After two installs, there should still be exactly one QATES section.
	home, _ := os.UserHomeDir()
	data, err := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md"))
	if err != nil {
		t.Fatalf("read CLAUDE.md: %v", err)
	}
	got := bytes.Count(data, []byte("<!-- qates:system-prompt -->"))
	if got != 1 {
		t.Errorf("found %d QATES sections after 2 installs, want 1", got)
	}
}

// TestRun_UnknownAgent_ReturnsError — defensive: garbage agent ID must be
// rejected with a clear message before any side effects occur.
func TestRun_UnknownAgent_ReturnsError(t *testing.T) {
	withFakeClaudeHome(t)

	_, err := Run(Options{
		AgentID:        "totally-fake-agent",
		PresetID:       model.PresetFoundation,
		SkipMemoryGate: true,
		Out:            io.Discard,
	})
	if err == nil {
		t.Fatal("Run with unknown agent: err = nil, want non-nil")
	}
}

// TestRun_MultipleAgents_AccumulatesState pins the contract that installing
// a second agent must NOT wipe the first from state.InstalledAgents. The
// previous implementation set InstalledAgents to a singleton slice every
// time, so a user who installed claude-code then cursor ended up with only
// cursor in state.json — leaving the first install orphaned and confusing
// `qates doctor` output.
//
// The accumulation must also be deduplicated: reinstalling the same agent
// twice should still yield one entry, not two.
func TestRun_MultipleAgents_AccumulatesState(t *testing.T) {
	home := withFakeClaudeHome(t)
	// The cursor adapter needs both ~/.cursor config dir AND a cursor binary
	// on PATH (exec.LookPath) to report "detected".
	if err := os.MkdirAll(filepath.Join(home, ".cursor"), 0o755); err != nil {
		t.Fatalf("mkdir .cursor: %v", err)
	}
	withFakeBinaryOnPath(t, "cursor")

	// Install #1: claude-code.
	if _, err := Run(Options{
		AgentID:        "claude-code",
		PresetID:       model.PresetFoundation,
		SkipMemoryGate: true,
		Out:            io.Discard,
	}); err != nil {
		t.Fatalf("Run claude-code: %v", err)
	}

	// Install #2: cursor. Must keep claude-code in the state.
	if _, err := Run(Options{
		AgentID:        "cursor",
		PresetID:       model.PresetFoundation,
		SkipMemoryGate: true,
		Out:            io.Discard,
	}); err != nil {
		t.Fatalf("Run cursor: %v", err)
	}

	st, err := state.Read()
	if err != nil {
		t.Fatalf("state.Read: %v", err)
	}
	got := map[model.AgentID]bool{}
	for _, id := range st.InstalledAgents {
		got[id] = true
	}
	if !got["claude-code"] {
		t.Error("state.InstalledAgents missing claude-code after second install")
	}
	if !got["cursor"] {
		t.Error("state.InstalledAgents missing cursor after second install")
	}

	// Install #3: claude-code again. Must not duplicate.
	if _, err := Run(Options{
		AgentID:        "claude-code",
		PresetID:       model.PresetFoundation,
		SkipMemoryGate: true,
		Out:            io.Discard,
	}); err != nil {
		t.Fatalf("Run claude-code (re-install): %v", err)
	}
	st, _ = state.Read()
	count := 0
	for _, id := range st.InstalledAgents {
		if id == "claude-code" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("claude-code appears %d times, want 1 (reinstall must dedupe)", count)
	}
}

// TestRun_UnknownPreset_ReturnsError pins the contract that only the three
// supported presets (foundation, acceleration, optimization) are accepted.
// Previously `custom` silently resolved to AllSkills() because presets.go
// had a PresetCustom branch that was never implemented — users could pass
// --preset custom and get an Optimization-shaped install mislabelled as
// "custom", which is worse than rejecting it outright.
func TestRun_UnknownPreset_ReturnsError(t *testing.T) {
	withFakeClaudeHome(t)

	cases := []struct {
		name   string
		preset model.PresetID
	}{
		{"the removed custom preset", "custom"},
		{"arbitrary typo", "acceeleration"},
		{"empty preset", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Run(Options{
				AgentID:        "claude-code",
				PresetID:       tc.preset,
				SkipMemoryGate: true,
				Out:            io.Discard,
			})
			if err == nil {
				t.Fatalf("Run with preset %q: err = nil, want non-nil", tc.preset)
			}
		})
	}
}

// TestRun_EmitsProgress verifies the narrative seen by CLI/TUI. If this
// breaks, the TUI's "installing..." screen will show an empty log.
func TestRun_EmitsProgress(t *testing.T) {
	withFakeClaudeHome(t)

	var buf bytes.Buffer
	if _, err := Run(Options{
		AgentID:        "claude-code",
		PresetID:       model.PresetFoundation,
		SkipMemoryGate: true,
		Out:            &buf,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	out := buf.String()
	mustContain := []string{
		"QATES install",
		"Agent:   Claude Code",
		"Preset:  foundation",
		"Profile: standard preset",
		"Skills: 9 injected",
		"Workflows injected",
		"QA agents injected into system prompt",
		"Memory:",
	}
	for _, phrase := range mustContain {
		if !bytes.Contains([]byte(out), []byte(phrase)) {
			t.Errorf("install output missing required phrase %q\nfull output:\n%s", phrase, out)
		}
	}
}

// TestRun_WritesSubagentFilesForClaudeCode is the regression test for
// the screenshot-evidence bug confirmed 2026-04-27: install completed
// successfully, doctor showed 9/10, and yet the host could not invoke
// any qa-* sub-agent because ~/.claude/agents/ was empty. The previous
// install pipeline never wrote those files. This test pins that after
// Run() against the claude-code adapter, every QA agent the preset
// includes has a corresponding ~/.claude/agents/qa-<id>.md on disk
// with valid frontmatter and the embedded system prompt body.
func TestRun_WritesSubagentFilesForClaudeCode(t *testing.T) {
	home := withFakeClaudeHome(t)

	if _, err := Run(Options{
		AgentID:        "claude-code",
		PresetID:       model.PresetOptimization,
		SkipMemoryGate: true,
		Out:            io.Discard,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	expected := []string{
		"qa-analyst.md", "qa-test-designer.md", "qa-automator.md",
		"qa-reviewer.md", "qa-ops.md",
	}
	agentsDir := filepath.Join(home, ".claude", "agents")
	for _, name := range expected {
		path := filepath.Join(agentsDir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("agent file %q missing: %v", name, err)
			continue
		}
		// Sanity: every file must be a valid frontmatter+body. Without
		// the frontmatter the host harness ignores the file silently.
		if !bytes.HasPrefix(data, []byte("---\n")) {
			t.Errorf("agent file %q missing frontmatter open", name)
		}
	}
}

// TestRun_SkillsAndWorkflowsCoexistOnDisk pins the on-disk invariant that
// matters operationally: after a successful Run, BOTH skills and workflows
// have their SKILL.md present under qates/. The bug this guards against:
// skills.Inject does an atomic swap of the entire qates/ directory
// (replacing whatever was there), and workflows.Inject writes into qates/
// without any swap of its own. If a future refactor reverses the call
// order in Run() — workflows first, then skills — the workflows would be
// silently wiped by the skills swap and the user would see "1 workflow
// injected" in stdout while the file is gone from disk.
//
// state.ActiveWorkflows already pins that the *state* lists workflows,
// but the state is computed from the registry, not from disk. This test
// closes the gap: registry says it should be there AND disk confirms it
// is there.
func TestRun_SkillsAndWorkflowsCoexistOnDisk(t *testing.T) {
	home := withFakeClaudeHome(t)

	res, err := Run(Options{
		AgentID:        "claude-code",
		PresetID:       model.PresetFoundation,
		SkipMemoryGate: true,
		Out:            io.Discard,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.SkillIDs) == 0 {
		t.Fatal("setup: no skills returned, cannot validate coexistence")
	}
	if len(res.WorkflowIDs) == 0 {
		t.Fatal("setup: no workflows returned, cannot validate coexistence")
	}

	qatesDir := filepath.Join(home, ".claude", "skills", "qates")

	// Every skill the result advertised must have a SKILL.md on disk.
	for _, skillID := range res.SkillIDs {
		path := filepath.Join(qatesDir, string(skillID), "SKILL.md")
		if _, err := os.Stat(path); err != nil {
			t.Errorf("skill %q reported by Run but missing on disk at %q: %v",
				skillID, path, err)
		}
	}

	// Every workflow the result advertised must ALSO have a SKILL.md on
	// disk. This is the half that would silently disappear if someone
	// inverted the injection order.
	for _, workflowID := range res.WorkflowIDs {
		path := filepath.Join(qatesDir, string(workflowID), "SKILL.md")
		if _, err := os.Stat(path); err != nil {
			t.Errorf("workflow %q reported by Run but missing on disk at %q: %v",
				workflowID, path, err)
		}
	}
}

// TestRun_PersistsDetectedFrameworksInState pins the regression for the
// state.json bug where DetectedFrameworks was always null even when the
// project clearly used a known test framework. doctor recomputed the
// frameworks fresh at every invocation but the persisted state was stuck
// at null, breaking any downstream consumer that reads state (qates sync
// drift detection, future "qates report" KPI tooling, the chip 3 project
// discovery). The fix calls frameworks.Detect on the install CWD and
// stores the result; this test pins it.
func TestRun_PersistsDetectedFrameworksInState(t *testing.T) {
	home := withFakeClaudeHome(t)

	// Run install from a CWD that contains a multi-line package.json with
	// @playwright/test â€” the detector's string-based parser only recognises
	// quoted dep names on their own line. (The minified-JSON corner case is
	// a separate latent bug noted 2026-04-27, out of scope for this test.)
	project := t.TempDir()
	pkgJSON := "{\n  \"devDependencies\": {\n    \"@playwright/test\": \"^1.50.0\"\n  }\n}\n"
	if err := os.WriteFile(filepath.Join(project, "package.json"), []byte(pkgJSON), 0o644); err != nil {
		t.Fatalf("write package.json: %v", err)
	}
	prevWd, _ := os.Getwd()
	if err := os.Chdir(project); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(prevWd) })

	if _, err := Run(Options{
		AgentID:        "claude-code",
		PresetID:       model.PresetFoundation,
		SkipMemoryGate: true,
		Out:            io.Discard,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	st, err := state.Read()
	if err != nil {
		t.Fatalf("state.Read: %v", err)
	}
	if len(st.DetectedFrameworks) == 0 {
		t.Fatal("state.DetectedFrameworks is empty â€” install did not persist framework detection")
	}
	var hasPW bool
	for _, fw := range st.DetectedFrameworks {
		if fw == model.FrameworkPlaywright {
			hasPW = true
			break
		}
	}
	if !hasPW {
		t.Errorf("DetectedFrameworks missing Playwright. Got: %v", st.DetectedFrameworks)
	}

	_ = home // keep the linter quiet; home is used implicitly by withFakeClaudeHome
}

func TestRun_ProfilePrunesIrrelevantSkillsAndPersistsProfile(t *testing.T) {
	withFakeClaudeHome(t)
	profile := &model.ProjectProfile{
		Frameworks:          []model.FrameworkID{model.FrameworkPlaywright, model.FrameworkPostman},
		Trackers:            []model.TrackerID{model.TrackerJira},
		Concerns:            []model.ConcernID{model.ConcernSecurity},
		FrameworksSpecified: true,
		TrackersSpecified:   true,
		ConcernsSpecified:   true,
	}

	res, err := Run(Options{
		AgentID:        "claude-code",
		PresetID:       model.PresetOptimization,
		Profile:        profile,
		SkipMemoryGate: true,
		Out:            io.Discard,
	})
	if err != nil {
		t.Fatalf("Run with profile: %v", err)
	}
	if containsSkill(res.SkillIDs, model.SkillADOWorkitemReader) {
		t.Fatal("profile install kept ADO reader even though tracker=jira")
	}
	if containsSkill(res.SkillIDs, model.SkillAppiumScaffold) {
		t.Fatal("profile install kept Appium even though framework=playwright,postman")
	}
	if !containsSkill(res.SkillIDs, model.SkillJiraTicketReader) {
		t.Fatal("profile install pruned Jira despite tracker=jira")
	}
	if len(res.PrunedSkillIDs) == 0 {
		t.Fatal("PrunedSkillIDs is empty, want profile pruning to be visible")
	}

	st, err := state.Read()
	if err != nil {
		t.Fatalf("state.Read: %v", err)
	}
	if st.Profile == nil {
		t.Fatal("state.Profile = nil, want persisted profile")
	}
	if containsSkill(st.ActiveSkills, model.SkillADOWorkitemReader) {
		t.Fatal("state.ActiveSkills kept ADO reader even though profile pruned it")
	}
}

func containsSkill(ids []model.SkillID, want model.SkillID) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}
