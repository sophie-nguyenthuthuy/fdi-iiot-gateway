// Command ingestion is the MQTT → TimescaleDB pipeline.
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

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/fdi-iiot/services/common/pkg/logger"
	"github.com/fdi-iiot/services/ingestion/internal/consumer"
	"github.com/fdi-iiot/services/ingestion/internal/store"
)

var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

func main() {
	log := logger.New("ingestion")
	log.Info().Str("version", version).Str("commit", commit).Msg("starting")

	dsn := mustEnv("TIMESCALE_URL")
	broker := mustEnv("MQTT_BROKER")
	topic := envOr("MQTT_TOPIC", "spBv1.0/+/DDATA/#")
	clientID := envOr("MQTT_CLIENT_ID", fmt.Sprintf("ingestion-%d", time.Now().Unix()))

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	w, err := store.New(ctx, dsn, log)
	if err != nil {
		log.Fatal().Err(err).Msg("store init")
	}
	go w.Run(ctx)

	c := consumer.New(consumer.Config{
		Broker:   broker,
		ClientID: clientID,
		Topic:    topic,
		CAFile:   os.Getenv("MQTT_CA_FILE"),
		CertFile: os.Getenv("MQTT_CERT_FILE"),
		KeyFile:  os.Getenv("MQTT_KEY_FILE"),
	}, w, log)

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	srv := &http.Server{Addr: envOr("METRICS_ADDR", ":9100"), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error().Err(err).Msg("metrics server")
		}
	}()

	if err := c.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Error().Err(err).Msg("consumer exited")
	}
	shutCtx, cancelSh := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelSh()
	_ = srv.Shutdown(shutCtx)
	_ = w.Close(shutCtx)
	log.Info().Msg("stopped")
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
