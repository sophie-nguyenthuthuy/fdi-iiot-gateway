# Integration tests

End-to-end tests that bring up the docker-compose dev stack, run the OPC-UA
simulator, and assert that data lands in TimescaleDB and is queryable via the
API.

```bash
make dev-up
go test -tags=integration ./test/integration/...
```

These are excluded from default `go test` runs (`//go:build integration`)
because they need a live stack and take ~45 s.

## What's covered

- `edge_to_db_test.go` — start the gateway, write a known sample to the sim,
  assert the row appears in `telemetry.samples` within 5 s.
- `api_tenant_isolation_test.go` — issue two JWTs for different tenants and
  assert each sees only its own gateways.
- `fleet_provisioning_test.go` — `POST /v1/gateways`, parse the returned
  cert, use it to connect to EMQX, publish a heartbeat, observe the row in
  Postgres.
- `ota_rollback_test.go` — TODO: simulate a bad OTA, confirm the
  bootloader rolls back to the previous version.
