// Package modbus implements Modbus TCP/RTU polling sources.
//
// Many older PLCs, VFDs, energy meters, and weighing controllers only speak
// Modbus. We support both TCP and RTU (over USB serial) — the gateway is
// often deployed with a USB-RS485 adapter for legacy panels.
package modbus

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"

	mb "github.com/goburrow/modbus"
	"github.com/rs/zerolog"

	"github.com/fdi-iiot/edge/internal/buffer"
	"github.com/fdi-iiot/edge/internal/config"
)

// Source polls a Modbus device over TCP or RTU.
type Source struct {
	cfg     config.Source
	log     zerolog.Logger
	handler ClosableHandler
	client  mb.Client
}

// ClosableHandler is the union of goburrow handler types we use.
type ClosableHandler interface {
	Connect() error
	Close() error
}

// New constructs a Modbus source. Connect must be called before Run.
func New(cfg config.Source, log zerolog.Logger) (*Source, error) {
	s := &Source{
		cfg: cfg,
		log: log.With().Str("source", cfg.Name).Str("kind", cfg.Kind).Logger(),
	}
	switch cfg.Kind {
	case "modbus-tcp":
		h := mb.NewTCPClientHandler(cfg.Endpoint)
		h.Timeout = 5 * time.Second
		h.SlaveId = 1
		s.handler = h
		s.client = mb.NewClient(h)
	case "modbus-rtu":
		h := mb.NewRTUClientHandler(cfg.Endpoint)
		h.BaudRate = 9600
		h.DataBits = 8
		h.Parity = "N"
		h.StopBits = 1
		h.Timeout = 5 * time.Second
		s.handler = h
		s.client = mb.NewClient(h)
	default:
		return nil, fmt.Errorf("unsupported modbus kind %q", cfg.Kind)
	}
	return s, nil
}

// Connect opens the underlying transport.
func (s *Source) Connect(_ context.Context) error {
	if err := s.handler.Connect(); err != nil {
		return fmt.Errorf("modbus connect %s: %w", s.cfg.Endpoint, err)
	}
	s.log.Info().Str("endpoint", s.cfg.Endpoint).Int("registers", len(s.cfg.Registers)).Msg("modbus connected")
	return nil
}

// Close shuts the transport down.
func (s *Source) Close(_ context.Context) error {
	return s.handler.Close()
}

// Run polls the configured registers at cfg.PollInterval.
func (s *Source) Run(ctx context.Context, out chan<- buffer.Sample) error {
	if s.client == nil {
		return errors.New("modbus: not connected")
	}
	t := time.NewTicker(s.cfg.PollInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			if err := s.poll(ctx, out); err != nil {
				s.log.Warn().Err(err).Msg("modbus poll failed")
			}
		}
	}
}

func (s *Source) poll(ctx context.Context, out chan<- buffer.Sample) error {
	now := time.Now()
	for _, r := range s.cfg.Registers {
		raw, err := s.client.ReadHoldingRegisters(r.Address, r.Quantity)
		if err != nil {
			s.log.Trace().Err(err).Uint16("addr", r.Address).Msg("read failed")
			continue
		}
		val, ok := decode(raw, r.Type)
		if !ok {
			continue
		}
		select {
		case out <- buffer.Sample{
			Source:    s.cfg.Name,
			Tag:       r.Alias,
			Value:     val,
			Timestamp: now,
			Quality:   192, // OPC GOOD
		}:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// decode interprets the raw register bytes per the configured type. We use
// big-endian by convention; if a customer ships a device with byte-swapped
// floats, a per-register `swap` option will be added.
func decode(raw []byte, kind string) (interface{}, bool) {
	switch kind {
	case "uint16":
		if len(raw) < 2 {
			return nil, false
		}
		return binary.BigEndian.Uint16(raw[:2]), true
	case "int16":
		if len(raw) < 2 {
			return nil, false
		}
		return int16(binary.BigEndian.Uint16(raw[:2])), true
	case "uint32":
		if len(raw) < 4 {
			return nil, false
		}
		return binary.BigEndian.Uint32(raw[:4]), true
	case "float32":
		if len(raw) < 4 {
			return nil, false
		}
		bits := binary.BigEndian.Uint32(raw[:4])
		return math.Float32frombits(bits), true
	case "bool":
		if len(raw) < 1 {
			return nil, false
		}
		return raw[0] != 0, true
	default:
		return nil, false
	}
}
