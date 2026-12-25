// SPDX-License-Identifier: AGPL-3.0-or-later

package helper

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azzzooiho/airtime/internal/release"
	"github.com/azzzooiho/airtime/internal/release/releasetest"
)

// machine is a pretend Debian. A package's content is its version; one that
// ends in "broken" damages the database and never gets healthy.
type machine struct {
	installed, content string
	running            bool
	db                 string
	started            int
	failInstall        error
}

func content(deb string) string { b, _ := os.ReadFile(deb); return string(b) }

func (m *machine) Installed(context.Context) (string, error) { return m.installed, nil }
func (m *machine) PackageInfo(_ context.Context, deb string) (name, version, arch string, err error) {
	v, _, _ := strings.Cut(content(deb), " ")
	return "airtime", v, "amd64", nil
}
func (m *machine) Older(_ context.Context, a, b string) bool { return a < b }
func (m *machine) Install(_ context.Context, deb string) error {
	if m.failInstall != nil && strings.Contains(content(deb), "refused") {
		return m.failInstall
	}
	m.content = content(deb)
	m.installed, _, _ = strings.Cut(m.content, " ")
	if strings.HasSuffix(m.content, "broken") {
		_ = os.WriteFile(m.db, []byte("damaged"), 0o600)
	}
	m.running = true
	return nil
}
func (m *machine) Repair(context.Context)         {}
func (m *machine) StopApp(context.Context) error  { m.running = false; return nil }
func (m *machine) StartApp(context.Context) error { m.running = true; return nil }
func (m *machine) Healthy(context.Context) error {
	if !m.running || strings.HasSuffix(m.content, "broken") {
		return errors.New("not running")
	}
	return nil
}
func (m *machine) Crashes(context.Context) int              { return 0 }
func (m *machine) AppLog(context.Context, time.Time) string { return "the log" }
func (m *machine) StartUpdate(context.Context) error        { m.started++; return nil }

type rig struct {
	*Helper
	t   *testing.T
	m   *machine
	key releasetest.Key
}

func newRig(t *testing.T) *rig {
	dir, data := t.TempDir(), t.TempDir()
	m := &machine{installed: "0.9.0", content: "0.9.0", running: true, db: filepath.Join(data, "db", "airtime.db")}
	key := releasetest.NewKey(t)
	r := &rig{&Helper{Dir: dir, DataDir: data, Keys: key.Pub, Sys: m, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		HealthTimeout: 20 * time.Millisecond, HealthEvery: time.Millisecond, Settle: 2 * time.Millisecond}, t, m, key}
	r.write(m.db, "good")
	r.write(filepath.Join(dir, "installed.deb"), "0.9.0")
	return r
}

func (r *rig) write(name, s string) {
	r.t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o700), os.WriteFile(name, []byte(s), 0o600)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) stage(v string, files map[string][]byte) {
	for name, b := range files {
		r.write(filepath.Join(r.DataDir, StagingDir, v, name), string(b))
	}
}

func (r *rig) refused(req UpdateRequest, code string) {
	r.t.Helper()
	var p Problem
	if _, err := r.Prepare(context.Background(), req); !errors.As(err, &p) || p.Code != code {
		r.t.Errorf("%+v: got %v, want %s", req, err, code)
	}
	if r.m.started != 0 {
		r.t.Fatal("an update was started")
	}
}

func (r *rig) apply(v, deb string) State {
	r.t.Helper()
	r.stage(v, r.key.Files(v, []byte(deb)))
	if _, err := r.Prepare(context.Background(), UpdateRequest{Version: v}); err != nil {
		r.t.Fatal(err)
	}
	_ = r.Apply(context.Background())
	s, err := r.Status(context.Background())
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := os.Stat(r.dbCopy()); err == nil {
		r.t.Error("the temporary copy of the database is still there")
	}
	return s.State
}

func TestRefusals(t *testing.T) {
	r := newRig(t)
	r.refused(UpdateRequest{Version: "../../etc"}, "bad_version")
	r.refused(UpdateRequest{Version: "0.8.0"}, "not_newer")
	r.refused(UpdateRequest{Version: "0.9.0"}, "not_newer")
	r.refused(UpdateRequest{Version: "0.9.1"}, "update_incomplete")

	good := r.key.Files("0.9.1", []byte("0.9.1"))
	changed := r.key.Files("0.9.1", []byte("0.9.1"))
	changed[release.PackageFile("0.9.1")] = []byte("0.9.1 changed")
	r.stage("0.9.1", changed)
	r.refused(UpdateRequest{Version: "0.9.1"}, "not_genuine")

	r.stage("0.9.1", releasetest.NewKey(t).Files("0.9.1", []byte("0.9.1"))) // somebody else's key
	r.refused(UpdateRequest{Version: "0.9.1"}, "not_genuine")

	old := r.key.Files("0.9.1", []byte("0.9.1")) // an old signature under a new number
	r.stage("0.9.2", map[string][]byte{release.PackageFile("0.9.2"): old[release.PackageFile("0.9.1")], release.SumsFile: old[release.SumsFile], release.SignatureFile: old[release.SignatureFile]})
	r.refused(UpdateRequest{Version: "0.9.2"}, "not_genuine")

	r.stage("0.9.1", good)
	if err := os.Remove(filepath.Join(r.DataDir, StagingDir, "0.9.1", release.SignatureFile)); err != nil {
		t.Fatal(err)
	}
	r.refused(UpdateRequest{Version: "0.9.1"}, "not_signed")

	// A link to a file that the app itself may not read.
	secret := filepath.Join(t.TempDir(), "secret")
	r.write(secret, "0.9.1")
	r.stage("0.9.1", good)
	link := filepath.Join(r.DataDir, StagingDir, "0.9.1", release.PackageFile("0.9.1"))
	if err := errors.Join(os.Remove(link), os.Symlink(secret, link)); err != nil {
		t.Fatal(err)
	}
	r.refused(UpdateRequest{Version: "0.9.1"}, "update_incomplete")

	// Without the installed version's package there is nothing to go back to.
	r.stage("0.9.1", good)
	_ = os.Remove(link)
	r.stage("0.9.1", good)
	_ = os.Remove(r.installedDeb())
	r.refused(UpdateRequest{Version: "0.9.1"}, "no_way_back")
}

func TestUpdate(t *testing.T) {
	r := newRig(t)
	if s := r.apply("0.9.1", "0.9.1"); s.Phase != PhaseDone || s.Error != "" || r.m.installed != "0.9.1" || content(r.m.db) != "good" {
		t.Fatalf("%+v %+v", s, r.m)
	}
	if content(r.installedDeb()) != "0.9.1" {
		t.Error("the next update could not go back to this version")
	}
}

func TestBrokenVersionsAreUndone(t *testing.T) {
	r := newRig(t)
	s := r.apply("0.9.1", "0.9.1 broken")
	if s.Phase != PhaseRolledBack || s.Log != "the log" || r.m.installed != "0.9.0" || !r.m.running || content(r.m.db) != "good" {
		t.Fatalf("does not start: %+v %+v db %q", s, r.m, content(r.m.db))
	}
	r.m.failInstall = errors.New("dpkg says no")
	if s := r.apply("0.9.2", "0.9.2 refused"); s.Phase != PhaseRolledBack || r.m.installed != "0.9.0" || !r.m.running {
		t.Fatalf("does not install: %+v %+v", s, r.m)
	}
}

func TestPowerCut(t *testing.T) {
	r := newRig(t)
	r.write(filepath.Join(r.dbCopy(), "airtime.db"), "good")
	r.write(r.m.db, "half written")
	r.m.installed, r.m.content, r.m.running = "0.9.1", "0.9.1", false
	if err := r.writeState(State{Phase: PhaseInstalling, From: "0.9.0", To: "0.9.1"}); err != nil {
		t.Fatal(err)
	}
	r.refused(UpdateRequest{Version: "0.9.2"}, "update_running")
	if err := r.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s, _ := r.readState(); s.Phase != PhaseRolledBack || r.m.installed != "0.9.0" || content(r.m.db) != "good" {
		t.Fatalf("%+v %+v", s, r.m)
	}
}
