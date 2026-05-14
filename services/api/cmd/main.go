// Command api serves the customer/admin REST API.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/fdi-iiot/services/api/internal/auth"
	"github.com/fdi-iiot/services/api/internal/handlers"
	"github.com/fdi-iiot/services/api/internal/middleware"
	"github.com/fdi-iiot/services/api/internal/store"
	"github.com/fdi-iiot/services/common/pkg/logger"
)

var version = "dev"

func main() {
	log := logger.New("api")

	addr := envOr("HTTP_ADDR", ":8081")
	metaDSN := mustEnv("METADATA_URL")
	telDSN := mustEnv("TIMESCALE_URL")
	oidcIssuer := mustEnv("OIDC_ISSUER")
	oidcAud := mustEnv("OIDC_AUDIENCE")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	st, err := store.Open(ctx, metaDSN, telDSN)
	if err != nil {
		log.Fatal().Err(err).Msg("open store")
	}
	defer st.Close()

	verifier, err := auth.NewVerifier(ctx, oidcIssuer, oidcAud)
	if err != nil {
		log.Fatal().Err(err).Msg("oidc init")
	}

	api := &handlers.API{Store: st, Log: log}

	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)
	r.Use(chimw.Timeout(20 * time.Second))
	r.Use(middleware.Observability(log))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{envOr("CORS_ALLOW_ORIGIN", "*")},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	// Public
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	r.Get("/v1/version", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"service":"api","version":%q}`, version)
	})

	// Protected
	r.Group(func(r chi.Router) {
		r.Use(verifier.Middleware(false))
		r.Use(auth.RequireRole("viewer"))
		api.Mount(r)
	})

	// Metrics server on a separate port (do not expose externally)
	mMux := http.NewServeMux()
	mMux.Handle("/metrics", promhttp.Handler())
	mSrv := &http.Server{Addr: envOr("METRICS_ADDR", ":9100"), Handler: mMux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := mSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error().Err(err).Msg("metrics server")
		}
	}()

	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info().Str("addr", addr).Msg("api listening")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal().Err(err).Msg("listen")
		}
	}()

	<-ctx.Done()
	log.Info().Msg("shutting down")
	shCtx, cancelSh := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelSh()
	_ = srv.Shutdown(shCtx)
	_ = mSrv.Shutdown(shCtx)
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
