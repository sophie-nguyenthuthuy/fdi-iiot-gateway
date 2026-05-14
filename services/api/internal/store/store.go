// Package store contains DB queries for the API service.
//
// We split the connections by purpose:
//   - metadata: Postgres for tenants/sites/gateways/users (transactional)
//   - telemetry: TimescaleDB for the read-side of sample data (analytical)
package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fdi-iiot/services/common/pkg/tenancy"
)

type Store struct {
	Meta      *pgxpool.Pool
	Telemetry *pgxpool.Pool
}

func Open(ctx context.Context, metaDSN, telemetryDSN string) (*Store, error) {
	meta, err := pgxpool.New(ctx, metaDSN)
	if err != nil {
		return nil, fmt.Errorf("metadata pool: %w", err)
	}
	tel, err := pgxpool.New(ctx, telemetryDSN)
	if err != nil {
		meta.Close()
		return nil, fmt.Errorf("telemetry pool: %w", err)
	}
	return &Store{Meta: meta, Telemetry: tel}, nil
}

func (s *Store) Close() {
	s.Meta.Close()
	s.Telemetry.Close()
}

// --- Gateway listing ------------------------------------------------------

type Gateway struct {
	ID         string    `json:"id"`
	Tenant     string    `json:"tenant_id"`
	Site       string    `json:"site"`
	Line       string    `json:"line"`
	Status     string    `json:"status"`
	LastSeen   time.Time `json:"last_seen"`
	Version    string    `json:"version"`
	BufferDepth int      `json:"buffer_depth"`
}

func (s *Store) ListGateways(ctx context.Context, t tenancy.TenantID) ([]Gateway, error) {
	rows, err := s.Meta.Query(ctx, `
		SELECT g.id, g.tenant_id, g.site, g.line, g.status, g.last_seen, g.version, g.buffer_depth
		FROM gateways g
		WHERE g.tenant_id = $1
		ORDER BY g.last_seen DESC NULLS LAST`,
		string(t))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Gateway{}
	for rows.Next() {
		var g Gateway
		if err := rows.Scan(&g.ID, &g.Tenant, &g.Site, &g.Line, &g.Status, &g.LastSeen, &g.Version, &g.BufferDepth); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// --- Telemetry queries ----------------------------------------------------

type TimeBucket struct {
	Bucket time.Time `json:"t"`
	Avg    float64   `json:"avg"`
	Min    float64   `json:"min"`
	Max    float64   `json:"max"`
	Count  int64     `json:"n"`
}

// SeriesAggregate returns time-bucketed aggregates for one tag.
// bucket is a Postgres interval string (eg. "1 minute", "5 minutes").
func (s *Store) SeriesAggregate(ctx context.Context, t tenancy.TenantID, gw, source, tag string, from, to time.Time, bucket string) ([]TimeBucket, error) {
	rows, err := s.Telemetry.Query(ctx, `
		SELECT
		  time_bucket($1::interval, ts) AS b,
		  avg(value_num)::float8 AS avg,
		  min(value_num)::float8 AS min,
		  max(value_num)::float8 AS max,
		  count(*)::int8 AS n
		FROM telemetry.samples
		WHERE tenant_id = $2
		  AND gateway_id = $3
		  AND source    = $4
		  AND tag       = $5
		  AND ts >= $6 AND ts < $7
		  AND value_num IS NOT NULL
		GROUP BY b
		ORDER BY b`,
		bucket, string(t), gw, source, tag, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []TimeBucket{}
	for rows.Next() {
		var b TimeBucket
		if err := rows.Scan(&b.Bucket, &b.Avg, &b.Min, &b.Max, &b.Count); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// LatestValue returns the most recent sample for a tag.
func (s *Store) LatestValue(ctx context.Context, t tenancy.TenantID, gw, source, tag string) (time.Time, *float64, error) {
	var ts time.Time
	var v *float64
	err := s.Telemetry.QueryRow(ctx, `
		SELECT ts, value_num
		FROM telemetry.samples
		WHERE tenant_id = $1 AND gateway_id = $2 AND source = $3 AND tag = $4
		ORDER BY ts DESC
		LIMIT 1`,
		string(t), gw, source, tag).Scan(&ts, &v)
	return ts, v, err
}
