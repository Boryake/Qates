package verify

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type pythonCompileValidator struct {
	runner  Runner
	timeout time.Duration
}

type ruffValidator struct {
	runner      Runner
	projectRoot string
	timeout     time.Duration
}

func newRuffValidator(runner Runner, projectRoot string, timeout time.Duration) *ruffValidator {
	return &ruffValidator{runner: runner, projectRoot: projectRoot, timeout: timeout}
}

func (r *ruffValidator) Name() string    { return "ruff" }
func (r *ruffValidator) MinLevel() Level { return LevelMedium }
func (r *ruffValidator) Applies(f File) bool {
	return IsPython(f)
}

func (r *ruffValidator) Validate(ctx context.Context, f File) Result {
	res := Result{File: f.Path, Status: StatusPass}
	ruff, ok := r.resolveRuff()
	if !ok {
		res.Status = StatusToolMissing
		res.Message = "ruff not found in project virtualenv or on PATH"
		return res
	}

	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	out := r.runner.Run(ctx, ruff, "check", "--output-format", "json", f.Path)
	res.Duration = out.Duration
	if out.Err != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("ruff failed to run: %v", out.Err)
		return res
	}
	if out.ExitCode == 0 {
		return res
	}
	issues, err := parseRuffJSON(out.Stdout)
	if err != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("unable to parse ruff output: %v", err)
		return res
	}
	res.Status = StatusFail
	res.Message = fmt.Sprintf("%d lint problem(s)", len(issues))
	res.Issues = issues
	return res
}

func (r *ruffValidator) resolveRuff() (string, bool) {
	if p, ok := resolveVenvTool(r.projectRoot, "ruff"); ok {
		return p, true
	}
	if p, err := exec.LookPath("ruff"); err == nil {
		return p, true
	}
	return "", false
}

func newPythonCompileValidator(runner Runner, timeout time.Duration) *pythonCompileValidator {
	return &pythonCompileValidator{runner: runner, timeout: timeout}
}

func (p *pythonCompileValidator) Name() string    { return "python-py_compile" }
func (p *pythonCompileValidator) MinLevel() Level { return LevelLight }
func (p *pythonCompileValidator) Applies(f File) bool {
	return IsPython(f)
}

func (p *pythonCompileValidator) Validate(ctx context.Context, f File) Result {
	res := Result{File: f.Path, Status: StatusPass}
	python, ok := resolvePython()
	if !ok {
		res.Status = StatusToolMissing
		res.Message = "python not found on PATH"
		return res
	}

	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	out := p.runner.Run(ctx, python, "-m", "py_compile", f.Path)
	res.Duration = out.Duration
	if out.Err != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("python py_compile failed to run: %v", out.Err)
		return res
	}
	if out.ExitCode == 0 {
		return res
	}
	res.Status = StatusFail
	res.Message = "python syntax error"
	combined := strings.TrimSpace(out.Stdout + "\n" + out.Stderr)
	res.Issues = parsePythonCompileOutput(combined)
	if len(res.Issues) == 0 && combined != "" {
		res.Issues = []Issue{{Message: combined}}
	}
	return res
}

type pytestCollectValidator struct {
	runner      Runner
	projectRoot string
	timeout     time.Duration
}

func newPytestCollectValidator(runner Runner, projectRoot string, timeout time.Duration) *pytestCollectValidator {
	return &pytestCollectValidator{runner: runner, projectRoot: projectRoot, timeout: timeout}
}

func (p *pytestCollectValidator) Name() string    { return "pytest-collect" }
func (p *pytestCollectValidator) MinLevel() Level { return LevelFull }
func (p *pytestCollectValidator) Applies(f File) bool {
	return LooksLikePytest(f)
}

func (p *pytestCollectValidator) Validate(ctx context.Context, f File) Result {
	res := Result{File: f.Path, Status: StatusPass}
	pytest, ok := p.resolvePytest()
	if !ok {
		res.Status = StatusToolMissing
		res.Message = "pytest not found in project virtualenv or on PATH"
		return res
	}

	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	out := p.runner.Run(ctx, pytest, "--collect-only", "-q", f.Path)
	res.Duration = out.Duration
	if out.Err != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("pytest --collect-only failed to run: %v", out.Err)
		return res
	}
	if out.ExitCode == 0 {
		return res
	}
	res.Status = StatusFail
	res.Message = "pytest collection failed"
	combined := strings.TrimSpace(out.Stdout + "\n" + out.Stderr)
	if combined != "" {
		res.Issues = []Issue{{Message: combined}}
	}
	return res
}

func (p *pytestCollectValidator) resolvePytest() (string, bool) {
	if p, ok := resolveVenvTool(p.projectRoot, "pytest"); ok {
		return p, true
	}
	if p, err := exec.LookPath("pytest"); err == nil {
		return p, true
	}
	return "", false
}

func resolveVenvTool(projectRoot, name string) (string, bool) {
	if projectRoot == "" {
		return "", false
	}
	candidates := []string{
		filepath.Join(projectRoot, ".venv", "bin", name),
		filepath.Join(projectRoot, "venv", "bin", name),
	}
	if runtime.GOOS == "windows" {
		candidates = []string{
			filepath.Join(projectRoot, ".venv", "Scripts", name+".exe"),
			filepath.Join(projectRoot, ".venv", "Scripts", name+".cmd"),
			filepath.Join(projectRoot, "venv", "Scripts", name+".exe"),
			filepath.Join(projectRoot, "venv", "Scripts", name+".cmd"),
		}
	}
	for _, candidate := range candidates {
		if p, err := exec.LookPath(candidate); err == nil {
			return p, true
		}
	}
	return "", false
}

func resolvePython() (string, bool) {
	names := []string{"python3", "python"}
	if runtime.GOOS == "windows" {
		names = []string{"python", "py"}
	}
	for _, name := range names {
		if p, err := exec.LookPath(name); err == nil {
			return p, true
		}
	}
	return "", false
}

var pythonCompileLineRE = regexp.MustCompile(`(?m)^\s*File\s+"[^"]+",\s+line\s+(\d+)`)

func parsePythonCompileOutput(raw string) []Issue {
	line := 0
	if m := pythonCompileLineRE.FindStringSubmatch(raw); m != nil {
		line, _ = strconv.Atoi(m[1])
	}
	for _, candidate := range strings.Split(raw, "\n") {
		msg := strings.TrimSpace(candidate)
		if strings.HasPrefix(msg, "SyntaxError:") ||
			strings.HasPrefix(msg, "IndentationError:") ||
			strings.HasPrefix(msg, "TabError:") {
			return []Issue{{Line: line, Message: msg}}
		}
	}
	return nil
}

type ruffIssue struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Location struct {
		Row    int `json:"row"`
		Column int `json:"column"`
	} `json:"location"`
}

func parseRuffJSON(raw string) ([]Issue, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var parsed []ruffIssue
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, err
	}
	out := make([]Issue, 0, len(parsed))
	for _, item := range parsed {
		out = append(out, Issue{
			Line:    item.Location.Row,
			Column:  item.Location.Column,
			Rule:    item.Code,
			Message: item.Message,
		})
	}
	return out, nil
}
