package verify

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// gofmtValidator runs `gofmt -l <file>`. This is a light, no-side-effect
// formatting/syntax check: gofmt exits non-zero for malformed Go and prints
// the file path when formatting would change.
type gofmtValidator struct {
	runner  Runner
	timeout time.Duration
}

func newGoFmtValidator(runner Runner, timeout time.Duration) *gofmtValidator {
	return &gofmtValidator{runner: runner, timeout: timeout}
}

func (g *gofmtValidator) Name() string    { return "gofmt" }
func (g *gofmtValidator) MinLevel() Level { return LevelLight }
func (g *gofmtValidator) Applies(f File) bool {
	return IsGo(f)
}

func (g *gofmtValidator) Validate(ctx context.Context, f File) Result {
	res := Result{File: f.Path, Status: StatusPass}
	if _, err := exec.LookPath("gofmt"); err != nil {
		res.Status = StatusToolMissing
		res.Message = "gofmt not found on PATH"
		return res
	}

	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()

	out := g.runner.Run(ctx, "gofmt", "-l", f.Path)
	res.Duration = out.Duration
	if out.Err != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("gofmt failed to run: %v", out.Err)
		return res
	}
	if out.ExitCode != 0 {
		res.Status = StatusFail
		res.Message = "go syntax/format check failed"
		combined := strings.TrimSpace(out.Stdout + "\n" + out.Stderr)
		if combined != "" {
			res.Issues = []Issue{{Message: combined}}
		}
		return res
	}
	if strings.TrimSpace(out.Stdout) != "" {
		res.Status = StatusFail
		res.Message = "file is not gofmt-formatted"
		res.Issues = []Issue{{Message: "run gofmt on " + f.Path}}
	}
	return res
}

// goTestListValidator runs `go test -run ^$ -list . <package>` for Go test
// files. It compiles the package and lists tests without executing them.
type goTestListValidator struct {
	runner      Runner
	projectRoot string
	timeout     time.Duration
}

func newGoTestListValidator(runner Runner, projectRoot string, timeout time.Duration) *goTestListValidator {
	return &goTestListValidator{runner: runner, projectRoot: projectRoot, timeout: timeout}
}

func (g *goTestListValidator) Name() string    { return "go-test-list" }
func (g *goTestListValidator) MinLevel() Level { return LevelFull }
func (g *goTestListValidator) Applies(f File) bool {
	return LooksLikeGoTest(f)
}

func (g *goTestListValidator) Validate(ctx context.Context, f File) Result {
	res := Result{File: f.Path, Status: StatusPass}
	if _, err := exec.LookPath("go"); err != nil {
		res.Status = StatusToolMissing
		res.Message = "go binary not found on PATH"
		return res
	}

	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()

	pkg := g.packageArg(f.Path)
	out := g.runner.Run(ctx, "go", "test", "-run", "^$", "-list", ".", pkg)
	res.Duration = out.Duration
	if out.Err != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("go test -list failed to run: %v", out.Err)
		return res
	}
	if out.ExitCode == 0 {
		return res
	}
	res.Status = StatusFail
	res.Message = "go test discovery failed"
	combined := strings.TrimSpace(out.Stdout + "\n" + out.Stderr)
	issues := parseGoTestOutput(combined, f.Path)
	if len(issues) == 0 && combined != "" {
		issues = []Issue{{Message: combined}}
	}
	res.Issues = issues
	return res
}

func (g *goTestListValidator) packageArg(filePath string) string {
	dir := filepath.Dir(filePath)
	absDir, err := filepath.Abs(dir)
	if err == nil {
		dir = absDir
	}
	if g.projectRoot == "" {
		return dir
	}
	root := g.projectRoot
	absRoot, err := filepath.Abs(root)
	if err == nil {
		root = absRoot
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return dir
	}
	if rel == "." {
		return "."
	}
	return "." + string(filepath.Separator) + rel
}

func parseGoTestOutput(raw, targetFile string) []Issue {
	var issues []Issue
	base := filepath.Base(targetFile)
	for _, line := range strings.Split(raw, "\n") {
		l := strings.TrimSpace(line)
		if l == "" || !strings.Contains(l, base+":") {
			continue
		}
		parts := strings.SplitN(l, ":", 3)
		if len(parts) < 3 {
			continue
		}
		lineNo, _ := strconv.Atoi(parts[1])
		issues = append(issues, Issue{
			Line:    lineNo,
			Message: strings.TrimSpace(parts[2]),
		})
	}
	return issues
}
