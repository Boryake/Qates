package verify

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// eslintValidator runs ESLint on TS/JS files with JSON output.
// Only runs if ESLint is available — most teams don't have it installed
// globally, so we check for a project-local binary first.
type eslintValidator struct {
	runner      Runner
	projectRoot string
	timeout     time.Duration
}

func newESLintValidator(runner Runner, projectRoot string, timeout time.Duration) *eslintValidator {
	return &eslintValidator{runner: runner, projectRoot: projectRoot, timeout: timeout}
}

func (e *eslintValidator) Name() string    { return "eslint" }
func (e *eslintValidator) MinLevel() Level { return LevelMedium }

func (e *eslintValidator) Applies(f File) bool {
	return IsTypeScript(f) || IsJavaScript(f)
}

func (e *eslintValidator) Validate(ctx context.Context, f File) Result {
	res := Result{File: f.Path, Status: StatusPass}

	bin, ok := e.resolveESLint()
	if !ok {
		res.Status = StatusToolMissing
		res.Message = "eslint not found in project's node_modules/.bin or on PATH"
		return res
	}

	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()

	out := e.runner.Run(ctx, bin, "--format", "json", "--no-error-on-unmatched-pattern", f.Path)
	res.Duration = out.Duration

	if out.Err != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("eslint failed to run: %v", out.Err)
		return res
	}

	// ESLint exit codes: 0 = no problems, 1 = problems found, 2 = config error.
	// We use the JSON output regardless; the exit code is informational.
	issues, parseErr := parseESLintJSON(out.Stdout)
	if parseErr != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("unable to parse eslint output: %v", parseErr)
		return res
	}

	if len(issues) == 0 {
		return res
	}

	res.Status = StatusFail
	res.Message = fmt.Sprintf("%d lint problem(s)", len(issues))
	res.Issues = issues
	return res
}

func (e *eslintValidator) resolveESLint() (string, bool) {
	if e.projectRoot != "" {
		local := filepath.Join(e.projectRoot, "node_modules", ".bin", "eslint")
		if runtime.GOOS == "windows" {
			for _, candidate := range []string{local + ".cmd", local + ".ps1", local} {
				if _, err := exec.LookPath(candidate); err == nil {
					return candidate, true
				}
			}
		} else {
			if _, err := exec.LookPath(local); err == nil {
				return local, true
			}
		}
	}
	if p, err := exec.LookPath("eslint"); err == nil {
		return p, true
	}
	return "", false
}

// eslintFile is the shape of eslint's JSON output (one entry per file).
type eslintFile struct {
	FilePath string          `json:"filePath"`
	Messages []eslintMessage `json:"messages"`
}

type eslintMessage struct {
	RuleID   string `json:"ruleId"`
	Severity int    `json:"severity"`
	Message  string `json:"message"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
}

func parseESLintJSON(raw string) ([]Issue, error) {
	if raw == "" {
		return nil, nil
	}
	var files []eslintFile
	if err := json.Unmarshal([]byte(raw), &files); err != nil {
		return nil, err
	}
	var out []Issue
	for _, f := range files {
		for _, m := range f.Messages {
			// Severity 2 = error, 1 = warning. We include both but only errors
			// flip the file to "fail" — that happens in Validate based on len.
			// For now, treat any reported problem as an issue.
			out = append(out, Issue{
				Line:    m.Line,
				Column:  m.Column,
				Rule:    m.RuleID,
				Message: m.Message,
			})
		}
	}
	return out, nil
}
