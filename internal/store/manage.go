package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ErrNotFound means the option id does not exist.
var ErrNotFound = errors.New("not found")

func cleanName(s string, field string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", invalid("%s is required", field)
	}
	if utf8.RuneCountInString(s) > 60 {
		return "", invalid("%s is longer than 60 characters", field)
	}
	return s, nil
}

var colorRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (v *Vessel) validate() error {
	var err error
	if v.Name, err = cleanName(v.Name, "name"); err != nil {
		return err
	}
	if len(v.Sizes) == 0 || len(v.Sizes) > 8 {
		return invalid("a vessel needs 1 to 8 sizes")
	}
	for i := range v.Sizes {
		if v.Sizes[i].Label, err = cleanName(v.Sizes[i].Label, "size label"); err != nil {
			return err
		}
		if v.Sizes[i].ML < 1 || v.Sizes[i].ML > 5000 {
			return invalid("size must be 1 to 5000 ml")
		}
	}
	if v.DefaultSize < 0 || v.DefaultSize >= len(v.Sizes) {
		v.DefaultSize = 0
	}
	return nil
}

func (v *Variety) validate() error {
	var err error
	if v.Name, err = cleanName(v.Name, "name"); err != nil {
		return err
	}
	if v.Color == "" {
		v.Color = "#c8c8cc"
	}
	if !colorRE.MatchString(v.Color) {
		return invalid("color must look like #c0c0c0")
	}
	if v.CaffeinePer100ML < 0 || v.CaffeinePer100ML > 100 {
		return invalid("caffeine must be 0 to 100 mg per 100 ml")
	}
	return nil
}

func (o *Option) validate() error {
	var err error
	o.Name, err = cleanName(o.Name, "name")
	return err
}

func (s *Store) validatePreset(ctx context.Context, p *Preset) error {
	var err error
	if p.Name, err = cleanName(p.Name, "name"); err != nil {
		return err
	}
	if p.Place, err = cleanText(p.Place, "place", 200); err != nil {
		return err
	}
	if p.VolumeML < 1 || p.VolumeML > 5000 {
		return invalid("volume_ml must be between 1 and 5000")
	}
	if p.CostCents != nil && (*p.CostCents < 0 || *p.CostCents > 100000) {
		return invalid("cost_cents is out of range")
	}
	for _, r := range []struct {
		table string
		id    int64
	}{{"vessels", p.VesselID}, {"varieties", p.VarietyID}, {"locations", p.LocationID}} {
		var one int
		if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM `+r.table+` WHERE id = ?`, r.id).Scan(&one); errors.Is(err, sql.ErrNoRows) {
			return invalid("unknown %s id %d", strings.TrimSuffix(r.table, "s"), r.id)
		} else if err != nil {
			return err
		}
	}
	return nil
}

// nextSort returns one more than the largest sort_order in table.
func (s *Store) nextSort(ctx context.Context, table string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), 0) + 1 FROM `+table).Scan(&n)
	return n, err
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SaveVessel creates (ID == 0) or updates a vessel.
func (s *Store) SaveVessel(ctx context.Context, v Vessel) (Vessel, error) {
	if err := v.validate(); err != nil {
		return v, err
	}
	sizes, _ := json.Marshal(v.Sizes)
	if v.ID == 0 {
		if v.SortOrder == 0 {
			v.SortOrder, _ = s.nextSort(ctx, "vessels")
		}
		res, err := s.db.ExecContext(ctx, `INSERT INTO vessels (name, icon, sizes, default_size, sort_order, archived) VALUES (?,?,?,?,?,?)`,
			v.Name, v.Icon, string(sizes), v.DefaultSize, v.SortOrder, v.Archived)
		if err != nil {
			return v, err
		}
		v.ID, _ = res.LastInsertId()
		return v, nil
	}
	return v, affected(s.db.ExecContext(ctx, `UPDATE vessels SET name=?, icon=?, sizes=?, default_size=?, sort_order=?, archived=? WHERE id=?`,
		v.Name, v.Icon, string(sizes), v.DefaultSize, v.SortOrder, v.Archived, v.ID))
}

func (s *Store) SaveVariety(ctx context.Context, v Variety) (Variety, error) {
	if err := v.validate(); err != nil {
		return v, err
	}
	if v.ID == 0 {
		if v.SortOrder == 0 {
			v.SortOrder, _ = s.nextSort(ctx, "varieties")
		}
		res, err := s.db.ExecContext(ctx, `INSERT INTO varieties (name, color, caffeine_mg_per_100ml, sort_order, archived) VALUES (?,?,?,?,?)`,
			v.Name, v.Color, v.CaffeinePer100ML, v.SortOrder, v.Archived)
		if err != nil {
			return v, err
		}
		v.ID, _ = res.LastInsertId()
		return v, nil
	}
	// Changing the caffeine value never rewrites past entries: they carry their own caffeine_mg.
	return v, affected(s.db.ExecContext(ctx, `UPDATE varieties SET name=?, color=?, caffeine_mg_per_100ml=?, sort_order=?, archived=? WHERE id=?`,
		v.Name, v.Color, v.CaffeinePer100ML, v.SortOrder, v.Archived, v.ID))
}

// SaveOption creates or updates a location or occasion; table is "locations" or "occasions".
func (s *Store) SaveOption(ctx context.Context, table string, o Option) (Option, error) {
	if table != "locations" && table != "occasions" {
		return o, errors.New("bad table")
	}
	if err := o.validate(); err != nil {
		return o, err
	}
	if o.ID == 0 {
		if o.SortOrder == 0 {
			o.SortOrder, _ = s.nextSort(ctx, table)
		}
		res, err := s.db.ExecContext(ctx, `INSERT INTO `+table+` (name, icon, sort_order, archived) VALUES (?,?,?,?)`,
			o.Name, o.Icon, o.SortOrder, o.Archived)
		if err != nil {
			return o, err
		}
		o.ID, _ = res.LastInsertId()
		return o, nil
	}
	return o, affected(s.db.ExecContext(ctx, `UPDATE `+table+` SET name=?, icon=?, sort_order=?, archived=? WHERE id=?`,
		o.Name, o.Icon, o.SortOrder, o.Archived, o.ID))
}

func (s *Store) SavePreset(ctx context.Context, p Preset) (Preset, error) {
	if err := s.validatePreset(ctx, &p); err != nil {
		return p, err
	}
	if p.ID == 0 {
		if p.SortOrder == 0 {
			p.SortOrder, _ = s.nextSort(ctx, "presets")
		}
		res, err := s.db.ExecContext(ctx, `INSERT INTO presets (name, vessel_id, variety_id, location_id, place, volume_ml, cost_cents, pinned, sort_order, archived)
			VALUES (?,?,?,?,?,?,?,?,?,?)`, p.Name, p.VesselID, p.VarietyID, p.LocationID, p.Place, p.VolumeML, p.CostCents, p.Pinned, p.SortOrder, p.Archived)
		if err != nil {
			return p, err
		}
		p.ID, _ = res.LastInsertId()
		return p, nil
	}
	return p, affected(s.db.ExecContext(ctx, `UPDATE presets SET name=?, vessel_id=?, variety_id=?, location_id=?, place=?, volume_ml=?, cost_cents=?,
		pinned=?, sort_order=?, archived=? WHERE id=?`, p.Name, p.VesselID, p.VarietyID, p.LocationID, p.Place, p.VolumeML, p.CostCents,
		p.Pinned, p.SortOrder, p.Archived, p.ID))
}

// usage says which entries/presets column references each option table.
var usage = map[string][]string{
	"vessels":   {"SELECT 1 FROM entries WHERE vessel_id = ?", "SELECT 1 FROM presets WHERE vessel_id = ?"},
	"varieties": {"SELECT 1 FROM entries WHERE variety_id = ?", "SELECT 1 FROM presets WHERE variety_id = ?"},
	"locations": {"SELECT 1 FROM entries WHERE location_id = ?", "SELECT 1 FROM presets WHERE location_id = ?"},
	"occasions": {"SELECT 1 FROM entries WHERE occasion_id = ?"},
	"presets":   {"SELECT 1 FROM entries WHERE preset_id = ?"},
}

// RemoveOption deletes an option nobody uses, or archives one that is in use
// (options in use are archived, never deleted). It reports whether it archived.
func (s *Store) RemoveOption(ctx context.Context, table string, id int64) (archived bool, err error) {
	checks, ok := usage[table]
	if !ok {
		return false, errors.New("bad table")
	}
	inUse := false
	for _, q := range checks {
		var one int
		err := s.db.QueryRowContext(ctx, q+" LIMIT 1", id).Scan(&one)
		if err == nil {
			inUse = true
			break
		} else if !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
	}
	if inUse {
		return true, affected(s.db.ExecContext(ctx, `UPDATE `+table+` SET archived = 1 WHERE id = ?`, id))
	}
	return false, affected(s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id))
}

// Place is a previously used place name, for autocomplete.
type Place struct {
	Name       string `json:"name"`
	Count      int    `json:"count"`
	LocationID int64  `json:"location_id"` // the location most often used with it
}

// Places returns place names from history, most used first.
func (s *Store) Places(ctx context.Context, limit int) ([]Place, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH p AS (
		  SELECT place, location_id, COUNT(*) AS n, MAX(consumed_at) AS last
		  FROM entries WHERE deleted_at IS NULL AND place IS NOT NULL GROUP BY place COLLATE NOCASE, location_id
		)
		SELECT place, SUM(n) AS total,
		  (SELECT location_id FROM p p2 WHERE p2.place = p.place COLLATE NOCASE ORDER BY n DESC, last DESC LIMIT 1)
		FROM p GROUP BY place COLLATE NOCASE ORDER BY total DESC, MAX(last) DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Place{}
	for rows.Next() {
		var p Place
		if err := rows.Scan(&p.Name, &p.Count, &p.LocationID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
