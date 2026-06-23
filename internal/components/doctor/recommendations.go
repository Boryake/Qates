package doctor

import "github.com/FacundoPasqua/qates/internal/model"

func recommendationsForReport(r *Report) []Recommendation {
	has := toolSet(r.Tools)
	var recs []Recommendation

	if !r.QATES.Installed {
		recs = append(recs, Recommendation{
			Severity: "critical",
			Message:  "Install QATES before relying on agentic QA workflows",
			Command:  "qates install --agent claude-code --preset foundation",
		})
	}

	if !r.Enforcement.AllInSync() {
		recs = append(recs, Recommendation{
			Severity: "warn",
			Message:  "QATES enforcement drift detected; refresh Claude Code guards",
			Command:  "qates sync",
		})
	}

	if !r.Enforcement.TrackingAllInSync() {
		recs = append(recs, Recommendation{
			Severity: "warn",
			Message:  "Usage tracking is enabled but its hooks are missing; re-apply them",
			Command:  "qates sync",
		})
	}

	if containsLanguage(r.Stack, "JavaScript/TypeScript") {
		if has["node"] && !has["tsc"] {
			recs = append(recs, Recommendation{Severity: "warn", Message: "Install TypeScript to enable JS/TS type validation", Command: "npm install -D typescript"})
		}
		if has["node"] && !has["eslint"] {
			recs = append(recs, Recommendation{Severity: "warn", Message: "Install eslint to reach MEDIUM JS/TS verification", Command: "npm install -D eslint"})
		}
	}

	if stackHasFramework(r.Stack, model.FrameworkPlaywright) {
		if !has["playwright"] {
			recs = append(recs, Recommendation{Severity: "warn", Message: "Install Playwright test runner to reach FULL browser test discovery", Command: "npm install -D @playwright/test"})
		}
		if !mcpInstalled(r.MCP, "playwright") {
			recs = append(recs, Recommendation{Severity: "warn", Message: "Configure Playwright MCP so QA agents can inspect live browser state", Command: "qates install --agent claude-code --preset acceleration"})
		}
	}

	if stackHasFramework(r.Stack, model.FrameworkGoTest) || containsLanguage(r.Stack, "Go") {
		if !has["gofmt"] {
			recs = append(recs, Recommendation{Severity: "critical", Message: "Install gofmt to validate generated Go files"})
		}
		if !has["go"] {
			recs = append(recs, Recommendation{Severity: "critical", Message: "Install Go to enable test discovery for *_test.go files"})
		}
	}

	if stackHasFramework(r.Stack, model.FrameworkPytest) || containsLanguage(r.Stack, "Python") {
		if !has["python"] {
			recs = append(recs, Recommendation{Severity: "critical", Message: "Install Python to validate generated Python tests"})
		}
		if !has["ruff"] {
			recs = append(recs, Recommendation{Severity: "warn", Message: "Install ruff to add Python lint validation", Command: "python -m pip install ruff"})
		}
		if stackHasFramework(r.Stack, model.FrameworkPytest) && !has["pytest"] {
			recs = append(recs, Recommendation{Severity: "warn", Message: "Install pytest to reach FULL Python test collection", Command: "python -m pip install pytest"})
		}
	}

	if stackHasFramework(r.Stack, model.FrameworkPostman) && !has["newman"] {
		recs = append(recs, Recommendation{Severity: "warn", Message: "Install newman to report Postman CLI readiness", Command: "npm install -D newman"})
	}

	return recs
}

func mcpInstalled(checks []MCPCheck, name string) bool {
	for _, c := range checks {
		if c.Name == name && c.Installed {
			return true
		}
	}
	return false
}
