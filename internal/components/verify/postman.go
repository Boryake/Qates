package verify

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

type postmanCollectionValidator struct {
	runner  Runner
	timeout time.Duration
}

func newPostmanCollectionValidator(runner Runner, timeout time.Duration) *postmanCollectionValidator {
	return &postmanCollectionValidator{runner: runner, timeout: timeout}
}

func (p *postmanCollectionValidator) Name() string    { return "postman-collection" }
func (p *postmanCollectionValidator) MinLevel() Level { return LevelLight }
func (p *postmanCollectionValidator) Applies(f File) bool {
	return IsPostmanCollection(f)
}

func (p *postmanCollectionValidator) Validate(ctx context.Context, f File) Result {
	res := Result{File: f.Path, Status: StatusPass}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		res.Status = StatusFail
		res.Message = fmt.Sprintf("read collection: %v", err)
		return res
	}
	if issues := validatePostmanCollectionJSON(data); len(issues) > 0 {
		res.Status = StatusFail
		res.Message = "invalid Postman collection structure"
		res.Issues = issues
	}
	return res
}

func validatePostmanCollectionJSON(data []byte) []Issue {
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return []Issue{{Message: "invalid JSON: " + err.Error()}}
	}
	var issues []Issue
	info, ok := doc["info"].(map[string]any)
	if !ok {
		issues = append(issues, Issue{Rule: "postman.info", Message: "missing info object"})
	} else {
		if _, ok := info["name"].(string); !ok {
			issues = append(issues, Issue{Rule: "postman.info.name", Message: "missing info.name"})
		}
		if _, ok := info["schema"].(string); !ok {
			issues = append(issues, Issue{Rule: "postman.info.schema", Message: "missing info.schema"})
		}
	}
	if _, ok := doc["item"].([]any); !ok {
		issues = append(issues, Issue{Rule: "postman.item", Message: "item must be an array"})
	}
	return issues
}

// newmanValidator is intentionally non-executing. Newman is a collection
// runner, not a dry-run validator; running it can hit real APIs. For QATES
// verify we only report CLI readiness and keep structural validation local.
type newmanValidator struct {
	runner      Runner
	projectRoot string
	timeout     time.Duration
}

func newNewmanValidator(runner Runner, projectRoot string, timeout time.Duration) *newmanValidator {
	return &newmanValidator{runner: runner, projectRoot: projectRoot, timeout: timeout}
}

func (n *newmanValidator) Name() string    { return "newman-ready" }
func (n *newmanValidator) MinLevel() Level { return LevelFull }
func (n *newmanValidator) Applies(f File) bool {
	return IsPostmanCollection(f)
}

func (n *newmanValidator) Validate(ctx context.Context, f File) Result {
	res := Result{File: f.Path, Status: StatusPass}
	bin, ok := n.resolveNewman()
	if !ok {
		res.Status = StatusToolMissing
		res.Message = "newman not found in project's node_modules/.bin or on PATH"
		return res
	}
	ctx, cancel := context.WithTimeout(ctx, n.timeout)
	defer cancel()
	out := n.runner.Run(ctx, bin, "--version")
	res.Duration = out.Duration
	if out.Err != nil || out.ExitCode != 0 {
		res.Status = StatusFail
		res.Message = "newman is present but could not run --version"
	}
	return res
}

func (n *newmanValidator) resolveNewman() (string, bool) {
	if n.projectRoot != "" {
		local := filepath.Join(n.projectRoot, "node_modules", ".bin", "newman")
		if runtime.GOOS == "windows" {
			for _, candidate := range []string{local + ".cmd", local + ".ps1", local} {
				if p, err := exec.LookPath(candidate); err == nil {
					return p, true
				}
			}
		} else {
			if p, err := exec.LookPath(local); err == nil {
				return p, true
			}
		}
	}
	if p, err := exec.LookPath("newman"); err == nil {
		return p, true
	}
	return "", false
}
