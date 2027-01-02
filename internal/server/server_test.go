package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/DanWillman/diet-coke-wrapped/internal/access"
	"github.com/DanWillman/diet-coke-wrapped/internal/config"
	"github.com/DanWillman/diet-coke-wrapped/internal/reminders"
	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

var now = time.Date(2027, 3, 14, 18, 0, 0, 0, time.UTC)

func newServer(t *testing.T, av *access.Validator) http.Handler {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	static := fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><title>shell</title>")},
		"sw.js":                {Data: []byte("// sw")},
		"manifest.webmanifest": {Data: []byte("{}")},
		"assets/app-abc123.js": {Data: []byte("console.log(1)")},
		"icons/icon-192.png":   {Data: []byte("png")},
	}
	n, err := reminders.NewNotifier(context.Background(), st, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	return (&Server{Cfg: config.Config{DefaultTimezone: "America/Chicago", TrackingStart: "2027-01-01"},
		Store: st, Access: av, Static: static, Version: "test", Now: func() time.Time { return now }, Notifier: n}).Handler()
}

const body = `{"consumed_at":"2027-03-14T17:30:00Z","timezone":"America/Chicago","vessel_id":1,"variety_id":1,"location_id":1,"volume_ml":355,"rev":1}`
const entryURL = "/api/entries/0b6c3c1e-8a4f-4b8e-9a51-1f0b5a6f6a01"

func do(h http.Handler, method, url, body string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.Host = "dc.example.com"
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

var xrw = map[string]string{"X-Requested-With": "XMLHttpRequest"}

func TestPutThenRepeatThenDelete(t *testing.T) {
	h := newServer(t, nil)
	if w := do(h, "PUT", entryURL, body, xrw); w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if w := do(h, "PUT", entryURL, body, xrw); w.Code != http.StatusOK {
		t.Fatalf("repeat: %d %s", w.Code, w.Body)
	}
	w := do(h, "GET", "/api/bootstrap?tz=America/Chicago", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"today":1`) {
		t.Fatalf("bootstrap: %d %s", w.Code, w.Body)
	}
	for i := 0; i < 2; i++ {
		if w := do(h, "DELETE", entryURL+"?rev=2", "", xrw); w.Code != http.StatusNoContent {
			t.Fatalf("delete %d: %d %s", i, w.Code, w.Body)
		}
	}
	if w := do(h, "GET", "/api/entries?from=2027-03-01&to=2027-03-31", "", nil); strings.Contains(w.Body.String(), "0b6c3c1e") {
		t.Fatalf("deleted entry listed: %s", w.Body)
	}
}

func TestValidationIs422(t *testing.T) {
	h := newServer(t, nil)
	bad := strings.Replace(body, `"volume_ml":355`, `"volume_ml":0`, 1)
	if w := do(h, "PUT", entryURL, bad, xrw); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d", w.Code)
	}
	if w := do(h, "PUT", entryURL, "{nope", xrw); w.Code != http.StatusBadRequest {
		t.Fatalf("bad json: got %d", w.Code)
	}
}

func TestCrossOriginWritesRejected(t *testing.T) {
	h := newServer(t, nil)
	cases := map[string]map[string]string{
		"no X-Requested-With": {},
		"other origin":        {"X-Requested-With": "XMLHttpRequest", "Origin": "https://evil.example"},
		"cross-site fetch":    {"X-Requested-With": "XMLHttpRequest", "Sec-Fetch-Site": "cross-site"},
	}
	for name, hdr := range cases {
		if w := do(h, "PUT", entryURL, body, hdr); w.Code != http.StatusForbidden {
			t.Errorf("%s: got %d", name, w.Code)
		}
	}
	ok := map[string]string{"X-Requested-With": "XMLHttpRequest", "Origin": "https://dc.example.com", "Sec-Fetch-Site": "same-origin"}
	if w := do(h, "PUT", entryURL, body, ok); w.Code != http.StatusCreated {
		t.Errorf("same origin: got %d %s", w.Code, w.Body)
	}
}

func TestAccessRequiredExceptHealthz(t *testing.T) {
	v := access.New("https://team.cloudflareaccess.com", "aud")
	v.CertsURL = "http://127.0.0.1:1/unreachable"
	h := newServer(t, v)
	for _, p := range []string{"/", "/api/bootstrap", "/manifest.webmanifest", "/reauth"} {
		if w := do(h, "GET", p, "", nil); w.Code != http.StatusForbidden {
			t.Errorf("%s without token: %d", p, w.Code)
		}
	}
	if w := do(h, "GET", "/healthz", "", nil); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "entries") {
		t.Errorf("healthz: %d %s", w.Code, w.Body)
	}
}

func TestStaticCaching(t *testing.T) {
	h := newServer(t, nil)
	cases := map[string]string{
		"/":                     "no-cache",
		"/sw.js":                "no-cache",
		"/manifest.webmanifest": "no-cache",
		"/assets/app-abc123.js": "immutable",
		"/history":              "no-cache", // app route falls back to the shell
	}
	for p, want := range cases {
		w := do(h, "GET", p, "", nil)
		if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), want) {
			t.Errorf("%s: %d %q", p, w.Code, w.Header().Get("Cache-Control"))
		}
	}
	if w := do(h, "GET", "/manifest.webmanifest", "", nil); w.Header().Get("Content-Type") != "application/manifest+json" {
		t.Errorf("manifest type %q", w.Header().Get("Content-Type"))
	}
	if w := do(h, "GET", "/missing.png", "", nil); w.Code != 404 {
		t.Errorf("missing asset: %d", w.Code)
	}
	if w := do(h, "GET", "/api/nope", "", nil); w.Code != 404 || w.Header().Get("Content-Type") != "application/json" {
		t.Errorf("unknown api: %d", w.Code)
	}
	if w := do(h, "GET", "/reauth", "", nil); w.Code != http.StatusFound || w.Header().Get("Location") != "/" {
		t.Errorf("reauth: %d %s", w.Code, w.Header().Get("Location"))
	}
}

func TestStatsAndFilteredHistory(t *testing.T) {
	h := newServer(t, nil)
	do(h, "PUT", entryURL, body, xrw)
	w := do(h, "GET", "/api/stats?year=2027&tz=America/Chicago", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"drinks":1`) || !strings.Contains(w.Body.String(), `"years":[2027]`) {
		t.Fatalf("stats: %d %s", w.Code, w.Body)
	}
	if w := do(h, "GET", "/api/stats?year=nope", "", nil); w.Code != 400 {
		t.Fatalf("bad year: %d", w.Code)
	}
	if w := do(h, "GET", "/api/entries?location_id=1", "", nil); !strings.Contains(w.Body.String(), "0b6c3c1e") {
		t.Fatalf("filter: %s", w.Body)
	}
	if w := do(h, "GET", "/api/entries?location_id=2", "", nil); strings.Contains(w.Body.String(), "0b6c3c1e") {
		t.Fatalf("filter should exclude: %s", w.Body)
	}
	if w := do(h, "GET", "/api/entries?vessel_id=x", "", nil); w.Code != 400 {
		t.Fatalf("bad vessel_id: %d", w.Code)
	}
}

func TestWrappedRealAndSample(t *testing.T) {
	h := newServer(t, nil)
	do(h, "PUT", entryURL, body, xrw)
	w := do(h, "GET", "/api/wrapped/2027?tz=America/Chicago", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"kind":"opening"`) || strings.Contains(w.Body.String(), `"sample"`) {
		t.Fatalf("wrapped: %d %s", w.Code, w.Body)
	}
	// A sample is generated in memory: a full story, and the real data is untouched.
	w = do(h, "GET", "/api/wrapped/2027?sample=full", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"sample":"full"`) || !strings.Contains(w.Body.String(), `"kind":"persona"`) {
		t.Fatalf("sample: %d %.300s", w.Code, w.Body)
	}
	if w := do(h, "GET", "/api/stats?year=2027", "", nil); !strings.Contains(w.Body.String(), `"drinks":1,`) {
		t.Fatalf("sample leaked into real stats: %.300s", w.Body)
	}
	if w := do(h, "GET", "/api/wrapped/2027?sample=huge", "", nil); w.Code != 400 {
		t.Fatalf("bad sample: %d", w.Code)
	}
	if w := do(h, "GET", "/api/wrapped/nope", "", nil); w.Code != 400 {
		t.Fatalf("bad year: %d", w.Code)
	}
}

func TestRemindersAPI(t *testing.T) {
	h := newServer(t, nil)
	w := do(h, "GET", "/api/reminders", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"public_key":"B`) || !strings.Contains(w.Body.String(), `"reminders":[]`) {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
	r := `{"name":"Afternoon","message":"Diet Coke o'clock","minute":900,"days":62,"timezone":"America/Chicago","condition":"none_today","threshold":1,"enabled":true}`
	if w := do(h, "POST", "/api/reminders", r, xrw); w.Code != 200 || !strings.Contains(w.Body.String(), `"id":1`) {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if w := do(h, "POST", "/api/reminders", strings.Replace(r, `"days":62`, `"days":0`, 1), xrw); w.Code != 422 {
		t.Fatalf("no days should be rejected: %d", w.Code)
	}
	if w := do(h, "PUT", "/api/reminders/1", strings.Replace(r, `"minute":900`, `"minute":960`, 1), xrw); w.Code != 200 || !strings.Contains(w.Body.String(), `"minute":960`) {
		t.Fatalf("update: %d %s", w.Code, w.Body)
	}
	if w := do(h, "PUT", "/api/reminders/9", r, xrw); w.Code != 404 {
		t.Fatalf("missing: %d", w.Code)
	}
	if w := do(h, "POST", "/api/reminders", r, nil); w.Code != 403 {
		t.Fatalf("writes need X-Requested-With: %d", w.Code)
	}

	sub := `{"endpoint":"https://web.push.apple.com/abc","keys":{"p256dh":"BNcR","auth":"tBHI"},"label":"iPhone"}`
	if w := do(h, "POST", "/api/push/subscribe", sub, xrw); w.Code != 200 {
		t.Fatalf("subscribe: %d %s", w.Code, w.Body)
	}
	if w := do(h, "POST", "/api/push/subscribe", `{"endpoint":"http://insecure"}`, xrw); w.Code != 422 {
		t.Fatalf("bad subscription: %d", w.Code)
	}
	w = do(h, "GET", "/api/reminders", "", nil)
	if !strings.Contains(w.Body.String(), `"label":"iPhone"`) || strings.Contains(w.Body.String(), "tBHI") {
		t.Fatalf("devices listed without their keys: %s", w.Body)
	}
	if w := do(h, "POST", "/api/push/unsubscribe", `{"endpoint":"https://web.push.apple.com/abc"}`, xrw); w.Code != 204 {
		t.Fatalf("unsubscribe: %d", w.Code)
	}
	if w := do(h, "DELETE", "/api/reminders/1", "", xrw); w.Code != 204 {
		t.Fatalf("delete: %d", w.Code)
	}
}
