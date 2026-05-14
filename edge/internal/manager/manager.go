// Package manager wires the components together and supervises their lifecycle.
//
// One Manager per gateway. It owns the buffer, the encoder, the MQTT client,
// and the source goroutines, and orchestrates the data flow:
//
//	sources -> samples chan -> buffer.Append -> drainer -> sparkplug -> mqtt
//
// The drainer runs as a single goroutine that wakes every flush_interval (or
// on backpressure) and tries to publish a batch from the buffer. On success it
// Acks the keys; on failure the batch stays buffered.
package manager

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/fdi-iiot/edge/internal/buffer"
	"github.com/fdi-iiot/edge/internal/config"
	"github.com/fdi-iiot/edge/internal/health"
	"github.com/fdi-iiot/edge/internal/modbus"
	"github.com/fdi-iiot/edge/internal/mqttx"
	"github.com/fdi-iiot/edge/internal/opcua"
	"github.com/fdi-iiot/edge/internal/sparkplug"
	"github.com/fdi-iiot/edge/internal/telemetry"
)

// Source is the polymorphic interface implemented by opcua.Source and modbus.Source.
type Source interface {
	Connect(ctx context.Context) error
	Close(ctx context.Context) error
	Run(ctx context.Context, out chan<- buffer.Sample) error
}

// Manager owns the gateway's runtime state.
type Manager struct {
	cfg     *config.Config
	log     zerolog.Logger
	buf     *buffer.Buffer
	enc     *sparkplug.Encoder
	mqtt    *mqttx.Client
	health  *health.Server
	sources []namedSource
}

type namedSource struct {
	name string
	src  Source
}

// New builds a Manager but does not start it. Call Run.
func New(cfg *config.Config, log zerolog.Logger) (*Manager, error) {
	buf, err := buffer.Open(cfg.Buffer.Path, cfg.Buffer.MaxAge)
	if err != nil {
		return nil, fmt.Errorf("open buffer: %w", err)
	}

	enc := sparkplug.New(cfg.Sparkplug.Namespace, cfg.Sparkplug.GroupID, cfg.Sparkplug.EdgeNodeID)
	deathTopic, deathBody, err := enc.NDeath()
	if err != nil {
		_ = buf.Close()
		return nil, fmt.Errorf("encode ndeath: %w", err)
	}

	mqtt := mqttx.New(cfg.MQTT, log, deathTopic, deathBody)

	srcs := make([]namedSource, 0, len(cfg.Sources))
	for _, sc := range cfg.Sources {
		s, err := buildSource(sc, log)
		if err != nil {
			_ = buf.Close()
			return nil, fmt.Errorf("build source %s: %w", sc.Name, err)
		}
		srcs = append(srcs, namedSource{name: sc.Name, src: s})
	}

	return &Manager{
		cfg:     cfg,
		log:     log,
		buf:     buf,
		enc:     enc,
		mqtt:    mqtt,
		health:  health.New(":9090", ":9100"),
		sources: srcs,
	}, nil
}

func buildSource(sc config.Source, log zerolog.Logger) (Source, error) {
	switch sc.Kind {
	case "opcua":
		return opcua.New(sc, log), nil
	case "modbus-tcp", "modbus-rtu":
		return modbus.New(sc, log)
	default:
		return nil, fmt.Errorf("unsupported source kind %q", sc.Kind)
	}
}

// Run blocks until ctx is cancelled or a fatal error occurs.
func (m *Manager) Run(ctx context.Context) error {
	defer func() { _ = m.buf.Close() }()

	// Health/metrics server (independent of MQTT availability)
	go func() {
		if err := m.health.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			m.log.Error().Err(err).Msg("health server")
		}
	}()

	// MQTT command handler — wire before connect so we don't miss messages
	// in the brief window after CONNACK.
	m.mqtt.OnCommand(m.handleCommand)

	// Initial connect; if it fails, we keep going (sources still buffer).
	if err := m.mqtt.Connect(ctx); err != nil {
		m.log.Warn().Err(err).Msg("initial mqtt connect failed; will retry in background")
		telemetry.MQTTConnected.Set(0)
	} else {
		telemetry.MQTTConnected.Set(1)
		if err := m.afterConnect(ctx); err != nil {
			m.log.Error().Err(err).Msg("post-connect setup failed")
		}
	}

	// Background reconnect loop. Re-runs afterConnect on each successful connect.
	go m.mqtt.RunReconnect(ctx, func() error {
		telemetry.MQTTConnected.Set(1)
		return m.afterConnect(ctx)
	})

	// Start the sources
	samples := make(chan buffer.Sample, 4096)
	var wg sync.WaitGroup
	for _, ns := range m.sources {
		ns := ns
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.runSource(ctx, ns, samples)
		}()
	}

	// Writer goroutine: drain the samples channel and append to buffer in batches.
	wg.Add(1)
	go func() {
		defer wg.Done()
		m.writer(ctx, samples)
	}()

	// Drainer: pull from buffer and publish.
	wg.Add(1)
	go func() {
		defer wg.Done()
		m.drainer(ctx)
	}()

	// Health reporter
	wg.Add(1)
	go func() {
		defer wg.Done()
		m.healthLoop(ctx)
	}()

	// Vacuumer
	wg.Add(1)
	go func() {
		defer wg.Done()
		m.vacuumLoop(ctx)
	}()

	<-ctx.Done()
	m.log.Info().Msg("shutting down")
	close(samples)

	// Try to drain anything still buffered before exit (best-effort, 10s budget).
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = m.drainOnce(shutCtx, 1000)

	disconnectCtx, dCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer dCancel()
	_ = m.mqtt.Disconnect(disconnectCtx)

	for _, ns := range m.sources {
		closeCtx, c := context.WithTimeout(context.Background(), 2*time.Second)
		_ = ns.src.Close(closeCtx)
		c()
	}
	wg.Wait()
	return nil
}

// afterConnect publishes NBIRTH and subscribes to the command topic. Called on
// every successful (re)connect.
func (m *Manager) afterConnect(ctx context.Context) error {
	names := make([]string, 0, len(m.sources))
	for _, ns := range m.sources {
		names = append(names, ns.name)
	}
	topic, body, err := m.enc.NBirth(m.cfg.Gateway.ID, names)
	if err != nil {
		return err
	}
	if err := m.mqtt.Publish(ctx, topic, body); err != nil {
		return fmt.Errorf("publish nbirth: %w", err)
	}
	if err := m.mqtt.Subscribe(ctx, m.enc.CmdTopic()); err != nil {
		return fmt.Errorf("subscribe ncmd: %w", err)
	}
	m.health.SetReady(true)
	return nil
}

func (m *Manager) runSource(ctx context.Context, ns namedSource, out chan<- buffer.Sample) {
	const reconnectBackoff = 10 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		if err := ns.src.Connect(ctx); err != nil {
			m.log.Warn().Err(err).Str("source", ns.name).Msg("source connect failed")
			telemetry.SourceUp.WithLabelValues(ns.name).Set(0)
			select {
			case <-ctx.Done():
				return
			case <-time.After(reconnectBackoff):
				continue
			}
		}
		telemetry.SourceUp.WithLabelValues(ns.name).Set(1)
		err := ns.src.Run(ctx, out)
		telemetry.SourceUp.WithLabelValues(ns.name).Set(0)
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return
		}
		m.log.Warn().Err(err).Str("source", ns.name).Msg("source run exited; reconnecting")
		_ = ns.src.Close(ctx)
	}
}

func (m *Manager) writer(ctx context.Context, in <-chan buffer.Sample) {
	const batchSize = 256
	batch := make([]buffer.Sample, 0, batchSize)
	flush := time.NewTicker(500 * time.Millisecond)
	defer flush.Stop()

	doFlush := func() {
		if len(batch) == 0 {
			return
		}
		if _, err := m.buf.Append(batch); err != nil {
			m.log.Error().Err(err).Msg("buffer append")
		}
		for _, s := range batch {
			telemetry.SamplesRead.WithLabelValues(s.Source).Inc()
		}
		batch = batch[:0]
	}

	for {
		select {
		case <-ctx.Done():
			doFlush()
			return
		case s, ok := <-in:
			if !ok {
				doFlush()
				return
			}
			batch = append(batch, s)
			if len(batch) >= batchSize {
				doFlush()
			}
		case <-flush.C:
			doFlush()
		}
	}
}

func (m *Manager) drainer(ctx context.Context) {
	t := time.NewTicker(m.cfg.Buffer.FlushInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := m.drainOnce(ctx, 256); err != nil {
				m.log.Trace().Err(err).Msg("drain cycle")
			}
		}
	}
}

func (m *Manager) drainOnce(ctx context.Context, batch int) error {
	if !m.mqtt.Connected() {
		return mqttx.ErrNotConnected
	}
	keys, samples, err := m.buf.Peek(batch)
	if err != nil {
		return err
	}
	if len(samples) == 0 {
		return nil
	}
	topic, body, err := m.enc.DData(m.cfg.Gateway.ID, samples)
	if err != nil {
		telemetry.PublishErrors.WithLabelValues("encode").Inc()
		return err
	}
	if err := m.mqtt.Publish(ctx, topic, body); err != nil {
		telemetry.PublishErrors.WithLabelValues("transport").Inc()
		telemetry.MQTTConnected.Set(0)
		return err
	}
	if err := m.buf.Ack(keys); err != nil {
		// Worst case: dupe publish on retry; ingestion service is idempotent
		// on (gateway, source, tag, ts).
		m.log.Error().Err(err).Msg("ack failed")
		return err
	}
	telemetry.SamplesPublished.WithLabelValues(m.cfg.Gateway.Tenant).Add(float64(len(samples)))
	return nil
}

func (m *Manager) healthLoop(ctx context.Context) {
	t := time.NewTicker(m.cfg.Health.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.reportHealth(ctx)
		}
	}
}

func (m *Manager) reportHealth(ctx context.Context) {
	d, _ := m.buf.Depth()
	age, _ := m.buf.OldestAge()
	telemetry.BufferDepth.Set(float64(d))
	telemetry.BufferOldestAge.Set(age.Seconds())

	if !m.mqtt.Connected() {
		return
	}
	body := []byte(fmt.Sprintf(
		`{"ts":%d,"buffer_depth":%d,"oldest_age_s":%.1f,"mqtt":true}`,
		time.Now().UnixMilli(), d, age.Seconds(),
	))
	topic := fmt.Sprintf("fdi/health/%s/%s", m.cfg.Gateway.Tenant, m.cfg.Gateway.ID)
	if err := m.mqtt.Publish(ctx, topic, body); err != nil {
		m.log.Trace().Err(err).Msg("health publish failed")
	}
}

func (m *Manager) vacuumLoop(ctx context.Context) {
	t := time.NewTicker(1 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := m.buf.Vacuum(); err == nil && n > 0 {
				m.log.Warn().Int("dropped", n).Msg("buffer vacuum dropped stale samples")
			}
		}
	}
}

// handleCommand processes inbound NCMD payloads. Whitelisted commands only —
// arbitrary code paths must not be reachable from the cloud.
func (m *Manager) handleCommand(topic string, payload []byte) {
	telemetry.CommandsReceived.WithLabelValues("ncmd").Inc()
	m.log.Info().Str("topic", topic).Int("len", len(payload)).Msg("command received")
	// TODO(v1.1): dispatch to a command registry: rebirth, set log level,
	//             reload config, trigger OTA. Payloads are signed; verify
	//             signature with cfg.Commands.SigningPubkey before applying.
}
