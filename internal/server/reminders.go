package server

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/DanWillman/diet-coke-wrapped/internal/reminders"
	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

func (s *Server) reminderRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/reminders", s.listReminders)
	mux.HandleFunc("POST /api/reminders", s.saveReminder)
	mux.HandleFunc("PUT /api/reminders/{id}", s.saveReminder)
	mux.HandleFunc("DELETE /api/reminders/{id}", s.deleteReminder)
	mux.HandleFunc("POST /api/push/subscribe", s.pushSubscribe)
	mux.HandleFunc("POST /api/push/unsubscribe", s.pushUnsubscribe)
	mux.HandleFunc("POST /api/push/test", s.pushTest)
}

// listReminders returns the reminders, the devices that get them, and the
// server's public key for subscribing a new device.
func (s *Server) listReminders(w http.ResponseWriter, r *http.Request) {
	rs, err := s.Store.Reminders(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	devices, err := s.Store.PushSubscriptions(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reminders": rs, "devices": devices, "public_key": s.Notifier.Keys.Public})
}

func (s *Server) saveReminder(w http.ResponseWriter, r *http.Request) {
	var in store.Reminder
	if !readJSON(w, r, &in) {
		return
	}
	in.ID = 0
	if idStr := r.PathValue("id"); idStr != "" {
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "bad id")
			return
		}
		in.ID = id
	}
	out, err := s.Store.SaveReminder(r.Context(), in)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such reminder")
		return
	}
	if err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteReminder(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad id")
		return
	}
	if err := s.Store.DeleteReminder(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such reminder")
		return
	} else if err != nil {
		serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type subscribeBody struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256DH string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Label string `json:"label"`
}

func (s *Server) pushSubscribe(w http.ResponseWriter, r *http.Request) {
	var in subscribeBody
	if !readJSON(w, r, &in) {
		return
	}
	err := s.Store.SavePushSubscription(r.Context(), store.PushSubscription{Endpoint: in.Endpoint, P256DH: in.Keys.P256DH, Auth: in.Keys.Auth, Label: in.Label})
	if err != nil {
		storeError(w, err)
		return
	}
	if err := s.Notifier.RememberOrigin(r.Context(), r.Host); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) pushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Store.DeletePushSubscription(r.Context(), in.Endpoint); err != nil {
		serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// pushTest sends a test notification to one device (by endpoint) or all.
func (s *Server) pushTest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	res, err := s.Notifier.SendAll(r.Context(), reminders.TestMessage(), in.Endpoint)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
