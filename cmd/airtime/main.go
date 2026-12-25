// SPDX-License-Identifier: AGPL-3.0-or-later

// Command airtime runs the app and its few maintenance commands.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/azzzooiho/airtime/internal/auth"
	"github.com/azzzooiho/airtime/internal/brand"
	"github.com/azzzooiho/airtime/internal/db"
	"github.com/azzzooiho/airtime/internal/server"
	"github.com/azzzooiho/airtime/internal/version"
)

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// dropRoot continues as the owner of the data folder when an administrator runs
// a command with sudo. Files made by root would lock the service out.
func dropRoot(dir string) error {
	st, err := os.Stat(dir)
	if err != nil || os.Geteuid() != 0 {
		return nil
	}
	own, ok := st.Sys().(*syscall.Stat_t)
	if !ok || own.Uid == 0 {
		return nil
	}
	return errors.Join(syscall.Setgroups(nil), syscall.Setgid(int(own.Gid)), syscall.Setuid(int(own.Uid)))
}

func run() error {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	dir := env("AIRTIME_DATA", "/var/lib/"+brand.Slug)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve", "reset-password":
	case "version":
		fmt.Println(brand.Name, version.Version)
		return nil
	case "setup-code":
		code, err := auth.SetupToken{Path: filepath.Join(dir, "setup-token")}.Read()
		if errors.Is(err, os.ErrNotExist) {
			return errors.New("there is no setup code: the account exists already, or the app has not started yet")
		}
		if err == nil {
			fmt.Println(code)
		}
		return err
	default:
		return fmt.Errorf("unknown command %q; use serve, setup-code, reset-password or version", cmd)
	}
	if err := dropRoot(dir); err != nil {
		return err
	}
	d, err := db.Open(ctx, filepath.Join(dir, "db", brand.Slug+".db"), log)
	if err != nil {
		return err
	}
	defer d.Close()
	if cmd == "reset-password" {
		// Read from the keyboard, so the password never ends up in the shell's history.
		fmt.Print("New password (at least 10 characters): ")
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			return err
		}
		name, err := server.ResetPassword(ctx, d, strings.TrimRight(line, "\r\n"))
		if err == nil {
			fmt.Printf("Done. Sign in as %s. Two-step login is off, and all devices are signed out.\n", name)
		}
		return err
	}
	s, err := server.New(d, dir, log)
	if err != nil {
		return err
	}
	worker := make(chan struct{})
	go func() { s.Work(ctx); close(worker) }()
	s.RunUpdates(ctx)
	// Only this machine by default; Tailscale passes visitors on from here.
	srv := &http.Server{Addr: env("AIRTIME_LISTEN", brand.DefaultListen), Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	log.Info("started", "address", "http://"+srv.Addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-worker
	return nil
}
