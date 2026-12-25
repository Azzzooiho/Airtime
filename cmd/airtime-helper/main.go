// SPDX-License-Identifier: AGPL-3.0-or-later

// Command airtime-helper installs updates, the one job that needs root.
// systemd runs it; it is not meant to be run by hand.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/azzzooiho/airtime/internal/brand"
	"github.com/azzzooiho/airtime/internal/helper"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	listen := os.Getenv("AIRTIME_LISTEN")
	if listen == "" {
		listen = brand.DefaultListen
	}
	h := helper.New(helper.StateDir, "/var/lib/"+brand.Slug, helper.Debian{Listen: listen}, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	cmd := ""
	if len(os.Args) == 2 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve": // answer the app's requests (airtime-helper.socket)
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
		defer stop()
		lis, err := helper.ActivationListener()
		if err != nil {
			return err
		}
		return h.Serve(ctx, lis, 5*time.Minute)
	case "apply": // carry out a prepared update (airtime-update.service)
		// Not tied to a signal: stopping half-way is worse than finishing.
		return h.Apply(context.Background())
	}
	return errors.New("systemd runs this program; there is nothing to do by hand")
}
