package store

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
)

const note = `date,time,vessel,variety,location,place,note
2027-01-01,12:30,12 oz can,Regular,Home,,first of the year
2027-01-01,12:30,12 oz can,Regular,Home,,first of the year
2027-01-02,,20 oz bottle,cherry,car,,
1/3/2027,2:15 pm,Fountain,Regular,Fast food,McDonald's,
2027-03-14,2:30,12 oz can,Regular,Home,,spring forward gap
2027-01-04,25:00,12 oz can,Regular,Home,,
2027-01-05,09:00,Thermos,Regular,Home,,
2027-02-30,09:00,12 oz can,Regular,Home,,
`

func TestImportPreviewThenApplyThenReimport(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()

	prev, err := s.ImportCSV(ctx, strings.NewReader(note), "America/Chicago", true)
	if err != nil {
		t.Fatal(err)
	}
	if prev.New != 5 || prev.Errors != 3 || prev.Imported != 0 {
		t.Fatalf("preview: %+v", prev)
	}
	if r, _ := s.RecentEntries(ctx, 50); len(r) != 0 {
		t.Fatal("dry run wrote entries")
	}
	for _, r := range prev.Rows {
		if r.Status == "error" && r.Error == "" {
			t.Errorf("line %d: error without message", r.Line)
		}
	}

	res, err := s.ImportCSV(ctx, strings.NewReader(note), "America/Chicago", false)
	if err != nil || res.Imported != 5 {
		t.Fatalf("apply: %+v %v", res, err)
	}
	entries, _ := s.EntriesBetween(ctx, "2027-01-01", "2027-12-31")
	if len(entries) != 5 {
		t.Fatalf("got %d entries", len(entries))
	}
	// Two identical lines are two drinks.
	if entries[0].LocalDate != "2027-01-01" || *entries[0].LocalMinute != 12*60+30 || entries[1].LocalDate != "2027-01-01" {
		t.Fatalf("first entries: %+v %+v", entries[0], entries[1])
	}
	// Blank time is unknown, kept on the right day.
	var car Entry
	for _, e := range entries {
		if e.LocalDate == "2027-01-02" {
			car = e
		}
	}
	if car.TimeKnown || car.LocalMinute != nil || car.VolumeML != 591 {
		t.Fatalf("unknown-time entry: %+v", car)
	}
	// US date and 12-hour time; fountain gets its default (medium) size.
	var mcd Entry
	for _, e := range entries {
		if e.Place != nil && *e.Place == "McDonald's" {
			mcd = e
		}
	}
	if mcd.LocalDate != "2027-01-03" || *mcd.LocalMinute != 14*60+15 || mcd.VolumeML != 621 {
		t.Fatalf("fountain entry: %+v", mcd)
	}

	again, err := s.ImportCSV(ctx, strings.NewReader(note), "America/Chicago", false)
	if err != nil || again.Imported != 0 || again.Duplicates != 5 {
		t.Fatalf("re-import should add nothing: %+v %v", again, err)
	}
}

func TestExportReimportsAsDuplicates(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	s.PutEntry(ctx, id1, input(1))
	var buf bytes.Buffer
	if err := s.ExportCSV(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), id1) || !strings.Contains(buf.String(), "12 oz can") {
		t.Fatalf("export: %s", buf.String())
	}
	res, err := s.ImportCSV(ctx, &buf, "UTC", false)
	if err != nil || res.Duplicates != 1 || res.Imported != 0 || res.Errors != 0 {
		t.Fatalf("reimport: %+v %v", res, err)
	}
}

func TestImportNeedsHeader(t *testing.T) {
	s := newStore(t)
	if _, err := s.ImportCSV(context.Background(), strings.NewReader("2027-01-01,12 oz can,Regular\n"), "UTC", true); err == nil {
		t.Fatal("accepted a file without a header")
	}
}

func TestOptionsArchiveWhenInUse(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	loc, err := s.SaveOption(ctx, "locations", Option{Name: "Boat"})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := s.RemoveOption(ctx, "locations", loc.ID)
	if err != nil || archived {
		t.Fatalf("unused option should be deleted: %v %v", archived, err)
	}
	// Home is used by an entry: archive, don't delete.
	s.PutEntry(ctx, id1, input(1))
	archived, err = s.RemoveOption(ctx, "locations", 1)
	if err != nil || !archived {
		t.Fatalf("in-use option should be archived: %v %v", archived, err)
	}
	o, _ := s.AllOptions(ctx)
	if !o.Locations[0].Archived {
		t.Fatal("Home not archived")
	}
	// Changing a variety's caffeine doesn't rewrite the entry.
	v := o.Varieties[0]
	v.CaffeinePer100ML = 50
	if _, err := s.SaveVariety(ctx, v); err != nil {
		t.Fatal(err)
	}
	e, _ := getEntry(ctx, s.db, id1)
	if e.CaffeineMG != 46 {
		t.Fatalf("history rewritten: %v", e.CaffeineMG)
	}
	if _, err := s.SaveVessel(ctx, Vessel{Name: "Bad", Sizes: nil}); err == nil {
		t.Fatal("vessel without sizes accepted")
	}
	p, err := s.SavePreset(ctx, Preset{Name: "Big one", VesselID: 7, VarietyID: 1, LocationID: 4, VolumeML: 887, Pinned: true})
	if err != nil || p.ID == 0 {
		t.Fatalf("preset: %+v %v", p, err)
	}
}

func TestPlaces(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	for i, place := range []string{"Sonic", "McDonald's", "Sonic", "sonic"} {
		in := input(1)
		in.Place = &place
		in.LocationID = 4
		s.PutEntry(ctx, importID("p", i), in)
	}
	ps, err := s.Places(ctx, 10)
	if err != nil || len(ps) != 2 || !strings.EqualFold(ps[0].Name, "sonic") || ps[0].Count != 3 || ps[0].LocationID != 4 {
		t.Fatalf("places: %+v %v", ps, err)
	}
}

func TestFilterEntriesAndPaging(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	for i := 0; i < 7; i++ {
		in := input(1)
		in.ConsumedAt = fmt.Sprintf("2027-03-%02dT18:00:00Z", i+1)
		if i%2 == 0 {
			p := "Sonic 100%"
			in.Place = &p
			in.LocationID = 4
		}
		if i == 3 {
			n := "a lovely one"
			in.Note = &n
		}
		s.PutEntry(ctx, importID("f", i), in)
	}
	got, _, _ := s.FilterEntries(ctx, Filter{LocationID: 4})
	if len(got) != 4 || got[0].LocalDate != "2027-03-07" {
		t.Fatalf("location filter: %d, first %s", len(got), got[0].LocalDate)
	}
	if got, _, _ := s.FilterEntries(ctx, Filter{Query: "100%"}); len(got) != 4 {
		t.Fatalf("LIKE wildcards must be literal: %d", len(got))
	}
	if got, _, _ := s.FilterEntries(ctx, Filter{Query: "LOVELY"}); len(got) != 1 {
		t.Fatalf("note search: %d", len(got))
	}
	// Page through 3 at a time: every entry exactly once.
	seen := map[string]bool{}
	cursor := ""
	for page := 0; page < 5; page++ {
		es, next, err := s.FilterEntries(ctx, Filter{Limit: 3, Before: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range es {
			if seen[e.ID] {
				t.Fatalf("duplicate %s", e.ID)
			}
			seen[e.ID] = true
		}
		if next == "" {
			break
		}
		cursor = next
	}
	if len(seen) != 7 {
		t.Fatalf("paged %d of 7", len(seen))
	}
}
