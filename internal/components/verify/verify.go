// Package verify provides output validation for QA agent-generated code.
//
// It wraps external tools (tsc, eslint, node --check, playwright --list) to
// check that generated test files are syntactically valid and conform to the
// target project's conventions. This mitigates the "hallucinations in test
// generation" risk called out in the QA Transformation Plan.
package verify

import (
	"context"
	"fmt"
	"path/filepath"
	"time"
)

// Level controls how strict the validation is.
type Level int

const (
	// LevelLight checks syntax only (fastest; no project deps required).
	LevelLight Level = iota + 1
	// LevelMedium adds linting (requires project config, e.g. eslint).
	LevelMedium
	// LevelFull adds framework dry-runs (e.g. playwright test --list).
	LevelFull
)

func (l Level) String() string {
	switch l {
	case LevelLight:
		return "light"
	case LevelMedium:
		return "medium"
	case LevelFull:
		return "full"
	default:
		return "unknown"
	}
}

// ParseLevel converts a CLI flag value into a Level.
func ParseLevel(s string) (Level, error) {
	switch s {
	case "light":
		return LevelLight, nil
	case "medium", "":
		return LevelMedium, nil
	case "full":
		return LevelFull, nil
	default:
		return 0, fmt.Errorf("invalid level %q (expected light, medium, or full)", s)
	}
}

// Options control verification behavior.
type Options struct {
	// Level controls how deep the validation goes.
	Level Level
	// ProjectRoot is the root of the project being validated (for resolving
	// tools like local eslint/tsc). Defaults to the CWD if empty.
	ProjectRoot string
	// Timeout is the max duration per individual validator invocation.
	// Zero means use the package default (30s).
	Timeout time.Duration
	// Runner is the command runner. Defaults to realRunner.
	// Set for tests to inject deterministic behavior.
	Runner Runner
}

// Service orchestrates file discovery, validator selection, and execution.
type Service struct {
	opts       Options
	validators []Validator
}

// NewService constructs a verification service with the default validator set
// (TypeScript, JavaScript, ESLint, Playwright).
func NewService(opts Options) *Service {
	if opts.Timeout == 0 {
		opts.Timeout = 30 * time.Second
	}
	if opts.Runner == nil {
		opts.Runner = realRunner{}
	}
	s := &Service{opts: opts}
	s.validators = defaultValidators(opts)
	return s
}

// NewServiceWithValidators is the test-friendly constructor that accepts a
// custom validator list.
func NewServiceWithValidators(opts Options, validators []Validator) *Service {
	if opts.Timeout == 0 {
		opts.Timeout = 30 * time.Second
	}
	if opts.Runner == nil {
		opts.Runner = realRunner{}
	}
	return &Service{opts: opts, validators: validators}
}

// Run executes validation for the given paths and returns a combined report.
// Paths can be files or directories; directories are walked recursively.
func (s *Service) Run(ctx context.Context, paths []string) (*Report, error) {
	targets, err := collectFiles(paths)
	if err != nil {
		return nil, fmt.Errorf("collect files: %w", err)
	}

	report := &Report{
		Level:     s.opts.Level,
		StartedAt: time.Now(),
	}

	for _, f := range targets {
		applicable := s.applicableValidators(f)
		if len(applicable) == 0 {
			report.Skipped = append(report.Skipped, SkippedFile{
				Path:   f.Path,
				Reason: "no validator matches extension " + filepath.Ext(f.Path),
			})
			continue
		}
		for _, v := range applicable {
			res := v.Validate(ctx, f)
			res.Validator = v.Name()
			report.Results = append(report.Results, res)
		}
	}

	report.FinishedAt = time.Now()
	report.computeSummary()
	return report, nil
}

// applicableValidators returns validators that apply to the given file given
// the current Level.
func (s *Service) applicableValidators(f File) []Validator {
	var out []Validator
	for _, v := range s.validators {
		if v.MinLevel() > s.opts.Level {
			continue
		}
		if v.Applies(f) {
			out = append(out, v)
		}
	}
	return out
}
