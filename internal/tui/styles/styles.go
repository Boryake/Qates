package styles

import "github.com/charmbracelet/lipgloss"

var (
	// Colors
	Purple = lipgloss.Color("#7C3AED")
	Green  = lipgloss.Color("#10B981")
	Teal   = lipgloss.Color("#2DD4BF")
	Red    = lipgloss.Color("#EF4444")
	Gray   = lipgloss.Color("#6B7280")
	White  = lipgloss.Color("#FFFFFF")
	Dim    = lipgloss.Color("#9CA3AF")

	// LogoGradient colors the ASCII logo line by line, teal fading into
	// the brand green. Indexed modulo len, so any line count is safe.
	LogoGradient = []lipgloss.Color{
		lipgloss.Color("#2DD4BF"),
		lipgloss.Color("#27CFB3"),
		lipgloss.Color("#21C9A6"),
		lipgloss.Color("#1CC49A"),
		lipgloss.Color("#16BE8D"),
		lipgloss.Color("#10B981"),
	}

	// Logo line (color is applied per line from LogoGradient)
	Logo = lipgloss.NewStyle().Bold(true)

	// Brand is the compact "QATES" wordmark used in headers and the
	// narrow-terminal logo fallback.
	Brand = lipgloss.NewStyle().
		Foreground(Green).
		Bold(true)

	// Tagline under the logo / next to the brand
	Tagline = lipgloss.NewStyle().Foreground(Dim)

	// Title
	Title = lipgloss.NewStyle().
		Bold(true).
		Foreground(Purple).
		MarginBottom(1)

	// Subtitle / help text
	Help = lipgloss.NewStyle().
		Foreground(Gray).
		MarginTop(1)

	// Cursor marker for the focused list item
	Cursor = lipgloss.NewStyle().
		Foreground(Teal).
		Bold(true)

	// Selected item (cursor on it)
	Selected = lipgloss.NewStyle().
			Foreground(Purple).
			Bold(true)

	// Normal item
	Normal = lipgloss.NewStyle().
		Foreground(White)

	// Dimmed text (descriptions)
	Dimmed = lipgloss.NewStyle().
		Foreground(Dim)

	// Check mark for detected items
	Check = lipgloss.NewStyle().
		Foreground(Green).
		Bold(true)

	// Success message
	Success = lipgloss.NewStyle().
		Foreground(Green).
		Bold(true)

	// Spinner frame on the active install step
	Spinner = lipgloss.NewStyle().
		Foreground(Teal).
		Bold(true)

	// ErrorTitle heads the error panel
	ErrorTitle = lipgloss.NewStyle().
			Foreground(Red).
			Bold(true)

	// ErrorText is the body copy inside the error panel
	ErrorText = lipgloss.NewStyle().Foreground(White)

	// Label in summary
	Label = lipgloss.NewStyle().
		Foreground(Gray).
		Width(14)

	// Value in summary
	Value = lipgloss.NewStyle().
		Foreground(White).
		Bold(true)

	// Panel frames the summary and final-success content
	Panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(Green).
		Padding(0, 2)

	// SummaryPanel frames the pre-install confirmation (neutral border)
	SummaryPanel = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(Gray).
			Padding(0, 2)

	// ErrorPanel frames install failures
	ErrorPanel = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(Red).
			Padding(0, 2)

	// App container
	App = lipgloss.NewStyle().
		Padding(1, 2)
)
