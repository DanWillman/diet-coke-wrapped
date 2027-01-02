package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ---------- export ----------

// ExportColumns is the CSV export header. The importer accepts this format too,
// so an export can be re-imported (ids make that idempotent).
var ExportColumns = []string{"id", "date", "time", "time_known", "timezone", "consumed_at_utc", "vessel", "size", "volume_ml",
	"variety", "location", "place", "occasion", "rating", "cost", "caffeine_mg", "refill", "note", "preset"}

type exportRow struct {
	Entry
	Vessel, Variety, Location string
	Occasion, Preset          sql.NullString
	Sizes                     string
}

func (s *Store) exportRows(ctx context.Context) ([]exportRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+prefixed("e", entryCols)+`, v.name, v.sizes, k.name, l.name, o.name, p.name
		FROM entries e
		JOIN vessels v ON v.id = e.vessel_id JOIN varieties k ON k.id = e.variety_id JOIN locations l ON l.id = e.location_id
		LEFT JOIN occasions o ON o.id = e.occasion_id LEFT JOIN presets p ON p.id = e.preset_id
		WHERE e.deleted_at IS NULL ORDER BY e.consumed_at, e.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []exportRow
	for rows.Next() {
		var r exportRow
		var minute sql.NullInt64
		e := &r.Entry
		if err := rows.Scan(&e.ID, &e.ConsumedAt, &e.Timezone, &e.LocalDate, &minute, &e.TimeKnown, &e.VesselID,
			&e.VarietyID, &e.LocationID, &e.PresetID, &e.Place, &e.OccasionID, &e.Rating, &e.Note,
			&e.VolumeML, &e.CaffeineMG, &e.CostCents, &e.IsRefill, &e.Rev, &e.CreatedAt, &e.UpdatedAt, &e.DeletedAt,
			&r.Vessel, &r.Sizes, &r.Variety, &r.Location, &r.Occasion, &r.Preset); err != nil {
			return nil, err
		}
		if minute.Valid {
			m := int(minute.Int64)
			e.LocalMinute = &m
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func prefixed(p, cols string) string {
	parts := strings.Split(cols, ",")
	for i, c := range parts {
		parts[i] = p + "." + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}

// ExportCSV writes every live entry as CSV.
func (s *Store) ExportCSV(ctx context.Context, w io.Writer) error {
	rows, err := s.exportRows(ctx)
	if err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Write(ExportColumns)
	for _, r := range rows {
		e := r.Entry
		t := ""
		if e.LocalMinute != nil {
			t = fmt.Sprintf("%02d:%02d", *e.LocalMinute/60, *e.LocalMinute%60)
		}
		size := ""
		for _, sz := range parseSizes(r.Sizes) {
			if sz.ML == e.VolumeML {
				size = sz.Label
			}
		}
		cost, rating := "", ""
		if e.CostCents != nil {
			cost = fmt.Sprintf("%.2f", float64(*e.CostCents)/100)
		}
		if e.Rating != nil {
			rating = strconv.Itoa(*e.Rating)
		}
		cw.Write([]string{e.ID, e.LocalDate, t, strconv.FormatBool(e.TimeKnown), e.Timezone, e.ConsumedAt, r.Vessel, size,
			strconv.Itoa(e.VolumeML), r.Variety, r.Location, deref(e.Place), r.Occasion.String, rating, cost,
			strconv.FormatFloat(e.CaffeineMG, 'f', -1, 64), strconv.FormatBool(e.IsRefill), deref(e.Note), r.Preset.String})
	}
	cw.Flush()
	return cw.Error()
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// Export is the full JSON export: every live entry plus all options.
type Export struct {
	ExportedAt string  `json:"exported_at"`
	Options    Options `json:"options"`
	Entries    []Entry `json:"entries"`
}

func (s *Store) ExportJSON(ctx context.Context) (Export, error) {
	opts, err := s.AllOptions(ctx)
	if err != nil {
		return Export{}, err
	}
	entries, err := s.queryEntries(ctx, `SELECT `+entryCols+` FROM entries WHERE deleted_at IS NULL ORDER BY consumed_at, id`)
	return Export{ExportedAt: s.now().UTC().Format(time.RFC3339), Options: opts, Entries: entries}, err
}

// ---------- import ----------

// ImportRow is one line of an import, as previewed or applied.
type ImportRow struct {
	Line    int     `json:"line"`
	Status  string  `json:"status"` // "new", "duplicate" (already imported) or "error"
	Error   string  `json:"error,omitempty"`
	ID      string  `json:"id,omitempty"`
	Date    string  `json:"date,omitempty"`
	Time    string  `json:"time,omitempty"` // empty when unknown
	Summary string  `json:"summary,omitempty"`
	Note    *string `json:"note,omitempty"`
}

type ImportResult struct {
	DryRun     bool        `json:"dry_run"`
	New        int         `json:"new"`
	Duplicates int         `json:"duplicates"`
	Errors     int         `json:"errors"`
	Imported   int         `json:"imported"`
	Rows       []ImportRow `json:"rows"`
}

// MaxImportRows bounds one import.
const MaxImportRows = 20000

type resolver struct {
	opts Options
}

func norm(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// find matches by exact name, then by a unique name containing the text.
func find[T any](items []T, name func(T) string, want string) (T, bool) {
	var zero T
	w := norm(want)
	if w == "" {
		return zero, false
	}
	for _, it := range items {
		if norm(name(it)) == w {
			return it, true
		}
	}
	var hit T
	n := 0
	for _, it := range items {
		if strings.Contains(norm(name(it)), w) {
			hit = it
			n++
		}
	}
	return hit, n == 1
}

var (
	dateISO   = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})$`)
	dateUS    = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{2}|\d{4})$`)
	timeRE    = regexp.MustCompile(`^(\d{1,2})(?::(\d{2}))?\s*([ap]\.?m\.?)?$`)
	truthy    = map[string]bool{"1": true, "y": true, "yes": true, "true": true, "x": true, "refill": true}
	falsy     = map[string]bool{"": true, "0": true, "n": true, "no": true, "false": true}
	moneyTrim = strings.NewReplacer("$", "", ",", "")
)

func parseDate(s string) (int, int, int, error) {
	s = strings.TrimSpace(s)
	var y, m, d int
	if g := dateISO.FindStringSubmatch(s); g != nil {
		y, _ = strconv.Atoi(g[1])
		m, _ = strconv.Atoi(g[2])
		d, _ = strconv.Atoi(g[3])
	} else if g := dateUS.FindStringSubmatch(s); g != nil {
		m, _ = strconv.Atoi(g[1])
		d, _ = strconv.Atoi(g[2])
		y, _ = strconv.Atoi(g[3])
		if y < 100 {
			y += 2000
		}
	} else {
		return 0, 0, 0, fmt.Errorf("date %q should look like 2027-01-31", s)
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if t.Year() != y || int(t.Month()) != m || t.Day() != d {
		return 0, 0, 0, fmt.Errorf("date %q does not exist", s)
	}
	return y, m, d, nil
}

// parseClock returns minutes after midnight, or -1 when blank (time unknown).
func parseClock(s string) (int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return -1, nil
	}
	g := timeRE.FindStringSubmatch(s)
	if g == nil {
		return 0, fmt.Errorf("time %q should look like 14:30 or 2:30 pm", s)
	}
	h, _ := strconv.Atoi(g[1])
	m := 0
	if g[2] != "" {
		m, _ = strconv.Atoi(g[2])
	}
	if ampm := strings.ReplaceAll(g[3], ".", ""); ampm != "" {
		if h < 1 || h > 12 {
			return 0, fmt.Errorf("time %q is not a valid 12-hour time", s)
		}
		h %= 12
		if ampm == "pm" {
			h += 12
		}
	} else if g[2] == "" {
		return 0, fmt.Errorf("time %q needs minutes or am/pm", s)
	}
	if h > 23 || m > 59 {
		return 0, fmt.Errorf("time %q is out of range", s)
	}
	return h*60 + m, nil
}

// ZonedInstant converts a local wall-clock time in tz to an instant.
func ZonedInstant(y, mo, d, minute int, tz string) (time.Time, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "" {
		return time.Time{}, fmt.Errorf("unknown time zone %q", tz)
	}
	return time.Date(y, time.Month(mo), d, minute/60, minute%60, 0, 0, loc), nil
}

// importID derives a stable id from the row's content and how many identical
// rows came before it, so importing the same file twice adds nothing new.
func importID(key string, occurrence int) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("dcw-import\x00%s\x00%d", key, occurrence)))
	h[6] = (h[6] & 0x0f) | 0x50 // version 5-style
	h[8] = (h[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// ImportCSV reads entries from CSV. The header names the columns, in any
// order: date, vessel and variety are required; time, location, place, note,
// size, occasion, rating, cost, refill, timezone and id are optional. With
// dryRun nothing is written. Rows already imported are reported as duplicates
// and left alone; bad rows are reported and skipped.
func (s *Store) ImportCSV(ctx context.Context, r io.Reader, tz string, dryRun bool) (ImportResult, error) {
	res := ImportResult{DryRun: dryRun, Rows: []ImportRow{}}
	if _, err := time.LoadLocation(tz); err != nil || tz == "" {
		return res, invalid("unknown time zone %q", tz)
	}
	opts, err := s.AllOptions(ctx)
	if err != nil {
		return res, err
	}
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	header, err := cr.Read()
	if err == io.EOF {
		return res, invalid("the file is empty")
	} else if err != nil {
		return res, invalid("could not read CSV: %v", err)
	}
	col := map[string]int{}
	for i, h := range header {
		h = norm(strings.TrimPrefix(h, "\ufeff"))
		h = strings.ReplaceAll(h, " ", "_")
		if h == "consumed_at_utc" || h == "volume_ml" || h == "caffeine_mg" || h == "time_known" || h == "preset" {
			continue // export-only columns; recomputed on import
		}
		col[h] = i
	}
	for _, req := range []string{"date", "vessel", "variety"} {
		if _, ok := col[req]; !ok {
			return res, invalid("the header must include date, vessel and variety (found: %s)", strings.Join(header, ", "))
		}
	}
	seen := map[string]int{}
	line := 1
	for {
		rec, err := cr.Read()
		line++
		if err == io.EOF {
			break
		}
		if err != nil {
			res.Rows = append(res.Rows, ImportRow{Line: line, Status: "error", Error: err.Error()})
			res.Errors++
			continue
		}
		if len(res.Rows) >= MaxImportRows {
			return res, invalid("more than %d rows; split the file", MaxImportRows)
		}
		get := func(name string) string {
			if i, ok := col[name]; ok && i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		blank := true
		for _, f := range rec {
			if strings.TrimSpace(f) != "" {
				blank = false
			}
		}
		if blank {
			continue
		}
		row, in, err := s.importRow(opts, get, tz)
		row.Line = line
		if err != nil {
			row.Status, row.Error = "error", err.Error()
			res.Rows = append(res.Rows, row)
			res.Errors++
			continue
		}
		if row.ID == "" {
			key := strings.Join(rec, "\x1f")
			row.ID = importID(key, seen[key])
			seen[key]++
		}
		if !ValidID(row.ID) {
			row.Status, row.Error = "error", "id must be a lowercase UUID"
			res.Rows = append(res.Rows, row)
			res.Errors++
			continue
		}
		var one int
		err = s.db.QueryRowContext(ctx, `SELECT 1 FROM entries WHERE id = ?`, row.ID).Scan(&one)
		if err == nil {
			row.Status = "duplicate"
			res.Duplicates++
			res.Rows = append(res.Rows, row)
			continue
		} else if !errors.Is(err, sql.ErrNoRows) {
			return res, err
		}
		if dryRun {
			err = s.checkEntry(ctx, in)
		} else {
			_, _, err = s.PutEntry(ctx, row.ID, in)
		}
		if err != nil {
			var ve *ValidationError
			if !errors.As(err, &ve) {
				return res, err
			}
			row.Status, row.Error = "error", ve.Msg
			res.Errors++
		} else {
			row.Status = "new"
			res.New++
			if !dryRun {
				res.Imported++
			}
		}
		res.Rows = append(res.Rows, row)
	}
	return res, nil
}

// checkEntry validates without writing.
func (s *Store) checkEntry(ctx context.Context, in EntryInput) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	t, err := s.validate(ctx, tx, &in)
	if err != nil {
		return err
	}
	_, _, err = LocalTime(t, in.Timezone)
	return err
}

func (s *Store) importRow(o Options, get func(string) string, defaultTZ string) (ImportRow, EntryInput, error) {
	row := ImportRow{ID: strings.ToLower(get("id"))}
	var in EntryInput
	y, mo, d, err := parseDate(get("date"))
	if err != nil {
		return row, in, err
	}
	row.Date = fmt.Sprintf("%04d-%02d-%02d", y, mo, d)
	minute, err := parseClock(get("time"))
	if err != nil {
		return row, in, err
	}
	known := minute >= 0
	if !known {
		minute = 12 * 60 // unknown times sit at local noon and are left out of hourly stats
	} else {
		row.Time = fmt.Sprintf("%02d:%02d", minute/60, minute%60)
	}
	tz := get("timezone")
	if tz == "" {
		tz = defaultTZ
	}
	t, err := ZonedInstant(y, mo, d, minute, tz)
	if err != nil {
		return row, in, err
	}

	vessel, ok := find(o.Vessels, func(v Vessel) string { return v.Name }, get("vessel"))
	if !ok {
		return row, in, fmt.Errorf("unknown vessel %q", get("vessel"))
	}
	volume := vessel.Sizes[vessel.DefaultSize].ML
	if sz := get("size"); sz != "" {
		s, ok := find(vessel.Sizes, func(s Size) string { return s.Label }, sz)
		if !ok {
			return row, in, fmt.Errorf("unknown size %q for %s", sz, vessel.Name)
		}
		volume = s.ML
	}
	variety, ok := find(o.Varieties, func(v Variety) string { return v.Name }, get("variety"))
	if !ok {
		return row, in, fmt.Errorf("unknown variety %q", get("variety"))
	}
	locName := get("location")
	if locName == "" {
		locName = "Other"
	}
	location, ok := find(o.Locations, func(l Option) string { return l.Name }, locName)
	if !ok {
		return row, in, fmt.Errorf("unknown location %q", locName)
	}
	in = EntryInput{
		ConsumedAt: t.UTC().Format(time.RFC3339), Timezone: tz, TimeKnown: &known,
		VesselID: vessel.ID, VarietyID: variety.ID, LocationID: location.ID, VolumeML: volume, Rev: 1,
	}
	if p := get("place"); p != "" {
		in.Place = &p
	}
	if n := get("note"); n != "" {
		in.Note = &n
		row.Note = &n
	}
	if oc := get("occasion"); oc != "" {
		occ, ok := find(o.Occasions, func(x Option) string { return x.Name }, oc)
		if !ok {
			return row, in, fmt.Errorf("unknown occasion %q", oc)
		}
		in.OccasionID = &occ.ID
	}
	if r := get("rating"); r != "" {
		n, err := strconv.Atoi(r)
		if err != nil || n < 1 || n > 5 {
			return row, in, fmt.Errorf("rating %q must be 1 to 5", r)
		}
		in.Rating = &n
	}
	if c := get("cost"); c != "" {
		f, err := strconv.ParseFloat(moneyTrim.Replace(c), 64)
		if err != nil || f < 0 {
			return row, in, fmt.Errorf("cost %q is not an amount", c)
		}
		cents := int(math.Round(f * 100))
		in.CostCents = &cents
	}
	ref := norm(get("refill"))
	switch {
	case truthy[ref]:
		in.IsRefill = true
	case !falsy[ref]:
		return row, in, fmt.Errorf("refill %q should be yes or no", get("refill"))
	}
	row.Summary = fmt.Sprintf("%s · %s · %s", vessel.Name, variety.Name, location.Name)
	if in.Place != nil {
		row.Summary += " · " + *in.Place
	}
	return row, in, nil
}
