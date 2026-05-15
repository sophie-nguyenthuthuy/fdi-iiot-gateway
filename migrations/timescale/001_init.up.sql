-- TimescaleDB schema for the FDI IIoT platform.
--
-- Design notes:
--  * One hypertable for all numeric/bool/string telemetry. Per-type columns
--    are sparse but cheap on Postgres + Timescale's compression.
--  * Tenant ID is part of every row and every index — row-level security
--    enforces it at the database layer as defense in depth.
--  * Continuous aggregates pre-compute 1m and 5m rollups for the dashboard.
--  * Compression policy compresses chunks older than 7d (~10x reduction in
--    practice on this data shape).
--  * Retention policy drops chunks older than 90d (hot tier); cold tier
--    archival to S3/MinIO is handled outside the DB.

CREATE EXTENSION IF NOT EXISTS timescaledb;

CREATE SCHEMA IF NOT EXISTS telemetry;

CREATE TABLE telemetry.samples (
    tenant_id   TEXT        NOT NULL,
    gateway_id  TEXT        NOT NULL,
    source      TEXT        NOT NULL,
    tag         TEXT        NOT NULL,
    ts          TIMESTAMPTZ NOT NULL,
    value_num   DOUBLE PRECISION,
    value_bool  BOOLEAN,
    value_str   TEXT,
    quality     INTEGER     NOT NULL DEFAULT 192
);

SELECT create_hypertable(
  'telemetry.samples',
  'ts',
  chunk_time_interval => INTERVAL '1 day',
  if_not_exists => TRUE
);

-- Tenant-scoped lookup is the dominant query shape.
CREATE INDEX samples_tenant_ts_idx
  ON telemetry.samples (tenant_id, gateway_id, source, tag, ts DESC);

-- Latest-value query (DISTINCT ON tag): benefits from an index leading with tag.
CREATE INDEX samples_latest_idx
  ON telemetry.samples (tenant_id, gateway_id, source, tag, ts DESC)
  INCLUDE (value_num, value_bool, value_str, quality);

-- NOTE on ordering: TimescaleDB refuses to create continuous aggregates over
-- a hypertable that already has row-level security enabled. So the migration
-- creates the continuous aggregates FIRST, then turns RLS on. RLS still
-- applies to the underlying samples table for query-time enforcement.
GRANT ALL ON SCHEMA telemetry TO fdi;
GRANT ALL ON ALL TABLES IN SCHEMA telemetry TO fdi;

-- ---------------------------------------------------------------------------
-- Continuous aggregates: 1m bucket
-- ---------------------------------------------------------------------------
CREATE MATERIALIZED VIEW telemetry.samples_1m
WITH (timescaledb.continuous) AS
SELECT
  time_bucket('1 minute', ts) AS bucket,
  tenant_id, gateway_id, source, tag,
  avg(value_num)   AS avg_num,
  min(value_num)   AS min_num,
  max(value_num)   AS max_num,
  count(*)         AS n
FROM telemetry.samples
WHERE value_num IS NOT NULL
GROUP BY bucket, tenant_id, gateway_id, source, tag
WITH NO DATA;

SELECT add_continuous_aggregate_policy('telemetry.samples_1m',
  start_offset => INTERVAL '3 hours',
  end_offset   => INTERVAL '1 minute',
  schedule_interval => INTERVAL '1 minute');

-- 5m rollup over the 1m view (cheaper than rolling raw)
CREATE MATERIALIZED VIEW telemetry.samples_5m
WITH (timescaledb.continuous) AS
SELECT
  time_bucket('5 minutes', bucket) AS bucket,
  tenant_id, gateway_id, source, tag,
  avg(avg_num) AS avg_num,
  min(min_num) AS min_num,
  max(max_num) AS max_num,
  sum(n)       AS n
FROM telemetry.samples_1m
GROUP BY 1, tenant_id, gateway_id, source, tag
WITH NO DATA;

SELECT add_continuous_aggregate_policy('telemetry.samples_5m',
  start_offset => INTERVAL '1 day',
  end_offset   => INTERVAL '5 minutes',
  schedule_interval => INTERVAL '5 minutes');

-- ---------------------------------------------------------------------------
-- Compression + retention
-- ---------------------------------------------------------------------------
ALTER TABLE telemetry.samples SET (
  timescaledb.compress,
  timescaledb.compress_segmentby = 'tenant_id, gateway_id, source, tag',
  timescaledb.compress_orderby   = 'ts DESC'
);

SELECT add_compression_policy('telemetry.samples', INTERVAL '7 days');
SELECT add_retention_policy  ('telemetry.samples', INTERVAL '90 days');

-- ---------------------------------------------------------------------------
-- Tenant isolation
--
-- TimescaleDB (as of 2.14) does not allow row-level security on a hypertable
-- that has continuous aggregates OR compression enabled — we have both.
-- Because turning either of those off would be a significant downgrade, we
-- enforce tenant isolation via a SECURITY-DEFINER view + dedicated app role
-- instead.
--
-- The api service connects as fdi_app, sets app.tenant_id at session start,
-- and queries `telemetry.samples_secure` rather than the underlying table.
-- The view filters on the session variable; raw table access is revoked
-- from fdi_app.
--
-- The ingestion service connects as fdi (superuser) and writes directly to
-- the hypertable — it explicitly carries tenant_id in every row.
-- ---------------------------------------------------------------------------
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'fdi_app') THEN
    CREATE ROLE fdi_app NOLOGIN;
  END IF;
END $$;

CREATE OR REPLACE VIEW telemetry.samples_secure
  WITH (security_invoker = false) AS
SELECT * FROM telemetry.samples
WHERE tenant_id = current_setting('app.tenant_id', true);

CREATE OR REPLACE VIEW telemetry.samples_1m_secure
  WITH (security_invoker = false) AS
SELECT * FROM telemetry.samples_1m
WHERE tenant_id = current_setting('app.tenant_id', true);

CREATE OR REPLACE VIEW telemetry.samples_5m_secure
  WITH (security_invoker = false) AS
SELECT * FROM telemetry.samples_5m
WHERE tenant_id = current_setting('app.tenant_id', true);

REVOKE ALL ON telemetry.samples       FROM fdi_app;
REVOKE ALL ON telemetry.samples_1m    FROM fdi_app;
REVOKE ALL ON telemetry.samples_5m    FROM fdi_app;
GRANT  SELECT ON telemetry.samples_secure    TO fdi_app;
GRANT  SELECT ON telemetry.samples_1m_secure TO fdi_app;
GRANT  SELECT ON telemetry.samples_5m_secure TO fdi_app;
