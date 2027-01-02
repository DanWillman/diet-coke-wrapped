package wrapped

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/DanWillman/diet-coke-wrapped/internal/fake"
	"github.com/DanWillman/diet-coke-wrapped/internal/stats"
	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

var allKinds = []string{"opening", "total", "volume", "first", "vessel", "flavors", "places", "peak", "records",
	"streaks", "caffeine", "money", "occasions", "best", "persona", "summary"}

func build(year int, es []store.Entry, today string) Wrapped {
	in := stats.Input{Year: year, Entries: es, Options: fake.Options(), Today: today, TrackingStart: fmt.Sprintf("%d-01-01", year)}
	return Build(in, stats.Compute(in))
}

func kinds(w Wrapped) []string {
	var ks []string
	for _, c := range w.Cards {
		ks = append(ks, c.Kind)
	}
	return ks
}

func sample(kind string) Wrapped {
	return build(2027, fake.Entries(2027, "America/Chicago", kind), "2028-01-01")
}

func TestFullYearRendersEveryCardInOrder(t *testing.T) {
	w := sample(fake.SampleFull)
	if got := strings.Join(kinds(w), ","); got != strings.Join(allKinds, ",") {
		t.Fatalf("cards:\n got %s\nwant %s", got, strings.Join(allKinds, ","))
	}
	if !w.Final || w.Persona == nil || w.Persona.Reason == "" {
		t.Fatalf("final=%v persona=%+v", w.Final, w.Persona)
	}
	// Same input, same story (tie-breaks are fixed).
	a, _ := json.Marshal(w)
	b, _ := json.Marshal(sample(fake.SampleFull))
	if string(a) != string(b) {
		t.Fatal("not deterministic")
	}
	t.Logf("persona: %s: %s (runners-up %v)", w.Persona.Name, w.Persona.Reason, w.Persona.RunnersUp)
}

func TestEmptySingleAndSparseYears(t *testing.T) {
	if got := strings.Join(kinds(sample(fake.SampleEmpty)), ","); got != "opening,empty" {
		t.Fatalf("empty: %s", got)
	}
	single := sample(fake.SampleSingle)
	if got := strings.Join(kinds(single), ","); got != "opening,total,volume,first,caffeine,summary" {
		t.Fatalf("single: %s", got)
	}
	if single.Persona != nil {
		t.Fatal("one drink should not get a persona")
	}
	sparse := sample(fake.SampleSparse)
	ks := strings.Join(kinds(sparse), ",")
	// Every card shown clears its threshold.
	es := fake.Entries(2027, "America/Chicago", fake.SampleSparse)
	in := stats.Input{Year: 2027, Entries: es, Options: fake.Options(), Today: "2028-01-01", TrackingStart: "2027-01-01"}
	st := stats.Compute(in)
	tagged := 0
	for _, o := range st.Occasions {
		tagged += o.Count
	}
	for _, c := range sparse.Cards {
		switch {
		case c.Kind == "best" && st.Ratings < Thresholds.MinRatingsForBest,
			c.Kind == "occasions" && tagged < Thresholds.MinTaggedForOccasions,
			c.Kind == "money" && st.CostKnown < Thresholds.MinCostsForMoney,
			c.Kind == "streaks" && st.LongestStreak.Days < 2:
			t.Fatalf("sparse shows %s without enough data", c.Kind)
		}
	}
	for _, need := range []string{"vessel", "places", "records", "persona", "summary"} {
		if !strings.Contains(ks, need) {
			t.Fatalf("sparse should have %s: %s", need, ks)
		}
	}
	t.Logf("sparse: %d drinks, %d ratings, %d tagged: %s", len(es), st.Ratings, tagged, ks)
}

func TestSoFarHasCurrentStreakAndIsNotFinal(t *testing.T) {
	es := fake.Entries(2027, "America/Chicago", fake.SampleFull)
	var upTo []store.Entry
	for _, e := range es {
		if e.LocalDate <= "2027-06-30" {
			upTo = append(upTo, e)
		}
	}
	w := build(2027, upTo, "2027-06-30")
	if w.Final {
		t.Fatal("mid-year should not be final")
	}
	for _, c := range w.Cards {
		if c.Kind == "streaks" {
			if _, ok := c.Data.(map[string]any)["current"]; !ok {
				t.Fatal("so-far streak card should include the current streak")
			}
			return
		}
	}
	t.Fatal("no streaks card")
}

// entry makes a timed entry at the given local date and hour.
func entry(id int, date string, hour int, vessel, variety, location int64) store.Entry {
	m := hour * 60
	return store.Entry{ID: fmt.Sprintf("%04d", id), LocalDate: date, ConsumedAt: fmt.Sprintf("%sT%02d:00:00Z", date, hour),
		LocalMinute: &m, TimeKnown: true, VesselID: vessel, VarietyID: variety, LocationID: location, VolumeML: 355, CaffeineMG: 46}
}

func TestPersonas(t *testing.T) {
	var cans, night, fountain []store.Entry
	for d := 1; d <= 20; d++ {
		date := fmt.Sprintf("2027-01-%02d", d)
		cans = append(cans, entry(d, date, 8+d%10, 1, 1, 1))                     // all cans, hours spread out
		night = append(night, entry(d, date, 22, 5, int64(1+d%3), int64(1+d%4))) // bottles at 10 PM, varied
		fountain = append(fountain, entry(d, date, 9+d%9, 7, 1, int64(3+d%2)))   // fountains, restaurants/fast food
	}
	cases := []struct {
		es   []store.Entry
		want string
	}{{cans, "can_purist"}, {night, "regular"}, {fountain, "fountain"}}
	for _, c := range cases {
		p := build(2027, c.es, "2027-01-20").Persona
		if p == nil || p.Key != c.want {
			t.Fatalf("want %s, got %+v", c.want, p)
		}
		t.Logf("%s: %s", p.Name, p.Reason)
	}
	// All-night bottles: the 10 PM Regular wins the tie with Night Owl (earlier in the list)
	// and Night Owl is listed as a runner-up.
	p := build(2027, night, "2027-01-20").Persona
	if p.Name != "The 10 PM Regular" || len(p.RunnersUp) == 0 || p.RunnersUp[0] != "Night Owl" {
		t.Fatalf("got %+v", p)
	}
}

func TestBestOfPrefersANoteThenEarliest(t *testing.T) {
	var es []store.Entry
	for d := 1; d <= 6; d++ {
		e := entry(d, fmt.Sprintf("2027-02-%02d", d), 12, 1, 1, 1)
		r := 4
		if d >= 3 {
			r = 5
		}
		e.Rating = &r
		if d == 5 {
			note := "perfect fizz"
			e.Note = &note
		}
		es = append(es, e)
	}
	w := build(2027, es, "2027-02-28")
	for _, c := range w.Cards {
		if c.Kind == "best" {
			b := c.Data.(map[string]any)["best"].(Drink)
			if b.Date != "2027-02-05" || b.Note != "perfect fizz" {
				t.Fatalf("best = %+v", b)
			}
			return
		}
	}
	t.Fatal("no best card")
}

func TestVolumeComparisons(t *testing.T) {
	small := volume(355 * 10) // 120 oz
	if small["compare_unit"] != "2-liter bottles" || small["cans"] != float64(10) {
		t.Fatalf("%+v", small)
	}
	big := volume(355 * 1000)
	if big["compare_unit"] != "40-gallon bathtubs" {
		t.Fatalf("%+v", big)
	}
}
