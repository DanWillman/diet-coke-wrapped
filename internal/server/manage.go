package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

// optionRoutes registers create / update / remove for every option type:
// POST /api/{kind}, PUT /api/{kind}/{id}, DELETE /api/{kind}/{id}.
// DELETE archives an option that entries use, and deletes it otherwise.
func (s *Server) optionRoutes(mux *http.ServeMux) {
	type saver func(ctx context.Context, id int64, r *http.Request, w http.ResponseWriter) (any, bool)
	kinds := map[string]saver{
		"vessels": func(ctx context.Context, id int64, r *http.Request, w http.ResponseWriter) (any, bool) {
			var v store.Vessel
			if !readJSON(w, r, &v) {
				return nil, false
			}
			v.ID = id
			out, err := s.Store.SaveVessel(ctx, v)
			return out, s.optionErr(w, err)
		},
		"varieties": func(ctx context.Context, id int64, r *http.Request, w http.ResponseWriter) (any, bool) {
			var v store.Variety
			if !readJSON(w, r, &v) {
				return nil, false
			}
			v.ID = id
			out, err := s.Store.SaveVariety(ctx, v)
			return out, s.optionErr(w, err)
		},
		"presets": func(ctx context.Context, id int64, r *http.Request, w http.ResponseWriter) (any, bool) {
			var p store.Preset
			if !readJSON(w, r, &p) {
				return nil, false
			}
			p.ID = id
			out, err := s.Store.SavePreset(ctx, p)
			return out, s.optionErr(w, err)
		},
	}
	for _, table := range []string{"locations", "occasions"} {
		kinds[table] = func(ctx context.Context, id int64, r *http.Request, w http.ResponseWriter) (any, bool) {
			var o store.Option
			if !readJSON(w, r, &o) {
				return nil, false
			}
			o.ID = id
			out, err := s.Store.SaveOption(ctx, table, o)
			return out, s.optionErr(w, err)
		}
	}
	for kind, save := range kinds {
		mux.HandleFunc("POST /api/"+kind, func(w http.ResponseWriter, r *http.Request) {
			if out, ok := save(r.Context(), 0, r, w); ok {
				writeJSON(w, http.StatusCreated, out)
			}
		})
		mux.HandleFunc("PUT /api/"+kind+"/{id}", func(w http.ResponseWriter, r *http.Request) {
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil || id <= 0 {
				writeError(w, http.StatusBadRequest, "bad id")
				return
			}
			if out, ok := save(r.Context(), id, r, w); ok {
				writeJSON(w, http.StatusOK, out)
			}
		})
		mux.HandleFunc("DELETE /api/"+kind+"/{id}", func(w http.ResponseWriter, r *http.Request) {
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil || id <= 0 {
				writeError(w, http.StatusBadRequest, "bad id")
				return
			}
			archived, err := s.Store.RemoveOption(r.Context(), kind, id)
			if !s.optionErr(w, err) {
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"archived": archived, "deleted": !archived})
		})
	}
}

// optionErr writes an error response and returns false, or returns true if err is nil.
func (s *Server) optionErr(w http.ResponseWriter, err error) bool {
	if err == nil {
		return true
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return false
	}
	storeError(w, err)
	return false
}

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	stamp := s.now().Format("2006-01-02")
	switch r.URL.Query().Get("format") {
	case "csv", "":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="diet-coke-%s.csv"`, stamp))
		w.Header().Set("Cache-Control", "no-store")
		if err := s.Store.ExportCSV(r.Context(), w); err != nil {
			serverError(w, err)
		}
	case "json":
		out, err := s.Store.ExportJSON(r.Context())
		if err != nil {
			serverError(w, err)
			return
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="diet-coke-%s.json"`, stamp))
		writeJSON(w, http.StatusOK, out)
	default:
		writeError(w, http.StatusBadRequest, "format must be csv or json")
	}
}

// importCSV takes a CSV body. ?dry_run=1 previews without writing.
func (s *Server) importCSV(w http.ResponseWriter, r *http.Request) {
	ct := r.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "text/csv") && !strings.HasPrefix(ct, "text/plain") {
		writeError(w, http.StatusUnsupportedMediaType, "send the CSV as text/csv")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "file too large (5 MB max)")
		return
	}
	dry := r.URL.Query().Get("dry_run") == "1"
	res, err := s.Store.ImportCSV(r.Context(), strings.NewReader(string(body)), s.tz(r), dry)
	if err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
