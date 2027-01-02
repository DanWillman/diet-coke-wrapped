package reminders

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

type fixture struct {
	t     *testing.T
	st    *store.Store
	s     *Scheduler
	clock time.Time
	mu    sync.Mutex
	hits  map[string]int
}

func setup(t *testing.T) *fixture {
	f := &fixture{t: t, hits: map[string]int{}, clock: time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)} // a Monday
	now := func() time.Time { return f.clock }
	st, err := store.Open(context.Background(), t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.hits[r.URL.Path]++
		f.mu.Unlock()
		if r.URL.Path == "/gone" {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(srv.Close)
	n, err := NewNotifier(context.Background(), st, now)
	if err != nil {
		t.Fatal(err)
	}
	n.Client = srv.Client()
	f.st, f.s = st, &Scheduler{Store: st, Notifier: n, Now: now}
	f.device(srv.URL + "/phone")
	return f
}

func (f *fixture) device(endpoint string) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	rand.Read(auth)
	enc := base64.RawURLEncoding.EncodeToString
	if err := f.st.SavePushSubscription(context.Background(), store.PushSubscription{Endpoint: endpoint, P256DH: enc(ua.PublicKey().Bytes()), Auth: enc(auth), Label: "iPhone"}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) reminder(r store.Reminder) store.Reminder {
	if r.Name == "" {
		r.Name = "Diet Coke o'clock"
	}
	if r.Days == 0 {
		r.Days = 127
	}
	if r.Timezone == "" {
		r.Timezone = "America/Chicago"
	}
	if r.Condition == "" {
		r.Condition = store.CondAlways
	}
	if r.Threshold == 0 {
		r.Threshold = 1
	}
	r.Enabled = true
	out, err := f.st.SaveReminder(context.Background(), r)
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

// at sets the clock to a Chicago wall time on 2027-03-01 (+ days) and ticks.
func (f *fixture) at(days, hour, min int) int {
	loc, _ := time.LoadLocation("America/Chicago")
	f.clock = time.Date(2027, 3, 1+days, hour, min, 0, 0, loc)
	before := f.hits["/phone"]
	if err := f.s.Tick(context.Background()); err != nil {
		f.t.Fatal(err)
	}
	return f.hits["/phone"] - before
}

func (f *fixture) log(date string) {
	loc, _ := time.LoadLocation("America/Chicago")
	d, _ := time.ParseInLocation(time.DateOnly, date, loc)
	id := "0b6c3c1e-8a4f-4b8e-9a51-" + d.Format("20060102") + "0000"
	if _, _, err := f.st.PutEntry(context.Background(), id, store.EntryInput{ConsumedAt: d.Add(9 * time.Hour).UTC().Format(time.RFC3339),
		Timezone: "America/Chicago", VesselID: 1, VarietyID: 1, LocationID: 1, VolumeML: 355, Rev: 1}); err != nil {
		f.t.Fatal(err)
	}
}

func TestFiresOnceAtItsTime(t *testing.T) {
	f := setup(t)
	f.reminder(store.Reminder{Minute: 15 * 60})
	if n := f.at(0, 14, 59); n != 0 {
		t.Fatalf("early: sent %d", n)
	}
	if n := f.at(0, 15, 0); n != 1 {
		t.Fatalf("on time: sent %d", n)
	}
	if n := f.at(0, 15, 5); n != 0 {
		t.Fatalf("twice in a day: sent %d", n)
	}
	if n := f.at(1, 15, 1); n != 1 {
		t.Fatalf("next day: sent %d", n)
	}
}

func TestWeekdaysOnly(t *testing.T) {
	f := setup(t)
	f.reminder(store.Reminder{Minute: 9 * 60, Days: 0b0111110}) // Mon–Fri
	if n := f.at(0, 9, 0); n != 1 {                             // Monday
		t.Fatalf("monday: %d", n)
	}
	if n := f.at(5, 9, 0); n != 0 { // Saturday
		t.Fatalf("saturday: %d", n)
	}
}

func TestConditions(t *testing.T) {
	f := setup(t)
	f.reminder(store.Reminder{Name: "none yet", Minute: 10 * 60, Condition: store.CondNoneToday})
	f.reminder(store.Reminder{Name: "fewer than 2", Minute: 16 * 60, Condition: store.CondBelow, Threshold: 2})
	f.log("2027-03-01")
	if n := f.at(0, 10, 0); n != 0 {
		t.Fatalf("already logged: sent %d", n)
	}
	if n := f.at(0, 16, 0); n != 1 { // one logged, fewer than 2
		t.Fatalf("below threshold: sent %d", n)
	}
	if n := f.at(1, 10, 0); n != 1 { // nothing yet on the 2nd
		t.Fatalf("nothing logged: sent %d", n)
	}
}

func TestSkipsStaleAfterDowntime(t *testing.T) {
	f := setup(t)
	r := f.reminder(store.Reminder{Minute: 8 * 60})
	if n := f.at(0, 9, 0); n != 0 { // server came back an hour late
		t.Fatalf("stale: sent %d", n)
	}
	rs, _ := f.st.Reminders(context.Background())
	if rs[0].ID != r.ID || rs[0].LastFiredDate == nil || *rs[0].LastFiredDate != "2027-03-01" {
		t.Fatalf("stale reminder should be marked done: %+v", rs[0])
	}
	if n := f.at(0, 8, 20); n != 0 { // within grace but already handled today
		t.Fatalf("resent: %d", n)
	}
}

func TestOwnTimeZoneAndDST(t *testing.T) {
	f := setup(t)
	f.reminder(store.Reminder{Minute: 9 * 60, Timezone: "Asia/Tokyo"})
	f.clock = time.Date(2027, 3, 2, 0, 0, 0, 0, time.UTC) // 09:00 in Tokyo
	f.s.Tick(context.Background())
	if f.hits["/phone"] != 1 {
		t.Fatalf("tokyo: %d", f.hits["/phone"])
	}
	// Chicago springs forward on 2027-03-14: 15:00 local is 20:00 UTC, not 21:00.
	f2 := setup(t)
	f2.reminder(store.Reminder{Minute: 15 * 60})
	f2.clock = time.Date(2027, 3, 14, 20, 0, 0, 0, time.UTC)
	f2.s.Tick(context.Background())
	if f2.hits["/phone"] != 1 {
		t.Fatal("DST day: did not fire at 3 PM local")
	}
}

func TestEditingTimeRunsAgainTodayAndGoneDevicesAreRemoved(t *testing.T) {
	f := setup(t)
	r := f.reminder(store.Reminder{Minute: 9 * 60})
	if n := f.at(0, 9, 0); n != 1 {
		t.Fatal(n)
	}
	r.Minute = 17 * 60 // moved later the same day
	if _, err := f.st.SaveReminder(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	r.Name = "renamed only" // a rename keeps today's "done" mark
	if _, err := f.st.SaveReminder(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	subs, _ := f.st.PushSubscriptions(context.Background())
	phone := subs[0].Endpoint
	f.device(phone[:len(phone)-len("/phone")] + "/gone")

	if n := f.at(0, 17, 0); n != 1 {
		t.Fatalf("moved reminder: sent %d", n)
	}
	subs, _ = f.st.PushSubscriptions(context.Background())
	if len(subs) != 1 || subs[0].LastOKAt == nil {
		t.Fatalf("gone device should be removed, phone marked ok: %+v", subs)
	}
}
