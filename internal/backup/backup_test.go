package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeStore struct{ dir string }

func (f fakeStore) BackupDir() string { return f.dir }
func (f fakeStore) Backup(_ context.Context, dest string) error {
	return os.WriteFile(dest, []byte("db"), 0o600)
}

func TestTickAndPrune(t *testing.T) {
	dir := t.TempDir()
	loc, _ := time.LoadLocation("America/Chicago")
	now := time.Date(2027, 1, 1, 2, 0, 0, 0, loc)
	s := &Scheduler{Store: fakeStore{dir}, Loc: loc, Daily: 3, Monthly: 2, Hour: 3, Now: func() time.Time { return now }}
	ctx := context.Background()

	s.Tick(ctx) // before 03:00: nothing
	if m, _ := filepath.Glob(filepath.Join(dir, "*")); len(m) != 0 {
		t.Fatalf("backed up too early: %v", m)
	}
	os.WriteFile(filepath.Join(dir, "pre-migrate-0002-x.sqlite"), []byte("x"), 0o600)
	// Run once a day for 70 days, several ticks a day.
	for d := 0; d < 70; d++ {
		for _, h := range []int{3, 9, 23} {
			now = time.Date(2027, 1, 1+d, h, 0, 0, 0, loc)
			if err := s.Tick(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	daily, _ := filepath.Glob(filepath.Join(dir, "daily-*.sqlite"))
	monthly, _ := filepath.Glob(filepath.Join(dir, "monthly-*.sqlite"))
	pre, _ := filepath.Glob(filepath.Join(dir, "pre-migrate-*.sqlite"))
	if len(daily) != 3 || len(monthly) != 2 || len(pre) != 1 {
		t.Fatalf("daily %v monthly %v pre %v", daily, monthly, pre)
	}
	if filepath.Base(daily[2]) != "daily-2027-03-11.sqlite" || filepath.Base(monthly[1]) != "monthly-2027-03.sqlite" {
		t.Fatalf("kept the wrong ones: %v %v", daily, monthly)
	}
}
