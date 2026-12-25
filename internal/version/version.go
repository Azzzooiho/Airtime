// SPDX-License-Identifier: AGPL-3.0-or-later

// Package version holds build information, set at link time with -ldflags.
package version

// Version is the release version, for example "0.1.0", and "dev" for local builds.
var Version = "dev"

// Repo is the GitHub repository that releases are published to.
const Repo = "Azzzooiho/Airtime"
