// Package health exposes liveness, readiness, and metrics HTTP endpoints.
package health

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Server bundles the /healthz, /readyz, /metrics endpoints.
type Server struct {
	addr        string
	metricsAddr string
	ready       atomic.Bool
	startedAt   time.Time
}

// New returns a Server. The health server runs on `health` and metrics on `metrics`.
func New(healthAddr, metricsAddr string) *Server {
	return &Server{addr: healthAddr, metricsAddr: metricsAddr, startedAt: time.Now()}
}

// SetReady toggles the readiness signal. Wire this from the manager when the
// first source produces data AND MQTT is connected.
func (s *Server) SetReady(v bool) { s.ready.Store(v) }

// Run blocks until ctx is cancelled.
func (s *Server) Run(ctx context.Context) error {
	healthMux := http.NewServeMux()
	healthMux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	healthMux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !s.ready.Load() {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready"))
	})

	metricsMux := http.NewServeMux()
	metricsMux.Handle("/metrics", promhttp.Handler())

	hSrv := &http.Server{Addr: s.addr, Handler: healthMux, ReadHeaderTimeout: 5 * time.Second}
	mSrv := &http.Server{Addr: s.metricsAddr, Handler: metricsMux, ReadHeaderTimeout: 5 * time.Second}

	errCh := make(chan error, 2)
	go func() { errCh <- hSrv.ListenAndServe() }()
	go func() { errCh <- mSrv.ListenAndServe() }()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hSrv.Shutdown(shutdownCtx)
		_ = mSrv.Shutdown(shutdownCtx)
		return ctx.Err()
	case err := <-errCh:
		return err
	}
}
