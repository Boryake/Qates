package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FacundoPasqua/qates/internal/components/usage"
)

// reportNow is the fixed reference time every usage test aggregates
// against: Thursday 2026-06-11 (ISO week 24).
var reportNow = time.Date(2026, 6, 11, 12, 0, 0, 0, time.UTC)

// writeUsageFixture points QATES_USAGE_LOG at a temp file holding the
// given JSONL content.
func writeUsageFixture(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "usage.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	t.Setenv(usage.LogEnv, path)
	return path
}

func TestReadUsage_NoFileReturnsNil(t *testing.T) {
	t.Setenv(usage.LogEnv, filepath.Join(t.TempDir(), "missing.jsonl"))
	if got := ReadUsage(reportNow, ViolationsSummary{}); got != nil {
		t.Fatalf("ReadUsage with missing file = %+v, want nil", got)
	}
}

func TestReadUsage_PairsDurationsAndAggregates(t *testing.T) {
	writeUsageFixture(t,
		// qa-automator: 2 paired delegations, 60s and 120s.
		`{"v":1,"ts":"2026-06-10T10:00:00Z","event":"tool_start","tool_use_id":"a1","agent":"qa-automator","session":"s1","project":"demo"}`,
		`{"v":1,"ts":"2026-06-10T10:01:00Z","event":"tool_end","tool_use_id":"a1","agent":"qa-automator","session":"s1","project":"demo"}`,
		`{"v":1,"ts":"2026-06-10T11:00:00Z","event":"tool_start","tool_use_id":"a2","agent":"qa-automator","session":"s1","project":"demo"}`,
		`{"v":1,"ts":"2026-06-10T11:02:00Z","event":"tool_end","tool_use_id":"a2","agent":"qa-automator","session":"s1","project":"demo"}`,
		// qa-analyst: unpaired start (no duration, still a delegation).
		`{"v":1,"ts":"2026-06-09T09:00:00Z","event":"tool_start","tool_use_id":"b1","agent":"qa-analyst","session":"s2","project":"demo"}`,
		// artifacts and a test run.
		`{"v":1,"ts":"2026-06-10T10:00:30Z","event":"artifact","kind":"test_file","ext":".spec.ts","agent":"qa-automator","session":"s1","project":"demo"}`,
		`{"v":1,"ts":"2026-06-10T11:01:00Z","event":"artifact","kind":"test_file","ext":".spec.ts","agent":"qa-automator","session":"s1","project":"demo"}`,
		`{"v":1,"ts":"2026-06-10T11:03:00Z","event":"test_run","runner":"playwright","session":"s1","project":"demo"}`,
	)

	got := ReadUsage(reportNow, ViolationsSummary{Last7Days: 1, Last30Days: 1})
	if got == nil {
		t.Fatal("ReadUsage = nil, want summary")
	}
	if got.EventsTotal != 8 {
		t.Errorf("EventsTotal = %d, want 8", got.EventsTotal)
	}
	w := got.Last7Days
	if w.Delegations != 3 || w.Artifacts != 2 || w.TestRuns != 1 {
		t.Errorf("7d window = %d delegations / %d artifacts / %d test runs, want 3/2/1",
			w.Delegations, w.Artifacts, w.TestRuns)
	}
	if w.DelegationRate == nil || *w.DelegationRate != 0.75 {
		t.Errorf("DelegationRate = %v, want 0.75 (3 delegations vs 1 violation)", w.DelegationRate)
	}

	var automator *AgentUsage
	for i := range w.Agents {
		if w.Agents[i].Agent == "qa-automator" {
			automator = &w.Agents[i]
		}
	}
	if automator == nil {
		t.Fatalf("qa-automator missing from agents: %+v", w.Agents)
	}
	if automator.Delegations != 2 || automator.Artifacts != 2 || automator.DurationsMeasured != 2 {
		t.Errorf("qa-automator = %+v, want 2 delegations / 2 artifacts / 2 measured", automator)
	}
	if automator.MeanDurationSeconds != 90 {
		t.Errorf("mean duration = %v, want 90s", automator.MeanDurationSeconds)
	}
	if automator.MedianDurationSeconds != 90 {
		t.Errorf("median duration = %v, want 90s", automator.MedianDurationSeconds)
	}
}

func TestReadUsage_ToleratesMalformedAndSkewedLines(t *testing.T) {
	writeUsageFixture(t,
		`this is not json`,
		`{"v":1,"ts":"not-a-time","event":"artifact"}`,
		`{"truncated`,
		// Clock-skewed pair: end BEFORE start. Delegation counts, the
		// negative duration does not.
		`{"v":1,"ts":"2026-06-10T10:05:00Z","event":"tool_start","tool_use_id":"skew","agent":"qa-ops"}`,
		`{"v":1,"ts":"2026-06-10T10:00:00Z","event":"tool_end","tool_use_id":"skew","agent":"qa-ops"}`,
		// Future-dated artifact (machine clock jumped): not in any window.
		`{"v":1,"ts":"2027-01-01T00:00:00Z","event":"artifact","kind":"test_file","ext":".py"}`,
		// End without a start: still a delegation.
		`{"v":1,"ts":"2026-06-10T12:00:00Z","event":"tool_end","tool_use_id":"orphan","agent":"qa-reviewer"}`,
	)

	got := ReadUsage(reportNow, ViolationsSummary{})
	if got == nil {
		t.Fatal("ReadUsage = nil, want summary (malformed lines must be skipped, not fatal)")
	}
	if got.EventsTotal != 4 {
		t.Errorf("EventsTotal = %d, want 4 (3 malformed lines skipped)", got.EventsTotal)
	}
	w := got.Last7Days
	if w.Delegations != 2 {
		t.Errorf("Delegations = %d, want 2 (skewed pair + orphan end)", w.Delegations)
	}
	if w.Artifacts != 0 {
		t.Errorf("Artifacts = %d, want 0 (future-dated artifact must not count)", w.Artifacts)
	}
	for _, a := range w.Agents {
		if a.Agent == "qa-ops" && a.DurationsMeasured != 0 {
			t.Errorf("qa-ops DurationsMeasured = %d, want 0 (negative delta dropped)", a.DurationsMeasured)
		}
	}
}

func TestReadUsage_WeeklyArtifactsBucketsLastFourFullWeeks(t *testing.T) {
	// reportNow is Thursday of ISO week 24, 2026. Full weeks 20-23 are
	// the chart range; the current week (24) and older weeks are out.
	writeUsageFixture(t,
		`{"v":1,"ts":"2026-05-13T10:00:00Z","event":"artifact","ext":".go"}`, // week 20
		`{"v":1,"ts":"2026-05-20T10:00:00Z","event":"artifact","ext":".go"}`, // week 21
		`{"v":1,"ts":"2026-05-21T10:00:00Z","event":"artifact","ext":".go"}`, // week 21
		`{"v":1,"ts":"2026-06-03T10:00:00Z","event":"artifact","ext":".go"}`, // week 23
		`{"v":1,"ts":"2026-06-10T10:00:00Z","event":"artifact","ext":".go"}`, // week 24 (current, excluded)
		`{"v":1,"ts":"2026-04-01T10:00:00Z","event":"artifact","ext":".go"}`, // week 14 (too old)
	)

	got := ReadUsage(reportNow, ViolationsSummary{})
	if got == nil {
		t.Fatal("ReadUsage = nil")
	}
	want := []WeekBucket{
		{Week: "2026-W20", Artifacts: 1},
		{Week: "2026-W21", Artifacts: 2},
		{Week: "2026-W22", Artifacts: 0},
		{Week: "2026-W23", Artifacts: 1},
	}
	if len(got.WeeklyArtifacts) != len(want) {
		t.Fatalf("WeeklyArtifacts = %+v, want %+v", got.WeeklyArtifacts, want)
	}
	for i := range want {
		if got.WeeklyArtifacts[i] != want[i] {
			t.Errorf("bucket %d = %+v, want %+v", i, got.WeeklyArtifacts[i], want[i])
		}
	}
}

func TestReadUsage_EmptyFileReturnsNil(t *testing.T) {
	writeUsageFixture(t, "", "   ")
	if got := ReadUsage(reportNow, ViolationsSummary{}); got != nil {
		t.Fatalf("ReadUsage on blank file = %+v, want nil", got)
	}
}
