package store

import (
	"context"
	"encoding/json"
)

type Size struct {
	Label string `json:"label"`
	ML    int    `json:"ml"`
}

type Vessel struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Icon        string `json:"icon"`
	Sizes       []Size `json:"sizes"`
	DefaultSize int    `json:"default_size"`
	SortOrder   int    `json:"sort_order"`
	Archived    bool   `json:"archived"`
}

type Variety struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	Color            string  `json:"color"`
	CaffeinePer100ML float64 `json:"caffeine_mg_per_100ml"`
	SortOrder        int     `json:"sort_order"`
	Archived         bool    `json:"archived"`
}

// Option is a location or occasion.
type Option struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	SortOrder int    `json:"sort_order"`
	Archived  bool   `json:"archived"`
}

type Preset struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	VesselID   int64   `json:"vessel_id"`
	VarietyID  int64   `json:"variety_id"`
	LocationID int64   `json:"location_id"`
	Place      *string `json:"place"`
	VolumeML   int     `json:"volume_ml"`
	CostCents  *int    `json:"cost_cents"`
	Pinned     bool    `json:"pinned"`
	SortOrder  int     `json:"sort_order"`
	Archived   bool    `json:"archived"`
	LastUsedAt *string `json:"last_used_at"`
}

type Options struct {
	Vessels   []Vessel  `json:"vessels"`
	Varieties []Variety `json:"varieties"`
	Locations []Option  `json:"locations"`
	Occasions []Option  `json:"occasions"`
	Presets   []Preset  `json:"presets"`
}

// AllOptions returns every option, archived ones included (old entries still
// need their names), in display order. Presets come pinned first in the
// owner's order, then by most recent use.
func (s *Store) AllOptions(ctx context.Context) (Options, error) {
	o := Options{Vessels: []Vessel{}, Varieties: []Variety{}, Locations: []Option{}, Occasions: []Option{}, Presets: []Preset{}}

	rows, err := s.db.QueryContext(ctx, `SELECT id, name, icon, sizes, default_size, sort_order, archived FROM vessels ORDER BY sort_order, id`)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var v Vessel
		var sizes string
		if err := rows.Scan(&v.ID, &v.Name, &v.Icon, &sizes, &v.DefaultSize, &v.SortOrder, &v.Archived); err != nil {
			rows.Close()
			return o, err
		}
		if err := json.Unmarshal([]byte(sizes), &v.Sizes); err != nil {
			rows.Close()
			return o, err
		}
		o.Vessels = append(o.Vessels, v)
	}
	rows.Close()

	rows, err = s.db.QueryContext(ctx, `SELECT id, name, color, caffeine_mg_per_100ml, sort_order, archived FROM varieties ORDER BY sort_order, id`)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var v Variety
		if err := rows.Scan(&v.ID, &v.Name, &v.Color, &v.CaffeinePer100ML, &v.SortOrder, &v.Archived); err != nil {
			rows.Close()
			return o, err
		}
		o.Varieties = append(o.Varieties, v)
	}
	rows.Close()

	for _, t := range []struct {
		table string
		dest  *[]Option
	}{{"locations", &o.Locations}, {"occasions", &o.Occasions}} {
		rows, err = s.db.QueryContext(ctx, `SELECT id, name, icon, sort_order, archived FROM `+t.table+` ORDER BY sort_order, id`)
		if err != nil {
			return o, err
		}
		for rows.Next() {
			var v Option
			if err := rows.Scan(&v.ID, &v.Name, &v.Icon, &v.SortOrder, &v.Archived); err != nil {
				rows.Close()
				return o, err
			}
			*t.dest = append(*t.dest, v)
		}
		rows.Close()
	}

	rows, err = s.db.QueryContext(ctx, `SELECT id, name, vessel_id, variety_id, location_id, place, volume_ml,
		cost_cents, pinned, sort_order, archived, last_used_at FROM presets
		ORDER BY pinned DESC, CASE WHEN pinned THEN sort_order END, last_used_at DESC NULLS LAST, id`)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Preset
		if err := rows.Scan(&p.ID, &p.Name, &p.VesselID, &p.VarietyID, &p.LocationID, &p.Place, &p.VolumeML,
			&p.CostCents, &p.Pinned, &p.SortOrder, &p.Archived, &p.LastUsedAt); err != nil {
			return o, err
		}
		o.Presets = append(o.Presets, p)
	}
	return o, rows.Err()
}

func parseSizes(s string) []Size {
	var out []Size
	json.Unmarshal([]byte(s), &out)
	return out
}
