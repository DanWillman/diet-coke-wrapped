package store

import (
	"context"
	"strings"
)

// Filter selects entries for the history view. Zero values mean "any".
type Filter struct {
	From, To   string // local dates, inclusive
	VesselID   int64
	VarietyID  int64
	LocationID int64
	Place      string // exact, case-insensitive
	Query      string // substring of place or note
	Refill     *bool
	MinRating  int
	Before     string // cursor: "consumed_at|id" of the last entry already shown
	Limit      int
}

// FilterEntries returns matching live entries, newest first, and a cursor for
// the next page ("" when there are no more).
func (s *Store) FilterEntries(ctx context.Context, f Filter) ([]Entry, string, error) {
	where := []string{"deleted_at IS NULL"}
	var args []any
	add := func(cond string, a ...any) { where = append(where, cond); args = append(args, a...) }
	if f.From != "" {
		add("local_date >= ?", f.From)
	}
	if f.To != "" {
		add("local_date <= ?", f.To)
	}
	if f.VesselID > 0 {
		add("vessel_id = ?", f.VesselID)
	}
	if f.VarietyID > 0 {
		add("variety_id = ?", f.VarietyID)
	}
	if f.LocationID > 0 {
		add("location_id = ?", f.LocationID)
	}
	if f.Place != "" {
		add("place = ? COLLATE NOCASE", f.Place)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
		add(`(place LIKE ? ESCAPE '\' OR note LIKE ? ESCAPE '\')`, like, like)
	}
	if f.Refill != nil {
		add("is_refill = ?", *f.Refill)
	}
	if f.MinRating > 0 {
		add("rating >= ?", f.MinRating)
	}
	if f.Before != "" {
		if at, id, ok := strings.Cut(f.Before, "|"); ok {
			add("(consumed_at < ? OR (consumed_at = ? AND id > ?))", at, at, id)
		}
	}
	limit := f.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	args = append(args, limit+1)
	es, err := s.queryEntries(ctx, `SELECT `+entryCols+` FROM entries WHERE `+strings.Join(where, " AND ")+
		` ORDER BY consumed_at DESC, id LIMIT ?`, args...)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(es) > limit {
		es = es[:limit]
		last := es[len(es)-1]
		next = last.ConsumedAt + "|" + last.ID
	}
	return es, next, nil
}

// Years lists the years that have live entries, newest first.
func (s *Store) Years(ctx context.Context) ([]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT CAST(substr(local_date, 1, 4) AS INTEGER) AS y FROM entries
		WHERE deleted_at IS NULL ORDER BY y DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int{}
	for rows.Next() {
		var y int
		if err := rows.Scan(&y); err != nil {
			return nil, err
		}
		out = append(out, y)
	}
	return out, rows.Err()
}

// CountAllEntries counts every row, deleted ones included.
func (s *Store) CountAllEntries(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM entries`).Scan(&n)
	return n, err
}
