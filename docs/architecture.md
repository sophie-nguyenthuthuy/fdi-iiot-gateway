# Architecture

This document is for engineers joining the platform team. It assumes you've
read the top-level README.

## Bird's-eye view

```
                ┌───────────────────── factory LAN ─────────────────────┐
                │                                                       │
                │  PLCs ──OPC-UA/Modbus──> Edge Gateway (Go binary)     │
                │                              │                        │
                │                              │ MQTT 5.0 + mTLS (8883) │
                └──────────────────────────────┼────────────────────────┘
                                               ▼
                              ┌────────────────────────────────┐
                              │  EMQX cluster (3+ nodes)       │
                              │  - per-tenant ACL              │
                              │  - cert-based auth             │
                              └───────────────┬────────────────┘
                                              │
                       ┌──────────────────────┼────────────────────────┐
                       ▼                      ▼                        ▼
              ┌──────────────────┐  ┌──────────────────┐    ┌──────────────────┐
              │   Ingestion      │  │  Fleet (heartbt) │    │  Command publisher│
              │   (consumes      │  │  consumes NBIRTH │    │  (NOC tools)      │
              │    DDATA)        │  │  + health topic  │    │                   │
              └────────┬─────────┘  └────────┬─────────┘    └──────────────────┘
                       │ COPY                │ updates
                       ▼                     ▼
              ┌──────────────────┐   ┌──────────────────┐
              │  TimescaleDB     │   │  Postgres        │
              │  hypertables     │   │  (metadata)      │
              │  + cont. aggs    │   │  - tenants       │
              │  + compression   │   │  - gateways      │
              │  + retention     │   │  - users / audit │
              └────────┬─────────┘   └────────┬─────────┘
                       │                      │
                       └──────────┬───────────┘
                                  ▼
                        ┌──────────────────┐
                        │  API (Go)        │
                        │  - JWT auth      │
                        │  - tenant-scoped │
                        └────────┬─────────┘
                                 ▼
                        ┌──────────────────┐
                        │  Web (Next.js)   │
                        │  - Vietnamese UI │
                        └──────────────────┘
```

## Why these choices

**Sparkplug B over plain MQTT** — every customer is going to ask "can we
also ingest into Ignition?" The answer is yes, for free, because we already
speak Sparkplug. Same payload, same topic structure.

**OPC-UA polling not subscriptions** — many cheap PLCs have buggy
subscription stacks. Polling is boring and works.

**TimescaleDB not InfluxDB** — we already have Postgres for metadata; one
fewer database to operate, and continuous aggregates + RLS are excellent
for multi-tenancy.

**Go for everything backend** — single language for the team. Distroless
images. Easy ARM64 cross-compile for the edge.

**Per-gateway client certs not username/password** — passwords leak through
support chats; certs do not. We sign with a private CA at provisioning
time and the broker enforces topic ACLs based on the cert CN.

## Tenant isolation

Three independent layers, each sufficient on its own:

1. **MQTT topic ACL.** Cert CN `gw-acme-bn-line01` may only publish to
   `spBv1.0/acme/+/+/+`. Enforced by EMQX before the message hits any of
   our code. See [deploy/compose/emqx/etc/acl.conf](../deploy/compose/emqx/etc/acl.conf).
2. **API handler.** Every handler reads the tenant from the JWT, never
   from request params. Queries always include `WHERE tenant_id = $1`
   even if a path parameter could have provided it; the WHERE clause is
   considered defense-in-depth, not the primary control.
3. **Database secure view.** For tools that connect directly to the
   database (Grafana, BI), the `telemetry.samples_secure` view filters
   on `current_setting('app.tenant_id', true)`. The customer-facing
   `fdi_app` role is granted access only to the secure views, not the
   raw hypertable.

> **Note:** We do not use PostgreSQL RLS on the hypertable itself.
> TimescaleDB 2.14 rejects RLS on hypertables that have continuous
> aggregates or compression enabled (and we use both). The secure-view
> pattern provides equivalent isolation for direct-DB access while
> keeping continuous aggregates and compression. See the migration file
> for the full comment.

## Failure modes we expect

| Failure                          | Detection                | Behavior                                                  |
|----------------------------------|--------------------------|-----------------------------------------------------------|
| Factory link down                | gateway readyz fails     | Gateway buffers locally (BoltDB), retries broker          |
| PLC reboot                       | source-up=0 metric       | Gateway reconnects, samples resume                        |
| Broker rolling restart           | client reconnect         | Persistent session + QoS 1 ⇒ no message loss              |
| Ingestion service crash          | k8s restart              | EMQX retains unacked messages until next consumer comes up |
| TimescaleDB failover             | pool reconnect           | Ingestion buffers in-memory + back-pressures consumer     |
| Bad OTA released                 | health degrades fleet-wide | Manual `fleet ota rollback <channel> <prev-version>`   |
| Lost gateway hardware            | offline > 24h            | NOC pages the customer; reissue cert on replacement       |

## Capacity (per region)

Target: 5 000 gateways × 200 tags × 1 Hz sustained = **1 M samples/s**.

- EMQX: 5 nodes × m6i.xlarge handles this with headroom (Sparkplug
  payloads are small).
- Ingestion: 5 pods × 1 vCPU keeps p99 flush < 200ms.
- TimescaleDB: 3-node Citus or a single 16-vCPU node with compression on.
- Network egress in `ap-southeast-1` is the practical ceiling — about
  3-4 Gbps under sustained load.

## On-call

- Grafana dashboard `IIoT — Fleet Overview` (UID `fdi-fleet-001`).
- Alert routing: PagerDuty service `fdi-iiot-platform`.
- Runbooks: [docs/runbooks/](runbooks/).
