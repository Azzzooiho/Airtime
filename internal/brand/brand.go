// SPDX-License-Identifier: AGPL-3.0-or-later

// Package brand holds the app's name in one place, so it is easy to change.
package brand

const (
	// Name is shown to people.
	Name = "Airtime"
	// Slug is used in file names, cookies and commands.
	Slug = "airtime"
)

// DefaultListen is where the app listens unless AIRTIME_LISTEN says otherwise.
// Only this machine can reach it; Tailscale passes visitors on from here.
const DefaultListen = "127.0.0.1:8460"
