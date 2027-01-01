// Command dcw is the Diet Coke tracker server.
//
//	dcw serve        run the server (default)
//	dcw healthcheck  exit 0 if the local server is healthy (for the container health check)
//	dcw backup PATH  write a consistent snapshot of the database to PATH
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // bundle time-zone data; the minimal image has none

	"github.com/DanWillman/diet-coke-wrapped/internal/access"
	"github.com/DanWillman/diet-coke-wrapped/internal/backup"
	"github.com/DanWillman/diet-coke-wrapped/internal/config"
	"github.com/DanWillman/diet-coke-wrapped/internal/server"
	"github.com/DanWillman/diet-coke-wrapped/internal/store"
	"github.com/DanWillman/diet-coke-wrapped/web"
)

var version = "dev"

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve()
	case "healthcheck":
		err = healthcheck()
	case "backup":
		if len(os.Args) != 3 {
			err = errors.New("usage: dcw backup PATH")
		} else {
			err = backupTo(os.Args[2])
		}
	case "version":
		fmt.Println(version)
	default:
		err = fmt.Errorf("unknown command %q (serve, healthcheck, backup, version)", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "dcw:", err)
		os.Exit(1)
	}
}

func serve() error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DataDir, nil)
	if err != nil {
		return err
	}
	defer st.Close()

	var av *access.Validator
	if cfg.AccessEnabled() {
		av = access.New(cfg.AccessIssuer(), cfg.AccessAUD)
		slog.Info("Cloudflare Access token validation on", "issuer", cfg.AccessIssuer())
	} else {
		slog.Warn("Cloudflare Access token validation OFF: anyone who can reach this port can use the app")
	}

	loc, _ := time.LoadLocation(cfg.DefaultTimezone)
	sched := &backup.Scheduler{Store: st, Loc: loc, Daily: cfg.BackupDaily, Monthly: cfg.BackupMonthly, Hour: 3, Now: time.Now}
	go sched.Run(ctx)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           (&server.Server{Cfg: cfg, Store: st, Access: av, Static: web.Dist(), Version: version}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", srv.Addr, "version", version, "data", cfg.DataDir)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func healthcheck() error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", cfg.Port))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz returned %d", resp.StatusCode)
	}
	return nil
}

func backupTo(dest string) error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	st, err := store.Open(context.Background(), cfg.DataDir, nil)
	if err != nil {
		return err
	}
	defer st.Close()
	return st.Backup(context.Background(), dest)
}
