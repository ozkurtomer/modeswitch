// Package state persists what modeswitch changed so `modeswitch back` can
// undo it. The file is plain JSON and safe to delete at any time.
package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// MaxHistory is how many previous modes are remembered.
const MaxHistory = 20

// Snapshot records the effect of activating one mode.
type Snapshot struct {
	Mode        string    `json:"mode"`
	ActivatedAt time.Time `json:"activated_at"`
	// DNDBefore is the Do Not Disturb state before activation (nil = unknown
	// or untouched).
	DNDBefore *bool `json:"dnd_before,omitempty"`
	// DNDSet is true when modeswitch changed DND for this mode.
	DNDSet bool `json:"dnd_set,omitempty"`
	// Launched are apps that were not running and were started by us.
	Launched []string `json:"launched,omitempty"`
	// Quit are apps that were running and were closed by us.
	Quit []string `json:"quit,omitempty"`
	// SlackBefore is the Slack status before this mode changed it.
	SlackBefore *SlackStatus `json:"slack_before,omitempty"`
	// Until is set for timed modes (`--for 50m`); the mode is rolled back
	// automatically once it passes.
	Until *time.Time `json:"until,omitempty"`
	// Trigger records what activated the mode: "", "schedule", "calendar".
	Trigger string `json:"trigger,omitempty"`
	// TriggerID identifies the schedule entry / calendar event.
	TriggerID string `json:"trigger_id,omitempty"`
}

// SlackStatus is a saved Slack profile status.
type SlackStatus struct {
	Text       string `json:"text"`
	Emoji      string `json:"emoji"`
	Expiration int64  `json:"expiration,omitempty"`
}

// State is the full on-disk document.
type State struct {
	Current *Snapshot  `json:"current,omitempty"`
	History []Snapshot `json:"history,omitempty"` // most recent last
}

// DefaultPath returns $XDG_STATE_HOME/modeswitch/state.json
// (~/.local/state/... on Unix, %LocalAppData%\modeswitch on Windows).
func DefaultPath() string {
	if p := os.Getenv("MODESWITCH_STATE"); p != "" {
		return p
	}
	if x := os.Getenv("XDG_STATE_HOME"); x != "" {
		return filepath.Join(x, "modeswitch", "state.json")
	}
	if runtime.GOOS == "windows" {
		if d, err := os.UserCacheDir(); err == nil { // %LocalAppData%
			return filepath.Join(d, "modeswitch", "state.json")
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "modeswitch", "state.json")
}

// Load reads state from path. A missing file yields an empty state.
func Load(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &State{}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		// A corrupt state file must never block switching modes.
		return &State{}, nil
	}
	return &s, nil
}

// Save writes state atomically (temp file + rename).
func (s *State) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".state-*.json")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Push makes snap the current mode and moves the old current into history.
func (s *State) Push(snap Snapshot) {
	if s.Current != nil {
		s.History = append(s.History, *s.Current)
		if len(s.History) > MaxHistory {
			s.History = s.History[len(s.History)-MaxHistory:]
		}
	}
	s.Current = &snap
}

// Pop drops the current mode and restores the previous one as current.
// It returns the snapshot that was removed.
func (s *State) Pop() (*Snapshot, bool) {
	if s.Current == nil {
		return nil, false
	}
	removed := s.Current
	if n := len(s.History); n > 0 {
		prev := s.History[n-1]
		s.History = s.History[:n-1]
		s.Current = &prev
	} else {
		s.Current = nil
	}
	return removed, true
}

// Previous returns the mode that `back` would return to ("" if none).
func (s *State) Previous() string {
	if n := len(s.History); n > 0 {
		return s.History[n-1].Mode
	}
	return ""
}
