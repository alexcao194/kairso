-- +goose Up
-- Anonymous instance count. Every server sends a daily ping to the collector (api.kairso.com);
-- only the collector stores the telemetry_instances / telemetry_pings rows.

-- This server's identity at the collector, issued on first registration.
ALTER TABLE instance_settings ADD COLUMN telemetry_instance_id uuid;
ALTER TABLE instance_settings ADD COLUMN telemetry_token character varying(128) NOT NULL DEFAULT '';
ALTER TABLE instance_settings ADD COLUMN telemetry_sent_at timestamp with time zone;

-- Collector: one row per registered instance. ip_hash is a keyed hash of the sender's network
-- (/24 or /48), used to rate-limit registrations and spot one network faking many instances.
CREATE TABLE telemetry_instances (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ip_hash character varying(64) NOT NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    last_seen_at timestamp with time zone,
    version character varying(40) NOT NULL DEFAULT '',
    platform character varying(40) NOT NULL DEFAULT '',
    users_bucket character varying(16) NOT NULL DEFAULT '',
    workspaces_bucket character varying(16) NOT NULL DEFAULT ''
);
CREATE INDEX idx_telemetry_instances_ip_created ON telemetry_instances USING btree (ip_hash, created_at);

-- Collector: at most one row per instance per day; the counts are computed from these rows.
CREATE TABLE telemetry_pings (
    instance_id uuid NOT NULL REFERENCES telemetry_instances(id) ON DELETE CASCADE,
    day date NOT NULL,
    ip_hash character varying(64) NOT NULL,
    version character varying(40) NOT NULL DEFAULT '',
    PRIMARY KEY (instance_id, day)
);
CREATE INDEX idx_telemetry_pings_day ON telemetry_pings USING btree (day);

-- +goose Down
DROP TABLE telemetry_pings;
DROP TABLE telemetry_instances;
ALTER TABLE instance_settings DROP COLUMN telemetry_sent_at;
ALTER TABLE instance_settings DROP COLUMN telemetry_token;
ALTER TABLE instance_settings DROP COLUMN telemetry_instance_id;
