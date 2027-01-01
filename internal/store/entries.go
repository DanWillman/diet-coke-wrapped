package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Entry is one drink as stored and returned by the API.
type Entry struct {
	ID          string  `json:"id"`
	ConsumedAt  string  `json:"consumed_at"`
	Timezone    string  `json:"timezone"`
	LocalDate   string  `json:"local_date"`
	LocalMinute *int    `json:"local_minute"`
	TimeKnown   bool    `json:"time_known"`
	VesselID    int64   `json:"vessel_id"`
	VarietyID   int64   `json:"variety_id"`
	LocationID  int64   `json:"location_id"`
	PresetID    *int64  `json:"preset_id"`
	Place       *string `json:"place"`
	OccasionID  *int64  `json:"occasion_id"`
	Rating      *int    `json:"rating"`
	Note        *string `json:"note"`
	VolumeML    int     `json:"volume_ml"`
	CaffeineMG  float64 `json:"caffeine_mg"`
	CostCents   *int    `json:"cost_cents"`
	IsRefill    bool    `json:"is_refill"`
	Rev         int64   `json:"rev"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	DeletedAt   *string `json:"deleted_at,omitempty"`
}

// EntryInput is what the phone sends. Server-derived fields are ignored.
type EntryInput struct {
	ConsumedAt string  `json:"consumed_at"`
	Timezone   string  `json:"timezone"`
	TimeKnown  *bool   `json:"time_known"`
	VesselID   int64   `json:"vessel_id"`
	VarietyID  int64   `json:"variety_id"`
	LocationID int64   `json:"location_id"`
	PresetID   *int64  `json:"preset_id"`
	Place      *string `json:"place"`
	OccasionID *int64  `json:"occasion_id"`
	Rating     *int    `json:"rating"`
	Note       *string `json:"note"`
	VolumeML   int     `json:"volume_ml"`
	CostCents  *int    `json:"cost_cents"`
	IsRefill   bool    `json:"is_refill"`
	// Rev is the phone's clock, in ms, when this version was made. A write
	// with a lower rev than the stored one is ignored (last write wins even if
	// requests arrive out of order).
	Rev int64 `json:"rev"`
}

// ValidationError is a permanent problem with the request; retrying won't help.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, a ...any) error { return &ValidationError{fmt.Sprintf(format, a...)} }

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func ValidID(id string) bool { return uuidRE.MatchString(id) }

// LocalTime returns the local calendar date and minute of day of t in tz.
func LocalTime(t time.Time, tz string) (date string, minute int, err error) {
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "" || strings.EqualFold(tz, "local") {
		return "", 0, invalid("unknown time zone %q", tz)
	}
	lt := t.In(loc)
	return lt.Format(time.DateOnly), lt.Hour()*60 + lt.Minute(), nil
}

func cleanText(p *string, field string, max int) (*string, error) {
	if p == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil, nil
	}
	if !utf8.ValidString(v) {
		return nil, invalid("%s is not valid text", field)
	}
	if utf8.RuneCountInString(v) > max {
		return nil, invalid("%s is longer than %d characters", field, max)
	}
	return &v, nil
}

func (s *Store) validate(ctx context.Context, tx *sql.Tx, in *EntryInput) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, in.ConsumedAt)
	if err != nil {
		return t, invalid("consumed_at must be an RFC 3339 time")
	}
	if t.Year() < 2000 || t.After(s.now().Add(36*time.Hour)) {
		return t, invalid("consumed_at is out of range")
	}
	if in.VolumeML < 1 || in.VolumeML > 5000 {
		return t, invalid("volume_ml must be between 1 and 5000")
	}
	if in.Rating != nil && (*in.Rating < 1 || *in.Rating > 5) {
		return t, invalid("rating must be 1 to 5")
	}
	if in.CostCents != nil && (*in.CostCents < 0 || *in.CostCents > 100000) {
		return t, invalid("cost_cents is out of range")
	}
	if in.Rev < 0 {
		return t, invalid("rev must not be negative")
	}
	if in.Place, err = cleanText(in.Place, "place", 200); err != nil {
		return t, err
	}
	if in.Note, err = cleanText(in.Note, "note", 2000); err != nil {
		return t, err
	}
	refs := []struct {
		table string
		id    *int64
	}{
		{"vessels", &in.VesselID}, {"varieties", &in.VarietyID}, {"locations", &in.LocationID},
		{"presets", in.PresetID}, {"occasions", in.OccasionID},
	}
	for _, r := range refs {
		if r.id == nil {
			continue
		}
		var one int
		// Archived options are fine: old entries keep pointing at them.
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM `+r.table+` WHERE id = ?`, *r.id).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return t, invalid("unknown %s id %d", strings.TrimSuffix(r.table, "s"), *r.id)
		} else if err != nil {
			return t, err
		}
	}
	return t, nil
}

const entryCols = `id, consumed_at, timezone, local_date, local_minute, time_known, vessel_id, variety_id,
	location_id, preset_id, place, occasion_id, rating, note, volume_ml, caffeine_mg, cost_cents,
	is_refill, rev, created_at, updated_at, deleted_at`

type scanner interface{ Scan(dest ...any) error }

func scanEntry(r scanner) (Entry, error) {
	var e Entry
	var minute sql.NullInt64
	err := r.Scan(&e.ID, &e.ConsumedAt, &e.Timezone, &e.LocalDate, &minute, &e.TimeKnown, &e.VesselID,
		&e.VarietyID, &e.LocationID, &e.PresetID, &e.Place, &e.OccasionID, &e.Rating, &e.Note,
		&e.VolumeML, &e.CaffeineMG, &e.CostCents, &e.IsRefill, &e.Rev, &e.CreatedAt, &e.UpdatedAt, &e.DeletedAt)
	if minute.Valid {
		m := int(minute.Int64)
		e.LocalMinute = &m
	}
	return e, err
}

func getEntry(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (Entry, error) {
	return scanEntry(q.QueryRowContext(ctx, `SELECT `+entryCols+` FROM entries WHERE id = ?`, id))
}

// PutEntry creates or replaces the entry with this id. Repeating the same call
// has no further effect, and a call with an older rev than stored is ignored.
// It returns the entry as stored and whether it was newly created.
func (s *Store) PutEntry(ctx context.Context, id string, in EntryInput) (Entry, bool, error) {
	if !ValidID(id) {
		return Entry{}, false, invalid("id must be a lowercase UUID")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Entry{}, false, err
	}
	defer tx.Rollback()

	t, err := s.validate(ctx, tx, &in)
	if err != nil {
		return Entry{}, false, err
	}
	localDate, localMinute, err := LocalTime(t, in.Timezone)
	if err != nil {
		return Entry{}, false, err
	}
	timeKnown := in.TimeKnown == nil || *in.TimeKnown
	var minute *int
	if timeKnown {
		minute = &localMinute
	}

	old, err := getEntry(ctx, tx, id)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Entry{}, false, err
	}
	if exists && in.Rev < old.Rev {
		return old, false, tx.Commit() // stale write: keep the newer version
	}

	var caffeine float64
	if exists && old.VarietyID == in.VarietyID && old.VolumeML == in.VolumeML {
		caffeine = old.CaffeineMG // only variety or volume changes recalculate caffeine
	} else {
		var per100 float64
		if err := tx.QueryRowContext(ctx, `SELECT caffeine_mg_per_100ml FROM varieties WHERE id = ?`, in.VarietyID).Scan(&per100); err != nil {
			return Entry{}, false, err
		}
		caffeine = math.Round(per100*float64(in.VolumeML)/100*10) / 10
	}

	now := s.now().UTC().Format(time.RFC3339Nano)
	created := now
	if exists {
		created = old.CreatedAt
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO entries (`+entryCols+`)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,NULL)
		ON CONFLICT(id) DO UPDATE SET
		  consumed_at=excluded.consumed_at, timezone=excluded.timezone, local_date=excluded.local_date,
		  local_minute=excluded.local_minute, time_known=excluded.time_known, vessel_id=excluded.vessel_id,
		  variety_id=excluded.variety_id, location_id=excluded.location_id, preset_id=excluded.preset_id,
		  place=excluded.place, occasion_id=excluded.occasion_id, rating=excluded.rating, note=excluded.note,
		  volume_ml=excluded.volume_ml, caffeine_mg=excluded.caffeine_mg, cost_cents=excluded.cost_cents,
		  is_refill=excluded.is_refill, rev=excluded.rev, updated_at=excluded.updated_at, deleted_at=NULL`,
		id, t.UTC().Format(time.RFC3339Nano), in.Timezone, localDate, minute, timeKnown, in.VesselID,
		in.VarietyID, in.LocationID, in.PresetID, in.Place, in.OccasionID, in.Rating, in.Note,
		in.VolumeML, caffeine, in.CostCents, in.IsRefill, in.Rev, created, now)
	if err != nil {
		return Entry{}, false, err
	}
	if in.PresetID != nil && !exists {
		if _, err := tx.ExecContext(ctx, `UPDATE presets SET last_used_at = ? WHERE id = ?`, now, *in.PresetID); err != nil {
			return Entry{}, false, err
		}
	}
	e, err := getEntry(ctx, tx, id)
	if err != nil {
		return Entry{}, false, err
	}
	return e, !exists, tx.Commit()
}

// DeleteEntry soft-deletes an entry. Deleting a missing or already-deleted
// entry succeeds. A delete older than the stored rev is ignored. Deleting an
// id the server has never seen records a tombstone, so a delayed create for
// the same id cannot bring it back.
func (s *Store) DeleteEntry(ctx context.Context, id string, rev int64) error {
	if !ValidID(id) {
		return invalid("id must be a lowercase UUID")
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, `UPDATE entries SET deleted_at = COALESCE(deleted_at, ?), rev = ?, updated_at = ?
		WHERE id = ? AND rev <= ?`, now, rev, now, id, rev)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	var one int
	err = s.db.QueryRowContext(ctx, `SELECT 1 FROM entries WHERE id = ?`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		// Tombstone. References point at the first seeded options, which always exist.
		_, err = s.db.ExecContext(ctx, `INSERT INTO entries (id, consumed_at, timezone, local_date, vessel_id,
			variety_id, location_id, volume_ml, caffeine_mg, rev, created_at, updated_at, deleted_at)
			SELECT ?, ?, 'UTC', '0000-00-00', (SELECT MIN(id) FROM vessels), (SELECT MIN(id) FROM varieties),
			(SELECT MIN(id) FROM locations), 1, 0, ?, ?, ?, ?`, id, now, rev, now, now, now)
	}
	return err
}

// RecentEntries returns the most recent live entries, newest first.
func (s *Store) RecentEntries(ctx context.Context, limit int) ([]Entry, error) {
	return s.queryEntries(ctx, `SELECT `+entryCols+` FROM entries WHERE deleted_at IS NULL
		ORDER BY consumed_at DESC, id LIMIT ?`, limit)
}

// EntriesBetween returns live entries with from <= local_date <= to, oldest first.
func (s *Store) EntriesBetween(ctx context.Context, from, to string) ([]Entry, error) {
	return s.queryEntries(ctx, `SELECT `+entryCols+` FROM entries WHERE deleted_at IS NULL
		AND local_date BETWEEN ? AND ? ORDER BY consumed_at, id`, from, to)
}

func (s *Store) queryEntries(ctx context.Context, q string, args ...any) ([]Entry, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Counts are the headline numbers on the home screen.
type Counts struct {
	Today  int `json:"today"`
	Year   int `json:"year"`
	Streak int `json:"streak"` // consecutive days with a drink, ending today or yesterday
}

// HeadlineCounts computes counts for the calendar day `today` (YYYY-MM-DD).
func (s *Store) HeadlineCounts(ctx context.Context, today string) (Counts, error) {
	d, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return Counts{}, invalid("bad date")
	}
	c := Counts{}
	yearStart := fmt.Sprintf("%04d-01-01", d.Year())
	yearEnd := fmt.Sprintf("%04d-12-31", d.Year())
	if err := s.db.QueryRowContext(ctx, `SELECT
		COUNT(*) FILTER (WHERE local_date = ?),
		COUNT(*) FILTER (WHERE local_date BETWEEN ? AND ?)
		FROM entries WHERE deleted_at IS NULL`, today, yearStart, yearEnd).Scan(&c.Today, &c.Year); err != nil {
		return c, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT local_date FROM entries
		WHERE deleted_at IS NULL AND local_date <= ? ORDER BY local_date DESC LIMIT 800`, today)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	expect := d
	first := true
	for rows.Next() {
		var ds string
		if err := rows.Scan(&ds); err != nil {
			return c, err
		}
		day, err := time.Parse(time.DateOnly, ds)
		if err != nil {
			continue
		}
		if first && !day.Equal(expect) {
			// A streak is still alive if the last drink was yesterday.
			expect = expect.AddDate(0, 0, -1)
		}
		first = false
		if !day.Equal(expect) {
			break
		}
		c.Streak++
		expect = expect.AddDate(0, 0, -1)
	}
	return c, rows.Err()
}
