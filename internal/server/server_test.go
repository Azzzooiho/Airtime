// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base32"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azzzooiho/airtime/internal/auth"
	"github.com/azzzooiho/airtime/internal/db"
)

const password = "a long enough password"

type rig struct {
	t      *testing.T
	s      *Server
	h      http.Handler
	cookie *http.Cookie
	csrf   string
	from   string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	dir := t.TempDir()
	ctx, stop := context.WithCancel(context.Background())
	d, err := db.Open(ctx, filepath.Join(dir, "db", "t.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(d, dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	s.hasher = auth.NewHasher(auth.Argon2Params{MemoryKiB: 64, Iterations: 1, Parallelism: 1, SaltLen: 16, KeyLen: 32}, 2)
	done := make(chan struct{})
	go func() { s.Work(ctx); close(done) }()
	t.Cleanup(func() { stop(); <-done; _ = d.Close() })
	return &rig{t: t, s: s, h: s.Handler(), from: "127.0.0.1:5000"}
}

type answer struct {
	*httptest.ResponseRecorder
	t *testing.T
}

func (r *rig) do(method, path string, body any, change ...func(*http.Request)) answer {
	r.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	default:
		j, _ := json.Marshal(b)
		rd = bytes.NewReader(j)
	}
	q := httptest.NewRequest(method, path, rd)
	q.RemoteAddr = r.from
	if r.cookie != nil {
		q.AddCookie(r.cookie)
		q.Header.Set("X-CSRF-Token", r.csrf)
	}
	for _, f := range change {
		f(q)
	}
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, q)
	return answer{w, r.t}
}

func (a answer) want(status int, code string) {
	a.t.Helper()
	var e struct{ Error string }
	_ = json.Unmarshal(a.Body.Bytes(), &e)
	if a.Code != status || e.Error != code {
		a.t.Fatalf("got %d %s, want %d %q", a.Code, a.Body, status, code)
	}
}

func (a answer) into(v any) {
	a.t.Helper()
	if a.Code != 200 {
		a.t.Fatalf("got %d %s", a.Code, a.Body)
	}
	if err := json.Unmarshal(a.Body.Bytes(), v); err != nil {
		a.t.Fatal(err)
	}
}

func (r *rig) keep(a answer) {
	r.t.Helper()
	var in struct{ CSRF string }
	a.into(&in)
	r.csrf, r.cookie = in.CSRF, a.Result().Cookies()[0]
}

func (r *rig) setup() *rig {
	r.t.Helper()
	code, err := r.s.setup.Read()
	if err != nil {
		r.t.Fatal(err)
	}
	r.keep(r.do("POST", "/api/setup", map[string]string{"code": code, "username": "Sam", "password": password}))
	return r
}

func TestFirstAccountNeedsTheCodeAndHappensOnce(t *testing.T) {
	r := newRig(t)
	r.do("POST", "/api/setup", map[string]string{"code": "nope", "username": "Sam", "password": password}).want(403, "wrong_setup_code")
	code, _ := r.s.setup.Read()
	r.do("POST", "/api/setup", map[string]string{"code": code, "username": "Sam", "password": "short"}).want(422, "bad_password")
	r.setup()
	r.do("POST", "/api/setup", map[string]string{"code": code, "username": "Eve", "password": password}).want(409, "already_set_up")
	var st struct {
		NeedsSetup, SignedIn bool
		Username             string
	}
	r.do("GET", "/api/status", nil).into(&st)
	if st.NeedsSetup || !st.SignedIn || st.Username != "Sam" {
		t.Errorf("status %+v", st)
	}
	if !r.cookie.HttpOnly || r.cookie.SameSite != http.SameSiteStrictMode {
		t.Error("the login cookie is not protected")
	}
}

// Every address except these few must refuse a visitor who is not signed in.
func TestEverythingElseNeedsLogin(t *testing.T) {
	r := newRig(t).setup()
	r.cookie = nil
	for _, p := range []string{"GET /api/videos", "POST /api/videos", "GET /api/videos/1", "DELETE /api/videos/1", "GET /api/videos/1/file",
		"POST /api/videos/1/frames", "GET /api/videos/1/frames/1", "POST /api/videos/1/speed", "POST /api/jumps/preview", "GET /api/jumps",
		"POST /api/jumps", "DELETE /api/jumps/1", "GET /api/reach", "POST /api/reach", "DELETE /api/reach/1", "GET /api/export",
		"POST /api/logout", "POST /api/two-step/start", "POST /api/two-step/confirm", "POST /api/two-step/off"} {
		m, path, _ := strings.Cut(p, " ")
		r.do(m, path, nil).want(401, "signed_out")
	}
	r.do("GET", "/api/nonsense", nil).want(404, "not_found")
}

func TestOtherSitesCannotAct(t *testing.T) {
	r := newRig(t).setup()
	body := map[string]any{"type": "arms", "standingCm": 220, "touchCm": 255}
	r.do("POST", "/api/reach", body, func(q *http.Request) { q.Header.Del("X-CSRF-Token") }).want(403, "wrong_origin")
	r.do("POST", "/api/reach", body, func(q *http.Request) { q.Header.Set("Sec-Fetch-Site", "cross-site") }).want(403, "wrong_origin")
	r.do("POST", "/api/reach", body).want(200, "")
}

func TestInternetVisitorsAreRefused(t *testing.T) {
	r := newRig(t)
	forwarded := func(v string) func(*http.Request) {
		return func(q *http.Request) { q.Header.Set("X-Forwarded-For", v) }
	}
	for _, c := range []struct {
		from, fwd string
		ok        bool
	}{
		{"127.0.0.1:1", "", true}, {"192.168.1.20:1", "", true}, {"100.101.1.2:1", "", true}, {"[fd7a:115c:a1e0::1]:1", "", true},
		{"8.8.8.8:1", "", false}, {"[2001:4860::1]:1", "", false}, {"100.128.0.1:1", "", false},
		{"127.0.0.1:1", "100.70.1.1", true}, {"127.0.0.1:1", "8.8.8.8", false}, {"127.0.0.1:1", "192.168.1.1, 8.8.8.8", false},
		{"127.0.0.1:1", "rubbish", false}, {"8.8.8.8:1", "192.168.1.1", false},
	} {
		r.from = c.from
		var ch []func(*http.Request)
		if c.fwd != "" {
			ch = append(ch, forwarded(c.fwd))
		}
		if a := r.do("GET", "/api/status", nil, ch...); (a.Code == 200) != c.ok {
			t.Errorf("%s for %q: got %d", c.from, c.fwd, a.Code)
		}
	}
	r.from = "127.0.0.1:1"
	r.do("GET", "/api/status", nil, func(q *http.Request) { q.Header.Set("Tailscale-Funnel-Request", "?1") }).want(403, "not_from_internet")
}

func TestLoginIsSlowedDown(t *testing.T) {
	r := newRig(t).setup()
	r.cookie = nil
	login := func(user, pw string) answer {
		return r.do("POST", "/api/login", map[string]string{"username": user, "password": pw})
	}
	login("nobody", password).want(401, "wrong_login") // same answer as a wrong password
	for range 5 {
		login("Sam", "wrong wrong wrong").want(401, "wrong_login")
	}
	a := login("sam ", password)
	a.want(429, "too_many_attempts")
	if a.Header().Get("Retry-After") == "" {
		t.Error("no waiting time")
	}
}

func TestTwoStepLogin(t *testing.T) {
	r := newRig(t).setup()
	now := time.Now()
	r.s.Now = func() time.Time { return now }
	r.do("POST", "/api/two-step/start", map[string]string{"password": "not my password"}).want(403, "wrong_password")
	var st struct{ Secret, URI string }
	r.do("POST", "/api/two-step/start", map[string]string{"password": password}).into(&st)
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ReplaceAll(st.Secret, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	code := func() string { return auth.TOTPCode(secret, auth.TOTPStep(now)) }
	r.do("POST", "/api/two-step/confirm", map[string]string{"code": "abcdef"}).want(422, "wrong_code")
	var rc struct{ RecoveryCodes []string }
	r.do("POST", "/api/two-step/confirm", map[string]string{"code": code()}).into(&rc)
	if len(rc.RecoveryCodes) != 8 {
		t.Fatalf("%d recovery codes", len(rc.RecoveryCodes))
	}
	r.do("POST", "/api/two-step/start", map[string]string{"password": password}).want(409, "two_step_already_on")

	old := r.cookie
	r.cookie = nil
	r.from = "192.168.1.7:1" // another device: attempts are limited per address
	login := func(c string) answer {
		return r.do("POST", "/api/login", map[string]string{"username": "Sam", "password": password, "code": c})
	}
	login("").want(401, "code_needed")
	login(code()).want(401, "wrong_code") // used already
	now = now.Add(time.Minute)
	login(code()).want(200, "")
	login(rc.RecoveryCodes[0]).want(200, "")
	login(rc.RecoveryCodes[0]).want(401, "wrong_code")

	// The secret is encrypted in the database.
	var sealed []byte
	if err := r.s.DB.QueryRow(`SELECT totp_secret FROM users`).Scan(&sealed); err != nil || bytes.Contains(sealed, secret) {
		t.Errorf("secret stored in the open (%v)", err)
	}
	if _, err := ResetPassword(context.Background(), r.s.DB, "another long password"); err != nil {
		t.Fatal(err)
	}
	r.cookie = old
	r.do("GET", "/api/jumps", nil).want(401, "signed_out")
	r.cookie = nil
	r.s.hasher = auth.NewHasher(auth.DefaultParams, 1)
	r.do("POST", "/api/login", map[string]string{"username": "Sam", "password": "another long password"}).want(200, "")
}

func TestSessionsEnd(t *testing.T) {
	r := newRig(t).setup()
	real := time.Now()
	r.s.Now = func() time.Time { return real.Add(idleTimeout + time.Hour) }
	r.do("GET", "/api/jumps", nil).want(401, "signed_out")
	r = newRig(t).setup()
	r.do("POST", "/api/logout", nil).want(200, "")
	r.do("GET", "/api/jumps", nil).want(401, "signed_out")
}

// jumpClip is a 240 fps clip saved eight times slower, with a location in it.
// The picture is white while in the air: 0.6 s, or 44.1 cm.
func jumpClip(t *testing.T) []byte {
	t.Helper()
	p := filepath.Join(t.TempDir(), "in.mp4")
	out, err := exec.Command("ffmpeg", "-v", "error", "-nostdin", "-f", "lavfi", "-i",
		"color=black:s=320x180:r=240:d=1.5,format=gray,geq=lum='if(between(T,0.4999,1.0999),235,16)',setpts=8*PTS",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "ultrafast", "-fps_mode", "passthrough", "-video_track_timescale", "90000",
		"-metadata", "location=+48.8584+002.2945/", p).CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type vid struct {
	ID         int64
	Status     string
	Error      string
	SpeedKnown bool
	Times      []float64
}

func (r *rig) uploaded(body []byte) (v vid) {
	r.t.Helper()
	r.do("POST", "/api/videos?name=../../jump.mp4", body).into(&v)
	id := v.ID
	for range 400 {
		r.do("GET", fmt.Sprintf("/api/videos/%d", id), nil).into(&v)
		if v.Status == "ready" || v.Status == "failed" {
			return v
		}
		time.Sleep(25 * time.Millisecond)
	}
	r.t.Fatal("the clip was never finished")
	return v
}

func TestUploadToHistory(t *testing.T) {
	r := newRig(t).setup()
	clip := jumpClip(t)
	v := r.uploaded(clip)
	if v.Status != "ready" || v.SpeedKnown {
		t.Fatalf("video %+v", v)
	}
	base := fmt.Sprintf("/api/videos/%d", v.ID)
	files, _ := os.ReadDir(r.s.videoDir(v.ID))
	if len(files) != 1 || files[0].Name() != "clip.mp4" {
		t.Errorf("left on disk: %v", files)
	}
	if a := r.do("GET", base+"/file", nil); a.Code != 200 || bytes.Contains(a.Body.Bytes(), []byte("48.8584")) {
		t.Error("the location was not removed")
	}
	jump := map[string]any{"videoId": v.ID, "type": "arms", "takeoff": 120, "landing": 264}
	r.do("POST", "/api/jumps", jump).want(422, "speed_unknown")
	r.do("POST", base+"/speed", map[string]any{"frame1": 0, "frame2": 359, "watch1": 0, "watch2": 1.5}).want(422, "stopwatch_too_short")

	// The clip is too short for a stopwatch check, so set the result directly;
	// the check itself is covered by TestSpeedCheck.
	if _, err := r.s.DB.Exec(`UPDATE camera_modes SET factor = 0.125, factor_error = 0.002`); err != nil {
		t.Fatal(err)
	}
	r.do("POST", base+"/frames", map[string]int{"first": 0, "last": 400}).want(422, "frame_out_of_range")
	r.do("POST", base+"/frames", map[string]int{"first": 100, "last": 130}).want(200, "")
	r.do("GET", base+"/frames/120", nil).want(200, "")
	r.do("GET", base+"/frames/131", nil).want(404, "not_found")

	var got struct {
		ID     int64
		Result struct{ HeightCm, LowCm, HighCm float64 }
	}
	r.do("POST", "/api/jumps", jump).into(&got)
	if math.Abs(got.Result.HeightCm-44.1) > 0.2 || got.Result.LowCm >= got.Result.HeightCm || got.Result.HighCm <= got.Result.HeightCm {
		t.Errorf("result %+v", got.Result)
	}
	// A second clip of the same kind needs no new check.
	if v2 := r.uploaded(clip); !v2.SpeedKnown {
		t.Error("the speed check should count for every clip of this kind")
	}
	// Deleting the video keeps the result.
	r.do("DELETE", base, nil).want(200, "")
	if _, err := os.Stat(r.s.videoDir(v.ID)); !os.IsNotExist(err) {
		t.Error("the video is still on disk")
	}
	var hist []struct {
		Type   string
		BestID int64
		Jumps  []struct{ HeightCm float64 }
	}
	r.do("GET", "/api/jumps", nil).into(&hist)
	if len(hist) != 3 || len(hist[1].Jumps) != 1 || hist[1].BestID != got.ID || len(hist[0].Jumps)+len(hist[2].Jumps) != 0 {
		t.Errorf("history %+v", hist)
	}
}

func TestSpeedCheck(t *testing.T) {
	r := newRig(t).setup()
	v := r.uploaded(jumpClip(t))
	// Pretend that the clip shows 12 s, so that a stopwatch check fits in it.
	r.do("POST", fmt.Sprintf("/api/videos/%d/speed", v.ID), map[string]any{"frame1": 0, "frame2": 300, "watch1": 1, "watch2": 6}).want(200, "")
	if _, err := r.s.DB.Exec(`INSERT INTO jumps(type, video_id, takeoff_frame, landing_frame, flight_seconds, height_cm, low_cm, high_cm, jumped_at) VALUES('arms',?,120,130,0.3,11,10,12,1700000000)`, v.ID); err != nil {
		t.Fatal(err)
	}
	r.do("POST", fmt.Sprintf("/api/videos/%d/speed", v.ID), map[string]any{"frame1": 0, "frame2": 300, "watch1": 0, "watch2": 7}).want(422, "speed_unclear")
	// A new answer corrects jumps that were saved before.
	r.do("POST", fmt.Sprintf("/api/videos/%d/speed", v.ID), map[string]any{"frame1": 0, "frame2": 300, "watch1": 0, "watch2": 10}).want(200, "")
	var flight float64
	if err := r.s.DB.QueryRow(`SELECT flight_seconds FROM jumps`).Scan(&flight); err != nil || math.Abs(flight-10.0/30) > 0.001 {
		t.Errorf("flight %v, %v", flight, err)
	}
}

func TestBadUploads(t *testing.T) {
	r := newRig(t).setup()
	r.do("POST", "/api/videos", []byte("just text, no video")).want(422, "not_a_video")
	v := r.uploaded([]byte("\x00\x00\x00\x18ftypmp42 and then rubbish"))
	if v.Status != "failed" || v.Error != "not_a_video" {
		t.Errorf("video %+v", v)
	}
	if _, err := os.Stat(r.s.videoDir(v.ID)); !os.IsNotExist(err) {
		t.Error("a refused file stayed on disk")
	}
	r.s.MaxUpload = 10
	r.do("POST", "/api/videos", []byte("more than ten bytes")).want(413, "video_too_big")
	r.do("POST", "/api/videos", []byte("more than ten bytes"), func(q *http.Request) { q.ContentLength = -1 }).want(413, "video_too_big")
	left, _ := os.ReadDir(filepath.Join(r.s.Dir, "videos"))
	if len(left) != 0 {
		t.Errorf("left on disk: %v", left)
	}
}

func TestProgressIsHonest(t *testing.T) {
	r := newRig(t).setup()
	add := func(day int, height float64, bent bool) {
		if _, err := r.s.DB.Exec(`INSERT INTO jumps(type, takeoff_frame, landing_frame, flight_seconds, height_cm, low_cm, high_cm, bent_knees, jumped_at) VALUES('hips',1,2,0.5,?,?,?,?,?)`,
			height, height-0.6, height+0.6, bent, 1700000000+day*86400); err != nil {
			t.Fatal(err)
		}
	}
	change := func() (c *struct {
		CM   float64
		Real bool
	}, best int64) {
		var h []struct {
			BestID int64
			Change *struct {
				CM   float64
				Real bool
			}
		}
		r.do("GET", "/api/jumps", nil).into(&h)
		return h[0].Change, h[0].BestID
	}
	add(0, 40, false)
	if c, _ := change(); c != nil {
		t.Error("one test day is not a trend")
	}
	add(20, 41.5, false)
	if c, _ := change(); c == nil || c.Real {
		t.Errorf("1.5 cm must not be celebrated: %+v", c)
	}
	add(40, 50, true)
	if c, best := change(); c.Real || best != 2 {
		t.Errorf("a landing with bent knees counted: %+v, best %d", c, best)
	}
	add(41, 45, false)
	if c, _ := change(); !c.Real {
		t.Errorf("5 cm should count: %+v", c)
	}
}

func TestExport(t *testing.T) {
	r := newRig(t).setup()
	r.do("POST", "/api/reach", map[string]any{"type": "approach", "standingCm": 220, "touchCm": 270}).want(200, "")
	r.do("POST", "/api/reach", map[string]any{"type": "approach", "standingCm": 270, "touchCm": 220}).want(422, "reach_implausible")
	a := r.do("GET", "/api/export", nil)
	z, err := zip.NewReader(bytes.NewReader(a.Body.Bytes()), int64(a.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		files[f.Name] = string(b)
	}
	if len(files) != 3 || !strings.Contains(files["reach-tests.csv"], "approach") || !json.Valid([]byte(files["airtime.json"])) {
		t.Errorf("export %v", files)
	}
}

func TestWorkResumesAfterAPowerCut(t *testing.T) {
	r := newRig(t).setup()
	v := r.uploaded(jumpClip(t))
	// Stopped after the original was removed, before the clip was marked ready.
	if _, err := r.s.DB.Exec(`UPDATE videos SET status = 'working'`); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	r.s.Work(ctx)
	got, err := r.s.videoByID(context.Background(), v.ID)
	if err != nil || got.Status != "ready" || len(got.info.Ticks) != len(v.Times) {
		t.Errorf("status %q, %v", got.Status, err)
	}
}
