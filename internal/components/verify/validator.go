package verify

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// File represents a file to be validated.
type File struct {
	Path    string
	Ext     string // lowercase, with leading "."
	Content []byte // optional; validators that need content can read from disk
}

// Validator is the interface that every output validator implements.
//
// Validators are responsible for one external tool (e.g. tsc, eslint).
// They must be pure w.r.t. the Runner injected in options so tests can run
// without the real tool installed.
type Validator interface {
	// Name returns a short identifier, e.g. "tsc", "eslint".
	Name() string
	// MinLevel is the minimum verification level that activates this validator.
	MinLevel() Level
	// Applies reports whether this validator should run on the given file.
	Applies(f File) bool
	// Validate runs the external tool and returns a Result.
	// A nil context uses a package default timeout.
	Validate(ctx context.Context, f File) Result
}

// Runner abstracts command execution so tests can stub external tools.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) CommandOutput
}

// CommandOutput captures the outcome of a single command execution.
type CommandOutput struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Err      error // non-nil if the command failed to start or timed out
	Duration time.Duration
}

// realRunner executes commands using os/exec.
type realRunner struct{}

func (realRunner) Run(ctx context.Context, name string, args ...string) CommandOutput {
	start := time.Now()
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()

	out := CommandOutput{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		Duration: time.Since(start),
	}
	if err != nil {
		// If it's an exit error, capture the exit code. Otherwise the command
		// itself failed (missing binary, timeout, etc.) — bubble that up via Err.
		if ee, ok := err.(*exec.ExitError); ok {
			out.ExitCode = ee.ExitCode()
		} else {
			out.Err = err
		}
	}
	return out
}
