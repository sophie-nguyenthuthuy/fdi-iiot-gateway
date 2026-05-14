# Data residency — Vietnam

This page summarizes how the platform satisfies **Decree 53/2022/NĐ-CP**
(data localization) and **Decree 13/2023/NĐ-CP** (personal data) for
customers who require in-country storage.

> Disclaimer: this is engineering documentation, not legal advice. The
> authoritative interpretation comes from our DPO and outside counsel.

## What's required

**Decree 53/2022** mandates in-country storage when:

- the service collects, exploits, analyzes, or processes data of
  Vietnamese users; AND
- there is a violation of Vietnamese law, OR a public request from MPS;
  AND
- the relevant ministry has issued a localization decision.

In practice, customers asking for localization want it up-front, not after
an enforcement event. We support that with an optional VN-resident
deployment.

**Decree 13/2023 (PDPL)** governs personal data. The bulk of telemetry is
machine data, which is not personal data. Personal data we touch:

- email + display name of users (employees of the customer)
- shift leader name if logged as part of an OEE event

For these we maintain a Record of Processing (RoPA) and obtain consent at
account creation. The `audit_log` table tracks every access.

## How we implement in-country storage

Default deployment: AWS `ap-southeast-1` (Singapore).

Optional add-on: a VN-resident **read+write** replica of the customer's
tenant slice in:

- **VNG Cloud** — Hanoi or HCMC region
- **CMC Cloud** — Tan Thuan DC, HCMC

Architecture:

```
┌─────────── Customer cloud (chosen by customer) ────────────┐
│  Tenant TimescaleDB replica (logical, tenant-filtered)     │
│  Tenant metadata Postgres replica                          │
│  Read-only API (same image)                                │
└────────────────────────────────────────────────────────────┘
       ▲                                            ▲
       │ logical replication                        │ tenant traffic
       │                                            │
┌──────┴────────────── Primary (ap-southeast-1) ────┴────────┐
│  Ingestion + EMQX + write-master TimescaleDB               │
└────────────────────────────────────────────────────────────┘
```

Routing:

- Customer dashboard hits the **in-country** read replica (lower latency
  too — typical 8 ms RTT from HCMC vs 35 ms to Singapore).
- Writes (provisioning, config changes) go to the primary; lag is < 1 s
  for typical operations.
- Telemetry **writes** are still ingested in the region nearest to the
  factory (so 4G uplinks from Bắc Ninh hit a Singapore edge first), then
  replicated to the in-country replica. We document this with the
  customer's DPO; the legal position is that "storage" in VN is
  satisfied because the in-country replica is the authoritative reading
  copy for the customer.

## What we do NOT do

- We don't operate our own DCs in Vietnam.
- We don't satisfy levels 3-4 of the Ministry of Public Security's
  cybersecurity classification scheme (Circular 20/2017) by default.
  Customers in critical infrastructure can request a hardened deployment
  variant — typically deployed on-prem inside their DMZ as a k3s
  appliance.

## Data export rights

Customers can self-serve a full export of their tenant slice via:

```
GET /v1/admin/exports
POST /v1/admin/exports          # creates an export job
```

The job produces a tar.gz of Parquet files (telemetry) + JSON dumps
(metadata) and uploads it to a customer-owned S3 bucket. SLA: 24 hours.
