package cli

import (
	"strings"
	"testing"
)

func resetVerifyFlags() {
	verifyLevelFlag = "medium"
	verifyJSONFlag = false
	verifyProjectFlag = ""
}

func TestRunVerify_InvalidLevel_ReturnsError(t *testing.T) {
	resetVerifyFlags()
	verifyLevelFlag = "totally-not-a-level"

	err := runVerify(verifyCmd, []string{"."})
	if err == nil {
		t.Fatal("runVerify with invalid level: err = nil, want non-nil")
	}
}

func TestRunVerify_NoPaths_ReturnsError(t *testing.T) {
	// collectFiles requires ≥1 path. runVerify should surface that as a
	// return error, NOT a panic or silent success.
	resetVerifyFlags()
	verifyLevelFlag = "light"
	verifyProjectFlag = t.TempDir()

	err := runVerify(verifyCmd, nil)
	if err == nil {
		t.Fatal("runVerify with no paths: err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "no paths") {
		t.Errorf("error = %v, want mention of 'no paths'", err)
	}
}

func TestRunVerify_EmptyDir_SucceedsWithNoFailures(t *testing.T) {
	// An empty directory has no test files to validate — report is empty,
	// HasFailures is false, runVerify returns nil (no os.Exit).
	// Pin: earlier regression exited 1 on empty input which broke the
	// pre-commit hook when no test files were staged.
	resetVerifyFlags()
	verifyLevelFlag = "light"
	dir := t.TempDir()
	verifyProjectFlag = dir

	out := captureStdout(t, func() {
		if err := runVerify(verifyCmd, []string{dir}); err != nil {
			t.Fatalf("runVerify on empty dir: err = %v, want nil", err)
		}
	})
	if strings.TrimSpace(out) == "" {
		t.Error("expected human report on stdout, got empty")
	}
}

func TestRunVerify_JSONFlag_EmitsJSON(t *testing.T) {
	resetVerifyFlags()
	verifyLevelFlag = "light"
	verifyJSONFlag = true
	dir := t.TempDir()
	verifyProjectFlag = dir

	out := captureStdout(t, func() {
		if err := runVerify(verifyCmd, []string{dir}); err != nil {
			t.Fatalf("runVerify json: %v", err)
		}
	})

	trimmed := strings.TrimSpace(out)
	if !strings.HasPrefix(trimmed, "{") || !strings.HasSuffix(trimmed, "}") {
		t.Errorf("JSON report should start with '{' and end with '}', got:\n%s", out)
	}
}

func TestRunVerify_ProjectFlagEmpty_UsesCwd(t *testing.T) {
	// When --project is empty, runVerify should fall back to os.Getwd() —
	// verify that the command doesn't crash in that branch.
	resetVerifyFlags()
	verifyLevelFlag = "light"
	verifyProjectFlag = ""
	dir := t.TempDir()

	captureStdout(t, func() {
		if err := runVerify(verifyCmd, []string{dir}); err != nil {
			t.Errorf("runVerify with empty --project: err = %v, want nil", err)
		}
	})
}
