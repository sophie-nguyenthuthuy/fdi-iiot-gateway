# FDI Factory IIoT Gateway-as-a-Service

> Managed edge-to-cloud telemetry for FDI manufacturers in Vietnamese industrial parks.
> Plug an industrial PC into the factory LAN, point it at the PLCs, and the platform
> handles the rest — no in-house IT team required.

[![CI](https://img.shields.io/badge/ci-github_actions-blue)](.github/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache_2.0-green)](LICENSE)
[![Edge runtime](https://img.shields.io/badge/edge-Go_1.22-blue)](edge/go.mod)

## Who this is for

Tier-2 and tier-3 suppliers in the Samsung / Foxconn supply chain who are being
pushed to digitize but don't have the resources to stand up an OT/IT team:

- **KCN Bắc Ninh** — electronics assembly, PCB, mechanical parts
- **KCN VSIP Bình Dương** — automotive, plastics injection, precision machining
- **KCN Hải Phòng (DEEP C, Tràng Duệ)** — display, battery, components

Typical site: one factory, 20–200 PLCs (Siemens S7, Mitsubishi MELSEC, Omron, Keyence),
two production shifts, no dedicated IT staff, customer audits asking for OEE numbers.

## What this is

A turnkey IIoT platform delivered as a managed service:

1. **Edge gateway** (this repo, `edge/`) — a small Go binary that runs on a fanless
   industrial PC (Advantech, Moxa, IEI). Reads PLCs over **OPC-UA** and **Modbus
   TCP/RTU**, buffers locally during network outages, and ships data to the cloud
   over **MQTT 5.0 with mTLS** using **Sparkplug B** topic structure.
2. **Cloud backend** (`services/`) — multi-tenant ingestion → TimescaleDB pipeline,
   REST API, fleet management, OTA gateway updates.
3. **Customer dashboard** (`web/`) — Next.js app for the factory manager: live
   telemetry, OEE, alerts, downtime reasons. Vietnamese UI by default.
4. **Operator console** (`web/app/(admin)`) — for our NOC team: fleet health,
   gateway provisioning, billing, customer support.

## Repo layout

```
edge/                     Go edge gateway (cross-compiles to arm64 + amd64)
services/
  ingestion/              MQTT → TimescaleDB ingest pipeline (Go)
  api/                    Customer/admin REST API (Go, chi)
  fleet/                  Gateway provisioning + OTA (Go)
  common/                 Shared Go packages (logger, tracing, tenancy)
web/                      Next.js 14 dashboard (TypeScript)
deploy/
  compose/                docker-compose for local dev + small single-VM customers
  helm/                   Helm chart for production K8s deploys
  k8s/                    Raw Kustomize manifests
  terraform/              AWS/Azure/on-prem provisioning
migrations/
  timescale/              Time-series schema (hypertables, continuous aggregates)
  postgres/               Metadata schema (tenants, sites, gateways, tags, users)
proto/                    Protobuf definitions (Sparkplug B + internal gRPC)
docs/                     Architecture, security, ops, customer onboarding
test/                     Integration + e2e tests
examples/                 OPC-UA simulator, sample tenant config
```

## Quick start (local development)

Prereqs: Docker 24+, Docker Compose v2, Go 1.22+, Node 20+, `make`.

```bash
# Bring up the full stack (TimescaleDB, EMQX, Keycloak, services, web, OPC-UA sim)
make dev-up

# Tail the gateway logs as it reads simulated PLC data and publishes to MQTT
make dev-logs SERVICE=edge-gateway

# Open the dashboard
open http://localhost:3000          # customer dashboard
open http://localhost:18083         # EMQX dashboard (admin/public)
open http://localhost:8080          # Keycloak (admin/admin)
open http://localhost:3001          # Grafana ops dashboard (admin/admin)

make dev-down
```

The dev stack ships a Prosys-style OPC-UA simulator (`examples/opcua-simulator`)
so you can validate the full edge→cloud path without real PLCs.

## Production deployment

Two supported topologies:

### Multi-tenant SaaS (our hosted offering)

```bash
helm install fdi-iiot deploy/helm/fdi-iiot-gateway \
  --namespace fdi-iiot \
  --values deploy/helm/fdi-iiot-gateway/values.production.yaml
```

Hosted in `ap-southeast-1` (AWS Singapore) with optional in-country replica in
**VNG Cloud** or **CMC Cloud** to satisfy Decree 53/2022 data residency for
sensitive customers. See [docs/security.md](docs/security.md) and
[docs/data-residency-vn.md](docs/data-residency-vn.md).

### Single-tenant on-prem

For customers under NDAs that forbid public cloud (common for Samsung tier-1s),
the same Helm chart deploys to k3s on a 3-node cluster inside the factory DMZ.
See [docs/runbooks/onprem-install.md](docs/runbooks/onprem-install.md).

## Edge gateway

The gateway is a single statically-linked Go binary (~25 MB) that runs as a
systemd unit on Debian 12 or as a container on `balenaOS` / Yocto. It does five
things:

1. **Read** — periodic polling or OPC-UA subscriptions against a configured set
   of nodes / Modbus registers.
2. **Buffer** — write every sample to a local BoltDB store-and-forward queue
   (configurable retention: hours of buffer at 10k tags/s).
3. **Publish** — drain the queue to MQTT with QoS 1 + persistent session.
   Sparkplug B encoding keeps payloads compact and self-describing.
4. **Report** — emit gateway health (uplink status, queue depth, CPU, mem,
   PLC reachability) on a dedicated topic every 30 s.
5. **Obey** — listen on a command topic for OTA updates, config reloads,
   and remote diagnostics initiated by our NOC.

See [edge/README.md](edge/README.md) for the full design.

## Security model

- **mTLS everywhere** — every gateway has a unique X.509 client cert provisioned
  during onboarding. EMQX rejects connections without a valid cert.
- **Per-tenant ACLs** — gateways can only publish under `spBv1.0/<tenant>/...`
  and the broker enforces this at the topic level.
- **No inbound ports** on the factory side — all comms are gateway-initiated
  outbound over 8883/tcp, friendly to factory firewalls.
- **Signed OTA updates** — gateway only installs binaries signed by the release
  key whose public counterpart is baked into the image.
- **Audit log** — every config change, OTA, and remote command is logged to an
  append-only stream for the customer to review.

Full threat model and controls in [docs/security.md](docs/security.md).

## Compliance notes (Vietnam)

- **Decree 13/2023 (personal data)** — telemetry data is industrial/machine
  data, not personal data, so PDPL obligations are minimal. Operator and
  shift-leader identities (if collected) are treated as personal data and
  stored separately with DPO sign-off.
- **Decree 53/2022 (data localization)** — customers can opt for in-country
  storage. See [docs/data-residency-vn.md](docs/data-residency-vn.md).
- **Circular 20/2017 (cybersecurity for critical IS)** — not in scope by
  default but the platform can be deployed in a configuration that satisfies
  level-3 controls.

## Pricing model

Sold as a per-gateway monthly subscription with tiered tag/sample volumes.
Includes:

- Onboarding visit (one engineer, 1–2 days on-site)
- 24×7 NOC monitoring of the gateway uplink
- Quarterly OTA firmware updates
- Customer dashboard access for up to 10 users
- 90 days of hot retention, 2 years of cold retention

See [docs/pricing.md](docs/pricing.md).

## Contributing

This is a commercial product, not an open-source community project. External
contributions are accepted under a CLA — see [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Apache 2.0 — see [LICENSE](LICENSE).
