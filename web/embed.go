// SPDX-License-Identifier: AGPL-3.0-or-later

// Package web holds the built web app (web/dist). Build it with
// "npm --prefix web run build" before "go build".
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built files.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
