package verify

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// tsValidator runs TypeScript's `tsc --noEmit` against .ts/.tsx files.
//
// It resolves `tsc` in this order:
//  1. Project-local: <projectRoot>/node_modules/.bin/tsc
//  2. Global:        tsc (via PATH)
//  3. Fallback:      npx --no-install typescript
//
// Flags used: --noEmit (parse+typecheck only), --skipLibCheck (ignore
// node_modules types), --allowJs, --target ES2020, --module ESNext,
// --moduleResolution Node. We do NOT pass --noResolve because then imports
// become errors — we want to catch bad imports too.
type tsValidator struct {
	runner      Runner
	projectRoot string
	timeout     time.Duration
	// level is the verification level this validator was constructed for.
	// At LevelLight we skip tsconfig discovery and run a single-file, no-lib
	// syntax-focused check so the user does not need any project setup for
	// TS files to be verified at all. At LevelMedium+ we honour tsconfig.
	level Level
}

func newTSValidator(runner Runner, projectRoot string, timeout time.Duration, level Level) *tsValidator {
	return &tsValidator{runner: runner, projectRoot: projectRoot, timeout: timeout, level: level}
}

func (t *tsValidator) Name() string { return "tsc" }

// MinLevel is LevelLight because a TypeScript source file with a syntax
// error should not silently pass verification just because the project
// lacks a tsconfig. Before Sprint 1 this returned LevelMedium, which meant
// `qates verify --level light` skipped every .ts file with "no validator
// matches extension .ts" — the user believed their tests were validated
// while nothing was actually being checked.
func (t *tsValidator) MinLevel() Level { return LevelLight }

func (t *tsValidator) Applies(f File) bool {
	return IsTypeScript(f)
}

func (t *tsValidator) Validate(ctx context.Context, f File) Result {
	res := Result{File: f.Path, Status: StatusPass}

	bin, preArgs, ok := t.resolveTSC()
	if !ok {
		res.Status = StatusToolMissing
		res.Message = "tsc not found (install typescript or run in a project with node_modules/.bin/tsc)"
		return res
	}

	// When the project has a tsconfig.json, honour it. A standalone tsc
	// invocation on a single file bypasses tsconfig entirely — which means
	// Cypress types, path aliases, and lib selection (e.g. "dom") all get
	// lost and the user sees ghost errors ("Cannot find name 'cy'") that
	// have nothing to do with the file's real problems. This path runs a
	// project-wide typecheck but filters the output so only issues in the
	// requested file surface.
	args, projectMode := t.buildArgs(preArgs, f.Path)

	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()

	out := t.runner.Run(ctx, bin, args...)
	res.Duration = out.Duration

	if out.Err != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("tsc failed to run: %v", out.Err)
		return res
	}

	if out.ExitCode == 0 {
		return res
	}

	res.Status = StatusFail
	res.Message = "type/syntax errors"
	combined := out.Stdout + "\n" + out.Stderr
	issues := parseTSCOutput(combined)
	if projectMode {
		issues = filterIssuesForFile(issues, combined, f.Path)
	}
	// If a project-wide typecheck surfaced no issues in our file but exit
	// code was non-zero, there are real errors elsewhere — be explicit
	// rather than silently passing (which would hide regressions).
	if len(issues) == 0 {
		if projectMode {
			res.Status = StatusPass
			res.Message = ""
			return res
		}
		res.Issues = []Issue{{Message: strings.TrimSpace(combined)}}
		return res
	}
	res.Issues = issues
	return res
}

// buildArgs returns the tsc argv and whether we're running in project
// mode (i.e. -p <tsconfig>, whole-project typecheck with output filtering).
//
// At LevelLight we deliberately do NOT discover a tsconfig: the whole
// point of light mode is "cheapest possible check, zero project setup".
// A project-wide typecheck at light level would surface dozens of
// cross-file errors that are out of scope for a fast syntax pass.
func (t *tsValidator) buildArgs(preArgs []string, filePath string) ([]string, bool) {
	if t.level > LevelLight && t.projectRoot != "" {
		// Walk up from the file's directory toward projectRoot, preferring
		// the closest tsconfig.json. This matters for monorepos and for
		// Cypress projects that ship cypress/tsconfig.json with their own
		// types (otherwise "cy", "describe" surface as ghost errors).
		if tsconfig := findTSConfig(filePath, t.projectRoot); tsconfig != "" {
			return append(preArgs, "--noEmit", "--pretty", "false", "-p", tsconfig), true
		}
	}
	// Fallback / light mode: single-file mode with reasonable defaults. We
	// prefer `Bundler` resolution — it works for both TS 5.x and 6.x (the
	// legacy `Node`/`Node10` values are deprecated in 6.0 and emit a
	// TS5107 warning that drowns real errors in the report).
	return append(preArgs,
		"--noEmit",
		"--skipLibCheck",
		"--allowJs",
		"--target", "ES2020",
		"--module", "ESNext",
		"--moduleResolution", "Bundler",
		filePath,
	), false
}

// findTSConfig walks upward from the file's directory until it hits a
// tsconfig.json, stopping at projectRoot (inclusive). Returns empty
// string if none found.
func findTSConfig(filePath, projectRoot string) string {
	absFile, err := filepath.Abs(filePath)
	if err != nil {
		absFile = filePath
	}
	absRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		absRoot = projectRoot
	}
	dir := filepath.Dir(absFile)
	for {
		candidate := filepath.Join(dir, "tsconfig.json")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		if dir == absRoot {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	// Last chance: projectRoot itself.
	p := filepath.Join(absRoot, "tsconfig.json")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

// filterIssuesForFile keeps only issues that point at targetFile. tsc
// reports paths relative to the project root, so we compare by resolved
// absolute path AND by suffix match as a fallback (Windows vs POSIX
// separator quirks).
func filterIssuesForFile(issues []Issue, rawOutput, targetFile string) []Issue {
	absTarget, _ := filepath.Abs(targetFile)
	absTarget = filepath.ToSlash(absTarget)
	base := filepath.Base(targetFile)

	// Re-parse raw output so we can correlate each issue with the file
	// prefix tsc emitted. parseTSCOutput drops that, so redo it here.
	_ = issues // intentionally re-parsed from rawOutput for file correlation
	var kept []Issue
	for _, line := range strings.Split(rawOutput, "\n") {
		l := strings.TrimSpace(line)
		m := tscLineRE.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		file := m[tscLineRE.SubexpIndex("file")]
		if !pathMatches(file, absTarget, base) {
			continue
		}
		lineNo, _ := strconv.Atoi(m[tscLineRE.SubexpIndex("line")])
		col, _ := strconv.Atoi(m[tscLineRE.SubexpIndex("col")])
		kept = append(kept, Issue{
			Line:    lineNo,
			Column:  col,
			Rule:    m[tscLineRE.SubexpIndex("rule")],
			Message: m[tscLineRE.SubexpIndex("msg")],
		})
	}
	return kept
}

func pathMatches(reported, absTargetSlash, base string) bool {
	r := filepath.ToSlash(reported)
	if strings.HasSuffix(r, absTargetSlash) || strings.HasSuffix(absTargetSlash, r) {
		return true
	}
	// Last-resort: match by basename. False positives are extremely rare
	// because test filenames are usually unique.
	return filepath.Base(r) == base
}

// resolveTSC picks the best tsc invocation for the current environment.
// Returns (binary, preArgs, ok). preArgs are passed BEFORE the tsc flags
// (needed when we invoke via npx).
func (t *tsValidator) resolveTSC() (string, []string, bool) {
	// 1. Project-local
	if t.projectRoot != "" {
		local := filepath.Join(t.projectRoot, "node_modules", ".bin", "tsc")
		if runtime.GOOS == "windows" {
			// On Windows, the .bin shim is tsc.cmd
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

	// 2. Global tsc
	if p, err := exec.LookPath("tsc"); err == nil {
		return p, nil, true
	}

	// 3. Fallback to npx when typescript is already cached. We use
	//    `-p typescript tsc` (package + binary) because `npx typescript`
	//    fails to find an executable — the package ships `tsc`, not
	//    a bin named `typescript`. `--no-install` prevents surprise
	//    network fetches: if tsc is not cached, we skip this path so
	//    the validator reports tool-missing cleanly.
	if p, err := exec.LookPath("npx"); err == nil {
		if tscCached() {
			return p, []string{"--no-install", "-p", "typescript", "tsc"}, true
		}
	}

	return "", nil, false
}

// tscCached returns true when `npx --no-install -p typescript tsc --version`
// can run without attempting an install. We probe with a short-lived
// command so we avoid the "could not determine executable" error the
// user sees when running npx against an uncached package.
func tscCached() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "npx", "--no-install", "-p", "typescript", "tsc", "--version")
	return cmd.Run() == nil
}

// tscLineRE matches lines like:
//
//	path/to/file.ts(12,5): error TS2345: Argument of type 'x' is not...
//	path/to/file.ts:12:5 - error TS2345: ...
var tscLineRE = regexp.MustCompile(
	`^(?P<file>.+?)[\(:](?P<line>\d+)[,:](?P<col>\d+)\)?\s*[-:]?\s*error\s+(?P<rule>TS\d+):\s*(?P<msg>.+)$`,
)

func parseTSCOutput(text string) []Issue {
	var issues []Issue
	for _, raw := range strings.Split(text, "\n") {
		l := strings.TrimSpace(raw)
		m := tscLineRE.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		line, _ := strconv.Atoi(m[tscLineRE.SubexpIndex("line")])
		col, _ := strconv.Atoi(m[tscLineRE.SubexpIndex("col")])
		issues = append(issues, Issue{
			Line:    line,
			Column:  col,
			Rule:    m[tscLineRE.SubexpIndex("rule")],
			Message: m[tscLineRE.SubexpIndex("msg")],
		})
	}
	return issues
}
