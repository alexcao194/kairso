-- +goose Up
-- Instance administration for self-hosted installs: instance admins, disabled accounts and
-- workspaces, instance-wide settings (sign-up policy, quotas, announcement) and an audit log of
-- what admins do.
ALTER TABLE users ADD COLUMN is_instance_admin boolean NOT NULL DEFAULT false;
ALTER TABLE users ADD COLUMN disabled_at timestamp with time zone;
ALTER TABLE workspaces ADD COLUMN disabled_at timestamp with time zone;

-- One row (id = 1). signup_mode: open (anyone who can sign in), restricted (only allowed_domains /
-- allowed_emails), closed (no new accounts). max_workspaces_per_user 0 = unlimited.
CREATE TABLE instance_settings (
    id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    instance_name character varying(120) NOT NULL DEFAULT 'Kairso',
    signup_mode character varying(16) NOT NULL DEFAULT 'open' CHECK (signup_mode IN ('open', 'restricted', 'closed')),
    allowed_domains text[] NOT NULL DEFAULT '{}',
    allowed_emails text[] NOT NULL DEFAULT '{}',
    max_workspaces_per_user integer NOT NULL DEFAULT 0 CHECK (max_workspaces_per_user >= 0),
    announcement text NOT NULL DEFAULT '',
    announcement_level character varying(16) NOT NULL DEFAULT 'info' CHECK (announcement_level IN ('info', 'warning', 'danger')),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_by uuid REFERENCES users(id) ON DELETE SET NULL
);
INSERT INTO instance_settings (id) VALUES (1);

CREATE TABLE admin_audit_logs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id uuid REFERENCES users(id) ON DELETE SET NULL,
    action character varying(64) NOT NULL,
    target_type character varying(32) NOT NULL DEFAULT '',
    target_id uuid,
    detail jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);
CREATE INDEX idx_admin_audit_logs_created_at ON admin_audit_logs USING btree (created_at DESC);

-- +goose Down
DROP TABLE admin_audit_logs;
DROP TABLE instance_settings;
ALTER TABLE workspaces DROP COLUMN disabled_at;
ALTER TABLE users DROP COLUMN disabled_at;
ALTER TABLE users DROP COLUMN is_instance_admin;
