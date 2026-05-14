package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	Accepted = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "fdi_ingestion_samples_accepted_total",
		Help: "Number of samples successfully decoded and enqueued.",
	}, []string{"tenant"})

	Dropped = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "fdi_ingestion_samples_dropped_total",
		Help: "Samples dropped before reaching the store.",
	}, []string{"reason"})

	FlushDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "fdi_ingestion_flush_seconds",
		Help:    "Time taken to copy a batch into TimescaleDB.",
		Buckets: prometheus.ExponentialBuckets(0.01, 2, 10),
	})

	BatchSize = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "fdi_ingestion_batch_rows",
		Help:    "Number of rows per flushed batch.",
		Buckets: []float64{1, 10, 100, 500, 1000, 2000, 5000},
	})
)
