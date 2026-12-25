// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/azzzooiho/airtime/internal/auth"
	"github.com/azzzooiho/airtime/internal/brand"
)

const (
	cookieName  = brand.Slug + "_session"
	idleTimeout = 14 * 24 * time.Hour
	maxAge      = 90 * 24 * time.Hour
)

func sameToken(a, b string) bool {
	return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (s *Server) userCount(ctx context.Context) (n int, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Server) session(r *http.Request) (session, error) {
	no := refuse(http.StatusUnauthorized, "signed_out")
	c, err := r.Cookie(cookieName)
	if err != nil {
		return session{}, no
	}
	se := session{Hash: auth.HashToken(c.Value)}
	var created, seen int64
	err = s.DB.QueryRowContext(r.Context(), `SELECT u.id, u.username, s.csrf_token, s.created_at, s.last_seen_at
		FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.id_hash = ?`, se.Hash).
		Scan(&se.UserID, &se.Name, &se.CSRF, &created, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		return session{}, no
	}
	if err != nil {
		return session{}, err
	}
	now := s.Now()
	if now.Sub(time.Unix(created, 0)) > maxAge || now.Sub(time.Unix(seen, 0)) > idleTimeout {
		_, _ = s.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE id_hash = ?`, se.Hash)
		return session{}, no
	}
	if now.Unix()-seen > 3600 {
		_, _ = s.DB.ExecContext(r.Context(), `UPDATE sessions SET last_seen_at = ? WHERE id_hash = ?`, now.Unix(), se.Hash)
	}
	return se, nil
}

func (s *Server) cookie(r *http.Request, value string, age int) *http.Cookie {
	_, https, _ := client(r)
	return &http.Cookie{Name: cookieName, Value: value, Path: "/", HttpOnly: true, Secure: https, SameSite: http.SameSiteStrictMode, MaxAge: age} //nolint:gosec // Secure whenever HTTPS is used
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request, user int64) error {
	token, csrf, now := auth.RandomToken(), auth.RandomToken(), s.Now().Unix()
	if _, err := s.DB.ExecContext(r.Context(), `INSERT INTO sessions(id_hash, user_id, csrf_token, created_at, last_seen_at) VALUES(?,?,?,?,?)`,
		auth.HashToken(token), user, csrf, now, now); err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(r, token, int(maxAge.Seconds())))
	return reply(w, map[string]any{"csrf": csrf})
}

func (s *Server) getStatus(w http.ResponseWriter, r *http.Request) error {
	n, err := s.userCount(r.Context())
	if err != nil {
		return err
	}
	out := map[string]any{"name": brand.Name, "needsSetup": n == 0, "signedIn": false}
	if se, err := s.session(r); err == nil {
		var two bool
		if err := s.DB.QueryRowContext(r.Context(), `SELECT totp_enabled FROM users WHERE id = ?`, se.UserID).Scan(&two); err != nil {
			return err
		}
		out["signedIn"], out["username"], out["csrf"], out["twoStep"] = true, se.Name, se.CSRF, two
	}
	return reply(w, out)
}

// allow slows down guessing; name is the account, or "setup".
func (s *Server) allow(w http.ResponseWriter, r *http.Request, name string) error {
	addr, _, _ := client(r)
	if ok, wait := s.limiter.Allow(addr.String(), name); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		return refuse(http.StatusTooManyRequests, "too_many_attempts")
	}
	return nil
}

func (s *Server) postSetup(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Code, Username, Password string }
	if err := read(w, r, &in); err != nil {
		return err
	}
	// The name cannot clash with an account: "\x00" is not allowed in one.
	if err := s.allow(w, r, "\x00setup"); err != nil {
		return err
	}
	if n, err := s.userCount(r.Context()); err != nil {
		return err
	} else if n > 0 {
		return refuse(http.StatusConflict, "already_set_up")
	}
	if !s.setup.Check(in.Code) {
		s.limiter.Failure("\x00setup")
		return refuse(http.StatusForbidden, "wrong_setup_code")
	}
	name := strings.TrimSpace(in.Username)
	if name == "" || len(name) > 40 || strings.ContainsFunc(name, func(c rune) bool { return c < ' ' }) {
		return refuse(http.StatusUnprocessableEntity, "bad_username")
	}
	if auth.ValidatePassword(in.Password) != nil {
		return refuse(http.StatusUnprocessableEntity, "bad_password")
	}
	hash, err := s.hasher.Hash(r.Context(), in.Password)
	if err != nil {
		return err
	}
	// The condition closes the gap between the check above and this line.
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO users(username, password_hash, created_at) SELECT ?,?,? WHERE NOT EXISTS (SELECT 1 FROM users)`, name, hash, s.Now().Unix())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return refuse(http.StatusConflict, "already_set_up")
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if err := s.setup.Remove(); err != nil {
		s.Log.Error("remove setup code", "error", err)
	}
	s.note(r.Context(), "account_created", "")
	return s.signIn(w, r, id)
}

func (s *Server) postLogin(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Username, Password, Code string }
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := s.allow(w, r, in.Username); err != nil {
		return err
	}
	wrong := func() error {
		s.limiter.Failure(in.Username)
		s.note(r.Context(), "login_failed", "")
		return refuse(http.StatusUnauthorized, "wrong_login")
	}
	var id int64
	var hash string
	var two bool
	err := s.DB.QueryRowContext(r.Context(), `SELECT id, password_hash, totp_enabled FROM users WHERE username = ?`, strings.TrimSpace(in.Username)).Scan(&id, &hash, &two)
	if errors.Is(err, sql.ErrNoRows) {
		s.hasher.DummyVerify(r.Context(), in.Password)
		return wrong()
	}
	if err != nil {
		return err
	}
	if _, err := s.hasher.Verify(r.Context(), in.Password, hash); errors.Is(err, auth.ErrMismatch) {
		return wrong()
	} else if err != nil {
		return err
	}
	if two {
		if in.Code == "" {
			return refuse(http.StatusUnauthorized, "code_needed")
		}
		if ok, err := s.checkCode(r.Context(), id, in.Code); err != nil {
			return err
		} else if !ok {
			s.limiter.Failure(in.Username)
			return refuse(http.StatusUnauthorized, "wrong_code")
		}
	}
	s.limiter.Success(in.Username)
	s.note(r.Context(), "signed_in", "")
	return s.signIn(w, r, id)
}

func (s *Server) postLogout(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE id_hash = ?`, current(r).Hash); err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(r, "", -1))
	return done(w)
}

// checkCode accepts a code from the authenticator app or a recovery code. Each
// works once.
func (s *Server) checkCode(ctx context.Context, user int64, code string) (bool, error) {
	var sealed []byte
	var last int64
	if err := s.DB.QueryRowContext(ctx, `SELECT totp_secret, totp_last_step FROM users WHERE id = ?`, user).Scan(&sealed, &last); err != nil {
		return false, err
	}
	if sealed == nil {
		return false, nil
	}
	secret, err := s.box.Open(sealed)
	if err != nil {
		return false, err
	}
	var res sql.Result
	if step, ok := auth.VerifyTOTP(secret, code, s.Now(), last); ok {
		res, err = s.DB.ExecContext(ctx, `UPDATE users SET totp_last_step = ? WHERE id = ? AND totp_last_step < ?`, step, user, step)
	} else {
		res, err = s.DB.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?`, user, auth.HashRecoveryCode(code))
	}
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// askPassword protects changes to two-step login on a phone left unlocked.
func (s *Server) askPassword(w http.ResponseWriter, r *http.Request, password string) error {
	se := current(r)
	if err := s.allow(w, r, se.Name); err != nil {
		return err
	}
	var hash string
	if err := s.DB.QueryRowContext(r.Context(), `SELECT password_hash FROM users WHERE id = ?`, se.UserID).Scan(&hash); err != nil {
		return err
	}
	_, err := s.hasher.Verify(r.Context(), password, hash)
	if errors.Is(err, auth.ErrMismatch) {
		s.limiter.Failure(se.Name)
		return refuse(http.StatusForbidden, "wrong_password")
	}
	if err == nil {
		s.limiter.Success(se.Name)
	}
	return err
}

func (s *Server) startTwoStep(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Password string }
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := s.askPassword(w, r, in.Password); err != nil {
		return err
	}
	se, secret := current(r), auth.NewTOTPSecret()
	res, err := s.DB.ExecContext(r.Context(), `UPDATE users SET totp_secret = ?, totp_last_step = 0 WHERE id = ? AND totp_enabled = 0`, s.box.Seal(secret), se.UserID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return refuse(http.StatusConflict, "two_step_already_on")
	}
	return reply(w, map[string]string{"secret": auth.TOTPSecretText(secret), "uri": auth.TOTPURI(brand.Name, se.Name, secret)})
}

func (s *Server) confirmTwoStep(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Code string }
	if err := read(w, r, &in); err != nil {
		return err
	}
	se := current(r)
	if err := s.allow(w, r, se.Name); err != nil {
		return err
	}
	if ok, err := s.checkCode(r.Context(), se.UserID, in.Code); err != nil {
		return err
	} else if !ok {
		s.limiter.Failure(se.Name)
		return refuse(http.StatusUnprocessableEntity, "wrong_code")
	}
	codes := auth.NewRecoveryCodes(8)
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(r.Context(), `UPDATE users SET totp_enabled = 1 WHERE id = ? AND totp_enabled = 0`, se.UserID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return refuse(http.StatusConflict, "two_step_already_on")
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM recovery_codes WHERE user_id = ?`, se.UserID); err != nil {
		return err
	}
	for _, c := range codes {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO recovery_codes(user_id, code_hash) VALUES(?,?)`, se.UserID, auth.HashRecoveryCode(c)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.note(r.Context(), "two_step_on", "")
	return reply(w, map[string]any{"recoveryCodes": codes})
}

func (s *Server) stopTwoStep(w http.ResponseWriter, r *http.Request) error {
	var in struct{ Password string }
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := s.askPassword(w, r, in.Password); err != nil {
		return err
	}
	if err := clearTwoStep(r.Context(), s.DB, current(r).UserID); err != nil {
		return err
	}
	s.note(r.Context(), "two_step_off", "")
	return done(w)
}

func clearTwoStep(ctx context.Context, db *sql.DB, user int64) error {
	if _, err := db.ExecContext(ctx, `UPDATE users SET totp_enabled = 0, totp_secret = NULL, totp_last_step = 0 WHERE id = ?`, user); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, user)
	return err
}

// ResetPassword sets a new password from the machine's own command line. It
// also turns two-step login off and signs every device out.
func ResetPassword(ctx context.Context, db *sql.DB, password string) (username string, err error) {
	if err := auth.ValidatePassword(password); err != nil {
		return "", err
	}
	var id int64
	if err := db.QueryRowContext(ctx, `SELECT id, username FROM users ORDER BY id LIMIT 1`).Scan(&id, &username); err != nil {
		return "", err
	}
	hash, err := auth.NewHasher(auth.DefaultParams, 1).Hash(ctx, password)
	if err != nil {
		return "", err
	}
	if _, err := db.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, id); err != nil {
		return "", err
	}
	if err := clearTwoStep(ctx, db, id); err != nil {
		return "", err
	}
	_, err = db.ExecContext(ctx, `DELETE FROM sessions`)
	return username, err
}
