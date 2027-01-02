// Package fake generates a realistic year of drinks for development and tests.
// It is deterministic for a given year, and the command that uses it refuses
// to run on a database that already has entries.
package fake

import (
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

type Drink struct {
	ID    string
	Input store.EntryInput
}

type weighted[T any] struct {
	w int
	v T
}

func pick[T any](r *rand.Rand, xs []weighted[T]) T {
	total := 0
	for _, x := range xs {
		total += x.w
	}
	n := r.IntN(total)
	for _, x := range xs {
		if n < x.w {
			return x.v
		}
		n -= x.w
	}
	return xs[len(xs)-1].v
}

// Seeded option ids (see migrations/0001_init.sql).
const (
	vCan, vMini, vTall, vBottle169, vBottle20, vGlassBottle, vFountain, vGlass2L = 1, 2, 3, 4, 5, 6, 7, 8
	kRegular, kFree, kCherry, kLime, kVanilla                                    = 1, 2, 3, 4, 5
	lHome, lWork, lRestaurant, lFastFood, lCar, lFriend, lMovie, lTravel         = 1, 2, 3, 4, 5, 6, 7, 8
)

type drinkKind struct {
	vessel int64
	ml     int
	loc    int64
	place  string
	cost   int // cents; -1 unknown
}

// Year returns the drinks for year, through `until` (exclusive) if set.
func Year(year int, tz string, until time.Time) []Drink {
	r := rand.New(rand.NewPCG(uint64(year), 42))
	home, _ := time.LoadLocation(tz)
	travel, _ := time.LoadLocation("America/Los_Angeles")
	var out []Drink
	n := 0
	hours := []weighted[int]{{14, 8}, {10, 9}, {4, 10}, {6, 11}, {12, 12}, {8, 13}, {6, 14}, {14, 15}, {6, 16}, {5, 17}, {8, 18}, {5, 19}, {4, 20}, {3, 21}, {2, 22}, {1, 23}}
	varieties := []weighted[int64]{{80, kRegular}, {8, kCherry}, {5, kLime}, {2, kVanilla}}
	fast := []weighted[string]{{5, "Sonic"}, {4, "McDonald's"}, {2, "Chick-fil-A"}, {1, "Taco Bell"}}
	sitDown := []weighted[string]{{3, "Chili's"}, {2, "Main Street Diner"}, {2, "Pho House"}, {1, "Ichiran"}}

	for d := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() == year; d = d.AddDate(0, 0, 1) {
		weekend := d.Weekday() == time.Saturday || d.Weekday() == time.Sunday
		trip := d.Month() == time.July && d.Day() >= 10 && d.Day() <= 16
		cleanse := d.Month() == time.August && d.Day() >= 4 && d.Day() <= 9
		if cleanse || r.IntN(100) < 5 {
			continue // dry day
		}
		count := pick(r, []weighted[int]{{25, 1}, {40, 2}, {25, 3}, {10, 4}})
		if weekend {
			count += r.IntN(2)
		}
		used := map[int]bool{}
		for i := 0; i < count; i++ {
			h := pick(r, hours)
			for used[h] && h < 23 {
				h++
			}
			used[h] = true
			loc := home
			var k drinkKind
			switch {
			case trip:
				loc = travel
				k = pick(r, []weighted[drinkKind]{{5, drinkKind{vBottle20, 591, lTravel, "", 279}}, {3, drinkKind{vFountain, 621, lTravel, "In-N-Out", 229}}, {2, drinkKind{vCan, 355, lTravel, "", 150}}})
			case !weekend && h >= 9 && h <= 16 && r.IntN(100) < 55:
				k = pick(r, []weighted[drinkKind]{{6, drinkKind{vBottle20, 591, lWork, "", 249}}, {4, drinkKind{vCan, 355, lWork, "", 100}}})
			case (h == 12 || h == 13 || h == 18) && r.IntN(100) < 40:
				if r.IntN(3) == 0 {
					k = drinkKind{vFountain, 621, lRestaurant, pick(r, sitDown), 299}
				} else {
					size := pick(r, []weighted[int]{{2, 473}, {5, 621}, {3, 887}})
					k = drinkKind{vFountain, size, lFastFood, pick(r, fast), map[int]int{473: 149, 621: 199, 887: 249}[size]}
				}
			case weekend && h >= 17 && r.IntN(100) < 10:
				k = pick(r, []weighted[drinkKind]{{3, drinkKind{vCan, 355, lFriend, "", -1}}, {1, drinkKind{vFountain, 887, lMovie, "Alamo Drafthouse", 599}}})
			case r.IntN(100) < 6:
				k = drinkKind{vCan, 355, lCar, "", -1}
			default:
				k = pick(r, []weighted[drinkKind]{{70, drinkKind{vCan, 355, lHome, "", -1}}, {6, drinkKind{vMini, 222, lHome, "", -1}}, {10, drinkKind{vGlass2L, 473, lHome, "", -1}}, {4, drinkKind{vTall, 473, lHome, "", -1}}, {3, drinkKind{vGlassBottle, 237, lHome, "", -1}}, {2, drinkKind{vBottle169, 500, lHome, "", -1}}})
			}
			variety := pick(r, varieties)
			if h >= 20 && r.IntN(100) < 40 {
				variety = kFree
			}
			t := time.Date(year, d.Month(), d.Day(), h, r.IntN(60), 0, 0, loc)
			if !until.IsZero() && !t.Before(until) {
				return out
			}
			known := r.IntN(100) >= 2
			in := store.EntryInput{ConsumedAt: t.UTC().Format(time.RFC3339), Timezone: loc.String(), TimeKnown: &known,
				VesselID: k.vessel, VarietyID: variety, LocationID: k.loc, VolumeML: k.ml, Rev: 1}
			if k.place != "" {
				p := k.place
				in.Place = &p
			}
			if k.cost >= 0 {
				c := k.cost
				in.CostCents = &c
			}
			if r.IntN(100) < 15 {
				rt := pick(r, []weighted[int]{{1, 2}, {3, 3}, {6, 4}, {4, 5}})
				in.Rating = &rt
				if rt == 5 && r.IntN(3) == 0 {
					note := pick(r, []weighted[string]{{1, "perfect fizz"}, {1, "ice cold, exactly right"}, {1, "fountain machine was freshly serviced"}, {1, "needed this"}})
					in.Note = &note
				}
			}
			if r.IntN(100) < 20 {
				oc := pick(r, []weighted[int64]{{3, 1}, {4, 2}, {4, 3}, {2, 4}, {2, 5}, {1, 6}})
				in.OccasionID = &oc
			}
			out = append(out, Drink{fmt.Sprintf("fa4e0000-0000-4000-8000-%04d%08d", year, n), in})
			n++
			// A refill at the table now and then.
			if (k.loc == lRestaurant || k.loc == lMovie) && r.IntN(100) < 35 {
				ref := in
				ref.ConsumedAt = t.Add(25 * time.Minute).UTC().Format(time.RFC3339)
				zero := 0
				ref.CostCents, ref.IsRefill, ref.Rating, ref.Note = &zero, true, nil, nil
				out = append(out, Drink{fmt.Sprintf("fa4e0000-0000-4000-8000-%04d%08d", year, n), ref})
				n++
			}
		}
	}
	return out
}
