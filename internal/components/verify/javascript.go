package verify

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// jsValidator runs `node --check` on JavaScript files.
// This does syntax-only parsing, which is Level Light — no project setup
// required beyond having Node on PATH.
type jsValidator struct {
	runner  Runner
	timeout time.Duration
}

func newJSValidator(runner Runner, timeout time.Duration) *jsValidator {
	return &jsValidator{runner: runner, timeout: timeout}
}

func (j *jsValidator) Name() string    { return "node-check" }
func (j *jsValidator) MinLevel() Level { return LevelLight }

func (j *jsValidator) Applies(f File) bool {
	return IsJavaScript(f)
}

func (j *jsValidator) Validate(ctx context.Context, f File) Result {
	res := Result{File: f.Path, Status: StatusPass}

	if _, err := exec.LookPath("node"); err != nil {
		res.Status = StatusToolMissing
		res.Message = "node binary not found on PATH"
		return res
	}

	ctx, cancel := context.WithTimeout(ctx, j.timeout)
	defer cancel()

	out := j.runner.Run(ctx, "node", "--check", f.Path)
	res.Duration = out.Duration

	if out.Err != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("node --check failed to run: %v", out.Err)
		return res
	}

	if out.ExitCode == 0 {
		return res
	}

	res.Status = StatusFail
	res.Message = "syntax error"
	res.Issues = parseNodeCheckOutput(out.Stderr, f.Path)
	if len(res.Issues) == 0 {
		// Fallback: surface raw stderr so the user sees *something*.
		res.Issues = []Issue{{Message: strings.TrimSpace(out.Stderr)}}
	}
	return res
}

// parseNodeCheckOutput extracts line/column and message from node's stderr.
// Output looks like:
//
//	/path/to/file.js:12
//	  foo(( => {
//	       ^
//	SyntaxError: Unexpected token '=>'
//
// We grab the first "<file>:<line>" line and the first "SyntaxError:" line.
var nodeLocRE = regexp.MustCompile(`^(.+?):(\d+)(?::(\d+))?$`)

func parseNodeCheckOutput(stderr, filePath string) []Issue {
	var issues []Issue
	line := 0
	col := 0

	for _, raw := range strings.Split(stderr, "\n") {
		l := strings.TrimSpace(raw)
		if m := nodeLocRE.FindStringSubmatch(l); m != nil {
			// Match on file paths only when they look like ours (best-effort).
			if strings.Contains(l, filePath) || line == 0 {
				line, _ = strconv.Atoi(m[2])
				if len(m) > 3 && m[3] != "" {
					col, _ = strconv.Atoi(m[3])
				}
			}
			continue
		}
		if strings.HasPrefix(l, "SyntaxError:") || strings.HasPrefix(l, "Error:") {
			issues = append(issues, Issue{
				Line:    line,
				Column:  col,
				Message: l,
			})
			break
		}
	}
	return issues
}
