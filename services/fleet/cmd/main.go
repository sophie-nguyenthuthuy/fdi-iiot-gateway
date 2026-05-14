// Command fleet provisions gateways and manages OTA updates.
//
// Endpoints (internal — not exposed to customers):
//
//	POST /v1/gateways                 Onboard a new gateway, mints client cert
//	GET  /v1/gateways/{id}            Read gateway record
//	POST /v1/gateways/{id}/heartbeat  Internal: ingestion service forwards health
//	GET  /v1/ota/{channel}/manifest   Edge gateway polls for OTA updates
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/fdi-iiot/services/common/pkg/logger"
	"github.com/fdi-iiot/services/common/pkg/tenancy"
	"github.com/fdi-iiot/services/fleet/internal/provisioner"
	"github.com/fdi-iiot/services/fleet/internal/registry"
)

var version = "dev"

func main() {
	log := logger.New("fleet")

	addr := envOr("HTTP_ADDR", ":8082")
	dsn := mustEnv("METADATA_URL")
	caCert := mustEnv("CA_CERT_PATH")
	caKey := mustEnv("CA_KEY_PATH")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatal().Err(err).Msg("pool")
	}
	defer pool.Close()

	reg := registry.New(pool)
	prov, err := provisioner.NewFromDisk(caCert, caKey)
	if err != nil {
		log.Fatal().Err(err).Msg("provisioner")
	}

	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	r.Use(chimw.RequestID)
	r.Use(chimw.Timeout(20 * time.Second))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })

	r.Post("/v1/gateways", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			TenantID  string `json:"tenant_id"`
			GatewayID string `json:"gateway_id"`
			Site      string `json:"site"`
			Line      string `json:"line"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		t, err := tenancy.Parse(req.TenantID)
		if err != nil {
			http.Error(w, "bad tenant_id", http.StatusBadRequest)
			return
		}
		cert, err := prov.Issue(t, req.GatewayID)
		if err != nil {
			log.Error().Err(err).Msg("issue cert")
			http.Error(w, "internal", http.StatusInternalServerError)
			return
		}
		if _, err := reg.Register(r.Context(), registry.Gateway{
			ID:         req.GatewayID,
			TenantID:   req.TenantID,
			Site:       req.Site,
			Line:       req.Line,
			Version:    "unprovisioned",
			CertSerial: cert.Serial,
		}); err != nil {
			log.Error().Err(err).Msg("register")
			http.Error(w, "internal", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusCreated, cert)
	})

	r.Get("/v1/gateways/{id}", func(w http.ResponseWriter, r *http.Request) {
		g, err := reg.Get(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, g)
	})

	r.Post("/v1/gateways/{id}/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		var hb struct {
			BufferDepth int `json:"buffer_depth"`
		}
		_ = json.NewDecoder(r.Body).Decode(&hb)
		if err := reg.Heartbeat(r.Context(), chi.URLParam(r, "id"), hb.BufferDepth); err != nil {
			http.Error(w, "internal", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	r.Get("/v1/ota/{channel}/manifest", func(w http.ResponseWriter, r *http.Request) {
		ch := chi.URLParam(r, "channel")
		manifest := map[string]any{
			"channel":   ch,
			"version":   envOr("OTA_LATEST_VERSION", "1.0.3"),
			"sha256":    envOr("OTA_LATEST_SHA256", "0000000000000000000000000000000000000000000000000000000000000000"),
			"url":       envOr("OTA_LATEST_URL", "https://artifacts.fdi-iiot.vn/edge/fdi-edge-linux-amd64-1.0.3"),
			"signed_by": "fdi-release-2026",
			"signature": "<detached-sig-base64>",
		}
		writeJSON(w, http.StatusOK, manifest)
	})

	mMux := http.NewServeMux()
	mMux.Handle("/metrics", promhttp.Handler())
	mSrv := &http.Server{Addr: envOr("METRICS_ADDR", ":9100"), Handler: mMux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := mSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error().Err(err).Msg("metrics")
		}
	}()

	// Mark offline gateways periodically
	go func() {
		t := time.NewTicker(60 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n, err := reg.MarkOffline(ctx, 5*time.Minute); err == nil && n > 0 {
					log.Info().Int64("n", n).Msg("marked offline")
				}
			}
		}
	}()

	srv := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Info().Str("addr", addr).Msg("fleet listening")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal().Err(err).Msg("listen")
		}
	}()

	<-ctx.Done()
	shCtx, cancelSh := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelSh()
	_ = srv.Shutdown(shCtx)
	_ = mSrv.Shutdown(shCtx)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func mustEnv(k string) string {
	v := os.Getenv(k)
	if v == "" {
		fmt.Fprintf(os.Stderr, "missing env %s\n", k)
		os.Exit(2)
	}
	return v
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
