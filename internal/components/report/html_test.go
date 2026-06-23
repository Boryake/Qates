package report

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

// fixtureReport builds an AdoptionReport with a populated Usage section
// from the same synthetic jsonl fixture the aggregator tests use.
func fixtureReport(t *testing.T) *AdoptionReport {
	t.Helper()
	writeUsageFixture(t,
		`{"v":1,"ts":"2026-06-10T10:00:00Z","event":"tool_start","tool_use_id":"a1","agent":"qa-automator","session":"s1","project":"demo"}`,
		`{"v":1,"ts":"2026-06-10T10:01:00Z","event":"tool_end","tool_use_id":"a1","agent":"qa-automator","session":"s1","project":"demo"}`,
		`{"v":1,"ts":"2026-06-03T10:00:00Z","event":"artifact","kind":"test_file","ext":".spec.ts","agent":"qa-automator","session":"s1","project":"demo"}`,
		`{"v":1,"ts":"2026-05-20T10:00:00Z","event":"artifact","kind":"test_file","ext":".spec.ts","agent":"qa-automator","session":"s1","project":"demo"}`,
		`{"v":1,"ts":"2026-06-10T11:03:00Z","event":"test_run","runner":"playwright","session":"s1","project":"demo"}`,
	)
	rep := &AdoptionReport{
		GeneratedAt:   reportNow,
		ProjectPath:   "/Users/dev/GitHub/demo",
		Installed:     true,
		Preset:        "optimization",
		AdoptionLevel: "active",
	}
	rep.Usage = ReadUsage(reportNow, ViolationsSummary{Last30Days: 1})
	if rep.Usage == nil {
		t.Fatal("fixture produced no usage summary")
	}
	return rep
}

func renderHTML(t *testing.T, rep *AdoptionReport) string {
	t.Helper()
	var buf bytes.Buffer
	if err := rep.WriteHTML(&buf); err != nil {
		t.Fatalf("WriteHTML: %v", err)
	}
	return buf.String()
}

func TestWriteHTML_ContainsExpectedSections(t *testing.T) {
	html := renderHTML(t, fixtureReport(t))

	for _, want := range []string{
		// Header: project, period, preset, adoption badge.
		"Project: demo",
		"Period: Last 30 days",
		"Preset: optimization",
		`<span class="badge">active</span>`,
		// Cards.
		"Test artifacts generated (30d)",
		"QA delegations (30d)", // no test outcomes recorded → fallback card
		"Mean task duration (30d)",
		"measured, not estimated",
		"Delegation rate (30d)",
		// Chart + table sections.
		"Test artifacts per week (last 4 full weeks)",
		"<svg",
		"Per-agent activity (last 30 days)",
		"qa-automator",
		// Fixture values: 2 artifacts in 30d, 1m mean duration,
		// rate 2/(2+1)... wait: delegations=1, violations=1 → 50%.
		"1m 00s",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML missing %q", want)
		}
	}
	if !strings.Contains(html, "50%") {
		t.Errorf("HTML missing delegation rate 50%% (1 delegation vs 1 violation)")
	}
}

func TestWriteHTML_SelfContainedNoScriptsNoExternalResources(t *testing.T) {
	html := strings.ToLower(renderHTML(t, fixtureReport(t)))

	if strings.Contains(html, "<script") {
		t.Error("HTML contains a <script> tag — report must be JavaScript-free")
	}
	// No external resource references: src=, href=, url(...) pointing at
	// http(s) or protocol-relative URLs. The only attribute-like http
	// string allowed is the SVG xmlns.
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`src\s*=\s*["']?https?:`),
		regexp.MustCompile(`href\s*=\s*["']?(https?:)?//`),
		regexp.MustCompile(`url\(\s*["']?https?:`),
		regexp.MustCompile(`@import`),
		regexp.MustCompile(`<link`),
		regexp.MustCompile(`<iframe`),
	} {
		if re.MatchString(html) {
			t.Errorf("HTML references an external resource (matched %s)", re)
		}
	}
}

func TestWriteHTML_NoTimeSavedMetric(t *testing.T) {
	html := strings.ToLower(renderHTML(t, fixtureReport(t)))
	for _, banned := range []string{"time saved", "hours saved", "savings", "roi"} {
		if strings.Contains(html, banned) {
			t.Errorf("HTML contains banned estimate language %q", banned)
		}
	}
}

func TestWriteHTML_DeterministicOutput(t *testing.T) {
	rep := fixtureReport(t)
	first := renderHTML(t, rep)
	second := renderHTML(t, rep)
	if first != second {
		t.Error("WriteHTML is not deterministic for the same report")
	}
	// The report's generation timestamp must not be embedded — re-runs
	// over the same data must produce identical files.
	if strings.Contains(first, "2026-06-11") {
		t.Error("HTML embeds the generation timestamp")
	}
}

func TestWriteHTML_EmptyStateExplainsHowToEnable(t *testing.T) {
	rep := &AdoptionReport{
		ProjectPath:   "/Users/dev/GitHub/demo",
		Installed:     true,
		Preset:        "foundation",
		AdoptionLevel: "partial",
		Usage:         nil,
	}
	html := renderHTML(t, rep)
	for _, want := range []string{
		"Project: demo",
		`<span class="badge">partial</span>`,
		"No usage data recorded yet",
		"--usage-tracking",
		"qates track status",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("empty-state HTML missing %q", want)
		}
	}
	if strings.Contains(html, "Per-agent activity") {
		t.Error("empty-state HTML renders the per-agent table")
	}
}

func TestWeeklyArtifactsSVG_BarsScaleWithValues(t *testing.T) {
	svg := weeklyArtifactsSVG([]WeekBucket{
		{Week: "2026-W20", Artifacts: 1},
		{Week: "2026-W21", Artifacts: 4},
		{Week: "2026-W22", Artifacts: 0},
		{Week: "2026-W23", Artifacts: 2},
	})
	for _, want := range []string{"<svg", "2026-W20", "2026-W23", "</svg>"} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG missing %q", want)
		}
	}
	// Zero-count weeks get a label but no rect.
	if got := strings.Count(svg, "<rect"); got != 3 {
		t.Errorf("SVG has %d bars, want 3 (zero weeks draw no bar)", got)
	}
}

func TestFormatSeconds(t *testing.T) {
	cases := map[float64]string{
		0:    "—",
		45:   "45s",
		90:   "1m 30s",
		3725: "1h 02m",
	}
	for in, want := range cases {
		if got := formatSeconds(in); got != want {
			t.Errorf("formatSeconds(%v) = %q, want %q", in, got, want)
		}
	}
}
