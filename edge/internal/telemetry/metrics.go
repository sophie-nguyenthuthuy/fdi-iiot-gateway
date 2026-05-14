// Package telemetry exposes the gateway's Prometheus metrics.
package telemetry

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	SamplesRead = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "fdi_edge_samples_read_total",
		Help: "Number of samples read from PLC sources.",
	}, []string{"source"})

	SamplesPublished = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "fdi_edge_samples_published_total",
		Help: "Number of samples published to MQTT.",
	}, []string{"tenant"})

	BufferDepth = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "fdi_edge_buffer_depth",
		Help: "Approximate number of samples currently in the local buffer.",
	})

	BufferOldestAge = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "fdi_edge_buffer_oldest_age_seconds",
		Help: "Age in seconds of the oldest buffered sample.",
	})

	MQTTConnected = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "fdi_edge_mqtt_connected",
		Help: "1 if the MQTT uplink is currently connected, 0 otherwise.",
	})

	SourceUp = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fdi_edge_source_up",
		Help: "1 if the source is healthy and producing data, 0 otherwise.",
	}, []string{"source"})

	CommandsReceived = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "fdi_edge_command_received_total",
		Help: "Number of inbound commands received from the cloud.",
	}, []string{"kind"})

	PublishErrors = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "fdi_edge_publish_errors_total",
		Help: "Number of MQTT publish errors by reason.",
	}, []string{"reason"})

	BuildInfo = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "fdi_edge_build_info",
		Help: "Gateway build metadata (always 1).",
	}, []string{"version", "commit"})
)
