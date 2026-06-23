package doctor

// computeScore rolls up the report into a 0-10 readiness score.
//
// Breakdown (max 10):
//
//	stack detected:            +2  (languages or frameworks)
//	tools: verify-medium ready +3  (node + tsc + eslint)
//	tools: verify-full ready   +1  (playwright on top)
//	QATES installed            +2
//	MCP engram configured      +1
//	git available (for hooks)  +1
//	enforcement drift           -1 (only when a supported agent is out of sync)
//
// The score is advisory — tool-missing never hard-fails the report, same
// philosophy as `qates verify`. Enforcement drift is penalised (not
// rewarded) because "in sync" is the default state produced by a fresh
// install; losing a point is the signal that something changed out of
// band and `qates sync` needs to run.
func computeScore(r *Report) int {
	score := 0

	if len(r.Stack.Frameworks) > 0 || len(r.Stack.Languages) > 0 {
		score += 2
	}

	has := toolSet(r.Tools)
	if hasVerifyMedium(r.Stack, has) {
		score += 3
	}
	if hasVerifyFull(r.Stack, has) {
		score++
	}

	if r.QATES.Installed {
		score += 2
	}

	for _, m := range r.MCP {
		if m.Name == "engram" && m.Installed {
			score++
		}
	}

	if has["git"] {
		score++
	}

	// Enforcement drift penalty. AllInSync() returns true when the
	// section wasn't checked (QATES not installed) or when every
	// supported adapter matches its preset baseline, so this only
	// fires on the real failure case: a supported adapter with
	// missing/extra guards. Tracking drift (usage_tracking=true but
	// "qates track" hooks missing) is the same failure class — state
	// promises a hook family that settings.json doesn't deliver — so
	// it shares the single -1 rather than stacking a second penalty.
	// We never go below zero — doctor is a diagnostic, not a punishment.
	if !r.Enforcement.AllInSync() || !r.Enforcement.TrackingAllInSync() {
		score--
	}
	if score < 0 {
		score = 0
	}

	if score > 10 {
		score = 10
	}
	return score
}

func hasVerifyMedium(stack Stack, has map[string]bool) bool {
	if has["node"] && has["tsc"] && has["eslint"] {
		return true
	}
	if (stackHasFramework(stack, "go-test") || containsLanguage(stack, "Go")) && has["gofmt"] {
		return true
	}
	if (stackHasFramework(stack, "pytest") || containsLanguage(stack, "Python")) && has["python"] {
		return true
	}
	return false
}

func hasVerifyFull(stack Stack, has map[string]bool) bool {
	if has["playwright"] && has["node"] && has["tsc"] && has["eslint"] {
		return true
	}
	if (stackHasFramework(stack, "go-test") || containsLanguage(stack, "Go")) && has["go"] && has["gofmt"] {
		return true
	}
	if (stackHasFramework(stack, "pytest") || containsLanguage(stack, "Python")) && has["python"] && has["pytest"] {
		return true
	}
	return false
}

func toolSet(tools []ToolCheck) map[string]bool {
	out := make(map[string]bool, len(tools))
	for _, t := range tools {
		if t.Found {
			out[t.Name] = true
		}
	}
	return out
}
