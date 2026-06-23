package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/FacundoPasqua/qates/internal/model"
)

// State represents the persisted QATES installation state.
type State struct {
	InstalledAgents    []model.AgentID       `json:"installed_agents"`
	Preset             model.PresetID        `json:"preset"`
	DetectedFrameworks []model.FrameworkID   `json:"detected_frameworks"`
	Profile            *model.ProjectProfile `json:"profile,omitempty"`
	ActiveWorkflows    []model.WorkflowID    `json:"active_workflows"`
	ActiveSkills       []model.SkillID       `json:"active_skills"`
	// UsageTracking records whether the opt-in usage-metrics hooks
	// (`qates install --usage-tracking`) are enabled. Sync re-applies
	// the tracking hooks only when this is true; uninstall always
	// removes them.
	UsageTracking bool      `json:"usage_tracking,omitempty"`
	InstalledAt   time.Time `json:"installed_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func stateDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".qates")
}

func statePath() string {
	return filepath.Join(stateDir(), "state.json")
}

// Read loads the state from disk. Returns a zero State if none exists.
func Read() (*State, error) {
	data, err := os.ReadFile(statePath())
	if err != nil {
		if os.IsNotExist(err) {
			return &State{}, nil
		}
		return nil, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Write persists the state to disk.
func Write(s *State) error {
	s.UpdatedAt = time.Now()
	if s.InstalledAt.IsZero() {
		s.InstalledAt = s.UpdatedAt
	}

	if err := os.MkdirAll(stateDir(), 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(statePath(), data, 0o644)
}

// Remove deletes the state file but preserves the rest of the state
// directory — specifically, `~/.qates/memory/` which holds the Layer 2 file
// store. Uninstall must not destroy accumulated user memory silently; if
// callers want to wipe memory they must do it explicitly.
//
// The function is idempotent: removing a non-existent state file is not an
// error. If the state directory ends up empty after removal, it is left in
// place — cheap to recreate on next install and safer than guessing what
// else might live there.
func Remove() error {
	err := os.Remove(statePath())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
