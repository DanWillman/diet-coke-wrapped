// Package wrapped turns a year's stats into the ordered Wrapped story.
//
// Rules (brief section 8):
//   - A card needs enough data to be honest, or it is skipped. Thresholds live
//     in one place (Thresholds below).
//   - No comparisons to other people; comparisons are plain arithmetic against
//     objects (bottles, bathtubs, cups of coffee) and say what they assume.
//   - Ties break the same way every time, so the story never changes between views.
//   - Playful tone, no health judgment.
package wrapped

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/DanWillman/diet-coke-wrapped/internal/stats"
	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

// Thresholds: the minimum data for each card. Kept in one place.
var Thresholds = struct {
	MinDrinksForSplits     int // favorite vessel, flavors, places
	MinDrinkDaysForRecords int // biggest day / busiest month
	MinElapsedForStreaks   int // streak and dry-spell card
	MinCostsForMoney       int // drinks with a known cost
	MinTaggedForOccasions  int // drinks with an occasion
	MinRatingsForBest      int // best-of card
	MinDrinksForPersona    int
	MinPersonaScore        float64 // below this, the fallback persona is used
}{
	MinDrinksForSplits:     3,
	MinDrinkDaysForRecords: 3,
	MinElapsedForStreaks:   7,
	MinCostsForMoney:       3,
	MinTaggedForOccasions:  5,
	MinRatingsForBest:      5,
	MinDrinksForPersona:    10,
	MinPersonaScore:        0.5,
}

// Comparison constants (stated on the cards so nothing is a mystery).
const (
	mlPerOz         = 29.5735
	ozPerTwoLiter   = 67.628
	ozPerBathtub    = 40 * 128 // a 40-gallon bathtub
	canHeightInches = 4.83     // a 12 oz can
	mgPerCoffeeCup  = 95       // an 8 oz cup of brewed coffee
	ozPerCanEquiv   = 12
)

type Card struct {
	Kind string `json:"kind"`
	Data any    `json:"data"`
}

type Wrapped struct {
	Year    int      `json:"year"`
	Final   bool     `json:"final"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Sample  string   `json:"sample,omitempty"`
	Persona *Persona `json:"persona"`
	Cards   []Card   `json:"cards"`
}

type Named struct {
	Name  string  `json:"name"`
	Color string  `json:"color,omitempty"`
	Count int     `json:"count"`
	Share float64 `json:"share"`
}

type Drink struct {
	Date     string `json:"date"`
	Minute   *int   `json:"minute"`
	Vessel   string `json:"vessel"`
	Variety  string `json:"variety"`
	Location string `json:"location"`
	Place    string `json:"place,omitempty"`
	Rating   *int   `json:"rating,omitempty"`
	Note     string `json:"note,omitempty"`
}

type Persona struct {
	Key       string   `json:"key"`
	Name      string   `json:"name"`
	Reason    string   `json:"reason"`
	Score     float64  `json:"score"`
	RunnersUp []string `json:"runners_up"`
}

// Build assembles the story. in is what produced s (entries are needed for the
// first drink, best-of and personas).
func Build(in stats.Input, s stats.Stats) Wrapped {
	w := Wrapped{Year: s.Year, Final: s.Final, From: s.From, To: s.To}
	es := yearEntries(in)
	n := names(in.Options)
	add := func(kind string, data any) { w.Cards = append(w.Cards, Card{kind, data}) }

	add("opening", map[string]any{"year": s.Year, "final": s.Final})
	if s.Drinks == 0 {
		add("empty", map[string]any{"year": s.Year, "final": s.Final})
		return w
	}

	add("total", map[string]any{"drinks": s.Drinks, "avg_per_day": s.AvgPerDay, "days_with_drink": s.DaysWithDrink, "elapsed_days": s.ElapsedDays})
	add("volume", volume(s.VolumeML))
	add("first", n.drink(es[0]))

	if s.Drinks >= Thresholds.MinDrinksForSplits {
		top := named(s.Vessels[0])
		d := map[string]any{"top": top, "kinds": len(s.Vessels)}
		if len(s.Vessels) > 1 {
			d["runner_up"] = named(s.Vessels[1])
		}
		add("vessel", d)

		var vs []Named
		for _, v := range s.Varieties {
			vs = append(vs, named(v))
		}
		d = map[string]any{"varieties": vs}
		if len(vs) > 1 {
			d["rarest"] = vs[len(vs)-1] // slices sort by count desc, then name: the last is the rarest
		}
		add("flavors", d)

		var places []Named
		for i, p := range s.Places {
			if i == 3 {
				break
			}
			places = append(places, named(p))
		}
		add("places", map[string]any{"home": s.Home, "out": s.Out, "home_share": share(s.Home, s.Drinks), "top_places": places})
	}

	if s.PeakHour != nil {
		wd, wdCount := 0, -1
		for d, row := range s.Heatmap {
			t := 0
			for _, c := range row {
				t += c
			}
			if t > wdCount {
				wd, wdCount = d, t
			}
		}
		add("peak", map[string]any{"hour": s.PeakHour.Hour, "count": s.PeakHour.Count, "heatmap": s.Heatmap,
			"weekday": wd, "weekday_count": wdCount, "timed": s.TimedDrinks})
	}

	if s.DaysWithDrink >= Thresholds.MinDrinkDaysForRecords && s.BiggestDay != nil {
		d := map[string]any{"biggest_day": s.BiggestDay}
		months := 0
		for _, c := range s.PerMonth {
			if c > 0 {
				months++
			}
		}
		if months > 1 && s.BusiestMonth != nil {
			d["busiest_month"] = s.BusiestMonth
			d["per_month"] = s.PerMonth
		}
		add("records", d)
	}

	if s.ElapsedDays >= Thresholds.MinElapsedForStreaks && s.LongestStreak.Days >= 2 {
		d := map[string]any{"longest": s.LongestStreak, "dry": s.LongestDry}
		if !s.Final && s.CurrentStreak.Days > 0 {
			d["current"] = s.CurrentStreak
		}
		add("streaks", d)
	}

	if s.CaffeineMG > 0 {
		free := 0
		for _, e := range es {
			if e.CaffeineMG == 0 {
				free++
			}
		}
		add("caffeine", map[string]any{"mg": math.Round(s.CaffeineMG), "coffee_cups": math.Round(s.CaffeineMG / mgPerCoffeeCup),
			"mg_per_cup": mgPerCoffeeCup, "caffeine_free": free})
	}

	if s.CostKnown >= Thresholds.MinCostsForMoney {
		avg := 0
		if s.CostKnown > 0 {
			avg = int(math.Round(float64(s.CostCents) / float64(s.CostKnown)))
		}
		add("money", map[string]any{"cost_cents": s.CostCents, "cost_known": s.CostKnown, "drinks": s.Drinks,
			"avg_cents": avg, "refills": s.Refills})
	}

	tagged := 0
	for _, o := range s.Occasions {
		tagged += o.Count
	}
	if tagged >= Thresholds.MinTaggedForOccasions {
		var os []Named
		for i, o := range s.Occasions {
			if i == 4 {
				break
			}
			x := named(o)
			x.Share = share(o.Count, tagged) // share of tagged drinks
			os = append(os, x)
		}
		add("occasions", map[string]any{"top": os[0], "occasions": os, "tagged": tagged})
	}

	if best := bestRated(es); best != nil && s.Ratings >= Thresholds.MinRatingsForBest {
		add("best", map[string]any{"best": n.drink(*best), "ratings": s.Ratings, "avg_rating": s.AvgRating})
	}

	if s.Drinks >= Thresholds.MinDrinksForPersona {
		p := choosePersona(es, s, n)
		w.Persona = &p
		add("persona", p)
	}

	sum := map[string]any{"drinks": s.Drinks, "oz": oz(s.VolumeML), "days_with_drink": s.DaysWithDrink, "longest_streak": s.LongestStreak.Days}
	if len(s.Vessels) > 0 {
		sum["vessel"] = s.Vessels[0].Name
	}
	if len(s.Varieties) > 0 {
		sum["variety"] = s.Varieties[0].Name
	}
	if len(s.Places) > 0 {
		sum["place"] = s.Places[0].Name
	}
	if s.PeakHour != nil {
		sum["peak_hour"] = s.PeakHour.Hour
	}
	if w.Persona != nil {
		sum["persona"] = w.Persona.Name
	}
	add("summary", sum)
	return w
}

func yearEntries(in stats.Input) []store.Entry {
	prefix := time.Date(in.Year, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006-")
	var es []store.Entry
	for _, e := range in.Entries {
		if e.DeletedAt == nil && strings.HasPrefix(e.LocalDate, prefix) {
			es = append(es, e)
		}
	}
	// Same order as stats: local date, then instant, then id.
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].LocalDate != es[j].LocalDate {
			return es[i].LocalDate < es[j].LocalDate
		}
		if es[i].ConsumedAt != es[j].ConsumedAt {
			return es[i].ConsumedAt < es[j].ConsumedAt
		}
		return es[i].ID < es[j].ID
	})
	return es
}

// bestRated: highest rating; among ties, one with a note; then the earliest.
func bestRated(es []store.Entry) *store.Entry {
	var best *store.Entry
	for i := range es {
		e := &es[i]
		if e.Rating == nil {
			continue
		}
		if best == nil || *e.Rating > *best.Rating || (*e.Rating == *best.Rating && hasNote(e) && !hasNote(best)) {
			best = e
		}
	}
	return best
}

func hasNote(e *store.Entry) bool { return e.Note != nil && strings.TrimSpace(*e.Note) != "" }

func volume(ml int) map[string]any {
	o := float64(ml) / mlPerOz
	d := map[string]any{"oz": math.Round(o), "cans": math.Round(o / ozPerCanEquiv),
		"stack_feet": math.Round(o/ozPerCanEquiv*canHeightInches/12*10) / 10}
	if o >= ozPerBathtub {
		d["compare_count"], d["compare_unit"] = math.Round(o/ozPerBathtub*10)/10, "40-gallon bathtubs"
	} else {
		d["compare_count"], d["compare_unit"] = math.Round(o/ozPerTwoLiter*10)/10, "2-liter bottles"
	}
	return d
}

func oz(ml int) float64 { return math.Round(float64(ml) / mlPerOz) }

func share(n, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(n) / float64(total)
}

func named(s stats.Slice) Named {
	return Named{Name: s.Name, Color: s.Color, Count: s.Count, Share: s.Share}
}

type nameSet struct {
	vessel, variety, location map[int64]string
}

func names(o store.Options) nameSet {
	n := nameSet{map[int64]string{}, map[int64]string{}, map[int64]string{}}
	for _, v := range o.Vessels {
		n.vessel[v.ID] = v.Name
	}
	for _, v := range o.Varieties {
		n.variety[v.ID] = v.Name
	}
	for _, v := range o.Locations {
		n.location[v.ID] = v.Name
	}
	return n
}

func (n nameSet) drink(e store.Entry) Drink {
	d := Drink{Date: e.LocalDate, Vessel: n.vessel[e.VesselID], Variety: n.variety[e.VarietyID], Location: n.location[e.LocationID], Rating: e.Rating}
	if e.TimeKnown {
		d.Minute = e.LocalMinute
	}
	if e.Place != nil {
		d.Place = *e.Place
	}
	if e.Note != nil {
		d.Note = strings.TrimSpace(*e.Note)
	}
	return d
}
