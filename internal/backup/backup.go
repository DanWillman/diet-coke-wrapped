// Package backup takes nightly SQLite snapshots and prunes old ones.
package backup

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Snapshotter interface {
	Backup(ctx context.Context, dest string) error
	BackupDir() string
}

type Scheduler struct {
	Store   Snapshotter
	Loc     *time.Location
	Daily   int // daily snapshots to keep
	Monthly int // monthly snapshots to keep
	Hour    int // local hour after which the day's snapshot is taken
	Now     func() time.Time
}

// Run checks hourly and takes the day's snapshot once it is past Hour. Because
// it checks rather than sleeping until a fixed time, a restart or a server that
// was off overnight still gets its backup.
func (s *Scheduler) Run(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := s.Tick(ctx); err != nil {
			slog.Error("backup failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Scheduler) Tick(ctx context.Context) error {
	now := s.Now().In(s.Loc)
	if now.Hour() < s.Hour {
		return nil
	}
	dir := s.Store.BackupDir()
	daily := filepath.Join(dir, "daily-"+now.Format(time.DateOnly)+".sqlite")
	if _, err := os.Stat(daily); err == nil {
		return nil
	}
	if err := s.Store.Backup(ctx, daily); err != nil {
		return err
	}
	slog.Info("backup written", "path", daily)
	monthly := filepath.Join(dir, "monthly-"+now.Format("2006-01")+".sqlite")
	if _, err := os.Stat(monthly); os.IsNotExist(err) {
		if err := copyFile(daily, monthly); err != nil {
			return fmt.Errorf("monthly backup: %w", err)
		}
	}
	return Prune(dir, s.Daily, s.Monthly)
}

// Prune keeps the newest `daily` daily-* and `monthly` monthly-* snapshots.
// Pre-migration backups are never pruned.
func Prune(dir string, daily, monthly int) error {
	for _, k := range []struct {
		prefix string
		keep   int
	}{{"daily-", daily}, {"monthly-", monthly}} {
		matches, err := filepath.Glob(filepath.Join(dir, k.prefix+"*.sqlite"))
		if err != nil {
			return err
		}
		sort.Sort(sort.Reverse(sort.StringSlice(matches))) // names sort by date
		for i, m := range matches {
			if i >= k.keep && strings.HasPrefix(filepath.Base(m), k.prefix) {
				if err := os.Remove(m); err != nil {
					return err
				}
				slog.Info("pruned backup", "path", m)
			}
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp := dst + ".partial"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
