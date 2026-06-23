package verify

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// playwrightValidator runs `playwright test --list <file>` to ensure generated
// spec files are discoverable and compilable by Playwright itself. This is
// LevelFull — the deepest check we currently offer for TS/JS test code.
//
// Requires the target project to have `@playwright/test` installed. This is
// reasonable because if the user is *generating* Playwright tests, they
// presumably want to run them too.
type playwrightValidator struct {
	runner      Runner
	projectRoot string
	timeout     time.Duration
}

func newPlaywrightValidator(runner Runner, projectRoot string, timeout time.Duration) *playwrightValidator {
	return &playwrightValidator{runner: runner, projectRoot: projectRoot, timeout: timeout}
}

func (p *playwrightValidator) Name() string    { return "playwright-list" }
func (p *playwrightValidator) MinLevel() Level { return LevelFull }

func (p *playwrightValidator) Applies(f File) bool {
	return LooksLikePlaywrightSpec(f)
}

func (p *playwrightValidator) Validate(ctx context.Context, f File) Result {
	res := Result{File: f.Path, Status: StatusPass}

	bin, preArgs, ok := p.resolvePlaywright()
	if !ok {
		res.Status = StatusToolMissing
		res.Message = "playwright not found (install @playwright/test locally)"
		return res
	}

	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	args := append([]string{}, preArgs...)
	args = append(args, "test", "--list", f.Path)

	out := p.runner.Run(ctx, bin, args...)
	res.Duration = out.Duration

	if out.Err != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("playwright failed to run: %v", out.Err)
		return res
	}

	if out.ExitCode == 0 {
		return res
	}

	res.Status = StatusFail
	res.Message = "playwright could not list tests"
	combined := strings.TrimSpace(out.Stdout + "\n" + out.Stderr)
	if combined != "" {
		res.Issues = []Issue{{Message: combined}}
	}
	return res
}

// resolvePlaywright picks the best playwright CLI invocation.
// Returns (binary, preArgs, ok).
func (p *playwrightValidator) resolvePlaywright() (string, []string, bool) {
	if p.projectRoot != "" {
		local := filepath.Join(p.projectRoot, "node_modules", ".bin", "playwright")
		if runtime.GOOS == "windows" {
			for _, candidate := range []string{local + ".cmd", local + ".ps1", local} {
				if _, err := exec.LookPath(candidate); err == nil {
					return candidate, nil, true
				}
			}
		} else {
			if _, err := exec.LookPath(local); err == nil {
				return local, nil, true
			}
		}
	}
	// Try npx as a fallback — will use local install if present.
	if p, err := exec.LookPath("npx"); err == nil {
		return p, []string{"--no-install", "playwright"}, true
	}
	return "", nil, false
}
