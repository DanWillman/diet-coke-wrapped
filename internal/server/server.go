// Package server wires HTTP routes, middleware and static files.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/DanWillman/diet-coke-wrapped/internal/access"
	"github.com/DanWillman/diet-coke-wrapped/internal/config"
	"github.com/DanWillman/diet-coke-wrapped/internal/fake"
	"github.com/DanWillman/diet-coke-wrapped/internal/reminders"
	"github.com/DanWillman/diet-coke-wrapped/internal/stats"
	"github.com/DanWillman/diet-coke-wrapped/internal/store"
	"github.com/DanWillman/diet-coke-wrapped/internal/wrapped"
)

type Server struct {
	Cfg     config.Config
	Store   *store.Store
	Access  *access.Validator // nil when token validation is off
	Static  fs.FS             // built web app (index.html at the root)
	Version string
	Now     func() time.Time
	// Notifier sends web push (reminders and test notifications).
	Notifier *reminders.Notifier
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /reauth", s.reauth)
	mux.HandleFunc("GET /api/bootstrap", s.bootstrap)
	mux.HandleFunc("GET /api/entries", s.listEntries)
	mux.HandleFunc("PUT /api/entries/{id}", s.putEntry)
	mux.HandleFunc("DELETE /api/entries/{id}", s.deleteEntry)
	mux.HandleFunc("GET /api/stats", s.stats)
	mux.HandleFunc("GET /api/wrapped/{year}", s.wrappedYear)
	mux.HandleFunc("GET /api/export", s.export)
	mux.HandleFunc("POST /api/import", s.importCSV)
	s.optionRoutes(mux)
	s.reminderRoutes(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "no such endpoint")
	})
	mux.Handle("/", s.static())
	return s.securityHeaders(s.requireAccess(s.sameOriginWrites(mux)))
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; "+
			"connect-src 'self'; manifest-src 'self'; worker-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

// requireAccess rejects requests without a valid Cloudflare Access token, so
// the app is not open to anyone who reaches the container without going
// through Cloudflare. /healthz stays open for the container health check.
func (s *Server) requireAccess(next http.Handler) http.Handler {
	if s.Access == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		if _, err := s.Access.Validate(r.Context(), access.TokenFromRequest(r)); err != nil {
			slog.Warn("rejected request without valid Access token", "path", r.URL.Path, "err", err)
			http.Error(w, "Forbidden: this app is only reachable through Cloudflare Access.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameOriginWrites rejects cross-origin writes. API writes must also carry
// X-Requested-With, a custom header a cross-site form cannot send.
func (s *Server) sameOriginWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			writeError(w, http.StatusForbidden, "cross-origin write refused")
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || u.Host != r.Host {
				writeError(w, http.StatusForbidden, "cross-origin write refused")
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("X-Requested-With") == "" {
			writeError(w, http.StatusForbidden, "missing X-Requested-With header")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	if err := s.Store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": s.Version})
}

// reauth exists so the app can send the browser through Cloudflare's login
// with a full navigation; once signed in, Cloudflare lets this request through
// and we return to the app.
func (s *Server) reauth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *Server) tz(r *http.Request) string {
	if tz := r.URL.Query().Get("tz"); tz != "" {
		if _, err := time.LoadLocation(tz); err == nil {
			return tz
		}
	}
	return s.Cfg.DefaultTimezone
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	opts, err := s.Store.AllOptions(ctx)
	if err != nil {
		serverError(w, err)
		return
	}
	recent, err := s.Store.RecentEntries(ctx, 300)
	if err != nil {
		serverError(w, err)
		return
	}
	today, _, _ := store.LocalTime(s.now(), s.tz(r))
	counts, err := s.Store.HeadlineCounts(ctx, today)
	if err != nil {
		serverError(w, err)
		return
	}
	places, err := s.Store.Places(ctx, 100)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"places":         places,
		"version":        s.Version,
		"today":          today,
		"tracking_start": s.Cfg.TrackingStart,
		"options":        opts,
		"recent":         recent,
		"counts":         counts,
	})
}

func (s *Server) listEntries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.Filter{From: q.Get("from"), To: q.Get("to"), Place: q.Get("place"), Query: q.Get("q"), Before: q.Get("before")}
	for _, d := range []string{f.From, f.To} {
		if d == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			writeError(w, http.StatusBadRequest, "from and to must be YYYY-MM-DD")
			return
		}
	}
	ints := map[string]*int64{"vessel_id": &f.VesselID, "variety_id": &f.VarietyID, "location_id": &f.LocationID}
	for name, dst := range ints {
		if v := q.Get(name); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n <= 0 {
				writeError(w, http.StatusBadRequest, name+" must be a positive number")
				return
			}
			*dst = n
		}
	}
	if v := q.Get("refill"); v != "" {
		b := v == "1" || v == "true"
		f.Refill = &b
	}
	if v := q.Get("min_rating"); v != "" {
		f.MinRating, _ = strconv.Atoi(v)
	}
	if v := q.Get("limit"); v != "" {
		f.Limit, _ = strconv.Atoi(v)
	}
	entries, next, err := s.Store.FilterEntries(r.Context(), f)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "next": next})
}

// stats returns the year's dashboard numbers, computed from raw entries.
// yearInput loads what stats and Wrapped need for the ?year= (default: this year).
func (s *Server) yearInput(w http.ResponseWriter, r *http.Request, yearStr string) (stats.Input, bool) {
	today, _, _ := store.LocalTime(s.now(), s.tz(r))
	if yearStr == "" {
		yearStr = today[:4]
	}
	year, err := strconv.Atoi(yearStr)
	if err != nil || year < 2000 || year > 2200 {
		writeError(w, http.StatusBadRequest, "year must be like 2027")
		return stats.Input{}, false
	}
	ctx := r.Context()
	entries, err := s.Store.EntriesBetween(ctx, fmt.Sprintf("%04d-01-01", year), fmt.Sprintf("%04d-12-31", year))
	if err != nil {
		serverError(w, err)
		return stats.Input{}, false
	}
	opts, err := s.Store.AllOptions(ctx)
	if err != nil {
		serverError(w, err)
		return stats.Input{}, false
	}
	return stats.Input{Year: year, Entries: entries, Options: opts, Today: today, TrackingStart: s.Cfg.TrackingStart}, true
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	in, ok := s.yearInput(w, r, r.URL.Query().Get("year"))
	if !ok {
		return
	}
	years, err := s.Store.Years(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stats": stats.Compute(in), "years": years})
}

// wrappedYear serves the story. ?sample=full|sparse|single|empty builds it from
// generated data instead, in memory only: nothing is read from or written to
// the entries table, and the year is treated as finished.
func (s *Server) wrappedYear(w http.ResponseWriter, r *http.Request) {
	if kind := r.URL.Query().Get("sample"); kind != "" {
		if !fake.ValidSample(kind) {
			writeError(w, http.StatusBadRequest, "sample must be full, sparse, single or empty")
			return
		}
		year, err := strconv.Atoi(r.PathValue("year"))
		if err != nil || year < 2000 || year > 2200 {
			writeError(w, http.StatusBadRequest, "year must be like 2027")
			return
		}
		in := stats.Input{Year: year, Entries: fake.Entries(year, s.Cfg.DefaultTimezone, kind), Options: fake.Options(),
			Today: fmt.Sprintf("%04d-01-01", year+1), TrackingStart: fmt.Sprintf("%04d-01-01", year)}
		out := wrapped.Build(in, stats.Compute(in))
		out.Sample = kind
		writeJSON(w, http.StatusOK, out)
		return
	}
	in, ok := s.yearInput(w, r, r.PathValue("year"))
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, wrapped.Build(in, stats.Compute(in)))
}

func (s *Server) putEntry(w http.ResponseWriter, r *http.Request) {
	var in store.EntryInput
	if !readJSON(w, r, &in) {
		return
	}
	e, created, err := s.Store.PutEntry(r.Context(), r.PathValue("id"), in)
	if err != nil {
		storeError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, e)
}

func (s *Server) deleteEntry(w http.ResponseWriter, r *http.Request) {
	rev, err := strconv.ParseInt(r.URL.Query().Get("rev"), 10, 64)
	if err != nil || rev < 0 {
		writeError(w, http.StatusBadRequest, "rev query parameter is required")
		return
	}
	if err := s.Store.DeleteEntry(r.Context(), r.PathValue("id"), rev); err != nil {
		storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) static() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		b, err := fs.ReadFile(s.Static, name)
		if err != nil {
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
			// App routes fall back to the shell.
			name = "index.html"
			if b, err = fs.ReadFile(s.Static, name); err != nil {
				http.Error(w, "web app not built", http.StatusNotFound)
				return
			}
		}
		h := w.Header()
		switch {
		case strings.HasPrefix(name, "assets/"):
			h.Set("Cache-Control", "public, max-age=31536000, immutable") // content-hashed names
		case name == "index.html" || name == "sw.js" || name == "manifest.webmanifest":
			h.Set("Cache-Control", "no-cache")
		default:
			h.Set("Cache-Control", "public, max-age=86400")
		}
		ct := mime.TypeByExtension(path.Ext(name))
		if path.Ext(name) == ".webmanifest" {
			ct = "application/manifest+json"
		}
		if ct != "" {
			h.Set("Content-Type", ct)
		}
		if name == "sw.js" {
			h.Set("Service-Worker-Allowed", "/")
		}
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			w.Write(b)
		}
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func storeError(w http.ResponseWriter, err error) {
	var ve *store.ValidationError
	if errors.As(err, &ve) {
		writeError(w, http.StatusUnprocessableEntity, ve.Msg)
		return
	}
	serverError(w, err)
}

func serverError(w http.ResponseWriter, err error) {
	slog.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}
