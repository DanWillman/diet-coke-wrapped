package fake

import (
	"time"

	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

// Sample kinds for previewing Wrapped without touching the database.
const (
	SampleFull   = "full"   // a whole realistic year
	SampleSparse = "sparse" // about one drink a month
	SampleSingle = "single" // one drink
	SampleEmpty  = "empty"  // nothing
)

func ValidSample(kind string) bool {
	switch kind {
	case SampleFull, SampleSparse, SampleSingle, SampleEmpty:
		return true
	}
	return false
}

// Options mirrors the seeded options (migrations/0001_init.sql), so samples
// render the same whatever the owner has renamed or removed.
func Options() store.Options {
	v := func(id int64, name string, ml ...int) store.Vessel {
		var sizes []store.Size
		for _, m := range ml {
			sizes = append(sizes, store.Size{ML: m})
		}
		return store.Vessel{ID: id, Name: name, Sizes: sizes, SortOrder: int(id)}
	}
	k := func(id int64, name, color string, mg float64) store.Variety {
		return store.Variety{ID: id, Name: name, Color: color, CaffeinePer100ML: mg, SortOrder: int(id)}
	}
	o := func(id int64, name string) store.Option { return store.Option{ID: id, Name: name, SortOrder: int(id)} }
	return store.Options{
		Vessels: []store.Vessel{v(1, "12 oz can", 355), v(2, "7.5 oz mini can", 222), v(3, "16 oz tall can", 473), v(4, "16.9 oz bottle", 500),
			v(5, "20 oz bottle", 591), v(6, "Glass bottle", 237), v(7, "Fountain", 473, 621, 887), v(8, "Glass from a 2 L", 237, 473)},
		Varieties: []store.Variety{k(1, "Regular", "#c8c8cc", 12.96), k(2, "Caffeine Free", "#e8d9a0", 0), k(3, "Cherry", "#b3122e", 12.96),
			k(4, "Lime", "#7fbf3f", 12.96), k(5, "Vanilla", "#e9dcc4", 12.96), k(6, "Other", "#555555", 12.96)},
		Locations: []store.Option{o(1, "Home"), o(2, "Work"), o(3, "Restaurant"), o(4, "Fast food"), o(5, "Car"), o(6, "Friend's place"),
			o(7, "Movie theater"), o(8, "Travel"), o(9, "Other")},
		Occasions: []store.Option{o(1, "Morning start"), o(2, "With a meal"), o(3, "Afternoon slump"), o(4, "Treat"), o(5, "Social"), o(6, "Road trip")},
	}
}

// Entries builds sample entries in memory, computing the same derived fields
// the store would (local date and minute, caffeine).
func Entries(year int, tz, kind string) []store.Entry {
	drinks := Year(year, tz, time.Time{})
	switch kind {
	case SampleEmpty:
		drinks = nil
	case SampleSingle:
		drinks = drinks[:1]
	case SampleSparse:
		var keep []Drink
		for i := 0; i < len(drinks); i += 60 {
			keep = append(keep, drinks[i])
		}
		drinks = keep
	}
	rate := map[int64]float64{}
	for _, k := range Options().Varieties {
		rate[k.ID] = k.CaffeinePer100ML
	}
	out := make([]store.Entry, 0, len(drinks))
	for _, d := range drinks {
		in := d.Input
		t, _ := time.Parse(time.RFC3339, in.ConsumedAt)
		date, minute, _ := store.LocalTime(t, in.Timezone)
		e := store.Entry{
			ID: d.ID, ConsumedAt: in.ConsumedAt, Timezone: in.Timezone, LocalDate: date, TimeKnown: in.TimeKnown == nil || *in.TimeKnown,
			VesselID: in.VesselID, VarietyID: in.VarietyID, LocationID: in.LocationID, Place: in.Place, OccasionID: in.OccasionID,
			Rating: in.Rating, Note: in.Note, VolumeML: in.VolumeML, CaffeineMG: float64(in.VolumeML) * rate[in.VarietyID] / 100,
			CostCents: in.CostCents, IsRefill: in.IsRefill, Rev: 1,
		}
		if e.TimeKnown {
			m := minute
			e.LocalMinute = &m
		}
		out = append(out, e)
	}
	return out
}
