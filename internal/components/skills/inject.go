// Package skills handles installation of QATES skills into the target
// agent's skills directory.
//
// Inject is the only entry point and it must satisfy three contracts that
// callers (the installer + sync) depend on:
//
//  1. Idempotent — running Inject twice with the same preset produces
//     the same on-disk state. Sync re-runs Inject every time the user
//     upgrades QATES.
//
//  2. Atomic on failure — if any single skill fails to write, the
//     previous good state on disk is preserved exactly. The original
//     Inject (pre-2026-04-25) called os.RemoveAll(targetDir) up front
//     and then wrote skills one by one, so a mid-flight failure left
//     a half-populated qates/ directory and no signal to the user.
//
//  3. Preset-aware cleanup — switching from Optimization to Foundation
//     removes the Optimization-only skills. A user picking a smaller
//     preset must not still see the larger one's skills on disk.
//
// The implementation builds the new tree in a sibling staging directory,
// then swaps it into place atomically with a remove+rename pair. The
// rename is the boundary between "old state" and "new state" — anything
// before the rename can fail safely.
package skills

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/FacundoPasqua/qates/internal/agents"
	"github.com/FacundoPasqua/qates/internal/assets"
	"github.com/FacundoPasqua/qates/internal/model"
)

// readSkillFile is the package-level seam test code can shadow to inject
// deterministic read failures. Production code reads from the embedded
// assets FS; tests can swap a function that fails on a chosen skill ID
// to verify atomic-on-failure behaviour without depending on filesystem
// permissions or contrived embedded data.
var readSkillFile = func(srcPath string) ([]byte, error) {
	return assets.Skills.ReadFile(srcPath)
}

// stagingSuffix is appended to the final qates/ directory to compute
// the staging directory's path. Putting staging as a SIBLING of the
// final directory (not a child) is what lets us use os.Rename for the
// atomic swap — Rename only works when source and destination are on
// the same filesystem.
const stagingSuffix = ".qates-staging"

// Inject copies the skills for the given preset into the agent's
// skills directory. See package doc for the contracts this function
// satisfies.
func Inject(adapter agents.Adapter, preset model.PresetID) error {
	return InjectSkillIDs(adapter, ForPreset(preset))
}

// InjectSkillIDs copies exactly the provided skill IDs into the agent's
// skills directory. This is the profile-aware variant used by installers that
// resolve a preset down to a project-specific skill set.
func InjectSkillIDs(adapter agents.Adapter, skillIDs []model.SkillID) error {
	if !adapter.SupportsSkills() {
		return fmt.Errorf("agent %s does not support skills", adapter.Name())
	}

	finalDir := filepath.Join(adapter.SkillsDir(), "qates")
	stagingDir := finalDir + stagingSuffix

	// Make sure the parent (~/.<agent>/skills/) exists. Without this,
	// MkdirAll on stagingDir works but a fresh Cursor/Gemini install
	// where rules/ or skills/ doesn't exist yet would fail later when
	// we try to remove finalDir.
	if err := os.MkdirAll(filepath.Dir(finalDir), 0o755); err != nil {
		return fmt.Errorf("failed to create skills root: %w", err)
	}

	// Clean stale staging from a previously-interrupted run. Best-effort:
	// if the cleanup itself fails we'll surface the error from MkdirAll
	// in the next step, which is the more meaningful one to the user.
	_ = os.RemoveAll(stagingDir)

	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return fmt.Errorf("failed to create staging dir: %w", err)
	}

	for _, skillID := range skillIDs {
		if err := injectSkill(skillID, stagingDir); err != nil {
			// Best-effort cleanup of the half-built staging. We do NOT
			// touch finalDir — preserving the previous good state is
			// the whole point of the staging pattern.
			_ = os.RemoveAll(stagingDir)
			return fmt.Errorf("failed to inject skill %s: %w", skillID, err)
		}
	}

	// Atomic swap. os.Rename is atomic on POSIX but fails on Windows
	// when the target exists, so we remove first. There's a brief
	// window where finalDir doesn't exist — acceptable because install
	// and sync are not expected to race with agent reads, and the
	// alternative (leaving stale skills on a Rename failure) is worse.
	if err := os.RemoveAll(finalDir); err != nil {
		_ = os.RemoveAll(stagingDir)
		return fmt.Errorf("failed to clear previous skills dir: %w", err)
	}
	if err := os.Rename(stagingDir, finalDir); err != nil {
		return fmt.Errorf("failed to swap staging to final: %w", err)
	}

	return nil
}

// injectSkill writes a single skill's SKILL.md into the given target
// directory under <skillID>/SKILL.md. Used by Inject inside its
// staging loop — never write directly into the final directory.
func injectSkill(skillID model.SkillID, targetDir string) error {
	skillPath := skillID.Path()
	// Path inside the embedded FS: skills/{phase}/{skill-name}/SKILL.md
	srcPath := "skills/" + skillPath + "/SKILL.md"

	content, err := readSkillFile(srcPath)
	if err != nil {
		return fmt.Errorf("skill file not found: %s: %w", srcPath, err)
	}

	destDir := filepath.Join(targetDir, string(skillID))
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}

	destPath := filepath.Join(destDir, "SKILL.md")
	return os.WriteFile(destPath, content, 0o644)
}
