package report

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"path/filepath"
	"strings"
)

// htmlTemplate is the single-file report layout. Everything is inline
// (CSS in <style>, chart as inline SVG, zero JavaScript, zero external
// resources) so the output file can be e-mailed, attached to a ticket,
// or printed without a network connection.
//
//go:embed report.html.tmpl
var htmlTemplate string

var reportTmpl = template.Must(template.New("adoption").Parse(htmlTemplate))

// htmlData is the template's view model. Built entirely from the
// AdoptionReport — no clock reads, no environment access — so the same
// report renders byte-identical HTML every time (deterministic output;
// the report's own GeneratedAt timestamp is deliberately not embedded).
type htmlData struct {
	Project       string
	Period        string
	Preset        string
	AdoptionLevel string
	HasUsage      bool
	EventsTotal   int
	Cards         []htmlCard
	Chart         template.HTML
	Agents        []htmlAgentRow
}

type htmlCard struct {
	Value string
	Label string
	Note  string
}

type htmlAgentRow struct {
	Agent        string
	Tasks        int
	Artifacts    int
	MeanDuration string
}

// WriteHTML renders the adoption report as a self-contained HTML file.
// Layout: header (project, period, preset, adoption badge) → metric
// cards → weekly artifacts bar chart → per-agent table. With no usage
// data it renders the adoption info plus instructions for enabling
// tracking. There is deliberately NO "time saved" metric anywhere —
// every number shown is measured, not estimated.
func (r *AdoptionReport) WriteHTML(w io.Writer) error {
	return reportTmpl.Execute(w, buildHTMLData(r))
}

func buildHTMLData(r *AdoptionReport) htmlData {
	data := htmlData{
		Project:       filepath.Base(strings.TrimRight(r.ProjectPath, "/\\")),
		Period:        "Last 30 days",
		Preset:        r.Preset,
		AdoptionLevel: r.AdoptionLevel,
	}
	if data.Project == "." || data.Project == "" {
		data.Project = r.ProjectPath
	}
	if r.Usage == nil {
		return data
	}

	data.HasUsage = true
	data.EventsTotal = r.Usage.EventsTotal
	w30 := r.Usage.Last30Days

	// Card 1: artifacts generated.
	data.Cards = append(data.Cards, htmlCard{
		Value: fmt.Sprintf("%d", w30.Artifacts),
		Label: "Test artifacts generated (30d)",
	})

	// Card 2: tests-passing % when test runs carry outcomes; otherwise
	// the delegation count. Today outcomes are never recorded (the Bash
	// hook payload exposes no exit status — see internal/components/usage),
	// so the fallback is the common path.
	if w30.TestRunsWithOutcome > 0 {
		pct := float64(w30.TestRunsPassed) / float64(w30.TestRunsWithOutcome) * 100
		data.Cards = append(data.Cards, htmlCard{
			Value: fmt.Sprintf("%.0f%%", pct),
			Label: "Test runs passing (30d)",
		})
	} else {
		data.Cards = append(data.Cards, htmlCard{
			Value: fmt.Sprintf("%d", w30.Delegations),
			Label: "QA delegations (30d)",
		})
	}

	// Card 3: mean task duration, weighted across agents.
	data.Cards = append(data.Cards, htmlCard{
		Value: formatSeconds(overallMeanSeconds(w30.Agents)),
		Label: "Mean task duration (30d)",
		Note:  "measured, not estimated",
	})

	// Card 4: delegation rate.
	rate := "—"
	if w30.DelegationRate != nil {
		rate = fmt.Sprintf("%.0f%%", *w30.DelegationRate*100)
	}
	data.Cards = append(data.Cards, htmlCard{
		Value: rate,
		Label: "Delegation rate (30d)",
	})

	data.Chart = template.HTML(weeklyArtifactsSVG(r.Usage.WeeklyArtifacts))

	for _, a := range w30.Agents {
		row := htmlAgentRow{
			Agent:        a.Agent,
			Tasks:        a.Delegations,
			Artifacts:    a.Artifacts,
			MeanDuration: "—",
		}
		if a.DurationsMeasured > 0 {
			row.MeanDuration = formatSeconds(a.MeanDurationSeconds)
		}
		data.Agents = append(data.Agents, row)
	}
	return data
}

// overallMeanSeconds computes the duration mean across all agents,
// weighted by how many durations each agent contributed.
func overallMeanSeconds(agents []AgentUsage) float64 {
	var total float64
	var n int
	for _, a := range agents {
		total += a.MeanDurationSeconds * float64(a.DurationsMeasured)
		n += a.DurationsMeasured
	}
	if n == 0 {
		return 0
	}
	return total / float64(n)
}

// formatSeconds renders a duration in seconds as a compact human
// string: "45s", "2m 30s", "1h 05m". Zero (no measurements) renders as
// an em dash.
func formatSeconds(s float64) string {
	if s <= 0 {
		return "—"
	}
	total := int(s + 0.5)
	switch {
	case total < 60:
		return fmt.Sprintf("%ds", total)
	case total < 3600:
		return fmt.Sprintf("%dm %02ds", total/60, total%60)
	default:
		return fmt.Sprintf("%dh %02dm", total/3600, (total%3600)/60)
	}
}

// weeklyArtifactsSVG renders the 4-week artifact bar chart as inline
// SVG. Generated in Go (not scripted in the page) so the file stays
// JavaScript-free. Colors are hardcoded to match the template's light
// palette; the chart is static and print-friendly.
func weeklyArtifactsSVG(buckets []WeekBucket) string {
	const (
		width     = 640
		height    = 220
		padLeft   = 16
		padBottom = 36
		padTop    = 24
		barGap    = 24
	)
	if len(buckets) == 0 {
		return `<svg xmlns="http://www.w3.org/2000/svg" width="640" height="60" role="img" aria-label="No weekly data"><text x="16" y="36" fill="#5b6b7b" font-size="14">No weekly data</text></svg>`
	}

	maxVal := 1
	for _, b := range buckets {
		if b.Artifacts > maxVal {
			maxVal = b.Artifacts
		}
	}

	plotH := height - padTop - padBottom
	barW := (width - padLeft*2 - barGap*(len(buckets)-1)) / len(buckets)

	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="Test artifacts per week">`,
		width, height, width, height)
	// Baseline.
	fmt.Fprintf(&sb, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#dde4ea" stroke-width="1"/>`,
		padLeft, height-padBottom, width-padLeft, height-padBottom)

	for i, b := range buckets {
		x := padLeft + i*(barW+barGap)
		barH := 0
		if b.Artifacts > 0 {
			barH = b.Artifacts * plotH / maxVal
			if barH < 2 {
				barH = 2
			}
		}
		y := height - padBottom - barH
		if b.Artifacts > 0 {
			fmt.Fprintf(&sb, `<rect x="%d" y="%d" width="%d" height="%d" rx="3" fill="#0f6c5c"/>`, x, y, barW, barH)
		}
		// Value above the bar.
		fmt.Fprintf(&sb, `<text x="%d" y="%d" text-anchor="middle" font-size="13" font-weight="600" fill="#1c2733">%d</text>`,
			x+barW/2, y-6, b.Artifacts)
		// Week label under the axis.
		fmt.Fprintf(&sb, `<text x="%d" y="%d" text-anchor="middle" font-size="12" fill="#5b6b7b">%s</text>`,
			x+barW/2, height-padBottom+18, template.HTMLEscapeString(b.Week))
	}
	sb.WriteString(`</svg>`)
	return sb.String()
}
