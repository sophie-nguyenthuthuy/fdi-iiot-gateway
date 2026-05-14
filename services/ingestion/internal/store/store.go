// Package store batches incoming samples and inserts them into TimescaleDB.
//
// Performance characteristics under realistic load:
//
//   - Batch size: 1000 rows
//   - Flush interval: 1s (whichever comes first)
//   - Each batch is a single COPY FROM with a binary protocol writer
//
// At 10 gateways × 200 tags × 5 Hz that's 10k samples/s, served by one
// connection on a 4 vCPU TimescaleDB instance.
package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
)

// Sample is the canonical wire-shape used between the consumer and the writer.
type Sample struct {
	Tenant    string
	Gateway   string
	Source    string
	Tag       string
	Timestamp time.Time
	ValueNum  *float64
	ValueBool *bool
	ValueStr  *string
	Quality   int32
}

// Writer batches Samples and flushes them to TimescaleDB.
type Writer struct {
	pool *pgxpool.Pool
	log  zerolog.Logger

	mu    sync.Mutex
	batch []Sample

	batchSize int
	flushIvl  time.Duration
	in        chan Sample
	wg        sync.WaitGroup
}

// New constructs a Writer; call Run to start the flusher goroutine.
func New(ctx context.Context, dsn string, log zerolog.Logger) (*Writer, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}
	cfg.MaxConns = 8
	cfg.MinConns = 2
	cfg.MaxConnIdleTime = 5 * time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &Writer{
		pool:      pool,
		log:       log.With().Str("component", "store").Logger(),
		batchSize: 1000,
		flushIvl:  time.Second,
		in:        make(chan Sample, 8192),
	}, nil
}

// Close drains the in-flight batch and shuts the pool down.
func (w *Writer) Close(ctx context.Context) error {
	close(w.in)
	w.wg.Wait()
	w.pool.Close()
	return nil
}

// Enqueue adds a sample to the in-memory queue. Returns ErrQueueFull when
// the writer is overwhelmed (callers should drop or apply backpressure).
func (w *Writer) Enqueue(s Sample) error {
	select {
	case w.in <- s:
		return nil
	default:
		return ErrQueueFull
	}
}

// Run drives the flush loop. Blocks until Close is called.
func (w *Writer) Run(ctx context.Context) {
	w.wg.Add(1)
	defer w.wg.Done()
	t := time.NewTicker(w.flushIvl)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			w.flushLocked(context.Background())
			return
		case s, ok := <-w.in:
			if !ok {
				w.flushLocked(context.Background())
				return
			}
			w.mu.Lock()
			w.batch = append(w.batch, s)
			full := len(w.batch) >= w.batchSize
			w.mu.Unlock()
			if full {
				w.flush(ctx)
			}
		case <-t.C:
			w.flush(ctx)
		}
	}
}

func (w *Writer) flush(ctx context.Context) {
	w.mu.Lock()
	if len(w.batch) == 0 {
		w.mu.Unlock()
		return
	}
	batch := w.batch
	w.batch = nil
	w.mu.Unlock()

	if err := w.copyIn(ctx, batch); err != nil {
		w.log.Error().Err(err).Int("rows", len(batch)).Msg("flush failed")
		// Put the batch back at the head — we'd rather grow memory than lose data.
		w.mu.Lock()
		w.batch = append(batch, w.batch...)
		w.mu.Unlock()
	}
}

func (w *Writer) flushLocked(ctx context.Context) {
	w.flush(ctx)
}

func (w *Writer) copyIn(ctx context.Context, rows []Sample) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	src := pgx.CopyFromSlice(len(rows), func(i int) ([]any, error) {
		r := rows[i]
		return []any{
			r.Tenant, r.Gateway, r.Source, r.Tag,
			r.Timestamp, r.ValueNum, r.ValueBool, r.ValueStr, r.Quality,
		}, nil
	})

	n, err := w.pool.CopyFrom(ctx,
		pgx.Identifier{"telemetry", "samples"},
		[]string{"tenant_id", "gateway_id", "source", "tag", "ts", "value_num", "value_bool", "value_str", "quality"},
		src,
	)
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	w.log.Debug().Int64("rows", n).Msg("flushed")
	return nil
}

// Errors.
var ErrQueueFull = errors.New("ingestion: queue full")
