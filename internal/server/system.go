// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"

	"github.com/azzzooiho/airtime/internal/auth"
	"github.com/azzzooiho/airtime/internal/helper"
	"github.com/azzzooiho/airtime/internal/updates"
	"github.com/azzzooiho/airtime/internal/version"
)

// switches are the settings the owner can change. All are off by default.
var switches = []string{updates.AutoSetting, updates.TestsSetting}

// GetSetting returns "" for a setting that was never changed.
func (s *Server) GetSetting(ctx context.Context, key string) (v string, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return v, err
}

// SetSetting stores a value without a history entry; the app itself uses it.
func (s *Server) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Server) change(ctx context.Context, key string, on bool) error {
	old, err := s.GetSetting(ctx, key)
	if err != nil {
		return err
	}
	text := map[bool]string{true: "true", false: "false"}
	was := text[old == "true"]
	if was == text[on] {
		return nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, text[on]); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings_history(at, key, old, new) VALUES(?,?,?,?)`, s.Now().Unix(), key, was, text[on]); err != nil {
		return err
	}
	return tx.Commit()
}

type settingChange struct {
	ID  int64  `json:"id"`
	At  int64  `json:"at"`
	Key string `json:"key"`
	Old bool   `json:"old"`
	New bool   `json:"new"`
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) error {
	values := map[string]bool{}
	for _, k := range switches {
		v, err := s.GetSetting(r.Context(), k)
		if err != nil {
			return err
		}
		values[k] = v == "true"
	}
	rows, err := s.DB.QueryContext(r.Context(), `SELECT id, at, key, old = 'true', new = 'true' FROM settings_history ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return err
	}
	defer rows.Close()
	history := []settingChange{}
	for rows.Next() {
		var c settingChange
		if err := rows.Scan(&c.ID, &c.At, &c.Key, &c.Old, &c.New); err != nil {
			return err
		}
		history = append(history, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return reply(w, map[string]any{"values": values, "history": history})
}

func (s *Server) putSetting(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Key string
		On  bool
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	if !slices.Contains(switches, in.Key) {
		return refuse(http.StatusBadRequest, "bad_request")
	}
	if err := s.change(r.Context(), in.Key, in.On); err != nil {
		return err
	}
	return done(w)
}

func (s *Server) undoSetting(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var key string
	var old bool
	if err := s.DB.QueryRowContext(r.Context(), `SELECT key, old = 'true' FROM settings_history WHERE id = ?`, id).Scan(&key, &old); err != nil {
		return err
	}
	if err := s.change(r.Context(), key, old); err != nil {
		return err
	}
	return done(w)
}

func (s *Server) getActivity(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT id, at, action, detail FROM activity ORDER BY id DESC LIMIT 200`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type entry struct {
		ID     int64  `json:"id"`
		At     int64  `json:"at"`
		Action string `json:"action"`
		Detail string `json:"detail"`
	}
	out := []entry{}
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.ID, &e.At, &e.Action, &e.Detail); err != nil {
			return err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return reply(w, out)
}

// getConnection says how this device reaches the app, as the server sees it.
func (s *Server) getConnection(w http.ResponseWriter, r *http.Request) error {
	addr, https, _ := client(r)
	via := "home"
	switch a := addr.Unmap().WithZone(""); {
	case a.IsLoopback():
		via = "machine"
	case tailscaleNet.Contains(a) || tailscaleNet6.Contains(a):
		via = "tailscale"
	}
	return reply(w, map[string]any{"via": via, "https": https, "version": version.Version})
}

func (s *Server) postPassword(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Password, NewPassword string }
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := s.askPassword(w, r, in.Password); err != nil {
		return err
	}
	if auth.ValidatePassword(in.NewPassword) != nil {
		return refuse(http.StatusUnprocessableEntity, "bad_password")
	}
	hash, err := s.hasher.Hash(r.Context(), in.NewPassword)
	if err != nil {
		return err
	}
	se := current(r)
	if _, err := s.DB.ExecContext(r.Context(), `UPDATE users SET password_hash = ? WHERE id = ?`, hash, se.UserID); err != nil {
		return err
	}
	// Whoever knew the old password is signed out; this device stays.
	if _, err := s.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE user_id = ? AND id_hash <> ?`, se.UserID, se.Hash); err != nil {
		return err
	}
	s.note(r.Context(), "password_changed", "")
	return done(w)
}

// UseUpdates connects the update installer. Without it, the app still works.
func (s *Server) UseUpdates(i *updates.Installer) {
	i.Audit = s.note
	i.Busy = func() bool { return len(heavy) > 0 || len(s.upload) > 0 }
	s.updates = i
}

func (s *Server) getUpdate(w http.ResponseWriter, r *http.Request) error {
	state, reason := s.updates.State(r.Context())
	return reply(w, struct {
		updates.Info
		Progress helper.State `json:"progress"`
		Blocked  string       `json:"blocked"` // code of why "Update now" cannot work
	}{s.updates.Info(), state, reason})
}

func (s *Server) checkUpdate(w http.ResponseWriter, r *http.Request) error {
	_ = s.updates.Check(r.Context()) // the result, good or bad, is in Info
	return s.getUpdate(w, r)
}

func (s *Server) installUpdate(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Version string }
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := s.updates.Install(r.Context(), in.Version); err != nil {
		return err
	}
	s.note(r.Context(), "update_started", in.Version)
	return done(w)
}

// RunUpdates looks for a new release once a day and notes how the last update
// ended. Installing at night happens only when the owner turned that on.
func (s *Server) RunUpdates(ctx context.Context) {
	go s.updates.Run(ctx)
	go s.updates.RunAuto(ctx)
}
