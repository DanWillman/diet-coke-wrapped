package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

var fixedNow = time.Date(2027, 3, 14, 18, 0, 0, 0, time.UTC)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), t.TempDir(), func() time.Time { return fixedNow })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func input(rev int64) EntryInput {
	return EntryInput{
		ConsumedAt: "2027-03-14T17:30:00Z", Timezone: "America/Chicago",
		VesselID: 1, VarietyID: 1, LocationID: 1, VolumeML: 355, Rev: rev,
	}
}

const id1 = "0b6c3c1e-8a4f-4b8e-9a51-1f0b5a6f6a01"

func TestPutIsIdempotent(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	e1, created, err := s.PutEntry(ctx, id1, input(1))
	if err != nil || !created {
		t.Fatalf("first put: created=%v err=%v", created, err)
	}
	e2, created, err := s.PutEntry(ctx, id1, input(1))
	if err != nil || created {
		t.Fatalf("repeat put: created=%v err=%v", created, err)
	}
	if e1.CreatedAt != e2.CreatedAt || e2.LocalDate != "2027-03-14" || *e2.LocalMinute != 12*60+30 {
		t.Fatalf("unexpected entry %+v", e2)
	}
	if e2.CaffeineMG != 46 {
		t.Fatalf("caffeine = %v, want 46", e2.CaffeineMG)
	}
	recent, _ := s.RecentEntries(ctx, 10)
	if len(recent) != 1 {
		t.Fatalf("got %d entries, want 1", len(recent))
	}
}

func TestOutOfOrderWritesKeepNewest(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	newer := input(20)
	newer.VolumeML = 591
	if _, _, err := s.PutEntry(ctx, id1, newer); err != nil {
		t.Fatal(err)
	}
	e, _, err := s.PutEntry(ctx, id1, input(10)) // delayed older write
	if err != nil {
		t.Fatal(err)
	}
	if e.VolumeML != 591 {
		t.Fatalf("older write overwrote newer: volume %d", e.VolumeML)
	}
}

func TestDeleteIsRepeatableAndBlocksLateCreate(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	// Delete arrives before the create it undoes.
	if err := s.DeleteEntry(ctx, id1, 5); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteEntry(ctx, id1, 5); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PutEntry(ctx, id1, input(1)); err != nil {
		t.Fatal(err)
	}
	if recent, _ := s.RecentEntries(ctx, 10); len(recent) != 0 {
		t.Fatalf("late create resurrected a deleted entry")
	}
	// A newer write (e.g. undoing the delete) does bring it back.
	if _, _, err := s.PutEntry(ctx, id1, input(9)); err != nil {
		t.Fatal(err)
	}
	if recent, _ := s.RecentEntries(ctx, 10); len(recent) != 1 {
		t.Fatalf("newer write should restore the entry")
	}
}

func TestCaffeineOnlyRecalculatedForVarietyOrVolume(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	s.PutEntry(ctx, id1, input(1))
	// Change the variety default; an unrelated edit must not rewrite history.
	s.db.Exec(`UPDATE varieties SET caffeine_mg_per_100ml = 20 WHERE id = 1`)
	in := input(2)
	note := "lovely"
	in.Note = &note
	e, _, _ := s.PutEntry(ctx, id1, in)
	if e.CaffeineMG != 46 {
		t.Fatalf("note edit changed caffeine to %v", e.CaffeineMG)
	}
	in = input(3)
	in.VolumeML = 500
	e, _, _ = s.PutEntry(ctx, id1, in)
	if e.CaffeineMG != 100 {
		t.Fatalf("volume edit: caffeine %v, want 100", e.CaffeineMG)
	}
}

func TestValidation(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	bad := map[string]func(*EntryInput){
		"tz":     func(e *EntryInput) { e.Timezone = "Mars/Olympus" },
		"time":   func(e *EntryInput) { e.ConsumedAt = "yesterday" },
		"future": func(e *EntryInput) { e.ConsumedAt = "2027-06-01T00:00:00Z" },
		"vessel": func(e *EntryInput) { e.VesselID = 999 },
		"rating": func(e *EntryInput) { r := 6; e.Rating = &r },
		"volume": func(e *EntryInput) { e.VolumeML = 0 },
		"cost":   func(e *EntryInput) { c := -1; e.CostCents = &c },
	}
	for name, mut := range bad {
		in := input(1)
		mut(&in)
		_, _, err := s.PutEntry(ctx, id1, in)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: want validation error, got %v", name, err)
		}
	}
	if _, _, err := s.PutEntry(ctx, "not-a-uuid", input(1)); err == nil {
		t.Error("bad id accepted")
	}
}

func TestUnknownTimeHasNoMinute(t *testing.T) {
	s := newStore(t)
	in := input(1)
	f := false
	in.TimeKnown = &f
	e, _, err := s.PutEntry(context.Background(), id1, in)
	if err != nil || e.LocalMinute != nil || e.TimeKnown {
		t.Fatalf("got %+v, %v", e, err)
	}
}

func TestLocalTime(t *testing.T) {
	cases := []struct {
		utc, tz, date string
		minute        int
	}{
		// Late night in Chicago is already tomorrow in UTC.
		{"2027-03-15T04:30:00Z", "America/Chicago", "2027-03-14", 23*60 + 30},
		// The same instant while travelling in Tokyo.
		{"2027-03-15T04:30:00Z", "Asia/Tokyo", "2027-03-15", 13*60 + 30},
		// US spring-forward day: 03:30 CDT is 08:30 UTC.
		{"2027-03-14T08:30:00Z", "America/Chicago", "2027-03-14", 3*60 + 30},
		// Leap day.
		{"2028-02-29T12:00:00Z", "UTC", "2028-02-29", 12 * 60},
	}
	for _, c := range cases {
		ts, _ := time.Parse(time.RFC3339, c.utc)
		d, m, err := LocalTime(ts, c.tz)
		if err != nil || d != c.date || m != c.minute {
			t.Errorf("%s in %s: got %s %d %v, want %s %d", c.utc, c.tz, d, m, err, c.date, c.minute)
		}
	}
}

func TestHeadlineCountsAndStreak(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	ids := []string{
		"00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002",
		"00000000-0000-4000-8000-000000000003", "00000000-0000-4000-8000-000000000004",
	}
	times := []string{"2027-03-11T18:00:00Z", "2027-03-12T18:00:00Z", "2027-03-13T18:00:00Z", "2027-03-13T19:00:00Z"}
	for i, id := range ids {
		in := input(1)
		in.ConsumedAt = times[i]
		if _, _, err := s.PutEntry(ctx, id, in); err != nil {
			t.Fatal(err)
		}
	}
	// No drink yet on the 14th: streak from yesterday still counts.
	c, err := s.HeadlineCounts(ctx, "2027-03-14")
	if err != nil || c.Today != 0 || c.Year != 4 || c.Streak != 3 {
		t.Fatalf("got %+v %v", c, err)
	}
	c, _ = s.HeadlineCounts(ctx, "2027-03-16")
	if c.Streak != 0 {
		t.Fatalf("streak should have ended, got %d", c.Streak)
	}
}

func TestSurvivesReopenAndBacksUpBeforeMigration(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(ctx, dir, func() time.Time { return fixedNow })
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PutEntry(ctx, id1, input(1)); err != nil {
		t.Fatal(err)
	}
	// Pretend a later migration is pending.
	s.db.Exec(`DELETE FROM schema_migrations WHERE version = 1`)
	s.db.Exec(`INSERT INTO schema_migrations VALUES (0, 'fake', 'x')`)
	s.Close()
	// Re-running 0001 would fail (tables exist), but the backup must come first.
	if _, err := Open(ctx, dir, nil); err == nil {
		t.Fatal("expected migration failure")
	}
	backups, _ := filepath.Glob(filepath.Join(dir, "backups", "pre-migrate-*.sqlite"))
	if len(backups) != 1 {
		t.Fatalf("want 1 pre-migration backup, got %v", backups)
	}
	// The backup holds the entry.
	db, err := openDB(backups[0])
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM entries`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("backup has %d entries (%v), want 1", n, err)
	}
}

func TestBackupRefusesToOverwrite(t *testing.T) {
	s := newStore(t)
	dest := filepath.Join(t.TempDir(), "b.sqlite")
	if err := s.Backup(context.Background(), dest); err != nil {
		t.Fatal(err)
	}
	if err := s.Backup(context.Background(), dest); err == nil {
		t.Fatal("overwrote an existing backup")
	}
}
