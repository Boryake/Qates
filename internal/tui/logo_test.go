package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// Tests for the QATES logo, the responsive width fallback, and the
// installing-screen step list. Rendering helpers are exercised directly
// (no teatest) per the project's TUI testing pattern: Update/View cover
// the state machine, helper-level tests cover the visuals.

// TestRenderLogo pins the width contract: wide (or unknown) terminals get
// the full block-character wordmark, narrow ones get the plain "QATES"
// brand line — the art must never be emitted where it would wrap/garble.
func TestRenderLogo(t *testing.T) {
	tests := []struct {
		name      string
		width     int
		wantArt   bool   // expect block characters
		wantPlain string // substring that must be present
	}{
		{"wide terminal gets full logo", 100, true, "QA Agentic Testing Ecosystem"},
		{"exact minimum width gets full logo", logoMinWidth, true, "QA Agentic Testing Ecosystem"},
		{"narrow terminal falls back to text", 40, false, "QATES"},
		{"one below minimum falls back", logoMinWidth - 1, false, "QATES"},
		{"unknown width (no WindowSizeMsg yet) gets full logo", 0, true, "QA Agentic Testing Ecosystem"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := renderLogo(tt.width)

			hasArt := strings.Contains(out, "█")
			if hasArt != tt.wantArt {
				t.Errorf("renderLogo(%d) block chars = %v, want %v\nGot:\n%s",
					tt.width, hasArt, tt.wantArt, out)
			}
			if !strings.Contains(out, tt.wantPlain) {
				t.Errorf("renderLogo(%d) missing %q.\nGot:\n%s", tt.width, tt.wantPlain, out)
			}

			// The fallback must be a single line — that's the whole point.
			if !tt.wantArt && strings.Contains(out, "\n") {
				t.Errorf("renderLogo(%d) fallback spans multiple lines:\n%s", tt.width, out)
			}
		})
	}
}

// TestViewAgent_LogoRespondsToWindowSize walks the real message path: a
// tea.WindowSizeMsg must flip the first screen between full logo and the
// compact fallback. Width 100 and 40 mirror the two manual smoke sizes.
func TestViewAgent_LogoRespondsToWindowSize(t *testing.T) {
	tests := []struct {
		name    string
		width   int
		wantArt bool
	}{
		{"width 100 renders full logo", 100, true},
		{"width 40 renders compact fallback", 40, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New()
			updated, _ := m.Update(tea.WindowSizeMsg{Width: tt.width, Height: 30})
			m = updated.(Model)

			out := m.View()
			hasArt := strings.Contains(out, "█")
			if hasArt != tt.wantArt {
				t.Errorf("View() at width %d block chars = %v, want %v", tt.width, hasArt, tt.wantArt)
			}
			// Both renderings must keep the tagline or brand visible.
			if !strings.Contains(out, "QA Agentic Testing Ecosystem") && !strings.Contains(out, "QATES") {
				t.Errorf("View() at width %d lost the brand entirely:\n%s", tt.width, out)
			}
		})
	}
}

// TestFirstScreenFrame is the golden-ish assertion for the first screen at
// width 100: every logo line, the tagline, the step breadcrumb, the title,
// and the footer hints must all be present in one frame. Substring-based
// rather than byte-exact so lipgloss ANSI/profile differences across
// environments don't flake it.
func TestFirstScreenFrame(t *testing.T) {
	m := New()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = updated.(Model)

	out := m.View()

	wantLines := append(
		strings.Split(logoArt, "\n"),
		"QA Agentic Testing Ecosystem",
		"step 1 of 6",
		"Select your AI agent",
		"↑/↓ navigate",
		"enter select",
		"q quit",
	)
	for _, want := range wantLines {
		if !strings.Contains(out, want) {
			t.Errorf("first screen frame missing %q.\nGot:\n%s", want, out)
		}
	}
}

// TestRenderInstallSteps pins the step-list markers: ✓ before the active
// row, a spinner frame on the active row, a dim "·" on pending rows.
func TestRenderInstallSteps(t *testing.T) {
	out := renderInstallSteps(2, 0)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")

	if got, want := len(lines), len(installPipeline); got != want {
		t.Fatalf("rendered %d lines, want %d", got, want)
	}

	for i, line := range lines {
		switch {
		case i < 2:
			if !strings.Contains(line, "✓") {
				t.Errorf("completed step %d missing ✓: %q", i, line)
			}
		case i == 2:
			if !strings.Contains(line, spinnerFrames[0]) {
				t.Errorf("active step missing spinner frame %q: %q", spinnerFrames[0], line)
			}
		default:
			if !strings.Contains(line, "·") {
				t.Errorf("pending step %d missing · marker: %q", i, line)
			}
			if strings.Contains(line, "✓") {
				t.Errorf("pending step %d wrongly shows ✓: %q", i, line)
			}
		}
		if !strings.Contains(line, installPipeline[i]) {
			t.Errorf("step %d missing label %q: %q", i, installPipeline[i], line)
		}
	}
}

// TestUpdate_InstallTick covers the spinner message loop: while installing
// it advances the frame and reschedules itself; on any other step it is
// inert (no state change, no new tick) so the animation can't leak past
// stepDone.
func TestUpdate_InstallTick(t *testing.T) {
	t.Run("advances frame and reschedules while installing", func(t *testing.T) {
		m := New()
		m.step = stepInstalling
		m.spinnerFrame = 0
		m.installStep = 0

		updated, cmd := m.Update(installTickMsg{})
		got := updated.(Model)

		if got.spinnerFrame != 1 {
			t.Errorf("spinnerFrame = %d, want 1", got.spinnerFrame)
		}
		if cmd == nil {
			t.Error("tick while installing returned nil cmd, want rescheduled tick")
		}
	})

	t.Run("parks on the last pipeline step", func(t *testing.T) {
		m := New()
		m.step = stepInstalling

		// Drive enough ticks to walk past every stage.
		for i := 0; i < len(spinnerFrames)*len(installPipeline)*2; i++ {
			updated, _ := m.Update(installTickMsg{})
			m = updated.(Model)
		}
		if m.installStep != len(installPipeline)-1 {
			t.Errorf("installStep = %d, want parked at %d", m.installStep, len(installPipeline)-1)
		}
	})

	t.Run("inert outside stepInstalling", func(t *testing.T) {
		m := New()
		m.step = stepDone
		m.spinnerFrame = 3

		updated, cmd := m.Update(installTickMsg{})
		got := updated.(Model)

		if got.spinnerFrame != 3 {
			t.Errorf("spinnerFrame mutated to %d on stepDone, want 3", got.spinnerFrame)
		}
		if cmd != nil {
			t.Error("tick on stepDone rescheduled itself, want nil cmd")
		}
	})
}
