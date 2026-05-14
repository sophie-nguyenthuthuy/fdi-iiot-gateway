// Package consumer subscribes to Sparkplug B topics on EMQX and decodes each
// payload into rows for the store package.
package consumer

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	paho "github.com/eclipse/paho.golang/paho"
	"github.com/rs/zerolog"

	"github.com/fdi-iiot/services/ingestion/internal/metrics"
	"github.com/fdi-iiot/services/ingestion/internal/store"
)

// Config drives the consumer.
type Config struct {
	Broker   string
	ClientID string
	Topic    string
	CAFile   string
	CertFile string
	KeyFile  string
}

// Consumer wires MQTT subscriptions to the store.
type Consumer struct {
	cfg   Config
	log   zerolog.Logger
	w     *store.Writer
	cli   *paho.Client
}

// New builds a Consumer.
func New(cfg Config, w *store.Writer, log zerolog.Logger) *Consumer {
	return &Consumer{cfg: cfg, log: log.With().Str("component", "consumer").Logger(), w: w}
}

// Run blocks until ctx is cancelled, reconnecting indefinitely.
func (c *Consumer) Run(ctx context.Context) error {
	backoff := time.Second
	const maxBackoff = 60 * time.Second
	for {
		err := c.runOnce(ctx)
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return ctx.Err()
		}
		c.log.Warn().Err(err).Dur("retry_in", backoff).Msg("consumer disconnected; reconnecting")
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (c *Consumer) runOnce(ctx context.Context) error {
	conn, err := c.dial(ctx)
	if err != nil {
		return err
	}
	cli := paho.NewClient(paho.ClientConfig{
		Conn:     conn,
		ClientID: c.cfg.ClientID,
		OnPublishReceived: []func(paho.PublishReceived) (bool, error){
			func(p paho.PublishReceived) (bool, error) {
				c.handle(p.Packet.Topic, p.Packet.Payload)
				return true, nil
			},
		},
	})
	c.cli = cli

	ack, err := cli.Connect(ctx, &paho.Connect{
		ClientID:   c.cfg.ClientID,
		KeepAlive:  30,
		CleanStart: false,
	})
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	if ack.ReasonCode != 0 {
		return fmt.Errorf("connect refused: %d", ack.ReasonCode)
	}
	c.log.Info().Str("broker", c.cfg.Broker).Msg("connected")

	if _, err := cli.Subscribe(ctx, &paho.Subscribe{
		Subscriptions: []paho.SubscribeOptions{{Topic: c.cfg.Topic, QoS: 1}},
	}); err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	c.log.Info().Str("topic", c.cfg.Topic).Msg("subscribed")

	<-ctx.Done()
	_ = cli.Disconnect(&paho.Disconnect{ReasonCode: 0})
	return ctx.Err()
}

// handle parses a Sparkplug B topic + payload and enqueues each metric.
func (c *Consumer) handle(topic string, payload []byte) {
	// spBv1.0/<group>/<msgType>/<edge_node>[/<device>]
	parts := strings.Split(topic, "/")
	if len(parts) < 4 || parts[0] != "spBv1.0" {
		metrics.Dropped.WithLabelValues("bad_topic").Inc()
		return
	}
	tenant := parts[1]
	msgType := parts[2]
	edgeNode := parts[3]
	device := edgeNode
	if len(parts) >= 5 {
		device = parts[4]
	}
	if msgType != "DDATA" && msgType != "NDATA" {
		// NBIRTH / NDEATH events go to the fleet service via a separate consumer
		return
	}

	var p sparkplugPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		metrics.Dropped.WithLabelValues("bad_payload").Inc()
		return
	}
	ts := time.UnixMilli(p.Timestamp)
	for _, m := range p.Metrics {
		s := store.Sample{
			Tenant:    tenant,
			Gateway:   edgeNode,
			Source:    sourceFromName(m.Name),
			Tag:       tagFromName(m.Name),
			Timestamp: ts,
			Quality:   int32(m.Quality),
		}
		if m.Timestamp > 0 {
			s.Timestamp = time.UnixMilli(m.Timestamp)
		}
		setValue(&s, m)
		if err := c.w.Enqueue(s); err != nil {
			metrics.Dropped.WithLabelValues("queue_full").Inc()
			continue
		}
		metrics.Accepted.WithLabelValues(tenant).Inc()
	}
	_ = device // reserved for per-device sub-grouping in v1.1
}

func sourceFromName(n string) string {
	if i := strings.Index(n, "/"); i > 0 {
		return n[:i]
	}
	return "default"
}
func tagFromName(n string) string {
	if i := strings.Index(n, "/"); i > 0 {
		return n[i+1:]
	}
	return n
}

func setValue(s *store.Sample, m metric) {
	switch v := m.Value.(type) {
	case float64:
		s.ValueNum = &v
	case bool:
		s.ValueBool = &v
	case string:
		s.ValueStr = &v
	case int:
		f := float64(v)
		s.ValueNum = &f
	}
}

// --- MQTT dial helpers ----------------------------------------------------

func (c *Consumer) dial(ctx context.Context) (net.Conn, error) {
	u, err := url.Parse(c.cfg.Broker)
	if err != nil {
		return nil, fmt.Errorf("parse broker: %w", err)
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	switch u.Scheme {
	case "tcp", "mqtt", "":
		return d.DialContext(ctx, "tcp", u.Host)
	case "ssl", "mqtts", "tls":
		tc, err := c.tlsConfig()
		if err != nil {
			return nil, err
		}
		return (&tls.Dialer{NetDialer: &d, Config: tc}).DialContext(ctx, "tcp", u.Host)
	default:
		return nil, fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
}

func (c *Consumer) tlsConfig() (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(c.cfg.CertFile, c.cfg.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("load cert: %w", err)
	}
	pool := x509.NewCertPool()
	if c.cfg.CAFile != "" {
		pem, err := os.ReadFile(c.cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("read ca: %w", err)
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("ca file had no certs")
		}
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      pool,
		MinVersion:   tls.VersionTLS12,
	}, nil
}

// --- Sparkplug payload shape (JSON for now; switch to protobuf later) -----

type sparkplugPayload struct {
	Timestamp int64    `json:"timestamp"`
	Seq       uint64   `json:"seq"`
	Metrics   []metric `json:"metrics"`
}

type metric struct {
	Name      string      `json:"name"`
	Timestamp int64       `json:"timestamp,omitempty"`
	Type      string      `json:"dataType"`
	Value     interface{} `json:"value"`
	Quality   uint32      `json:"quality"`
}
