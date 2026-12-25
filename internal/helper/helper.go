// SPDX-License-Identifier: AGPL-3.0-or-later

// Package helper is the small privileged service. The web part never runs as
// root; installing an update needs root, so it is done here, asked for over a
// Unix socket that only the app's user can open.
//
// There is one fixed job. Nothing the app sends is ever run as a command, used
// as a path or trusted as "already checked": a version number is validated, and
// files are copied to a root-only folder and verified there before use.
//
// Problems are short codes. The words for them live in web/src/locales.
package helper

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Locations on an installed system.
const (
	SocketPath = "/run/airtime/helper.sock"
	StateDir   = "/var/lib/airtime-helper"
	// StagingDir, inside the app's data folder, is where the app puts a
	// downloaded release: updates/<version>/.
	StagingDir = "updates"
)

// Phases of an update.
const (
	PhaseIdle       = "idle"
	PhaseQueued     = "queued"
	PhaseInstalling = "installing"
	PhaseChecking   = "checking"
	PhaseRolling    = "rolling_back"
	PhaseDone       = "done"
	PhaseRolledBack = "rolled_back"
	PhaseFailed     = "failed"
)

// State is the progress or the result of the last update. It is kept on disk,
// so it survives restarts of the app, the helper and the machine.
type State struct {
	Phase string `json:"phase"`
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	// Error is the code of what went wrong, Detail the technical message and
	// Log the end of the new version's log when it did not start.
	Error      string    `json:"error,omitempty"`
	Detail     string    `json:"detail,omitempty"`
	Log        string    `json:"log,omitempty"`
	StartedAt  time.Time `json:"startedAt,omitzero"`
	FinishedAt time.Time `json:"finishedAt,omitzero"`
}

// Active reports whether an update is under way.
func (s State) Active() bool {
	switch s.Phase {
	case PhaseQueued, PhaseInstalling, PhaseChecking, PhaseRolling:
		return true
	}
	return false
}

// Status is what the app can ask for.
type Status struct {
	State State `json:"state"`
	// RollbackReady is true when the package of the installed version is kept,
	// so a failed update can be undone.
	RollbackReady bool `json:"rollbackReady"`
}

// UpdateRequest asks for the staged release of Version to be installed.
type UpdateRequest struct {
	Version string `json:"version"`
	// Previous is the installed version, staged too because the helper has no
	// copy of its package. Usually empty.
	Previous string `json:"previous,omitempty"`
}

// Problem is a refusal with a code that the app has words for.
type Problem struct {
	Code   string `json:"error"`
	Detail string `json:"detail,omitempty"`
}

func (p Problem) Error() string {
	if p.Detail == "" {
		return p.Code
	}
	return p.Code + ": " + p.Detail
}

func refuse(code string, err error) error {
	if err == nil {
		return Problem{Code: code}
	}
	return Problem{code, err.Error()}
}

func (h *Helper) statePath() string { return filepath.Join(h.Dir, "state.json") }

func (h *Helper) readState() (State, error) {
	b, err := os.ReadFile(h.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return State{Phase: PhaseIdle}, nil
	}
	if err != nil {
		return State{}, err
	}
	var s State
	return s, json.Unmarshal(b, &s)
}

// writeState replaces the file in one step, so a power cut leaves either the
// old or the new content.
func (h *Helper) writeState(s State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := h.statePath() + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(tmp, h.statePath())
	}
	return err
}
