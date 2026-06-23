package doctor

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/FacundoPasqua/qates/internal/model"
)

func TestWriteHuman_FullReport(t *testing.T) {
	r := &Report{
		ProjectPath: "/tmp/proj",
		Stack: Stack{
			Languages:  []string{"JavaScript/TypeScript"},
			Frameworks: []model.FrameworkID{model.FrameworkPlaywright, model.FrameworkJest},
		},
		Tools: []ToolCheck{
			{Name: "node", Found: true, Version: "v20.11.0", Source: "global"},
			{Name: "tsc", Found: true, Version: "5.3.3", Source: "project"},
			{Name: "eslint", Found: false, Required: true},
		},
		QATES: QATESState{
			Installed:      true,
			Preset:         model.PresetAcceleration,
			Agents:         []model.AgentID{model.AgentClaudeCode},
			SkillsCount:    28,
			WorkflowsCount: 3,
		},
		MCP: []MCPCheck{
			{Name: "engram", Installed: true, Source: "Claude Code MCP config"},
		},
		VerifyLevel: "light",
		Score:       7,
		Recommendations: []Recommendation{
			{Severity: "warn", Message: "Install eslint to reach MEDIUM verification", Command: "npm install -D eslint"},
		},
		StartedAt:  time.Unix(0, 0),
		FinishedAt: time.Unix(1, 0),
	}

	var buf bytes.Buffer
	r.WriteHuman(&buf)
	out := buf.String()

	wants := []string{
		"QATES Doctor Report",
		"Project path:     /tmp/proj",
		"JavaScript/TypeScript",
		"playwright",
		"✓ node",
		"v20.11.0",
		"✓ tsc",
		"(project-local)",
		"✗ eslint",
		"required for verify --level medium",
		"preset: acceleration",
		"28 active",
		"✓ engram",
		"LIGHT",
		"Score: 7/10",
		"mostly ready",
		"Recommended actions:",
		"Install eslint",
	}
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("human output missing %q\n--- output ---\n%s", w, out)
		}
	}
}

func TestRecommendationsForReport(t *testing.T) {
	r := &Report{
		Stack: Stack{
			Languages:  []string{"JavaScript/TypeScript", "Python"},
			Frameworks: []model.FrameworkID{model.FrameworkPlaywright, model.FrameworkPytest},
		},
		Tools: []ToolCheck{
			{Name: "node", Found: true},
			{Name: "tsc", Found: true},
			{Name: "eslint", Found: false},
			{Name: "playwright", Found: false},
			{Name: "python", Found: true},
			{Name: "pytest", Found: false},
		},
		MCP: []MCPCheck{{Name: "playwright", Installed: false}},
		Enforcement: EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{Agent: model.AgentClaudeCode, Supported: true, InSync: false},
			},
		},
	}

	recs := recommendationsForReport(r)
	assertRecommendationContains(t, recs, "eslint")
	assertRecommendationContains(t, recs, "pytest")
	assertRecommendationContains(t, recs, "Playwright MCP")
	assertRecommendationContains(t, recs, "qates sync")
}

func TestWriteHuman_NotInstalled(t *testing.T) {
	r := &Report{
		ProjectPath: "/tmp/x",
		QATES:       QATESState{Installed: false},
		MCP:         []MCPCheck{{Name: "engram", Installed: false}},
		VerifyLevel: "none",
		Score:       0,
	}
	var buf bytes.Buffer
	r.WriteHuman(&buf)
	out := buf.String()

	if !strings.Contains(out, "not installed") {
		t.Errorf("expected 'not installed' hint, got:\n%s", out)
	}
	if !strings.Contains(out, "install stack tooling") {
		t.Errorf("expected stack tooling hint when level=none, got:\n%s", out)
	}
	if !strings.Contains(out, "not ready") {
		t.Errorf("score 0 should recommend 'not ready', got:\n%s", out)
	}
}

func TestWriteJSON_RoundTrip(t *testing.T) {
	r := &Report{
		ProjectPath: "/x",
		VerifyLevel: "medium",
		Score:       7,
		Tools: []ToolCheck{
			{Name: "node", Found: true, Version: "v20"},
		},
	}
	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}
	if parsed["verify_level"] != "medium" {
		t.Errorf("verify_level = %v, want medium", parsed["verify_level"])
	}
	if parsed["score"].(float64) != 7 {
		t.Errorf("score = %v, want 7", parsed["score"])
	}
}

func TestLevelDescription(t *testing.T) {
	cases := map[string]string{
		"full":   "FULL",
		"medium": "MEDIUM",
		"light":  "LIGHT",
		"none":   "install stack tooling",
		"":       "install stack tooling",
	}
	for in, contains := range cases {
		if got := levelDescription(in); !strings.Contains(got, contains) {
			t.Errorf("levelDescription(%q) = %q, want to contain %q", in, got, contains)
		}
	}
}

func TestWriteHuman_EnforcementInSync(t *testing.T) {
	// Compliant install — the section must render a single ✓ line per
	// agent with the "in sync" note. No drift details.
	r := &Report{
		ProjectPath: "/x",
		QATES:       QATESState{Installed: true, Preset: model.PresetAcceleration},
		Enforcement: EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{
					Agent:             model.AgentClaudeCode,
					Supported:         true,
					InSync:            true,
					ExpectedCommands:  []string{"qates guard qa-delegation"},
					InstalledCommands: []string{"qates guard qa-delegation"},
					Note:              "in sync (1 guard(s) installed)",
				},
			},
		},
	}
	var buf bytes.Buffer
	r.WriteHuman(&buf)
	out := buf.String()
	if !strings.Contains(out, "Enforcement (QATES guards):") {
		t.Errorf("missing enforcement header: %s", out)
	}
	if !strings.Contains(out, "✓ claude-code") {
		t.Errorf("missing in-sync checkmark for claude-code: %s", out)
	}
	if !strings.Contains(out, "in sync") {
		t.Errorf("missing 'in sync' note: %s", out)
	}
	// We must NOT dump the expected/installed lists in the happy path
	// — they're noise for the 99% case.
	if strings.Contains(out, "missing:") || strings.Contains(out, "extra:") {
		t.Errorf("in-sync output should not include missing/extra bullets: %s", out)
	}
}

func TestWriteHuman_EnforcementDriftListsMissingAndExtra(t *testing.T) {
	// Drift detected — the human output must name the commands so the
	// user knows exactly what `qates sync` will fix.
	r := &Report{
		ProjectPath: "/x",
		QATES:       QATESState{Installed: true, Preset: model.PresetAcceleration},
		Enforcement: EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{
					Agent:           model.AgentClaudeCode,
					Supported:       true,
					InSync:          false,
					MissingCommands: []string{"qates guard stop-audit"},
					ExtraCommands:   []string{"qates guard old-leftover"},
					Note:            "drift detected — 1 missing, 1 extra (run `qates sync`)",
				},
			},
		},
	}
	var buf bytes.Buffer
	r.WriteHuman(&buf)
	out := buf.String()
	if !strings.Contains(out, "✗ claude-code") {
		t.Errorf("missing drift X mark: %s", out)
	}
	if !strings.Contains(out, "drift detected") {
		t.Errorf("missing drift note: %s", out)
	}
	if !strings.Contains(out, "qates guard stop-audit") {
		t.Errorf("missing specific missing command: %s", out)
	}
	if !strings.Contains(out, "qates guard old-leftover") {
		t.Errorf("missing specific extra command: %s", out)
	}
	if !strings.Contains(out, "qates sync") {
		t.Errorf("drift note should instruct the fix: %s", out)
	}
}

func TestWriteHuman_EnforcementUnsupportedAgentIsNeutral(t *testing.T) {
	// Cursor/Windsurf/Gemini: the section must be informational, not
	// alarming. A ✗ here would be misleading — nothing is broken.
	r := &Report{
		ProjectPath: "/x",
		QATES:       QATESState{Installed: true, Preset: model.PresetAcceleration},
		Enforcement: EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{
					Agent:     model.AgentCursor,
					Supported: false,
					Note:      "not supported by this agent (no PreToolUse hooks)",
				},
			},
		},
	}
	var buf bytes.Buffer
	r.WriteHuman(&buf)
	out := buf.String()
	if strings.Contains(out, "✗ cursor") {
		t.Errorf("unsupported agent must NOT get a failure mark: %s", out)
	}
	if !strings.Contains(out, "not supported") {
		t.Errorf("missing 'not supported' explanation: %s", out)
	}
}

func TestWriteHuman_EnforcementNotApplicableWhenNotInstalled(t *testing.T) {
	// QATES not installed → no expected baseline → section says
	// "not applicable" instead of showing drift.
	r := &Report{
		ProjectPath: "/x",
		QATES:       QATESState{Installed: false},
		Enforcement: EnforcementSection{Checked: false},
	}
	var buf bytes.Buffer
	r.WriteHuman(&buf)
	out := buf.String()
	if !strings.Contains(out, "not applicable") {
		t.Errorf("expected 'not applicable' when QATES missing: %s", out)
	}
}

func TestEnforcementSection_AllInSync(t *testing.T) {
	tests := []struct {
		name string
		sec  EnforcementSection
		want bool
	}{
		{
			name: "unchecked",
			sec:  EnforcementSection{Checked: false},
			want: true,
		},
		{
			name: "one in-sync supported agent",
			sec: EnforcementSection{
				Checked: true,
				Statuses: []EnforcementStatus{
					{Agent: model.AgentClaudeCode, Supported: true, InSync: true},
				},
			},
			want: true,
		},
		{
			name: "one drifting supported agent",
			sec: EnforcementSection{
				Checked: true,
				Statuses: []EnforcementStatus{
					{Agent: model.AgentClaudeCode, Supported: true, InSync: false},
				},
			},
			want: false,
		},
		{
			name: "unsupported agent is not a failure",
			sec: EnforcementSection{
				Checked: true,
				Statuses: []EnforcementStatus{
					{Agent: model.AgentCursor, Supported: false, InSync: false},
				},
			},
			want: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.sec.AllInSync(); got != tc.want {
				t.Errorf("AllInSync = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRecommendation(t *testing.T) {
	cases := []struct {
		score int
		want  string
	}{
		{10, "ready for agentic QA"},
		{9, "ready for agentic QA"},
		{7, "mostly ready"},
		{4, "partial"},
		{0, "not ready"},
	}
	for _, c := range cases {
		if got := recommendation(&Report{Score: c.score}); !strings.Contains(got, c.want) {
			t.Errorf("recommendation(%d) = %q, want to contain %q", c.score, got, c.want)
		}
	}
}

// When QATES is already installed, the "partial" recommendation should not
// contradict the report by telling the user to run `qates install` — it
// should point them at `qates sync` instead.
func TestRecommendation_InstalledSuggestsSync(t *testing.T) {
	r := &Report{Score: 4, QATES: QATESState{Installed: true}}
	got := recommendation(r)
	if !strings.Contains(got, "qates sync") {
		t.Errorf("installed project should be told to sync, got %q", got)
	}
	if strings.Contains(got, "qates install") {
		t.Errorf("installed project should NOT be told to install again, got %q", got)
	}
}

// Not-installed case keeps the original behavior.
func TestRecommendation_NotInstalledSuggestsInstall(t *testing.T) {
	r := &Report{Score: 4, QATES: QATESState{Installed: false}}
	got := recommendation(r)
	if !strings.Contains(got, "qates install") {
		t.Errorf("uninstalled project should be told to install, got %q", got)
	}
}

func assertRecommendationContains(t *testing.T, recs []Recommendation, needle string) {
	t.Helper()
	for _, rec := range recs {
		if strings.Contains(rec.Message, needle) || strings.Contains(rec.Command, needle) {
			return
		}
	}
	t.Fatalf("recommendations missing %q: %+v", needle, recs)
}
