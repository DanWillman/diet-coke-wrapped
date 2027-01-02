// Command dcw is the Diet Coke tracker server.
//
//	dcw serve        run the server (default)
//	dcw healthcheck  exit 0 if the local server is healthy (for the container health check)
//	dcw backup PATH  write a consistent snapshot of the database to PATH
//	dcw seed-fake [YEAR] [--until-now]
//	                 fill an EMPTY database with a realistic fake year (development only)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata" // bundle time-zone data; the minimal image has none

	"github.com/DanWillman/diet-coke-wrapped/internal/access"
	"github.com/DanWillman/diet-coke-wrapped/internal/backup"
	"github.com/DanWillman/diet-coke-wrapped/internal/config"
	"github.com/DanWillman/diet-coke-wrapped/internal/fake"
	"github.com/DanWillman/diet-coke-wrapped/internal/reminders"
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
	case "seed-fake":
		err = seedFake(os.Args[2:])
	case "version":
		fmt.Println(version)
	default:
		err = fmt.Errorf("unknown command %q (serve, healthcheck, backup, seed-fake, version)", cmd)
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

	notifier, err := reminders.NewNotifier(ctx, st, time.Now)
	if err != nil {
		return err
	}
	go (&reminders.Scheduler{Store: st, Notifier: notifier, Now: time.Now}).Run(ctx)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           (&server.Server{Cfg: cfg, Store: st, Access: av, Static: web.Dist(), Version: version, Notifier: notifier}).Handler(),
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

// seedFake fills an empty database with a generated year. It refuses to run if
// the database has any entries at all, so it can never mix with real data.
func seedFake(args []string) error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	year, untilNow := time.Now().Year(), false
	for _, a := range args {
		if a == "--until-now" {
			untilNow = true
		} else if y, err := strconv.Atoi(a); err == nil && y > 2000 {
			year = y
		} else {
			return fmt.Errorf("usage: dcw seed-fake [YEAR] [--until-now]")
		}
	}
	// Pretend it is the end of the year so a whole year passes validation.
	clock := time.Date(year, 12, 31, 23, 59, 0, 0, time.UTC)
	var until time.Time
	if untilNow {
		clock, until = time.Now(), time.Now()
	}
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DataDir, func() time.Time { return clock })
	if err != nil {
		return err
	}
	defer st.Close()
	n, err := st.CountAllEntries(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("refusing: the database in %s already has %d entries (seed-fake only runs on an empty database)", cfg.DataDir, n)
	}
	drinks := fake.Year(year, cfg.DefaultTimezone, until)
	for _, d := range drinks {
		if _, _, err := st.PutEntry(ctx, d.ID, d.Input); err != nil {
			return fmt.Errorf("entry %s: %w", d.ID, err)
		}
	}
	fmt.Printf("added %d fake drinks for %d\n", len(drinks), year)
	return nil
}
