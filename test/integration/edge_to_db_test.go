//go:build integration

package integration

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestEdgeToDB asserts that data produced by the dev OPC-UA simulator
// flows through the gateway, EMQX, ingestion service and lands in the
// TimescaleDB samples table within a reasonable deadline.
//
// Run prereqs: `make dev-up` (the simulator is publishing, the gateway is
// configured against it, and the ingestion service is consuming).
func TestEdgeToDB(t *testing.T) {
	dsn := os.Getenv("TIMESCALE_URL")
	if dsn == "" {
		dsn = "postgres://fdi:fdi@localhost:5433/telemetry?sslmode=disable"
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Wait up to 30 s for at least one row from gw-acme-bn-line01 within the
	// last minute.
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		var n int
		err := db.QueryRowContext(ctx, `
			SELECT count(*) FROM telemetry.samples
			WHERE gateway_id = 'gw-acme-bn-line01'
			  AND ts > now() - interval '1 minute'`).Scan(&n)
		if err == nil && n > 0 {
			t.Logf("found %d recent samples", n)
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("no samples appeared in TimescaleDB within 30s")
}
