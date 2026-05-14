# FDI Edge Gateway

The edge gateway is the on-prem half of the platform. It runs in the customer's
factory on a small industrial PC (typical spec: 4-core ARM/x86, 4 GB RAM, 32 GB
eMMC) and is the only thing we ship that lives outside our cloud.

## Design goals

1. **Survive bad networks.** Mobile/4G uplinks in industrial parks are flaky.
   The gateway must lose nothing during a multi-hour outage and catch up
   quickly when the link returns.
2. **Survive bad PLCs.** A misconfigured PLC must not crash the gateway, leak
   memory, or block other sources. Each source runs in its own goroutine pool
   with a circuit breaker.
3. **Be remotely operable.** Once it leaves our office, we may never physically
   touch the device again. Every behavior is reachable through MQTT commands:
   config reload, log level change, OTA update, diagnostic capture.
4. **Be small.** Single static binary (~25 MB), no runtime dependencies, ARM64
   + AMD64 builds, runs under systemd or Docker.

## Architecture

```
┌──────────────────────────────────────────────────────────────────┐
│  PLCs / sensors (OPC-UA, Modbus TCP, Modbus RTU)                │
└──────────────────────────────────────────────────────────────────┘
                          │ (poll / subscribe)
                          ▼
   ┌────────────────────────────────────────────────────────────┐
   │  sources/  — one goroutine pool per PLC, deadband filter   │
   └────────────────────────────────────────────────────────────┘
                          │ samples chan
                          ▼
   ┌────────────────────────────────────────────────────────────┐
   │  buffer/   — durable BoltDB queue (store-and-forward)      │
   │             writes are fsync'd before the source ACKs      │
   └────────────────────────────────────────────────────────────┘
                          │ drain chan
                          ▼
   ┌────────────────────────────────────────────────────────────┐
   │  sparkplug/ — encode batches into Sparkplug B payloads     │
   └────────────────────────────────────────────────────────────┘
                          │
                          ▼
   ┌────────────────────────────────────────────────────────────┐
   │  mqttx/    — MQTT 5 publisher, mTLS, persistent session    │
   └────────────────────────────────────────────────────────────┘
                          │   ▲
                          │   │ NCMD (config / OTA / diag)
                          ▼   │
                       ┌─────────┐
                       │  cloud  │
                       └─────────┘

   manager/   — supervises everything, exposes Prometheus /metrics
   health/    — periodic heartbeat to fdi/health/<tenant>/<gw>
   telemetry/ — local OpenTelemetry exporter (host metrics + tracing)
```

## Configuration

A single YAML file, by convention `/etc/fdi/gateway.yaml`. See
[../deploy/compose/edge-config/gateway.dev.yaml](../deploy/compose/edge-config/gateway.dev.yaml)
for an annotated example.

Three levels of config override (later wins):

1. File at `$FDI_CONFIG` (default `/etc/fdi/gateway.yaml`)
2. Env vars matching `FDI_<SECTION>_<KEY>` (e.g. `FDI_LOGGING_LEVEL=debug`)
3. Runtime overrides from cloud commands (subset of safe keys only)

## Build

```bash
make edge-build         # host platform
make edge-cross         # linux/amd64 + linux/arm64
```

## Run

```bash
./bin/fdi-edge --config /etc/fdi/gateway.yaml
```

Flags:

| Flag           | Default                  | Description                          |
| -------------- | ------------------------ | ------------------------------------ |
| `--config`     | `/etc/fdi/gateway.yaml`  | Path to config file                  |
| `--log-level`  | `info`                   | trace, debug, info, warn, error      |
| `--metrics`    | `:9100`                  | Prometheus metrics listen address    |
| `--health`     | `:9090`                  | Liveness/readiness listen address    |
| `--version`    |                          | Print version and exit               |

## Health endpoints

- `GET /healthz` — always 200 once the process starts (liveness)
- `GET /readyz`  — 200 when **at least one** source is producing data AND the
  MQTT uplink is connected (readiness)
- `GET /metrics` — Prometheus scrape target

## Observability

Metrics exposed (selected):

- `fdi_edge_samples_read_total{source,tag}`
- `fdi_edge_samples_published_total{tenant}`
- `fdi_edge_buffer_depth`
- `fdi_edge_buffer_oldest_age_seconds`
- `fdi_edge_mqtt_connected`
- `fdi_edge_source_up{source}` (1 if healthy, 0 if circuit-broken)
- `fdi_edge_command_received_total{kind}`

## Testing

```bash
make edge-test                              # unit tests
make edge-test ARGS="-run TestOPCUA"        # one suite
go test -tags=integration ./internal/...    # against the OPC-UA simulator
```
