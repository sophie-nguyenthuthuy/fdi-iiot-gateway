-- Metadata schema (transactional Postgres, not TimescaleDB).
--
-- Entities:
--   tenants   — the customer (FDI factory)
--   sites     — physical locations within a tenant
--   gateways  — the edge boxes
--   users     — local profile data linked to OIDC subjects
--   audit     — append-only audit log
--
-- Tenant IDs are the canonical key everywhere — short, URL-safe, immutable.

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE tenants (
    id              TEXT        PRIMARY KEY CHECK (id ~ '^[a-z][a-z0-9-]{2,31}$'),
    display_name    TEXT        NOT NULL,
    industrial_park TEXT,                                     -- 'kcn-bac-ninh', 'vsip-binh-duong', etc.
    business_id     TEXT,                                     -- VN tax ID
    plan            TEXT        NOT NULL DEFAULT 'standard', -- standard | premium | enterprise
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sites (
    id           TEXT        PRIMARY KEY,
    tenant_id    TEXT        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    display_name TEXT        NOT NULL,
    address      TEXT,
    latitude     DOUBLE PRECISION,
    longitude    DOUBLE PRECISION,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gateways (
    id            TEXT        PRIMARY KEY,
    tenant_id     TEXT        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    site          TEXT,
    line          TEXT,
    status        TEXT        NOT NULL DEFAULT 'provisioned'
                  CHECK (status IN ('provisioned','online','degraded','offline','decommissioned')),
    version       TEXT,
    last_seen     TIMESTAMPTZ,
    cert_serial   TEXT,
    cert_expires  TIMESTAMPTZ,
    buffer_depth  INTEGER     NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX gateways_tenant_idx ON gateways (tenant_id, status);
CREATE INDEX gateways_last_seen_idx ON gateways (last_seen DESC NULLS LAST);

CREATE TABLE tags (
    tenant_id   TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    gateway_id  TEXT NOT NULL,
    source      TEXT NOT NULL,
    tag         TEXT NOT NULL,
    display     TEXT,                  -- human-readable Vietnamese label
    unit        TEXT,                  -- 'degC', 'kWh', 'pcs', ...
    kind        TEXT NOT NULL DEFAULT 'counter',  -- counter | gauge | discrete
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, gateway_id, source, tag)
);

CREATE TABLE users (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    TEXT        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    oidc_subject TEXT        NOT NULL UNIQUE,
    email        TEXT        NOT NULL,
    display_name TEXT,
    roles        TEXT[]      NOT NULL DEFAULT ARRAY['viewer'],
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX users_tenant_idx ON users (tenant_id);

CREATE TABLE audit_log (
    id          BIGSERIAL   PRIMARY KEY,
    ts          TIMESTAMPTZ NOT NULL DEFAULT now(),
    tenant_id   TEXT        REFERENCES tenants(id),
    actor       TEXT        NOT NULL,    -- 'user:<uuid>' or 'svc:<name>' or 'gw:<id>'
    action      TEXT        NOT NULL,
    target      TEXT,
    details     JSONB
);
CREATE INDEX audit_log_tenant_ts_idx ON audit_log (tenant_id, ts DESC);

-- updated_at trigger
CREATE OR REPLACE FUNCTION touch_updated_at() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN NEW.updated_at = now(); RETURN NEW; END $$;

CREATE TRIGGER tenants_touch  BEFORE UPDATE ON tenants  FOR EACH ROW EXECUTE FUNCTION touch_updated_at();
CREATE TRIGGER gateways_touch BEFORE UPDATE ON gateways FOR EACH ROW EXECUTE FUNCTION touch_updated_at();

-- Seed: one demo tenant for local dev
INSERT INTO tenants (id, display_name, industrial_park, plan)
VALUES ('acme', 'ACME Electronics Co., Ltd.', 'kcn-bac-ninh', 'standard')
ON CONFLICT DO NOTHING;

INSERT INTO sites (id, tenant_id, display_name, address)
VALUES ('bacninh-plant1', 'acme', 'Bac Ninh Plant 1', 'KCN Quế Võ, Bắc Ninh')
ON CONFLICT DO NOTHING;

INSERT INTO gateways (id, tenant_id, site, line, status, version)
VALUES ('gw-acme-bn-line01', 'acme', 'bacninh-plant1', 'assembly-line-01', 'provisioned', '1.0.3')
ON CONFLICT DO NOTHING;
