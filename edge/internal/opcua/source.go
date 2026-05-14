// Package opcua implements an OPC-UA polling source.
//
// We use polling rather than subscriptions for two reasons:
//  1. Many low-end PLCs (Siemens S7-1200, Mitsubishi FX) handle polling more
//     reliably than the Subscribe service.
//  2. Polling makes the worst-case load predictable, which matters on cellular
//     uplinks where we need to plan bandwidth.
//
// A future revision adds subscriptions behind a per-source feature flag.
package opcua

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/gopcua/opcua"
	"github.com/gopcua/opcua/ua"
	"github.com/rs/zerolog"

	"github.com/fdi-iiot/edge/internal/buffer"
	"github.com/fdi-iiot/edge/internal/config"
)

// Source is an OPC-UA polling source. One Source per configured PLC.
type Source struct {
	cfg    config.Source
	log    zerolog.Logger
	client *opcua.Client

	lastValues map[string]float64 // for deadband
	lastMu     sync.Mutex
}

// New constructs an OPC-UA source. Call Connect before Run.
func New(cfg config.Source, log zerolog.Logger) *Source {
	return &Source{
		cfg:        cfg,
		log:        log.With().Str("source", cfg.Name).Str("kind", "opcua").Logger(),
		lastValues: make(map[string]float64, len(cfg.Nodes)),
	}
}

// Connect establishes the OPC-UA session.
func (s *Source) Connect(ctx context.Context) error {
	opts := []opcua.Option{
		opcua.SecurityPolicy(s.cfg.SecurityPolicy),
		opcua.SecurityModeString(s.cfg.SecurityMode),
		opcua.RequestTimeout(10 * time.Second),
	}
	if s.cfg.Username != "" {
		opts = append(opts, opcua.AuthUsername(s.cfg.Username, s.cfg.Password))
	} else {
		opts = append(opts, opcua.AuthAnonymous())
	}

	c, err := opcua.NewClient(s.cfg.Endpoint, opts...)
	if err != nil {
		return fmt.Errorf("opcua: new client: %w", err)
	}
	if err := c.Connect(ctx); err != nil {
		return fmt.Errorf("opcua: connect %s: %w", s.cfg.Endpoint, err)
	}
	s.client = c
	s.log.Info().Str("endpoint", s.cfg.Endpoint).Int("nodes", len(s.cfg.Nodes)).Msg("opcua connected")
	return nil
}

// Close terminates the session.
func (s *Source) Close(ctx context.Context) error {
	if s.client == nil {
		return nil
	}
	return s.client.Close(ctx)
}

// Run polls the configured nodes at cfg.PollInterval and emits filtered samples
// on out until ctx is cancelled.
func (s *Source) Run(ctx context.Context, out chan<- buffer.Sample) error {
	if s.client == nil {
		return errors.New("opcua: not connected")
	}
	ticker := time.NewTicker(s.cfg.PollInterval)
	defer ticker.Stop()

	nodeIDs := make([]*ua.NodeID, 0, len(s.cfg.Nodes))
	for _, n := range s.cfg.Nodes {
		id, err := ua.ParseNodeID(n.ID)
		if err != nil {
			s.log.Warn().Err(err).Str("node", n.ID).Msg("skip bad node id")
			continue
		}
		nodeIDs = append(nodeIDs, id)
	}
	if len(nodeIDs) == 0 {
		return errors.New("opcua: no valid nodes")
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := s.poll(ctx, nodeIDs, out); err != nil {
				s.log.Warn().Err(err).Msg("poll failed")
				// signal-back via metric is done by the manager
			}
		}
	}
}

func (s *Source) poll(ctx context.Context, ids []*ua.NodeID, out chan<- buffer.Sample) error {
	req := &ua.ReadRequest{
		MaxAge:             0,
		NodesToRead:        make([]*ua.ReadValueID, 0, len(ids)),
		TimestampsToReturn: ua.TimestampsToReturnBoth,
	}
	for _, id := range ids {
		req.NodesToRead = append(req.NodesToRead, &ua.ReadValueID{NodeID: id, AttributeID: ua.AttributeIDValue})
	}
	resp, err := s.client.Read(ctx, req)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}
	if resp == nil || len(resp.Results) != len(s.cfg.Nodes) {
		return fmt.Errorf("opcua: unexpected response shape")
	}

	now := time.Now()
	for i, r := range resp.Results {
		nc := s.cfg.Nodes[i]
		if r.Status != ua.StatusOK {
			s.log.Trace().Str("node", nc.ID).Uint32("status", uint32(r.Status)).Msg("bad status")
			continue
		}
		val := r.Value.Value()
		if !s.passesDeadband(nc.Alias, val, nc.Deadband) {
			continue
		}
		ts := now
		if !r.SourceTimestamp.IsZero() {
			ts = r.SourceTimestamp
		}
		select {
		case out <- buffer.Sample{
			Source:    s.cfg.Name,
			Tag:       nc.Alias,
			Value:     val,
			Timestamp: ts,
			Quality:   uint32(r.Status),
		}:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (s *Source) passesDeadband(tag string, v interface{}, db float64) bool {
	if db <= 0 {
		return true
	}
	f, ok := asFloat(v)
	if !ok {
		return true // non-numeric, always pass
	}
	s.lastMu.Lock()
	defer s.lastMu.Unlock()
	prev, seen := s.lastValues[tag]
	if !seen || math.Abs(f-prev) >= db {
		s.lastValues[tag] = f
		return true
	}
	return false
}

func asFloat(v interface{}) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	default:
		return 0, false
	}
}
