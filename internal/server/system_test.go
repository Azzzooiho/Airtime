// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

type settingsView struct {
	Values  map[string]bool
	History []settingChange
}

func TestSettingsAreOffAndCanBeUndone(t *testing.T) {
	r := newRig(t).setup()
	var v settingsView
	r.do("GET", "/api/settings", nil).into(&v)
	if len(v.Values) != 2 || v.Values["updates.auto"] || v.Values["updates.tests"] || len(v.History) != 0 {
		t.Fatalf("a fresh install has %+v", v)
	}
	r.do("POST", "/api/settings", map[string]any{"key": "updates.seen", "on": true}).want(400, "bad_request")
	for range 2 { // saying the same twice is one change
		r.do("POST", "/api/settings", map[string]any{"key": "updates.auto", "on": true}).want(200, "")
	}
	r.do("GET", "/api/settings", nil).into(&v)
	if !v.Values["updates.auto"] || len(v.History) != 1 || v.History[0].Old || !v.History[0].New {
		t.Fatalf("after turning on: %+v", v)
	}
	r.do("POST", "/api/settings/1/undo", nil).want(200, "")
	r.do("GET", "/api/settings", nil).into(&v)
	if v.Values["updates.auto"] || len(v.History) != 2 {
		t.Fatalf("after undo: %+v", v)
	}
	r.do("POST", "/api/settings/99/undo", nil).want(404, "not_found")
}

func TestNewPasswordSignsOutOtherDevices(t *testing.T) {
	r := newRig(t).setup()
	mine, csrf := r.cookie, r.csrf
	r.cookie = nil
	r.keep(r.do("POST", "/api/login", map[string]string{"username": "Sam", "password": password}))
	other, otherCSRF := r.cookie, r.csrf
	r.cookie, r.csrf = mine, csrf

	const next = "another long password"
	r.do("POST", "/api/password", map[string]string{"password": "wrong", "newPassword": next}).want(403, "wrong_password")
	r.do("POST", "/api/password", map[string]string{"password": password, "newPassword": "short"}).want(422, "bad_password")
	r.do("POST", "/api/password", map[string]string{"password": password, "newPassword": next}).want(200, "")
	r.do("GET", "/api/settings", nil).want(200, "")
	r.cookie, r.csrf = other, otherCSRF
	r.do("GET", "/api/settings", nil).want(401, "signed_out")
	r.cookie = nil
	r.do("POST", "/api/login", map[string]string{"username": "Sam", "password": next}).want(200, "")
}

func TestConnectionSaysHowADeviceComesIn(t *testing.T) {
	r := newRig(t).setup()
	for from, want := range map[string]string{"127.0.0.1:1": "machine", "192.168.1.9:1": "home", "100.101.1.2:1": "tailscale"} {
		var c struct {
			Via   string
			HTTPS bool
		}
		r.from = from
		r.do("GET", "/api/connection", nil).into(&c)
		if c.Via != want || c.HTTPS {
			t.Errorf("%s: %+v", from, c)
		}
	}
}

func TestPages(t *testing.T) {
	r := newRig(t)
	r.s.Web = fstest.MapFS{
		"index.html":        {Data: []byte("the app")},
		"blocked.html":      {Data: []byte("not from the internet")},
		"assets/app-1.js":   {Data: []byte("code")},
		"assets/font.woff2": {Data: []byte("font")},
	}
	r.h = r.s.Handler()
	for _, c := range []struct {
		path, body, kind string
		status           int
	}{
		{"/", "the app", "text/html", 200},
		{"/progress/arms", "the app", "text/html", 200},
		{"/assets/app-1.js", "code", "text/javascript", 200},
		{"/assets/old.js", "404", "text/plain", 404}, // not the app: a browser would run it as code
		{"/../../etc/passwd", "", "", 0},
	} {
		a := r.do("GET", c.path, nil)
		if c.status == 0 {
			if strings.Contains(a.Body.String(), "root:") {
				t.Errorf("%s leaves the folder", c.path)
			}
			continue
		}
		if a.Code != c.status || !strings.Contains(a.Body.String(), c.body) || !strings.HasPrefix(a.Header().Get("Content-Type"), c.kind) {
			t.Errorf("%s: %d %q %s", c.path, a.Code, a.Body, a.Header())
		}
	}
	if a := r.do("GET", "/", nil); a.Header().Get("Content-Security-Policy") == "" || a.Header().Get("Cache-Control") == "public, max-age=31536000, immutable" {
		t.Errorf("start page headers: %v", a.Header())
	}
	r.do("POST", "/", nil).want(405, "bad_request")
	r.from = "8.8.8.8:1"
	if a := r.do("GET", "/progress", nil); a.Code != http.StatusForbidden || !strings.Contains(a.Body.String(), "not from the internet") {
		t.Errorf("internet visitor: %d %s", a.Code, a.Body)
	}
}
