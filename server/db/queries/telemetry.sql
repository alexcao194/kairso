-- Sender side: this server's identity at the collector.

-- name: GetTelemetryIdentity :one
SELECT telemetry_instance_id, telemetry_token, telemetry_sent_at FROM instance_settings WHERE id = 1;

-- name: SetTelemetryIdentity :exec
UPDATE instance_settings SET telemetry_instance_id = $1, telemetry_token = $2 WHERE id = 1;

-- name: MarkTelemetrySent :exec
UPDATE instance_settings SET telemetry_sent_at = now() WHERE id = 1;

-- name: TelemetryLocalCounts :one
SELECT
  (SELECT count(*) FROM users WHERE deleted_at IS NULL)::int AS users,
  (SELECT count(*) FROM workspaces WHERE deleted_at IS NULL)::int AS workspaces;

-- Collector side.

-- name: CountTelemetryRegistrations :one
SELECT count(*)::int FROM telemetry_instances WHERE ip_hash = $1 AND created_at > now() - interval '24 hours';

-- name: CreateTelemetryInstance :one
INSERT INTO telemetry_instances (ip_hash, version) VALUES ($1, $2) RETURNING id;

-- name: TouchTelemetryInstance :execrows
UPDATE telemetry_instances
SET last_seen_at = now(), version = $2, platform = $3, users_bucket = $4, workspaces_bucket = $5
WHERE id = $1;

-- name: UpsertTelemetryPing :exec
INSERT INTO telemetry_pings (instance_id, day, ip_hash, version)
VALUES ($1, (now() AT TIME ZONE 'UTC')::date, $2, $3)
ON CONFLICT (instance_id, day) DO UPDATE SET ip_hash = EXCLUDED.ip_hash, version = EXCLUDED.version;

-- name: TelemetrySummary :one
-- "verified" instances have pinged on at least two different days, which filters out one-off
-- test runs and IDs registered just to inflate the count.
WITH recent AS (
  SELECT instance_id, max(day) AS last_day FROM telemetry_pings
  WHERE day > (now() AT TIME ZONE 'UTC')::date - 30 GROUP BY instance_id
), lifetime AS (
  SELECT instance_id, count(*) AS days FROM telemetry_pings GROUP BY instance_id
)
SELECT
  (SELECT count(*) FROM recent WHERE last_day >= (now() AT TIME ZONE 'UTC')::date - 1)::int AS active_1d,
  (SELECT count(*) FROM recent WHERE last_day > (now() AT TIME ZONE 'UTC')::date - 7)::int AS active_7d,
  (SELECT count(*) FROM recent)::int AS active_30d,
  (SELECT count(*) FROM recent r JOIN lifetime l USING (instance_id) WHERE l.days >= 2)::int AS verified_30d,
  (SELECT count(DISTINCT ip_hash) FROM telemetry_pings WHERE day > (now() AT TIME ZONE 'UTC')::date - 30)::int AS networks_30d,
  (SELECT count(*) FROM telemetry_instances)::int AS registered_total;

-- name: TelemetryDaily :many
SELECT day, count(*)::int AS instances FROM telemetry_pings
WHERE day > (now() AT TIME ZONE 'UTC')::date - sqlc.arg(days)::int
GROUP BY day ORDER BY day;

-- name: TelemetryVersions :many
SELECT i.version, count(*)::int AS instances FROM telemetry_instances i
WHERE i.last_seen_at > now() - interval '30 days'
GROUP BY i.version ORDER BY instances DESC, i.version DESC;

-- name: TelemetrySizes :many
SELECT i.users_bucket AS bucket, count(*)::int AS instances FROM telemetry_instances i
WHERE i.last_seen_at > now() - interval '30 days'
GROUP BY i.users_bucket ORDER BY instances DESC;
