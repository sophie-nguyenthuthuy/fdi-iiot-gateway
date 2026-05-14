// Package registry persists gateway metadata in Postgres.
package registry

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Gateway struct {
	ID          string
	TenantID    string
	Site        string
	Line        string
	Status      string
	Version     string
	LastSeen    *time.Time
	CertSerial  string
	BufferDepth int
}

type Registry struct{ pool *pgxpool.Pool }

func New(p *pgxpool.Pool) *Registry { return &Registry{pool: p} }

// Register inserts or updates a gateway record. Returns (created bool).
func (r *Registry) Register(ctx context.Context, g Gateway) (bool, error) {
	res, err := r.pool.Exec(ctx, `
		INSERT INTO gateways (id, tenant_id, site, line, status, version, cert_serial)
		VALUES ($1, $2, $3, $4, 'provisioned', $5, $6)
		ON CONFLICT (id) DO UPDATE SET
		  tenant_id    = EXCLUDED.tenant_id,
		  site         = EXCLUDED.site,
		  line         = EXCLUDED.line,
		  cert_serial  = EXCLUDED.cert_serial,
		  updated_at   = now()`,
		g.ID, g.TenantID, g.Site, g.Line, g.Version, g.CertSerial,
	)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() == 1, nil
}

// Heartbeat updates the last_seen + buffer depth from a health payload.
func (r *Registry) Heartbeat(ctx context.Context, id string, depth int) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE gateways
		SET last_seen = now(),
		    buffer_depth = $2,
		    status = CASE WHEN $2 > 50000 THEN 'degraded' ELSE 'online' END
		WHERE id = $1`,
		id, depth)
	return err
}

// MarkOffline runs periodically; flips gateways that haven't checked in.
func (r *Registry) MarkOffline(ctx context.Context, threshold time.Duration) (int64, error) {
	res, err := r.pool.Exec(ctx, `
		UPDATE gateways
		SET status = 'offline'
		WHERE status != 'offline'
		  AND (last_seen IS NULL OR last_seen < now() - $1::interval)`,
		threshold.String(),
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}

// Get returns a single gateway.
func (r *Registry) Get(ctx context.Context, id string) (*Gateway, error) {
	var g Gateway
	err := r.pool.QueryRow(ctx, `
		SELECT id, tenant_id, site, line, status, version, last_seen, cert_serial, buffer_depth
		FROM gateways WHERE id = $1`, id).
		Scan(&g.ID, &g.TenantID, &g.Site, &g.Line, &g.Status, &g.Version, &g.LastSeen, &g.CertSerial, &g.BufferDepth)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &g, err
}

// ErrNotFound is returned by Get when there is no matching row.
var ErrNotFound = errors.New("registry: gateway not found")
