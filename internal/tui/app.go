package tui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/components/frameworks"
	"github.com/FacundoPasqua/qates/internal/components/installer"
	"github.com/FacundoPasqua/qates/internal/components/memory"
	"github.com/FacundoPasqua/qates/internal/components/profile"
	"github.com/FacundoPasqua/qates/internal/components/skills"
	"github.com/FacundoPasqua/qates/internal/model"
	"github.com/FacundoPasqua/qates/internal/qaagents"
	"github.com/FacundoPasqua/qates/internal/tui/styles"

	tea "github.com/charmbracelet/bubbletea"
)

// step tracks which screen we're on.
type step int

const (
	stepAgent      step = iota // Step 1: pick AI agent
	stepPreset                 // Step 2: pick preset
	stepMemory                 // Step 3: memory backend preview + gate check
	stepFramework              // Step 4: detected frameworks (auto)
	stepProfile                // Step 5: confirm/edit project profile
	stepSummary                // Step 6: confirm & install
	stepInstalling             // Installing...
	stepDone                   // Done
)

// agentItem holds display info for each agent option.
type agentItem struct {
	id       model.AgentID
	name     string
	tier     model.Tier
	detected bool
}

// presetItem holds display info for each preset option.
type presetItem struct {
	id          model.PresetID
	name        string
	description string
	agents      int
	skills      int
	workflows   int
}

type profileOption struct {
	label    string
	kind     string
	value    string
	selected bool
	detected bool
}

// installDoneMsg signals that installation finished. result carries the
// installer.Result so the final screen can echo exactly what was installed
// (skills, workflows, memory/enforcement/usage status lines) without
// re-deriving anything; nil on failure.
type installDoneMsg struct {
	result *installer.Result
	err    error
}

// installTickMsg drives the spinner animation on the installing screen.
type installTickMsg time.Time

// installTick schedules the next spinner frame.
func installTick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg {
		return installTickMsg(t)
	})
}

// spinnerFrames is a tiny braille spinner — enough to show liveness on the
// installing screen without pulling in the bubbles dependency.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// installPipeline lists the stages installer.Run performs, in order. The
// installing screen renders them as a step list. installer.Run is a single
// atomic call (no progress callbacks — that contract must not change), so
// the active step advances on a timer purely as a visual cue and parks on
// the last step until installDoneMsg arrives.
var installPipeline = []string{
	"Injecting skills",
	"Injecting workflows",
	"Wiring QA sub-agents",
	"Applying memory configuration",
}

// Model is the main Bubble Tea model for the install TUI.
type Model struct {
	step   step
	cursor int
	width  int
	height int

	// Data
	agents     []agentItem
	presets    []presetItem
	frameworks []model.FrameworkID
	profile    []profileOption

	// Selections
	selectedAgent  int
	selectedPreset int

	// Memory gate state (populated when entering stepMemory). memGateOK mirrors
	// memory.Gate(preset, memStatus) so Update can branch without re-running
	// detection on every keystroke; memGateMsg is the recovery copy shown when
	// the gate fails.
	memStatus  memory.Status
	memGateOK  bool
	memGateMsg string

	// Registries
	agentRegistry *agents.Registry
	qaRegistry    *qaagents.Registry

	// Installing-screen animation state: spinnerFrame indexes
	// spinnerFrames, installStep is the visually-active pipeline stage.
	spinnerFrame int
	installStep  int

	// Result
	result *installer.Result
	err    error
}

// New creates a new TUI model with real registry data.
func New() Model {
	agentReg := agents.NewRegistry()
	qaReg := qaagents.NewRegistry()

	// Build agent items from registry
	allAdapters := agentReg.All()
	detectedMap := make(map[model.AgentID]bool)
	for _, a := range agentReg.Detect() {
		detectedMap[a.Agent()] = true
	}

	agentItems := make([]agentItem, 0, len(allAdapters))
	for _, a := range allAdapters {
		agentItems = append(agentItems, agentItem{
			id:       a.Agent(),
			name:     a.Name(),
			tier:     a.Tier(),
			detected: detectedMap[a.Agent()],
		})
	}

	// Build preset items from registry
	presetIDs := []model.PresetID{
		model.PresetFoundation,
		model.PresetAcceleration,
		model.PresetOptimization,
	}
	presetItems := make([]presetItem, 0, len(presetIDs))
	for _, pid := range presetIDs {
		qa := qaReg.AgentsForPreset(pid)
		sk := skills.ForPreset(pid)
		wf := qaReg.WorkflowsForPreset(pid)

		name, desc := presetMeta(pid)
		presetItems = append(presetItems, presetItem{
			id:          pid,
			name:        name,
			description: desc,
			agents:      len(qa),
			skills:      len(sk),
			workflows:   len(wf),
		})
	}

	return Model{
		step:          stepAgent,
		cursor:        defaultAgentCursor(agentItems),
		agents:        agentItems,
		presets:       presetItems,
		agentRegistry: agentReg,
		qaRegistry:    qaReg,
	}
}

// defaultAgentCursor returns the initial cursor position for the agent
// picker: the first detected Tier 1 agent, else the first detected agent
// of any tier, else 0. The list itself is never reordered — only where
// the cursor starts. Detection runs synchronously inside New() (via
// agents.Registry.Detect), so applying this at construction is safe: the
// user cannot have moved the cursor yet.
func defaultAgentCursor(items []agentItem) int {
	firstDetected := -1
	for i, a := range items {
		if !a.detected {
			continue
		}
		if a.tier == model.Tier1 {
			return i
		}
		if firstDetected == -1 {
			firstDetected = i
		}
	}
	if firstDetected >= 0 {
		return firstDetected
	}
	return 0
}

func presetMeta(id model.PresetID) (name, desc string) {
	switch id {
	case model.PresetFoundation:
		return "Foundation", "Mes 1-2: Quick Wins"
	case model.PresetAcceleration:
		return "Acceleration", "Mes 3-4: Build the Engine"
	case model.PresetOptimization:
		return "Optimization", "Mes 5-6: Full Model"
	default:
		return string(id), ""
	}
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case installDoneMsg:
		m.result = msg.result
		m.err = msg.err
		m.step = stepDone
		return m, nil

	case installTickMsg:
		// Only animate while installing — a stray tick after stepDone
		// must not reschedule itself forever.
		if m.step != stepInstalling {
			return m, nil
		}
		m.spinnerFrame = (m.spinnerFrame + 1) % len(spinnerFrames)
		// Advance the visually-active stage every few frames, parking on
		// the last one until the real installDoneMsg lands.
		if m.spinnerFrame%4 == 0 && m.installStep < len(installPipeline)-1 {
			m.installStep++
		}
		return m, installTick()

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			if m.step == stepDone || m.step == stepInstalling {
				return m, tea.Quit
			}
			return m, tea.Quit

		case "up", "k":
			if m.step == stepAgent || m.step == stepPreset || m.step == stepProfile {
				if m.cursor > 0 {
					m.cursor--
				}
			}

		case "down", "j":
			switch m.step {
			case stepAgent:
				if m.cursor < len(m.agents)-1 {
					m.cursor++
				}
			case stepPreset:
				if m.cursor < len(m.presets)-1 {
					m.cursor++
				}
			case stepProfile:
				if m.cursor < len(m.profile)-1 {
					m.cursor++
				}
			}

		case " ":
			if m.step == stepProfile && len(m.profile) > 0 {
				m.profile[m.cursor].selected = !m.profile[m.cursor].selected
			}

		case "enter":
			switch m.step {
			case stepAgent:
				m.selectedAgent = m.cursor
				m.cursor = 0
				m.step = stepPreset
			case stepPreset:
				m.selectedPreset = m.cursor
				m.cursor = 0
				// Run the memory gate NEXT — before framework detection and
				// before the summary — so users who won't pass it hit the
				// friendly recovery screen immediately, not at the last step.
				m.memStatus = memory.Detect()
				ok, msg := memory.Gate(m.presets[m.selectedPreset].id, m.memStatus)
				m.memGateOK = ok
				m.memGateMsg = msg
				m.step = stepMemory
			case stepMemory:
				// Enter is a no-op when the gate failed — the user must either
				// press "b" to pick a lighter preset or quit and fix their env.
				// This mirrors the CLI behaviour: installer.Run returns
				// ErrMemoryGate instead of proceeding.
				if !m.memGateOK {
					return m, nil
				}
				cwd, _ := os.Getwd()
				m.frameworks = frameworks.Detect(cwd)
				m.step = stepFramework
			case stepFramework:
				m.profile = defaultProfileOptions(m.frameworks)
				m.cursor = 0
				m.step = stepProfile
			case stepProfile:
				m.step = stepSummary
			case stepSummary:
				m.step = stepInstalling
				m.spinnerFrame = 0
				m.installStep = 0
				return m, tea.Batch(m.doInstall(), installTick())
			case stepDone:
				return m, tea.Quit
			}

		case "b":
			// "b" jumps back to the preset picker from the memory screen so a
			// user blocked by the gate can downgrade to Foundation without
			// quitting the wizard. Only wired from stepMemory — making it a
			// universal "go back" binding would conflict with future text
			// entry screens (e.g. custom skills).
			if m.step == stepMemory {
				m.step = stepPreset
				m.cursor = m.selectedPreset
			}
		}
	}

	return m, nil
}

// installOptions builds the installer.Options for the current selection.
// Extracted from doInstall so tests can assert on the constructed options
// without executing the Cmd (which would call installer.Run and touch real
// disk: ~/.qates/state.json, the agent's config dir, etc.).
//
// SkipMemoryGate is false because stepMemory already showed the user the
// gate result before they got here. installer.Run re-validates as defense
// in depth — identical detection logic, so the re-check is a no-op when
// the TUI screen passed. If a user somehow gets to stepSummary with the
// gate failing (e.g. state changes between screens — rare but possible
// on slow filesystems), installer.Run surfaces the error instead of
// silently bypassing it.
func (m Model) installOptions() installer.Options {
	agent := m.agents[m.selectedAgent]
	preset := m.presets[m.selectedPreset]
	profile := m.selectedProjectProfile()
	return installer.Options{
		AgentID:        agent.id,
		PresetID:       preset.id,
		Profile:        &profile,
		SkipMemoryGate: false,
		Out:            io.Discard,
	}
}

func (m Model) selectedProjectProfile() model.ProjectProfile {
	if len(m.profile) == 0 {
		return model.ProjectProfile{}
	}
	p := model.ProjectProfile{
		FrameworksSpecified: true,
		TrackersSpecified:   true,
		DocsSpecified:       true,
		ConcernsSpecified:   true,
	}
	for _, opt := range m.profile {
		if !opt.selected {
			continue
		}
		switch opt.kind {
		case "framework":
			p.Frameworks = append(p.Frameworks, model.FrameworkID(opt.value))
		case "tracker":
			p.Trackers = append(p.Trackers, model.TrackerID(opt.value))
		case "docs":
			p.Docs = append(p.Docs, model.DocsID(opt.value))
		case "concern":
			p.Concerns = append(p.Concerns, model.ConcernID(opt.value))
		}
	}
	return p
}

// doInstall delegates to installer.Run so the TUI path goes through the
// exact same pipeline as `qates install` (skills + workflows + persona +
// memory gate + full state persistence). Before the extraction this was
// open-coded and drifted — see P0 #1 in the 2026-04-18 deep analysis.
func (m Model) doInstall() tea.Cmd {
	return func() tea.Msg {
		res, err := installer.Run(m.installOptions())
		return installDoneMsg{result: res, err: err}
	}
}

// View implements tea.Model.
func (m Model) View() string {
	var s strings.Builder

	switch m.step {
	case stepAgent:
		m.viewAgent(&s)
	case stepPreset:
		m.viewPreset(&s)
	case stepMemory:
		m.viewMemory(&s)
	case stepFramework:
		m.viewFramework(&s)
	case stepProfile:
		m.viewProfile(&s)
	case stepSummary:
		m.viewSummary(&s)
	case stepInstalling:
		m.viewInstalling(&s)
	case stepDone:
		m.viewDone(&s)
	}

	return styles.App.Render(s.String())
}

// totalSteps is the number of numbered wizard screens shown in the header
// breadcrumb (agent, preset, memory, frameworks, profile, summary).
const totalSteps = 6

// writeHeader renders the consistent frame every screen shares: the
// compact QATES brand line, a dim "step x of y" breadcrumb (when stepNum
// > 0), and the screen title.
func writeHeader(s *strings.Builder, stepNum int, title string) {
	s.WriteString(styles.Brand.Render("QATES"))
	s.WriteString(styles.Tagline.Render(" · " + logoTagline))
	s.WriteString("\n")
	if stepNum > 0 {
		s.WriteString(styles.Dimmed.Render(fmt.Sprintf("step %d of %d", stepNum, totalSteps)))
		s.WriteString("\n")
	}
	s.WriteString("\n")
	s.WriteString(styles.Title.Render(title))
	s.WriteString("\n")
}

// writeFooter renders the dim contextual key-hint line every screen ends
// with, e.g. "↑/↓ navigate · enter select · q quit".
func writeFooter(s *strings.Builder, hints ...string) {
	s.WriteString("\n")
	s.WriteString(styles.Help.Render(strings.Join(hints, " · ")))
}

// cursorMarker returns the two-column prefix for list rows: an accent
// chevron on the focused row, spaces elsewhere.
func cursorMarker(focused bool) string {
	if focused {
		return styles.Cursor.Render("❯") + " "
	}
	return "  "
}

func (m Model) viewAgent(s *strings.Builder) {
	// First screen: full logo (or the narrow-terminal fallback) instead
	// of the compact brand header.
	s.WriteString(renderLogo(m.width))
	s.WriteString("\n\n")
	s.WriteString(styles.Dimmed.Render(fmt.Sprintf("step 1 of %d", totalSteps)))
	s.WriteString("\n\n")
	s.WriteString(styles.Title.Render("Select your AI agent"))
	s.WriteString("\n")

	for i, a := range m.agents {
		bullet := "○"
		nameStyle := styles.Normal
		if i == m.cursor {
			bullet = "●"
			nameStyle = styles.Selected
		}

		tierLabel := fmt.Sprintf("Tier %d", a.tier)
		detected := ""
		if a.detected {
			detected = styles.Check.Render(" ✓ detected")
		}

		line := fmt.Sprintf("%s%s %s %s%s",
			cursorMarker(i == m.cursor),
			nameStyle.Render(bullet),
			nameStyle.Render(a.name),
			styles.Dimmed.Render(tierLabel),
			detected,
		)
		s.WriteString(line)
		s.WriteString("\n")
	}

	writeFooter(s, "↑/↓ navigate", "enter select", "q quit")
}

func (m Model) viewPreset(s *strings.Builder) {
	writeHeader(s, 2, "Select transformation preset")

	for i, p := range m.presets {
		focused := i == m.cursor
		bullet := "○"
		nameStyle := styles.Normal
		descStyle := styles.Dimmed
		if focused {
			bullet = "●"
			nameStyle = styles.Selected
			descStyle = styles.Normal
		}

		line := fmt.Sprintf("%s%s %s %s",
			cursorMarker(focused),
			nameStyle.Render(bullet),
			nameStyle.Render(p.name),
			descStyle.Render("— "+p.description),
		)
		s.WriteString(line)
		s.WriteString("\n")

		detail := fmt.Sprintf("    %d QA agents · %d skills · %d %s",
			p.agents, p.skills, p.workflows,
			pluralize("workflow", p.workflows),
		)
		s.WriteString(styles.Dimmed.Render(detail))
		s.WriteString("\n")
	}

	writeFooter(s, "↑/↓ navigate", "enter select", "q quit")
}

// viewMemory renders the memory-backend preview and, when the selected
// preset would fail the gate, the recovery copy. This is the TUI mirror of
// the message installer.Run would emit if we let it run blind — showing it
// here (before framework detection / summary) prevents the classic UX
// failure of "I clicked through five screens and then it errored on the
// last one".
func (m Model) viewMemory(s *strings.Builder) {
	preset := m.presets[m.selectedPreset]

	writeHeader(s, 3, "Memory backend")

	// Current detection — what agents would use at runtime.
	s.WriteString(fmt.Sprintf("  %s %s\n",
		styles.Label.Render("Preset:"),
		styles.Value.Render(preset.name),
	))
	s.WriteString(fmt.Sprintf("  %s %s\n",
		styles.Label.Render("Backend:"),
		styles.Value.Render(memoryBackendLabel(m.memStatus)),
	))

	// Breakdown — same information the CLI's `qates doctor` would show, so
	// users learn the status line vocabulary here and recognise it later.
	if m.memStatus.Engram {
		detail := fmt.Sprintf("      engram: %s", m.memStatus.EngramPath)
		s.WriteString(styles.Dimmed.Render(detail))
		s.WriteString("\n")
	}
	if m.memStatus.File {
		detail := fmt.Sprintf("      file store: %s", m.memStatus.FilePath)
		s.WriteString(styles.Dimmed.Render(detail))
		s.WriteString("\n")
	}

	s.WriteString("\n")

	if m.memGateOK {
		s.WriteString(styles.Check.Render("  ✓ memory requirement satisfied for this preset"))
		s.WriteString("\n")
		writeFooter(s, "enter continue", "b back to preset", "q quit")
		return
	}

	// Gate failed. The preset demands a memory backend and we have none.
	// Reuse the exact copy memory.Gate would have returned — keeping the
	// CLI and TUI error text identical is what makes the two paths feel
	// like the same product.
	var panel strings.Builder
	panel.WriteString(styles.ErrorTitle.Render("⚠ Memory requirement not met"))
	panel.WriteString("\n\n")
	panel.WriteString(styles.Dimmed.Render(m.memGateMsg))
	s.WriteString(styles.ErrorPanel.Render(panel.String()))
	s.WriteString("\n")
	writeFooter(s, "b back to preset", "q quit")
}

// memoryBackendLabel returns a human label for the memory backend status.
// Kept here (not in memory package) because the wording is UX-specific:
// the CLI status line says "engram MCP (semantic search enabled)" which
// is too verbose for the TUI preview column.
func memoryBackendLabel(s memory.Status) string {
	switch s.Active() {
	case memory.BackendEngram:
		return "engram (semantic memory)"
	case memory.BackendFile:
		return "file store (~/.qates/memory/)"
	default:
		return "none detected"
	}
}

func (m Model) viewFramework(s *strings.Builder) {
	writeHeader(s, 4, "Detected test frameworks")

	if len(m.frameworks) == 0 {
		s.WriteString(styles.Dimmed.Render("  No test frameworks detected in this directory."))
		s.WriteString("\n")
	} else {
		for _, fw := range m.frameworks {
			line := fmt.Sprintf("  %s %s",
				styles.Check.Render("✓"),
				styles.Normal.Render(frameworkName(fw)),
			)
			s.WriteString(line)
			s.WriteString("\n")
		}
	}

	writeFooter(s, "enter continue", "q quit")
}

func (m Model) viewProfile(s *strings.Builder) {
	writeHeader(s, 5, "Project profile")
	s.WriteString(styles.Normal.Render("Select the tools this project actually uses:"))
	s.WriteString("\n\n")

	lastKind := ""
	for i, opt := range m.profile {
		if opt.kind != lastKind {
			if lastKind != "" {
				s.WriteString("\n")
			}
			s.WriteString(styles.Label.Render(profileKindLabel(opt.kind)))
			s.WriteString("\n")
			lastKind = opt.kind
		}

		focused := i == m.cursor
		box := "[ ]"
		if opt.selected {
			box = "[x]"
		}
		detected := ""
		if opt.detected {
			detected = styles.Check.Render(" ✓ detected")
		}
		body := fmt.Sprintf("%s %s", box, opt.label)
		if focused {
			body = styles.Selected.Render(body)
		} else {
			body = styles.Normal.Render(body)
		}
		s.WriteString(cursorMarker(focused))
		s.WriteString(body)
		s.WriteString(detected)
		s.WriteString("\n")
	}

	resolved := m.profileResolvedSkillCount()
	preset := m.presets[m.selectedPreset]
	s.WriteString("\n")
	s.WriteString(styles.Dimmed.Render(fmt.Sprintf("Final skill set: %d / %d from %s", resolved, preset.skills, preset.name)))
	s.WriteString("\n")
	writeFooter(s, "↑/↓ navigate", "space toggle", "enter continue", "q quit")
}

func (m Model) viewSummary(s *strings.Builder) {
	agent := m.agents[m.selectedAgent]
	preset := m.presets[m.selectedPreset]

	qaAgents := m.qaRegistry.AgentsForPreset(preset.id)
	workflows := m.qaRegistry.WorkflowsForPreset(preset.id)
	projectProfile := m.selectedProjectProfile()
	resolved := profile.ResolveSkills(preset.id, projectProfile)

	writeHeader(s, 6, "Ready to install")

	var panel strings.Builder

	row := func(label, value string) {
		panel.WriteString(fmt.Sprintf("%s %s\n",
			styles.Label.Render(label),
			styles.Value.Render(value),
		))
	}

	row("Agent:", agent.name)
	row("Preset:", preset.name)

	qaNames := make([]string, 0, len(qaAgents))
	for _, qa := range qaAgents {
		qaNames = append(qaNames, string(qa.ID))
	}
	row("QA Agents:", strings.Join(qaNames, ", "))

	row("Skills:", fmt.Sprintf("%d (%d pruned)", len(resolved.Skills), len(resolved.Pruned)))

	wfNames := make([]string, 0, len(workflows))
	for _, wf := range workflows {
		wfNames = append(wfNames, string(wf.ID))
	}
	row("Workflows:", strings.Join(wfNames, ", "))

	if len(m.frameworks) > 0 {
		fwNames := make([]string, 0, len(m.frameworks))
		for _, fw := range m.frameworks {
			fwNames = append(fwNames, frameworkName(fw))
		}
		row("Frameworks:", strings.Join(fwNames, ", "))
	}

	row("Profile:", profileSummary(projectProfile))

	s.WriteString(styles.SummaryPanel.Render(strings.TrimRight(panel.String(), "\n")))
	s.WriteString("\n")
	writeFooter(s, "enter install", "q cancel")
}

// viewInstalling renders the in-progress screen as a step list mirroring
// the pipeline installer.Run performs (skills + workflows + QA agents +
// memory) so what the user sees matches what is actually happening under
// the hood. installer.Run is atomic, so the active marker advances on a
// timer (see installTickMsg) — completed rows get a ✓, the active row a
// spinner, pending rows stay dim.
func (m Model) viewInstalling(s *strings.Builder) {
	writeHeader(s, 0, "Installing QATES...")
	s.WriteString(renderInstallSteps(m.installStep, m.spinnerFrame))
	writeFooter(s, "q quit")
}

// renderInstallSteps renders the install pipeline list: ✓ for rows before
// active, an animated spinner frame on the active row, dim pending rows.
// Extracted so tests can assert the markers without a full Model.
func renderInstallSteps(active, frame int) string {
	var b strings.Builder
	for i, label := range installPipeline {
		switch {
		case i < active:
			b.WriteString(fmt.Sprintf("  %s %s",
				styles.Check.Render("✓"),
				styles.Normal.Render(label),
			))
		case i == active:
			b.WriteString(fmt.Sprintf("  %s %s",
				styles.Spinner.Render(spinnerFrames[frame%len(spinnerFrames)]),
				styles.Selected.Render(label),
			))
		default:
			b.WriteString(styles.Dimmed.Render(fmt.Sprintf("  · %s", label)))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (m Model) viewDone(s *strings.Builder) {
	if m.err != nil {
		writeHeader(s, 0, "Installation failed")

		var panel strings.Builder
		panel.WriteString(styles.ErrorTitle.Render("✗ Installation failed"))
		panel.WriteString("\n")
		panel.WriteString(styles.Dimmed.Render(fmt.Sprintf("failed during: %s", installPipeline[m.installStep%len(installPipeline)])))
		panel.WriteString("\n\n")
		panel.WriteString(styles.ErrorText.Render(m.err.Error()))
		s.WriteString(styles.ErrorPanel.Render(panel.String()))
		s.WriteString("\n")

		writeFooter(s, "enter/q quit")
		return
	}

	agent := m.agents[m.selectedAgent]
	preset := m.presets[m.selectedPreset]

	writeHeader(s, 0, "Installation complete")

	var panel strings.Builder
	panel.WriteString(styles.Success.Render("✓ QATES [" + preset.name + "] installed into " + agent.name))
	panel.WriteString("\n\n")

	check := styles.Check.Render("✓")
	line := func(text string) {
		panel.WriteString(fmt.Sprintf("%s %s\n", check, styles.Normal.Render(text)))
	}

	// Echo what installer.Run actually reported. The result is nil only
	// in degenerate paths (e.g. tests constructing stepDone by hand), so
	// fall back to the preset-derived counts there.
	if m.result != nil {
		line(fmt.Sprintf("%d skills injected (%d pruned)", len(m.result.SkillIDs), len(m.result.PrunedSkillIDs)))
		line(fmt.Sprintf("%d workflows injected", len(m.result.WorkflowIDs)))
		line(fmt.Sprintf("%d QA agents wired into the system prompt", preset.agents))
		for _, status := range []string{
			m.result.MemoryStatusLine,
			m.result.EnforcementStatusLine,
			m.result.UsageStatusLine,
			m.result.MCPStatusLine,
		} {
			if status != "" {
				line(status)
			}
		}
	} else {
		line(fmt.Sprintf("%d skills injected", m.profileResolvedSkillCount()))
		line(fmt.Sprintf("%d workflows injected", preset.workflows))
		line(fmt.Sprintf("%d QA agents wired into the system prompt", preset.agents))
		line("Memory configuration applied")
	}

	s.WriteString(styles.Panel.Render(strings.TrimRight(panel.String(), "\n")))
	s.WriteString("\n\n")

	// Next steps — give the user something concrete to try right away.
	s.WriteString(styles.Label.Render("Next steps"))
	s.WriteString("\n")
	s.WriteString(styles.Dimmed.Render("  Open " + agent.name + " and try a prompt like:"))
	s.WriteString("\n")
	s.WriteString(styles.Normal.Render(`    "analyze this ticket and create tests"`))
	s.WriteString("\n")
	s.WriteString(styles.Normal.Render(`    "run spec-to-test for this feature"`))
	s.WriteString("\n")

	writeFooter(s, "enter/q quit")
}

// Run starts the TUI program and returns an error if it fails.
func Run() error {
	m := New()
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

// Helpers

func defaultProfileOptions(detected []model.FrameworkID) []profileOption {
	detectedSet := make(map[model.FrameworkID]bool, len(detected))
	for _, id := range detected {
		detectedSet[id] = true
	}

	selected := func(id model.FrameworkID) bool { return detectedSet[id] }
	return []profileOption{
		{label: "Playwright", kind: "framework", value: string(model.FrameworkPlaywright), selected: selected(model.FrameworkPlaywright), detected: selected(model.FrameworkPlaywright)},
		{label: "Cypress", kind: "framework", value: string(model.FrameworkCypress), selected: selected(model.FrameworkCypress), detected: selected(model.FrameworkCypress)},
		{label: "Postman/Newman", kind: "framework", value: string(model.FrameworkPostman), selected: selected(model.FrameworkPostman), detected: selected(model.FrameworkPostman)},
		{label: "Appium", kind: "framework", value: string(model.FrameworkAppium), selected: selected(model.FrameworkAppium), detected: selected(model.FrameworkAppium)},
		{label: "Detox / React Native", kind: "framework", value: string(model.FrameworkDetox), selected: selected(model.FrameworkDetox) || selected(model.FrameworkReactNative) || selected(model.FrameworkExpo), detected: selected(model.FrameworkDetox) || selected(model.FrameworkReactNative) || selected(model.FrameworkExpo)},
		{label: "Jira", kind: "tracker", value: string(model.TrackerJira)},
		{label: "Azure DevOps", kind: "tracker", value: string(model.TrackerADO)},
		{label: "Confluence", kind: "docs", value: string(model.DocsConfluence)},
		{label: "Security", kind: "concern", value: string(model.ConcernSecurity)},
		{label: "Performance", kind: "concern", value: string(model.ConcernPerformance)},
		{label: "Accessibility", kind: "concern", value: string(model.ConcernAccessibility)},
		{label: "Visual regression", kind: "concern", value: string(model.ConcernVisual)},
		{label: "Contract testing", kind: "concern", value: string(model.ConcernContract)},
	}
}

func (m Model) profileResolvedSkillCount() int {
	if len(m.presets) == 0 {
		return 0
	}
	preset := m.presets[m.selectedPreset]
	return len(profile.ResolveSkills(preset.id, m.selectedProjectProfile()).Skills)
}

func profileKindLabel(kind string) string {
	switch kind {
	case "framework":
		return "Frameworks"
	case "tracker":
		return "Trackers"
	case "docs":
		return "Docs"
	case "concern":
		return "Advanced concerns"
	default:
		return kind
	}
}

func profileSummary(p model.ProjectProfile) string {
	total := len(p.Frameworks) + len(p.Trackers) + len(p.Docs) + len(p.Concerns)
	if total == 0 {
		return "none selected"
	}
	return fmt.Sprintf("%d selected", total)
}

func frameworkName(id model.FrameworkID) string {
	names := map[model.FrameworkID]string{
		model.FrameworkPlaywright: "Playwright",
		model.FrameworkCypress:    "Cypress",
		model.FrameworkAppium:     "Appium",
		model.FrameworkDetox:      "Detox",
		model.FrameworkPostman:    "Postman",
		model.FrameworkJest:       "Jest",
		model.FrameworkVitest:     "Vitest",
		model.FrameworkPytest:     "Pytest",
		model.FrameworkGoTest:     "Go Test",
	}
	if n, ok := names[id]; ok {
		return n
	}
	return string(id)
}

func pluralize(word string, count int) string {
	if count == 1 {
		return word
	}
	return word + "s"
}
