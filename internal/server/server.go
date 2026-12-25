// SPDX-License-Identifier: AGPL-3.0-or-later

// Package server is the web service: login, videos, jumps and export. It
// answers with short error codes; the words people read live in web/src/locales.
package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/azzzooiho/airtime/internal/auth"
	"github.com/azzzooiho/airtime/internal/helper"
	"github.com/azzzooiho/airtime/internal/measure"
	"github.com/azzzooiho/airtime/internal/updates"
	"github.com/azzzooiho/airtime/internal/video"
	"github.com/azzzooiho/airtime/web"
)

// Server holds everything a request needs.
type Server struct {
	DB        *sql.DB
	Dir       string // data directory
	Log       *slog.Logger
	Now       func() time.Time
	MaxUpload int64 // bytes
	Web       fs.FS // the built web app

	hasher  *auth.Hasher
	limiter *auth.LoginLimiter
	setup   auth.SetupToken
	box     *auth.Box
	wake    chan struct{}
	upload  chan struct{} // one upload at a time
	updates *updates.Installer
}

// New prepares a server whose data lives in dir.
func New(db *sql.DB, dir string, log *slog.Logger) (*Server, error) {
	if err := os.MkdirAll(filepath.Join(dir, "videos"), 0o700); err != nil {
		return nil, err
	}
	box, err := auth.OpenBox(filepath.Join(dir, "secret.key"))
	if err != nil {
		return nil, err
	}
	s := &Server{
		DB: db, Dir: dir, Log: log, Now: time.Now, MaxUpload: 1 << 30, Web: web.Dist(),
		hasher: auth.NewHasher(auth.DefaultParams, 2), limiter: auth.NewLoginLimiter(),
		setup: auth.SetupToken{Path: filepath.Join(dir, "setup-token")}, box: box,
		wake: make(chan struct{}, 1), upload: make(chan struct{}, 1),
	}
	s.UseUpdates(updates.NewInstaller(updates.New(log), s, helper.NewClient(helper.SocketPath), dir))
	n, err := s.userCount(context.Background())
	if err != nil {
		return nil, err
	}
	if n == 0 {
		_, err = s.setup.Ensure()
	}
	return s, err
}

type handler func(w http.ResponseWriter, r *http.Request) error

// apiError is a refusal that the app explains in words.
type apiError struct {
	Status int
	Code   string
}

func (e apiError) Error() string { return e.Code }

func refuse(status int, code string) error { return apiError{status, code} }

var errNotFound = refuse(http.StatusNotFound, "not_found")

// Handler returns all routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	open := func(p string, h handler) { mux.Handle(p, s.wrap(h, false)) }
	private := func(p string, h handler) { mux.Handle(p, s.wrap(h, true)) }

	open("GET /api/status", s.getStatus)
	open("POST /api/setup", s.postSetup)
	open("POST /api/login", s.postLogin)
	private("POST /api/logout", s.postLogout)
	private("POST /api/two-step/start", s.startTwoStep)
	private("POST /api/two-step/confirm", s.confirmTwoStep)
	private("POST /api/two-step/off", s.stopTwoStep)

	private("POST /api/password", s.postPassword)
	private("GET /api/settings", s.getSettings)
	private("POST /api/settings", s.putSetting)
	private("POST /api/settings/{id}/undo", s.undoSetting)
	private("GET /api/activity", s.getActivity)
	private("GET /api/connection", s.getConnection)
	private("GET /api/update", s.getUpdate)
	private("POST /api/update/check", s.checkUpdate)
	private("POST /api/update/install", s.installUpdate)

	private("GET /api/videos", s.listVideos)
	private("POST /api/videos", s.postVideo)
	private("GET /api/videos/{id}", s.getVideo)
	private("DELETE /api/videos/{id}", s.deleteVideo)
	private("GET /api/videos/{id}/file", s.getVideoFile)
	private("POST /api/videos/{id}/frames", s.cutFrames)
	private("GET /api/videos/{id}/frames/{n}", s.getFrame)
	private("POST /api/videos/{id}/speed", s.postSpeed)

	private("POST /api/jumps/preview", s.previewJump)
	private("GET /api/jumps", s.listJumps)
	private("POST /api/jumps", s.postJump)
	private("DELETE /api/jumps/{id}", s.deleteJump)
	private("GET /api/reach", s.listReach)
	private("POST /api/reach", s.postReach)
	private("DELETE /api/reach/{id}", s.deleteReach)
	private("GET /api/export", s.export)
	open("/api/", func(http.ResponseWriter, *http.Request) error { return errNotFound })
	mux.HandleFunc("/", s.pages)
	return s.guard(mux)
}

// ours are the networks that may reach the app: this machine, home networks and
// Tailscale (100.64.0.0/10 and fd7a:115c:a1e0::/48, which is inside fc00::/7).
var (
	tailscaleNet  = netip.MustParsePrefix("100.64.0.0/10")
	tailscaleNet6 = netip.MustParsePrefix("fd7a:115c:a1e0::/48")
)

func atHome(a netip.Addr) bool {
	a = a.Unmap().WithZone("")
	return a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || tailscaleNet.Contains(a)
}

// client is the visitor's address. Only a proxy on this machine (Tailscale) may
// say on whose behalf it asks.
func client(r *http.Request) (addr netip.Addr, https, ok bool) {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return addr, false, false
	}
	https = r.TLS != nil
	if f := r.Header.Values("X-Forwarded-For"); len(f) > 0 {
		if !addr.Unmap().IsLoopback() {
			return addr, https, true // not our proxy: ignore the claim
		}
		parts := strings.Split(strings.Join(f, ","), ",")
		if addr, err = netip.ParseAddr(strings.TrimSpace(parts[len(parts)-1])); err != nil {
			return addr, false, false
		}
		https = https || r.Header.Get("X-Forwarded-Proto") == "https"
	}
	return addr, https, true
}

// guard refuses visitors from the internet, whatever the network settings are,
// and sets the browser's protections.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob: data:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		defer func() {
			if p := recover(); p != nil {
				s.Log.Error("panic", "path", r.URL.Path, "error", p, "stack", string(debug.Stack()))
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
			}
		}()
		// Tailscale marks visitors from the public internet with this header.
		// UNVERIFIED name; the address check below does not depend on it.
		addr, _, ok := client(r)
		if !ok || !atHome(addr) || r.Header.Get("Tailscale-Funnel-Request") != "" {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "not_from_internet"})
			} else {
				s.serveFile(w, http.StatusForbidden, "blocked.html")
			}
			return
		}
		next.ServeHTTP(w, r)
	})
}

type ctxKey struct{}

type session struct {
	UserID int64
	Name   string
	CSRF   string
	Hash   []byte
}

func current(r *http.Request) session { return r.Context().Value(ctxKey{}).(session) }

func (s *Server) wrap(h handler, private bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := func() error {
			changes := r.Method != http.MethodGet && r.Method != http.MethodHead
			// Browsers always say where a request comes from. This also protects
			// login and setup, which have no session yet.
			if site := r.Header.Get("Sec-Fetch-Site"); changes && site != "" && site != "same-origin" {
				return refuse(http.StatusForbidden, "wrong_origin")
			}
			if private {
				se, err := s.session(r)
				if err != nil {
					return err
				}
				if changes && !sameToken(r.Header.Get("X-CSRF-Token"), se.CSRF) {
					return refuse(http.StatusForbidden, "wrong_origin")
				}
				r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, se))
			}
			return h(w, r)
		}()
		s.fail(w, r, err)
	})
}

// fail turns an error into an answer. Unknown errors are logged, not shown.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if err == nil {
		return
	}
	var a apiError
	var p helper.Problem
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &a):
	case errors.As(err, &p):
		a = apiError{http.StatusConflict, p.Code}
	case errors.Is(err, sql.ErrNoRows):
		a = apiError{http.StatusNotFound, "not_found"}
	case errors.As(err, &tooBig):
		a = apiError{http.StatusRequestEntityTooLarge, "video_too_big"}
	default:
		for _, k := range []error{measure.ErrOrder, measure.ErrFrames, measure.ErrSpeed, measure.ErrImplausible,
			measure.ErrStopwatch, measure.ErrOddSpeed, video.ErrNotVideo, video.ErrTooLong, video.ErrTimes} {
			if errors.Is(err, k) {
				a = apiError{http.StatusUnprocessableEntity, k.Error()}
			}
		}
		if a.Code == "" {
			s.Log.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
			a = apiError{http.StatusInternalServerError, "internal"}
		}
	}
	writeJSON(w, a.Status, map[string]string{"error": a.Code, "detail": p.Detail})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func reply(w http.ResponseWriter, v any) error { writeJSON(w, http.StatusOK, v); return nil }

func done(w http.ResponseWriter) error { return reply(w, map[string]bool{"ok": true}) }

func read(w http.ResponseWriter, r *http.Request, v any) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return refuse(http.StatusBadRequest, "bad_request")
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, errNotFound
	}
	return id, nil
}

// note adds a line to the activity log. Never pass health details or secrets.
func (s *Server) note(ctx context.Context, action, detail string) {
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO activity(at, action, detail) VALUES(?,?,?)`, s.Now().Unix(), action, detail); err != nil {
		s.Log.Error("activity log", "error", err)
	}
}

func (s *Server) deleteRow(ctx context.Context, table string, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id) //nolint:gosec // table is a constant in the callers
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	return nil
}
