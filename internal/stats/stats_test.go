package stats

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

type fx struct {
	local    string // "2027-01-01 09:00" in tz, or "2027-01-09 ?" for unknown time
	tz       string
	vessel   int64
	ml       int
	variety  int64
	location int64
	place    string
	cost     int // -1 = unknown
	rating   int // 0 = none
	refill   bool
}

const chi = "America/Chicago"

// The hand-checked fixture. Seeded ids: vessels 1 can, 5 20oz bottle, 7 fountain;
// varieties 1 Regular, 3 Cherry; locations 1 Home, 2 Work, 3 Restaurant, 4 Fast food, 8 Travel.
var fixture = []fx{
	{"2027-01-01 09:00", chi, 1, 355, 1, 1, "", -1, 0, false},
	{"2027-01-01 13:30", chi, 7, 887, 1, 4, "Sonic", 199, 0, false},
	{"2027-01-02 09:15", chi, 1, 355, 1, 1, "", -1, 0, false},
	{"2027-01-03 23:59", chi, 1, 355, 3, 1, "", -1, 0, false}, // late night
	{"2027-01-04 00:01", chi, 1, 355, 3, 1, "", -1, 0, false}, // just after midnight: next day
	{"2027-01-08 15:00", chi, 5, 591, 1, 2, "", 249, 4, false},
	{"2027-01-08 15:30", chi, 5, 591, 1, 2, "", 0, 0, true}, // refill, free
	{"2027-01-09 ?", chi, 1, 355, 1, 1, "", -1, 0, false},   // time unknown
	{"2027-01-10 10:00", "Asia/Tokyo", 1, 355, 1, 8, "", -1, 0, false},
	{"2027-01-10 14:00", "Asia/Tokyo", 7, 621, 1, 3, "Ichiran", 300, 5, false},
	{"2027-01-19 21:00", chi, 1, 355, 1, 1, "", -1, 0, false},
	{"2027-01-20 08:00", chi, 1, 355, 1, 1, "", -1, 0, false},
}

func load(t *testing.T, now time.Time, rows []fx) ([]store.Entry, store.Options) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for i, r := range rows {
		known := r.local[len(r.local)-1] != '?'
		clock := "12:00"
		if known {
			clock = r.local[11:]
		}
		loc, _ := time.LoadLocation(r.tz)
		lt, err := time.ParseInLocation("2006-01-02 15:04", r.local[:10]+" "+clock, loc)
		if err != nil {
			t.Fatal(err)
		}
		in := store.EntryInput{ConsumedAt: lt.UTC().Format(time.RFC3339), Timezone: r.tz, TimeKnown: &known,
			VesselID: r.vessel, VarietyID: r.variety, LocationID: r.location, VolumeML: r.ml, IsRefill: r.refill, Rev: 1}
		if r.place != "" {
			p := r.place
			in.Place = &p
		}
		if r.cost >= 0 {
			c := r.cost
			in.CostCents = &c
		}
		if r.rating > 0 {
			rt := r.rating
			in.Rating = &rt
		}
		if _, _, err := st.PutEntry(ctx, fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1), in); err != nil {
			t.Fatalf("row %d: %v", i, err)
		}
	}
	// A deleted entry must not count.
	del := "00000000-0000-4000-8000-999999999999"
	k := true
	st.PutEntry(ctx, del, store.EntryInput{ConsumedAt: "2027-01-05T18:00:00Z", Timezone: chi, TimeKnown: &k, VesselID: 1, VarietyID: 1, LocationID: 1, VolumeML: 355, Rev: 1})
	st.DeleteEntry(ctx, del, 2)
	es, err := st.EntriesBetween(ctx, "2000-01-01", "2100-12-31")
	if err != nil {
		t.Fatal(err)
	}
	o, _ := st.AllOptions(ctx)
	return es, o
}

func TestHandCheckedFixture(t *testing.T) {
	now := time.Date(2027, 1, 20, 18, 0, 0, 0, time.UTC)
	es, o := load(t, now, fixture)
	s := Compute(Input{Year: 2027, Entries: es, Options: o, Today: "2027-01-20", TrackingStart: "2027-01-01"})

	check := func(name string, got, want any) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	check("drinks", s.Drinks, 12)
	check("days with drink", s.DaysWithDrink, 9)
	check("elapsed days", s.ElapsedDays, 20)
	check("avg per day", s.AvgPerDay, 0.6)
	check("volume", s.VolumeML, 5530)
	check("caffeine", s.CaffeineMG, 716.7)
	check("cost", s.CostCents, 748)
	check("cost known", s.CostKnown, 4)
	check("refills", s.Refills, 1)
	check("timed", s.TimedDrinks, 11)
	check("longest streak", s.LongestStreak, Span{4, "2027-01-01", "2027-01-04"})
	check("current streak", s.CurrentStreak, Span{2, "2027-01-19", "2027-01-20"})
	check("longest dry", s.LongestDry, Span{8, "2027-01-11", "2027-01-18"})
	check("biggest day (tie -> earliest)", *s.BiggestDay, DayCount{"2027-01-01", 2})
	check("busiest month", *s.BusiestMonth, DayCount{"2027-01", 12})
	check("peak hour (tie -> earliest)", s.PeakHour.Hour, 9)
	check("peak count", s.PeakHour.Count, 2)
	check("jan 3 late night", s.Heatmap[time.Sunday][23], 1)
	check("jan 4 just after midnight", s.Heatmap[time.Monday][0], 1)
	check("tokyo 10:00 on sunday jan 10", s.Heatmap[time.Sunday][10], 1)
	check("friday 15:00", s.Heatmap[time.Friday][15], 2)
	check("vessels", fmt.Sprintf("%s %d, %s %d, %s %d", s.Vessels[0].Name, s.Vessels[0].Count, s.Vessels[1].Name, s.Vessels[1].Count, s.Vessels[2].Name, s.Vessels[2].Count),
		"12 oz can 8, 20 oz bottle 2, Fountain 2")
	check("varieties", fmt.Sprintf("%s %d %s %d", s.Varieties[0].Name, s.Varieties[0].Count, s.Varieties[1].Name, s.Varieties[1].Count), "Regular 10 Cherry 2")
	check("home/out", fmt.Sprint(s.Home, "/", s.Out), "7/5")
	check("places", fmt.Sprint(s.Places[0].Name, ",", s.Places[1].Name), "Ichiran,Sonic")
	check("ratings", s.Ratings, 2)
	if s.AvgRating != nil {
		t.Error("average rating shown below its threshold")
	}
	check("per_month jan", s.PerMonth[0], 12)
	check("first week starts the Sunday before Jan 1", s.PerWeek[0], DayCount{"2026-12-27", 3}) // Jan 1 (2) + Jan 2 (1)
	check("final", s.Final, false)
}

func TestFullYearLeapAndDST(t *testing.T) {
	now := time.Date(2029, 1, 3, 12, 0, 0, 0, time.UTC)
	rows := []fx{
		{"2028-02-29 12:00", chi, 1, 355, 1, 1, "", -1, 0, false},
		{"2028-03-12 03:30", chi, 1, 355, 1, 1, "", -1, 0, false}, // just after spring-forward (2028-03-12)
		{"2028-11-05 01:30", chi, 1, 355, 1, 1, "", -1, 0, false}, // fall-back day, ambiguous hour
		{"2028-12-31 23:30", chi, 1, 355, 1, 1, "", -1, 0, false},
	}
	es, o := load(t, now, rows)
	s := Compute(Input{Year: 2028, Entries: es, Options: o, Today: "2029-01-03", TrackingStart: "2027-01-01"})
	if !s.Final || s.ElapsedDays != 366 || s.Drinks != 4 || s.To != "2028-12-31" {
		t.Fatalf("leap year: final=%v elapsed=%d drinks=%d to=%s", s.Final, s.ElapsedDays, s.Drinks, s.To)
	}
	if s.CurrentStreak.Days != 0 {
		t.Errorf("a finished year has no current streak: %+v", s.CurrentStreak)
	}
	if s.PerMonth[1] != 1 || s.PerMonth[2] != 1 || s.PerMonth[10] != 1 || s.PerMonth[11] != 1 {
		t.Errorf("per month: %v", s.PerMonth)
	}
	var hours [24]int
	for _, row := range s.Heatmap {
		for h, n := range row {
			hours[h] += n
		}
	}
	if hours[3] != 1 || hours[1] != 1 || hours[23] != 1 || hours[12] != 1 {
		t.Errorf("hours: %v", hours)
	}
}

func TestBeforeTrackingAndEmpty(t *testing.T) {
	s := Compute(Input{Year: 2027, Today: "2027-01-01", TrackingStart: "2027-01-01"})
	if s.Drinks != 0 || s.ElapsedDays != 1 || s.AvgPerDay != 0 || s.BiggestDay != nil || s.PeakHour != nil || s.LongestDry.Days != 1 {
		t.Fatalf("empty: %+v", s)
	}
	// Tracking starts mid-January: earlier days are not dry.
	now := time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC)
	es, o := load(t, now, []fx{{"2027-01-20 09:00", chi, 1, 355, 1, 1, "", -1, 0, false}})
	s = Compute(Input{Year: 2027, Entries: es, Options: o, Today: "2027-02-01", TrackingStart: "2027-01-20"})
	if s.From != "2027-01-20" || s.ElapsedDays != 13 || s.LongestDry.Days != 12 {
		t.Fatalf("tracking start: from=%s elapsed=%d dry=%+v", s.From, s.ElapsedDays, s.LongestDry)
	}
	// A year before tracking began (imported history) counts from the first drink.
	es, o = load(t, now, []fx{{"2026-12-30 09:00", chi, 1, 355, 1, 1, "", -1, 0, false}})
	s = Compute(Input{Year: 2026, Entries: es, Options: o, Today: "2027-02-01", TrackingStart: "2027-01-01"})
	if s.From != "2026-12-30" || s.ElapsedDays != 2 || s.Drinks != 1 {
		t.Fatalf("pre-tracking year: %+v", s)
	}
}
