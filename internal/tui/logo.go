package tui

import (
	"strings"

	"github.com/FacundoPasqua/qates/internal/tui/styles"

	"github.com/charmbracelet/lipgloss"
)

// logoArt is the full QATES wordmark shown on the wizard's first screen.
// Box-drawing + block characters, 6 lines tall, 42 columns wide.
const logoArt = ` ██████╗  █████╗ ████████╗███████╗███████╗
██╔═══██╗██╔══██╗╚══██╔══╝██╔════╝██╔════╝
██║   ██║███████║   ██║   █████╗  ███████╗
██║▄▄ ██║██╔══██║   ██║   ██╔══╝  ╚════██║
╚██████╔╝██║  ██║   ██║   ███████╗███████║
 ╚══▀▀═╝ ╚═╝  ╚═╝   ╚═╝   ╚══════╝╚══════╝`

// logoTagline sits under the wordmark (and next to the compact brand in
// screen headers).
const logoTagline = "QA Agentic Testing Ecosystem"

// logoMinWidth is the narrowest terminal that can show the full logo
// without wrapping: logo columns + the App container's horizontal padding.
var logoMinWidth = lipgloss.Width(logoArt) + 4

// renderLogo renders the QATES header for the first screen. When the
// terminal is wide enough (or the width is still unknown — no
// WindowSizeMsg yet), it returns the full gradient-colored wordmark with
// the tagline centered beneath it. On narrow terminals it falls back to a
// plain one-line "QATES" brand so the art never wraps or garbles.
func renderLogo(width int) string {
	if width > 0 && width < logoMinWidth {
		return styles.Brand.Render("QATES") + styles.Tagline.Render(" · "+logoTagline)
	}

	var b strings.Builder
	lines := strings.Split(logoArt, "\n")
	for i, line := range lines {
		color := styles.LogoGradient[i%len(styles.LogoGradient)]
		b.WriteString(styles.Logo.Foreground(color).Render(line))
		b.WriteString("\n")
	}

	// Center the tagline under the wordmark.
	pad := (lipgloss.Width(logoArt) - lipgloss.Width(logoTagline)) / 2
	if pad < 0 {
		pad = 0
	}
	b.WriteString(strings.Repeat(" ", pad))
	b.WriteString(styles.Tagline.Render(logoTagline))

	return b.String()
}
