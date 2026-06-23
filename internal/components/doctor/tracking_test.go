package doctor

import (
	"strings"
	"testing"
)

// Usage-tracking hooks ("qates track …") are opt-in: doctor checks
// them only when state.json has usage_tracking=true, and must stay
// silent about them when the flag is false (uninstall owns removal,
// present-but-disabled hooks are not drift). These tests mirror the
// enforcement drift tests one level up the stack.

// trackingBase mirrors the 10/10 report used by the enforcement drift
// penalty test so the "-1" isolation stays explicit.
func trackingBase() *Report {
	return &Report{
		Stack: Stack{Languages: []string{"TypeScript"}},
		Tools: []ToolCheck{
			{Name: "node", Found: true},
			{Name: "tsc", Found: true},
			{Name: "eslint", Found: true},
			{Name: "playwright", Found: true},
			{Name: "git", Found: true},
		},
		QATES: QATESState{Installed: true},
		MCP:   []MCPCheck{{Name: "engram", Installed: true}},
	}
}

func TestComputeScore_TrackingDriftPenalty(t *testing.T) {
	t.Run("tracking checked + in sync → no penalty", func(t *testing.T) {
		r := trackingBase()
		r.Enforcement = EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{Agent: "claude-code", Supported: true, InSync: true,
					TrackingChecked: true, TrackingInSync: true},
			},
		}
		if s := computeScore(r); s != 10 {
			t.Errorf("in-sync score = %d, want 10", s)
		}
	})

	t.Run("tracking checked + missing hooks → -1", func(t *testing.T) {
		r := trackingBase()
		r.Enforcement = EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{Agent: "claude-code", Supported: true, InSync: true,
					TrackingChecked: true, TrackingInSync: false,
					MissingTrackingCommands: []string{"qates track pre-tool-use"}},
			},
		}
		if s := computeScore(r); s != 9 {
			t.Errorf("tracking drift score = %d, want 9", s)
		}
	})

	t.Run("guard drift + tracking drift → single -1, not -2", func(t *testing.T) {
		// Both families out of sync is one "settings drifted, run
		// qates sync" failure, not two — same fix, same penalty.
		r := trackingBase()
		r.Enforcement = EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{Agent: "claude-code", Supported: true, InSync: false,
					MissingCommands: []string{"qates guard qa-delegation"},
					TrackingChecked: true, TrackingInSync: false,
					MissingTrackingCommands: []string{"qates track pre-tool-use"}},
			},
		}
		if s := computeScore(r); s != 9 {
			t.Errorf("double drift score = %d, want 9 (single penalty)", s)
		}
	})

	t.Run("tracking disabled → hooks state never penalised", func(t *testing.T) {
		// UsageTracking=false → statusFor leaves TrackingChecked false,
		// regardless of what's in settings.json. No penalty may fire.
		r := trackingBase()
		r.Enforcement = EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{Agent: "claude-code", Supported: true, InSync: true},
			},
		}
		if s := computeScore(r); s != 10 {
			t.Errorf("tracking-disabled score = %d, want 10", s)
		}
	})
}

func TestEnforcementSection_TrackingAllInSync(t *testing.T) {
	cases := []struct {
		name string
		sec  EnforcementSection
		want bool
	}{
		{name: "not checked section", sec: EnforcementSection{Checked: false}, want: true},
		{name: "tracking unchecked everywhere", sec: EnforcementSection{
			Checked:  true,
			Statuses: []EnforcementStatus{{Agent: "claude-code", Supported: true, InSync: true}},
		}, want: true},
		{name: "checked and in sync", sec: EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{Agent: "claude-code", Supported: true, TrackingChecked: true, TrackingInSync: true},
			},
		}, want: true},
		{name: "checked and missing", sec: EnforcementSection{
			Checked: true,
			Statuses: []EnforcementStatus{
				{Agent: "claude-code", Supported: true, TrackingChecked: true, TrackingInSync: false},
			},
		}, want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.sec.TrackingAllInSync(); got != c.want {
				t.Errorf("TrackingAllInSync() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestRecommendationsForReport_TrackingDriftWarns(t *testing.T) {
	r := trackingBase()
	r.Enforcement = EnforcementSection{
		Checked: true,
		Statuses: []EnforcementStatus{
			{Agent: "claude-code", Supported: true, InSync: true,
				TrackingChecked: true, TrackingInSync: false,
				MissingTrackingCommands: []string{"qates track pre-tool-use"}},
		},
	}
	recs := recommendationsForReport(r)
	var found bool
	for _, rec := range recs {
		if strings.Contains(rec.Message, "Usage tracking") {
			found = true
			if rec.Severity != "warn" {
				t.Errorf("tracking rec severity = %q, want warn", rec.Severity)
			}
			if rec.Command != "qates sync" {
				t.Errorf("tracking rec command = %q, want `qates sync`", rec.Command)
			}
		}
	}
	if !found {
		t.Errorf("expected a usage-tracking recommendation, got %+v", recs)
	}
}

func TestWriteHuman_TrackingDriftRendered(t *testing.T) {
	r := trackingBase()
	r.Enforcement = EnforcementSection{
		Checked: true,
		Statuses: []EnforcementStatus{
			{Agent: "claude-code", Supported: true, InSync: true,
				Note:            "in sync (3 guard(s) installed)",
				TrackingChecked: true, TrackingInSync: false,
				MissingTrackingCommands: []string{"qates track pre-tool-use", "qates track post-tool-use"},
				TrackingNote:            "drift detected — 2 missing, 0 extra (run `qates sync`)"},
		},
	}
	var b strings.Builder
	r.WriteHuman(&b)
	out := b.String()

	if !strings.Contains(out, "usage tracking: drift detected") {
		t.Errorf("human output missing tracking drift line:\n%s", out)
	}
	if !strings.Contains(out, "qates track pre-tool-use") {
		t.Errorf("human output missing the missing-hook list:\n%s", out)
	}
	// Tracking drift alone must flip the agent's mark to ✗ — the user
	// scanning the checklist needs to see something is wrong.
	if !strings.Contains(out, "✗ claude-code") {
		t.Errorf("agent line should be marked ✗ on tracking drift:\n%s", out)
	}
}

func TestWriteHuman_TrackingHiddenWhenNotChecked(t *testing.T) {
	// UsageTracking=false: no tracking line at all — present hooks are
	// not drift and absent hooks are not a gap.
	r := trackingBase()
	r.Enforcement = EnforcementSection{
		Checked: true,
		Statuses: []EnforcementStatus{
			{Agent: "claude-code", Supported: true, InSync: true, Note: "in sync (3 guard(s) installed)"},
		},
	}
	var b strings.Builder
	r.WriteHuman(&b)
	if strings.Contains(b.String(), "usage tracking") {
		t.Errorf("tracking line rendered although tracking was not checked:\n%s", b.String())
	}
}
