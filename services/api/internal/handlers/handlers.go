// Package handlers contains the HTTP handlers for the customer/admin API.
package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"github.com/fdi-iiot/services/api/internal/auth"
	"github.com/fdi-iiot/services/api/internal/store"
	"github.com/fdi-iiot/services/common/pkg/tenancy"
)

// API holds dependencies for the HTTP handlers.
type API struct {
	Store *store.Store
	Log   zerolog.Logger
}

// Mount attaches all routes to r.
func (a *API) Mount(r chi.Router) {
	r.Get("/healthz", a.healthz)
	r.Get("/v1/version", a.version)

	// Authenticated routes are mounted by the caller behind auth.Middleware.
	r.Route("/v1", func(r chi.Router) {
		r.Get("/gateways", a.listGateways)
		r.Get("/gateways/{gateway_id}/tags/{source}/{tag}/latest", a.latest)
		r.Get("/gateways/{gateway_id}/tags/{source}/{tag}/series", a.series)
	})
}

func (a *API) healthz(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("ok"))
}

func (a *API) version(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"service": "api", "version": "dev"})
}

func (a *API) listGateways(w http.ResponseWriter, r *http.Request) {
	t, err := tenancy.FromContext(r.Context())
	if err != nil {
		http.Error(w, "no tenant", http.StatusForbidden)
		return
	}
	gws, err := a.Store.ListGateways(r.Context(), t)
	if err != nil {
		a.Log.Error().Err(err).Msg("list gateways")
		http.Error(w, "internal", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, gws)
}

func (a *API) latest(w http.ResponseWriter, r *http.Request) {
	t, err := tenancy.FromContext(r.Context())
	if err != nil {
		http.Error(w, "no tenant", http.StatusForbidden)
		return
	}
	gw := chi.URLParam(r, "gateway_id")
	source := chi.URLParam(r, "source")
	tag := chi.URLParam(r, "tag")
	if gw == "" || source == "" || tag == "" {
		http.Error(w, "missing params", http.StatusBadRequest)
		return
	}
	ts, v, err := a.Store.LatestValue(r.Context(), t, gw, source, tag)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ts": ts, "value": v})
}

func (a *API) series(w http.ResponseWriter, r *http.Request) {
	t, err := tenancy.FromContext(r.Context())
	if err != nil {
		http.Error(w, "no tenant", http.StatusForbidden)
		return
	}
	gw := chi.URLParam(r, "gateway_id")
	source := chi.URLParam(r, "source")
	tag := chi.URLParam(r, "tag")

	q := r.URL.Query()
	bucket := q.Get("bucket")
	if bucket == "" {
		bucket = "1 minute"
	}
	from, err := parseTimeOrDefault(q.Get("from"), time.Now().Add(-1*time.Hour))
	if err != nil {
		http.Error(w, "bad from: "+err.Error(), http.StatusBadRequest)
		return
	}
	to, err := parseTimeOrDefault(q.Get("to"), time.Now())
	if err != nil {
		http.Error(w, "bad to: "+err.Error(), http.StatusBadRequest)
		return
	}
	if to.Sub(from) > 31*24*time.Hour {
		http.Error(w, "range too large (max 31 days)", http.StatusBadRequest)
		return
	}

	out, err := a.Store.SeriesAggregate(r.Context(), t, gw, source, tag, from, to, bucket)
	if err != nil {
		a.Log.Error().Err(err).Msg("series query")
		http.Error(w, "internal", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, out)

	// Sanity check: if the principal lacks the basic role, this code path
	// should be unreachable thanks to the middleware. Logged here as defense
	// in depth.
	if p, ok := auth.FromContext(r.Context()); ok && !p.HasRole("viewer") {
		a.Log.Warn().Str("sub", p.Subject).Msg("missing viewer role reached handler")
	}
}

// --- helpers --------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func parseTimeOrDefault(s string, def time.Time) (time.Time, error) {
	if s == "" {
		return def, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.Time{}, errors.New("expected RFC3339")
}
