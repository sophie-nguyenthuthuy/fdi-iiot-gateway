DROP VIEW IF EXISTS telemetry.samples_5m_secure;
DROP VIEW IF EXISTS telemetry.samples_1m_secure;
DROP VIEW IF EXISTS telemetry.samples_secure;
DROP MATERIALIZED VIEW IF EXISTS telemetry.samples_5m;
DROP MATERIALIZED VIEW IF EXISTS telemetry.samples_1m;
DROP TABLE IF EXISTS telemetry.samples;
DROP SCHEMA IF EXISTS telemetry CASCADE;
