package report

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/FacundoPasqua/qates/internal/components/usage"
)

// UsageSummary is the aggregated view of ~/.qates/usage.jsonl that the
// adoption report embeds. Every number here is MEASURED from recorded
// events — QATES deliberately reports no estimated "time saved".
type UsageSummary struct {
	Path        string      `json:"path"`
	EventsTotal int         `json:"events_total"`
	Last7Days   UsageWindow `json:"last_7_days"`
	Last30Days  UsageWindow `json:"last_30_days"`
	// WeeklyArtifacts covers the last 4 FULL ISO weeks (the current
	// partial week is excluded so the bars are comparable), oldest
	// first.
	WeeklyArtifacts []WeekBucket `json:"weekly_artifacts"`
}

// UsageWindow aggregates events whose timestamp falls within the
// window ending at the report's reference time.
type UsageWindow struct {
	Delegations int `json:"delegations"`
	Artifacts   int `json:"artifacts"`
	TestRuns    int `json:"test_runs"`
	// TestRunsWithOutcome / TestRunsPassed support a pass-rate metric
	// when test_run events carry a success field. The current capture
	// omits success (the Bash hook payload exposes no exit status —
	// see internal/components/usage), so these stay 0 until the
	// payload schema grows one.
	TestRunsWithOutcome int `json:"test_runs_with_outcome,omitempty"`
	TestRunsPassed      int `json:"test_runs_passed,omitempty"`
	// DelegationRate = delegations / (delegations + guard violations
	// in the same window). Nil when the denominator is zero.
	DelegationRate *float64     `json:"delegation_rate,omitempty"`
	Agents         []AgentUsage `json:"agents,omitempty"`
}

// AgentUsage is the per-qa-agent rollup inside a window.
type AgentUsage struct {
	Agent       string `json:"agent"`
	Delegations int    `json:"delegations"`
	Artifacts   int    `json:"artifacts"`
	// Durations come from pairing tool_start/tool_end events on
	// tool_use_id. Only pairs with non-negative deltas count —
	// clock-skewed pairs are dropped, unpaired events contribute to
	// Delegations but not to durations.
	DurationsMeasured     int     `json:"durations_measured,omitempty"`
	MeanDurationSeconds   float64 `json:"mean_duration_seconds,omitempty"`
	MedianDurationSeconds float64 `json:"median_duration_seconds,omitempty"`
}

// WeekBucket is one ISO week's artifact count for the bar chart.
type WeekBucket struct {
	Week      string `json:"week"` // e.g. "2026-W22"
	Artifacts int    `json:"artifacts"`
}

// delegationRecord is the intermediate pairing result: one qa-*
// delegation with an anchor timestamp and an optional measured
// duration.
type delegationRecord struct {
	agent    string
	at       time.Time
	duration time.Duration
	measured bool
}

// ReadUsage parses the usage log and aggregates it relative to now.
// Returns nil when the log is missing or holds no parseable events —
// the adoption report omits the section entirely in that case.
// Malformed lines are skipped (the log is append-only telemetry; one
// torn write must not invalidate the rest).
func ReadUsage(now time.Time, violations ViolationsSummary) *UsageSummary {
	path := usage.LogPath()
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var events []usage.Event
	var stamps []time.Time
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var ev usage.Event
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		ts, err := time.Parse(time.RFC3339, ev.TS)
		if err != nil {
			continue
		}
		events = append(events, ev)
		stamps = append(stamps, ts)
	}
	if len(events) == 0 {
		return nil
	}

	delegations, artifacts, testRuns := correlate(events, stamps)

	out := &UsageSummary{
		Path:        path,
		EventsTotal: len(events),
		Last7Days:   buildWindow(now, 7*24*time.Hour, delegations, artifacts, testRuns, violations.Last7Days),
		Last30Days:  buildWindow(now, 30*24*time.Hour, delegations, artifacts, testRuns, violations.Last30Days),
	}
	out.WeeklyArtifacts = weeklyArtifacts(now, artifacts)
	return out
}

// timedEvent anchors a non-delegation event to its parsed timestamp.
type timedEvent struct {
	ev usage.Event
	at time.Time
}

// correlate pairs tool_start/tool_end on tool_use_id and splits the
// rest into artifact and test_run streams. Pairing rules:
//
//   - start+end with the same tool_use_id → one delegation anchored at
//     the start, with a measured duration when end >= start (a negative
//     delta means clock skew; the delegation still counts, the duration
//     doesn't).
//   - unpaired start → one delegation, no duration.
//   - end without a start → one delegation anchored at the end, no
//     duration (the start line was lost or rotated away).
func correlate(events []usage.Event, stamps []time.Time) (delegations []delegationRecord, artifacts, testRuns []timedEvent) {
	type openStart struct {
		agent string
		at    time.Time
	}
	open := map[string]openStart{}

	for i, ev := range events {
		at := stamps[i]
		switch ev.Event {
		case "tool_start":
			if ev.ToolUseID == "" {
				delegations = append(delegations, delegationRecord{agent: ev.Agent, at: at})
				continue
			}
			open[ev.ToolUseID] = openStart{agent: ev.Agent, at: at}
		case "tool_end":
			start, ok := open[ev.ToolUseID]
			if !ok || ev.ToolUseID == "" {
				delegations = append(delegations, delegationRecord{agent: ev.Agent, at: at})
				continue
			}
			delete(open, ev.ToolUseID)
			rec := delegationRecord{agent: start.agent, at: start.at}
			if d := at.Sub(start.at); d >= 0 {
				rec.duration = d
				rec.measured = true
			}
			delegations = append(delegations, rec)
		case "artifact":
			artifacts = append(artifacts, timedEvent{ev: ev, at: at})
		case "test_run":
			testRuns = append(testRuns, timedEvent{ev: ev, at: at})
		}
	}
	// Leftover starts never saw their end (session crashed, log
	// rotated): still real delegations.
	for _, s := range open {
		delegations = append(delegations, delegationRecord{agent: s.agent, at: s.at})
	}
	return delegations, artifacts, testRuns
}

// inWindow reports whether at falls inside the window ending at now.
// The age must be non-negative: a future timestamp (clock skew) never
// lands in any window.
func inWindow(now, at time.Time, span time.Duration) bool {
	age := now.Sub(at)
	return age >= 0 && age <= span
}

func buildWindow(now time.Time, span time.Duration, delegations []delegationRecord, artifacts, testRuns []timedEvent, violationCount int) UsageWindow {
	w := UsageWindow{}
	perAgent := map[string]*AgentUsage{}
	durations := map[string][]time.Duration{}

	agentOf := func(name string) *AgentUsage {
		key := name
		if key == "" {
			key = "(unattributed)"
		}
		if a, ok := perAgent[key]; ok {
			return a
		}
		a := &AgentUsage{Agent: key}
		perAgent[key] = a
		return a
	}

	for _, d := range delegations {
		if !inWindow(now, d.at, span) {
			continue
		}
		w.Delegations++
		a := agentOf(d.agent)
		a.Delegations++
		if d.measured {
			durations[a.Agent] = append(durations[a.Agent], d.duration)
		}
	}
	for _, t := range artifacts {
		if !inWindow(now, t.at, span) {
			continue
		}
		w.Artifacts++
		agentOf(t.ev.Agent).Artifacts++
	}
	for _, t := range testRuns {
		if !inWindow(now, t.at, span) {
			continue
		}
		w.TestRuns++
		if t.ev.Success != nil {
			w.TestRunsWithOutcome++
			if *t.ev.Success {
				w.TestRunsPassed++
			}
		}
	}

	for agent, ds := range durations {
		a := perAgent[agent]
		a.DurationsMeasured = len(ds)
		a.MeanDurationSeconds = meanSeconds(ds)
		a.MedianDurationSeconds = medianSeconds(ds)
	}

	if denom := w.Delegations + violationCount; denom > 0 {
		rate := float64(w.Delegations) / float64(denom)
		w.DelegationRate = &rate
	}

	names := make([]string, 0, len(perAgent))
	for name := range perAgent {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w.Agents = append(w.Agents, *perAgent[name])
	}
	return w
}

// weeklyArtifacts buckets artifact events into the last 4 full ISO
// weeks before the week containing now, oldest first. Weeks with no
// artifacts are present with a zero count so the chart axis is stable.
func weeklyArtifacts(now time.Time, artifacts []timedEvent) []WeekBucket {
	currentWeekStart := isoWeekStart(now)
	buckets := make([]WeekBucket, 0, 4)
	index := map[string]int{}
	for i := 4; i >= 1; i-- {
		start := currentWeekStart.AddDate(0, 0, -7*i)
		label := isoWeekLabel(start)
		index[label] = len(buckets)
		buckets = append(buckets, WeekBucket{Week: label})
	}
	for _, t := range artifacts {
		label := isoWeekLabel(t.at)
		if i, ok := index[label]; ok {
			buckets[i].Artifacts++
		}
	}
	return buckets
}

// isoWeekStart returns the Monday 00:00 UTC of the ISO week containing t.
func isoWeekStart(t time.Time) time.Time {
	t = t.UTC()
	weekday := int(t.Weekday())
	if weekday == 0 { // Sunday is day 7 in ISO
		weekday = 7
	}
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return day.AddDate(0, 0, -(weekday - 1))
}

func isoWeekLabel(t time.Time) string {
	year, week := t.UTC().ISOWeek()
	return fmt.Sprintf("%d-W%02d", year, week)
}

func meanSeconds(ds []time.Duration) float64 {
	if len(ds) == 0 {
		return 0
	}
	var total time.Duration
	for _, d := range ds {
		total += d
	}
	return total.Seconds() / float64(len(ds))
}

func medianSeconds(ds []time.Duration) float64 {
	if len(ds) == 0 {
		return 0
	}
	sorted := make([]time.Duration, len(ds))
	copy(sorted, ds)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid].Seconds()
	}
	return (sorted[mid-1].Seconds() + sorted[mid].Seconds()) / 2
}
