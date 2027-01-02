package fake

import (
	"context"
	"testing"
	"time"

	"github.com/DanWillman/diet-coke-wrapped/internal/stats"
	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

func TestFakeYearIsValidAndRealistic(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir(), func() time.Time { return time.Date(2027, 12, 31, 23, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	drinks := Year(2027, "America/Chicago", time.Time{})
	for _, d := range drinks {
		if _, _, err := st.PutEntry(ctx, d.ID, d.Input); err != nil {
			t.Fatalf("%s: %v", d.ID, err)
		}
	}
	if again := Year(2027, "America/Chicago", time.Time{}); len(again) != len(drinks) || again[10].Input.ConsumedAt != drinks[10].Input.ConsumedAt {
		t.Fatal("not deterministic")
	}
	es, _ := st.EntriesBetween(ctx, "2027-01-01", "2027-12-31")
	o, _ := st.AllOptions(ctx)
	s := stats.Compute(stats.Input{Year: 2027, Entries: es, Options: o, Today: "2028-01-02", TrackingStart: "2027-01-01"})
	if s.Drinks < 500 || s.Drinks > 1200 || s.LongestDry.Days < 6 || s.Refills == 0 || s.PeakHour == nil || len(s.Places) < 5 || s.AvgRating == nil {
		t.Fatalf("unrealistic year: drinks=%d dry=%d refills=%d places=%d", s.Drinks, s.LongestDry.Days, s.Refills, len(s.Places))
	}
	t.Logf("fake 2027: %d drinks, %.2f/day, longest streak %d, dry %d, peak %d:00", s.Drinks, s.AvgPerDay, s.LongestStreak.Days, s.LongestDry.Days, s.PeakHour.Hour)
}
