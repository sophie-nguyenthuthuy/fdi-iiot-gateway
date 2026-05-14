// Package middleware contains cross-cutting HTTP middleware.
package middleware

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/rs/zerolog"
)

var (
	requestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "fdi_api_requests_total",
		Help: "Number of HTTP requests handled, by route and status.",
	}, []string{"method", "route", "status"})

	requestSeconds = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "fdi_api_request_seconds",
		Help:    "Request duration in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "route"})
)

// Observability emits structured access logs and Prometheus metrics.
func Observability(log zerolog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rw := &recorder{ResponseWriter: w, status: 200}
			next.ServeHTTP(rw, r)
			dur := time.Since(start)
			route := r.URL.Path // chi route templates would be better; ok for now
			requestsTotal.WithLabelValues(r.Method, route, http.StatusText(rw.status)).Inc()
			requestSeconds.WithLabelValues(r.Method, route).Observe(dur.Seconds())
			log.Info().
				Str("method", r.Method).
				Str("path", r.URL.Path).
				Int("status", rw.status).
				Dur("dur", dur).
				Str("remote", r.RemoteAddr).
				Msg("http")
		})
	}
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(s int) {
	r.status = s
	r.ResponseWriter.WriteHeader(s)
}
