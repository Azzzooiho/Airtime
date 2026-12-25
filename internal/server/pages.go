// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// pages serves the web app. Addresses such as /progress belong to the app
// itself, so everything that is not a file gets the app's start page.
func (s *Server) pages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "bad_request"})
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if st, err := fs.Stat(s.Web, name); name == "" || err != nil || st.IsDir() {
		if path.Ext(name) != "" {
			http.NotFound(w, r) // a missing file, not a page
			return
		}
		name = "index.html"
	}
	switch {
	case strings.HasPrefix(name, "assets/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable") // the name changes with the content
	case strings.HasSuffix(name, ".webmanifest"):
		w.Header().Set("Content-Type", "application/manifest+json")
	}
	s.serveFile(w, http.StatusOK, name)
}

func (s *Server) serveFile(w http.ResponseWriter, status int, name string) {
	b, err := fs.ReadFile(s.Web, name)
	if err != nil {
		http.Error(w, "This build has no web pages. Run: npm --prefix web run build", http.StatusInternalServerError)
		return
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", contentType(name))
	}
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func contentType(name string) string {
	switch path.Ext(name) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	}
	return "application/octet-stream"
}
