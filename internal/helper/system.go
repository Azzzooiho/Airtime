// SPDX-License-Identifier: AGPL-3.0-or-later

package helper

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Unit names.
const (
	appUnit    = "airtime.service"
	updateUnit = "airtime-update.service"
	pkgName    = "airtime"
)

// System is what the helper needs from the machine; tests replace it.
type System interface {
	// Installed is the installed package's Debian version.
	Installed(ctx context.Context) (string, error)
	// PackageInfo reads a .deb's name, version and architecture.
	PackageInfo(ctx context.Context, deb string) (name, version, arch string, err error)
	// Older reports whether Debian version a sorts before b.
	Older(ctx context.Context, a, b string) bool
	// Install installs a .deb, up or down.
	Install(ctx context.Context, deb string) error
	// Repair finishes a package installation that was cut off.
	Repair(ctx context.Context)
	StopApp(ctx context.Context) error
	StartApp(ctx context.Context) error
	// Healthy reports whether the app is up and says it is ready.
	Healthy(ctx context.Context) error
	// Crashes is how often systemd restarted the app since it was
	// last started on purpose.
	Crashes(ctx context.Context) int
	// AppLog is the end of the app's log since a time.
	AppLog(ctx context.Context, since time.Time) string
	// StartUpdate starts the update unit and returns at once.
	StartUpdate(ctx context.Context) error
}

// Debian is the real System.
type Debian struct{ Listen string } // where the app listens

func run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"DEBIAN_FRONTEND=noninteractive", "LC_ALL=C.UTF-8", "HOME=/root",
	}
	out, err := cmd.CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		return s, fmt.Errorf("%s: %w: %s", name, err, tail(s, 2000))
	}
	return s, nil
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "…" + strings.ToValidUTF8(s[len(s)-n:], "")
}

// Installed implements System.
func (Debian) Installed(ctx context.Context) (string, error) {
	return run(ctx, "dpkg-query", "-W", "-f", "${Version}", pkgName)
}

// PackageInfo implements System.
func (Debian) PackageInfo(ctx context.Context, deb string) (name, version, arch string, err error) {
	out, err := run(ctx, "dpkg-deb", "-W", "--showformat", "${Package}\n${Version}\n${Architecture}", deb)
	if err != nil {
		return "", "", "", err
	}
	f := strings.Split(out, "\n")
	if len(f) != 3 {
		return "", "", "", fmt.Errorf("unexpected package details %q", out)
	}
	return f[0], f[1], f[2], nil
}

// Older implements System.
func (Debian) Older(ctx context.Context, a, b string) bool {
	_, err := run(ctx, "dpkg", "--compare-versions", a, "lt", b)
	return err == nil
}

// Install implements System. apt waits for its lock (unattended-upgrades
// may hold it) and resolves new dependencies; config files that were
// edited are kept.
func (Debian) Install(ctx context.Context, deb string) error {
	_, err := run(ctx, "apt-get", "install", "-y", "--no-install-recommends", "--allow-downgrades", "--reinstall",
		"-o", "DPkg::Lock::Timeout=300", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold", deb)
	return err
}

// Repair implements System.
func (Debian) Repair(ctx context.Context) {
	_, _ = run(ctx, "dpkg", "--force-confold", "--configure", "-a")
}

// StopApp implements System.
func (Debian) StopApp(ctx context.Context) error {
	_, err := run(ctx, "systemctl", "stop", appUnit)
	return err
}

// StartApp implements System.
func (Debian) StartApp(ctx context.Context) error {
	_, _ = run(ctx, "systemctl", "reset-failed", appUnit)
	_, err := run(ctx, "systemctl", "start", appUnit)
	return err
}

// StartUpdate implements System.
func (Debian) StartUpdate(ctx context.Context) error {
	_, _ = run(ctx, "systemctl", "reset-failed", updateUnit)
	_, err := run(ctx, "systemctl", "start", "--no-block", updateUnit)
	return err
}

// AppLog implements System.
func (Debian) AppLog(ctx context.Context, since time.Time) string {
	out, err := run(ctx, "journalctl", "-u", appUnit, "--no-pager", "-o", "cat", "-n", "30",
		"--since", fmt.Sprintf("@%d", since.Unix()))
	if err != nil {
		return ""
	}
	return tail(out, 4000)
}

// Crashes implements System.
func (Debian) Crashes(ctx context.Context) int {
	out, err := run(ctx, "systemctl", "show", "-p", "NRestarts", "--value", appUnit)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(out)
	return n
}

// Healthy implements System. /api/status reads the database, so an answer means
// that both the app and its data work.
func (d Debian) Healthy(ctx context.Context) error {
	if _, err := run(ctx, "systemctl", "is-active", "--quiet", appUnit); err != nil {
		return errors.New("the app is not running")
	}
	host, port, err := net.SplitHostPort(d.Listen)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/api/status", nil)
	if err != nil {
		return err
	}
	cl := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := cl.Do(req)
	if err != nil {
		return fmt.Errorf("the app does not answer: %w", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the app says it is not ready (%s)", resp.Status)
	}
	return nil
}

func isRoot() bool { return os.Geteuid() == 0 }
