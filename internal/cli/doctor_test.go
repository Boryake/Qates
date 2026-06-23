package cli

import (
	"strings"
	"testing"
)

func resetDoctorFlags() {
	doctorJSON = false
	doctorProject = "."
}

func TestRunDoctor_Human_ProducesReport(t *testing.T) {
	withFakeClaudeHome(t)
	resetDoctorFlags()
	doctorProject = t.TempDir()

	out := captureStdout(t, func() {
		if err := runDoctor(doctorCmd, nil); err != nil {
			t.Fatalf("runDoctor: %v", err)
		}
	})

	// Human report should include the readiness score keyword so users
	// can find it at a glance.
	if !strings.Contains(strings.ToLower(out), "readiness") && !strings.Contains(out, "/10") {
		t.Errorf("human output should include 'readiness' or '/10' score, got:\n%s", out)
	}
}

func TestRunDoctor_JSON_ProducesValidJSON(t *testing.T) {
	withFakeClaudeHome(t)
	resetDoctorFlags()
	doctorJSON = true
	doctorProject = t.TempDir()

	out := captureStdout(t, func() {
		if err := runDoctor(doctorCmd, nil); err != nil {
			t.Fatalf("runDoctor: %v", err)
		}
	})

	trimmed := strings.TrimSpace(out)
	if !strings.HasPrefix(trimmed, "{") || !strings.HasSuffix(trimmed, "}") {
		t.Errorf("JSON output should start with '{' and end with '}', got:\n%s", out)
	}
}

func TestRunDoctor_AgainstNonexistentProject_DoesNotCrash(t *testing.T) {
	// Doctor must be robust to missing paths — it REPORTS gaps, it doesn't
	// crash on them. Pinned because a prior refactor made doctor panic on
	// a missing package.json.
	withFakeClaudeHome(t)
	resetDoctorFlags()
	doctorProject = "/nonexistent/path/for/sure/" + t.Name()

	err := runDoctor(doctorCmd, nil)
	if err != nil {
		t.Errorf("runDoctor on non-existent path: err = %v, want nil (should report gap, not fail)", err)
	}
}
