// Package stats computes the year's numbers from raw entries. It is pure: the
// caller passes entries, options and the current time, so results are easy to
// test and the same code feeds the dashboard and (later) Wrapped.
//
// Rules (brief section 8):
//   - All day and hour figures use each entry's own local_date / local_minute,
//     so travel never shifts history.
//   - Averages and dry spells use only elapsed days, starting no earlier than
//     the tracking start date (days before tracking are not "dry").
//   - Ties break the same way every time: earliest date, earliest hour, then
//     name A–Z.
//   - Entries with an unknown time are counted everywhere except hourly figures.
package stats

import (
	"sort"
	"strings"
	"time"

	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

// Thresholds: the minimum data for a figure to be shown honestly. Kept in one
// place; the UI and Wrapped skip a figure whose threshold is not met.
var Thresholds = struct {
	MinRatingsForAverage int // average rating
	MinTimedForPeakHour  int // peak hour / heatmap
	MinDaysForStreaks    int // elapsed days before streak cards mean anything
}{
	MinRatingsForAverage: 3,
	MinTimedForPeakHour:  5,
	MinDaysForStreaks:    3,
}

type Span struct {
	Days  int    `json:"days"`
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
}

type DayCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type Slice struct {
	ID       int64   `json:"id,omitempty"`
	Name     string  `json:"name"`
	Color    string  `json:"color,omitempty"`
	Count    int     `json:"count"`
	VolumeML int     `json:"volume_ml"`
	Share    float64 `json:"share"` // of all drinks, 0–1
}

type Stats struct {
	Year          int    `json:"year"`
	From          string `json:"from"`  // first day counted
	To            string `json:"to"`    // last day counted (today, or Dec 31)
	Today         string `json:"today"` // in the viewer's zone
	ElapsedDays   int    `json:"elapsed_days"`
	Final         bool   `json:"final"` // the year is over
	TrackingStart string `json:"tracking_start"`

	Drinks         int     `json:"drinks"`
	DaysWithDrink  int     `json:"days_with_drink"`
	AvgPerDay      float64 `json:"avg_per_day"`
	AvgPerDrinkDay float64 `json:"avg_per_drink_day"`
	VolumeML       int     `json:"volume_ml"`
	CaffeineMG     float64 `json:"caffeine_mg"`
	CostCents      int     `json:"cost_cents"`
	CostKnown      int     `json:"cost_known"` // drinks that had a cost (unknown ≠ free)
	Refills        int     `json:"refills"`
	TimedDrinks    int     `json:"timed_drinks"` // drinks with a known time

	CurrentStreak Span      `json:"current_streak"`
	LongestStreak Span      `json:"longest_streak"`
	LongestDry    Span      `json:"longest_dry"`
	BiggestDay    *DayCount `json:"biggest_day"`
	BusiestMonth  *DayCount `json:"busiest_month"` // Date is YYYY-MM

	PerDay   []DayCount `json:"per_day"`   // days with drinks only, ascending
	PerMonth [12]int    `json:"per_month"` // Jan..Dec
	PerWeek  []DayCount `json:"per_week"`  // Date = the Sunday starting the week
	// Heatmap[weekday][hour]: weekday 0 = Sunday. Timed drinks only.
	Heatmap  [7][24]int `json:"heatmap"`
	PeakHour *struct {
		Hour  int `json:"hour"`
		Count int `json:"count"`
	} `json:"peak_hour"`

	Vessels   []Slice `json:"vessels"`
	Varieties []Slice `json:"varieties"`
	Locations []Slice `json:"locations"`
	Places    []Slice `json:"places"` // top 10 named places
	Occasions []Slice `json:"occasions"`
	Home      int     `json:"home"` // drinks at the location named "Home"
	Out       int     `json:"out"`

	Ratings   int      `json:"ratings"`
	AvgRating *float64 `json:"avg_rating"`
}

// Input is everything Compute needs.
type Input struct {
	Year          int
	Entries       []store.Entry // live entries; any outside Year are ignored
	Options       store.Options
	Today         string // YYYY-MM-DD in the viewer's zone
	TrackingStart string // YYYY-MM-DD
}

const day = 24 * time.Hour

func parse(d string) time.Time {
	t, _ := time.Parse(time.DateOnly, d)
	return t
}

func fmtDate(t time.Time) string { return t.Format(time.DateOnly) }

// Compute builds the stats for in.Year.
func Compute(in Input) Stats {
	yearStart := time.Date(in.Year, 1, 1, 0, 0, 0, 0, time.UTC)
	yearEnd := time.Date(in.Year, 12, 31, 0, 0, 0, 0, time.UTC)
	today := parse(in.Today)

	var es []store.Entry
	for _, e := range in.Entries {
		if e.DeletedAt == nil && strings.HasPrefix(e.LocalDate, yearStart.Format("2006-")) {
			es = append(es, e)
		}
	}
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].LocalDate != es[j].LocalDate {
			return es[i].LocalDate < es[j].LocalDate
		}
		return es[i].ConsumedAt < es[j].ConsumedAt
	})

	// The counted period: from the later of Jan 1 and the tracking start (but
	// never after the first drink, e.g. imported history), to today or Dec 31.
	from := yearStart
	if ts := parse(in.TrackingStart); ts.After(from) {
		from = ts
	}
	if len(es) > 0 {
		if first := parse(es[0].LocalDate); first.Before(from) {
			from = first
		}
	}
	to := yearEnd
	if today.Before(to) {
		to = today
	}
	s := Stats{
		Year: in.Year, Today: in.Today, TrackingStart: in.TrackingStart,
		From: fmtDate(from), To: fmtDate(to), Final: today.After(yearEnd),
		PerDay: []DayCount{}, PerWeek: []DayCount{}, Vessels: []Slice{}, Varieties: []Slice{},
		Locations: []Slice{}, Places: []Slice{}, Occasions: []Slice{},
	}
	if !to.Before(from) {
		s.ElapsedDays = int(to.Sub(from)/day) + 1
	}

	perDay := map[string]int{}
	vessels, varieties, locations, occasions := map[int64]*Slice{}, map[int64]*Slice{}, map[int64]*Slice{}, map[int64]*Slice{}
	places := map[string]*Slice{}
	homeID := int64(-1)
	for _, l := range in.Options.Locations {
		if strings.EqualFold(l.Name, "Home") {
			homeID = l.ID
		}
	}
	ratingSum := 0
	for _, e := range es {
		s.Drinks++
		perDay[e.LocalDate]++
		s.VolumeML += e.VolumeML
		s.CaffeineMG += e.CaffeineMG
		if e.CostCents != nil {
			s.CostCents += *e.CostCents
			s.CostKnown++
		}
		if e.IsRefill {
			s.Refills++
		}
		d := parse(e.LocalDate)
		s.PerMonth[d.Month()-1]++
		if e.TimeKnown && e.LocalMinute != nil {
			s.TimedDrinks++
			s.Heatmap[d.Weekday()][*e.LocalMinute/60]++
		}
		bump(vessels, e.VesselID, e.VolumeML)
		bump(varieties, e.VarietyID, e.VolumeML)
		bump(locations, e.LocationID, e.VolumeML)
		if e.OccasionID != nil {
			bump(occasions, *e.OccasionID, e.VolumeML)
		}
		if e.Place != nil {
			key := strings.ToLower(strings.TrimSpace(*e.Place))
			p := places[key]
			if p == nil {
				p = &Slice{Name: strings.TrimSpace(*e.Place)}
				places[key] = p
			}
			p.Count++
			p.VolumeML += e.VolumeML
		}
		if e.LocationID == homeID {
			s.Home++
		} else {
			s.Out++
		}
		if e.Rating != nil {
			s.Ratings++
			ratingSum += *e.Rating
		}
	}
	s.CaffeineMG = round1(s.CaffeineMG)
	s.DaysWithDrink = len(perDay)
	if s.ElapsedDays > 0 {
		s.AvgPerDay = round2(float64(s.Drinks) / float64(s.ElapsedDays))
	}
	if s.DaysWithDrink > 0 {
		s.AvgPerDrinkDay = round2(float64(s.Drinks) / float64(s.DaysWithDrink))
	}
	if s.Ratings >= Thresholds.MinRatingsForAverage {
		avg := round2(float64(ratingSum) / float64(s.Ratings))
		s.AvgRating = &avg
	}

	// Per-day list, biggest day (ties: earliest), streaks and dry spells.
	dates := make([]string, 0, len(perDay))
	for d := range perDay {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	for _, d := range dates {
		s.PerDay = append(s.PerDay, DayCount{d, perDay[d]})
		if s.BiggestDay == nil || perDay[d] > s.BiggestDay.Count {
			s.BiggestDay = &DayCount{d, perDay[d]}
		}
	}
	for m, n := range s.PerMonth {
		if n > 0 && (s.BusiestMonth == nil || n > s.BusiestMonth.Count) {
			s.BusiestMonth = &DayCount{time.Date(in.Year, time.Month(m+1), 1, 0, 0, 0, 0, time.UTC).Format("2006-01"), n}
		}
	}
	s.LongestStreak, s.LongestDry, s.CurrentStreak = runs(perDay, from, to, today)

	// Weeks start on Sunday; the first week may start in the previous year.
	if s.ElapsedDays > 0 {
		for w := from.AddDate(0, 0, -int(from.Weekday())); !w.After(to); w = w.AddDate(0, 0, 7) {
			n := 0
			for i := 0; i < 7; i++ {
				n += perDay[fmtDate(w.AddDate(0, 0, i))]
			}
			s.PerWeek = append(s.PerWeek, DayCount{fmtDate(w), n})
		}
	}

	if s.TimedDrinks >= Thresholds.MinTimedForPeakHour {
		var hours [24]int
		for wd := range s.Heatmap {
			for h, n := range s.Heatmap[wd] {
				hours[h] += n
			}
		}
		best := 0
		for h := range hours {
			if hours[h] > hours[best] {
				best = h
			}
		}
		s.PeakHour = &struct {
			Hour  int `json:"hour"`
			Count int `json:"count"`
		}{best, hours[best]}
	}

	o := in.Options
	s.Vessels = slices(vessels, s.Drinks, func(id int64) (string, string) {
		for _, v := range o.Vessels {
			if v.ID == id {
				return v.Name, ""
			}
		}
		return "?", ""
	}, 0)
	s.Varieties = slices(varieties, s.Drinks, func(id int64) (string, string) {
		for _, v := range o.Varieties {
			if v.ID == id {
				return v.Name, v.Color
			}
		}
		return "?", ""
	}, 0)
	s.Locations = slices(locations, s.Drinks, func(id int64) (string, string) {
		for _, v := range o.Locations {
			if v.ID == id {
				return v.Name, ""
			}
		}
		return "?", ""
	}, 0)
	s.Occasions = slices(occasions, s.Drinks, func(id int64) (string, string) {
		for _, v := range o.Occasions {
			if v.ID == id {
				return v.Name, ""
			}
		}
		return "?", ""
	}, 0)
	for _, p := range places {
		p.Share = share(p.Count, s.Drinks)
		s.Places = append(s.Places, *p)
	}
	sortSlices(s.Places)
	if len(s.Places) > 10 {
		s.Places = s.Places[:10]
	}
	return s
}

// runs walks every counted day once and returns the longest streak, the
// longest dry spell (both earliest on ties) and the current streak.
func runs(perDay map[string]int, from, to, today time.Time) (longest, dry, current Span) {
	var run, gap Span
	for d := from; !d.After(to); d = d.Add(day) {
		ds := fmtDate(d)
		if perDay[ds] > 0 {
			if run.Days == 0 {
				run.Start = ds
			}
			run.Days++
			run.End = ds
			if run.Days > longest.Days {
				longest = run
			}
			gap = Span{}
		} else {
			if gap.Days == 0 {
				gap.Start = ds
			}
			gap.Days++
			gap.End = ds
			if gap.Days > dry.Days {
				dry = gap
			}
			run = Span{}
		}
	}
	// The current streak is alive if it reaches today, or yesterday when today
	// has no drink yet. Only meaningful while the period includes today.
	if to.Equal(today) {
		end := to
		if perDay[fmtDate(end)] == 0 {
			end = end.Add(-day)
		}
		for d := end; !d.Before(from) && perDay[fmtDate(d)] > 0; d = d.Add(-day) {
			if current.Days == 0 {
				current.End = fmtDate(d)
			}
			current.Days++
			current.Start = fmtDate(d)
		}
	}
	return
}

func bump(m map[int64]*Slice, id int64, ml int) {
	s := m[id]
	if s == nil {
		s = &Slice{ID: id}
		m[id] = s
	}
	s.Count++
	s.VolumeML += ml
}

func slices(m map[int64]*Slice, total int, name func(int64) (string, string), limit int) []Slice {
	out := make([]Slice, 0, len(m))
	for id, s := range m {
		s.Name, s.Color = name(id)
		s.Share = share(s.Count, total)
		out = append(out, *s)
	}
	sortSlices(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// sortSlices orders by count (high first), then name A–Z, so ties are stable.
func sortSlices(xs []Slice) {
	sort.Slice(xs, func(i, j int) bool {
		if xs[i].Count != xs[j].Count {
			return xs[i].Count > xs[j].Count
		}
		return strings.ToLower(xs[i].Name) < strings.ToLower(xs[j].Name)
	})
}

func share(n, total int) float64 {
	if total == 0 {
		return 0
	}
	return round2(float64(n) / float64(total))
}

func round1(f float64) float64 { return float64(int64(f*10+0.5)) / 10 }
func round2(f float64) float64 { return float64(int64(f*100+0.5)) / 100 }
