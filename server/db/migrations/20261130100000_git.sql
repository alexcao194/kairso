-- +goose Up
-- One Git repository (GitLab or GitHub) per project. GitLab sends the secret in X-Gitlab-Token;
-- GitHub signs the body with it (X-Hub-Signature-256).
CREATE TABLE git_connections (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid NOT NULL,
    project_id uuid NOT NULL,
    provider character varying(16) DEFAULT 'gitlab' NOT NULL,
    base_url character varying(512) NOT NULL,
    repo_path character varying(512) NOT NULL,
    secret character varying(255) NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    -- Target branch for "merged → done"; empty means the repository's default branch.
    merge_branch character varying(255) DEFAULT '' NOT NULL,
    rule_mr_opened_review boolean DEFAULT true NOT NULL,
    rule_mr_merged_done boolean DEFAULT true NOT NULL,
    rule_pipeline_failed_notify boolean DEFAULT true NOT NULL,
    last_event_at timestamp with time zone,
    last_error text DEFAULT '' NOT NULL,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT git_connections_pkey PRIMARY KEY (id),
    CONSTRAINT git_connections_project_id_key UNIQUE (project_id),
    CONSTRAINT git_connections_provider_check CHECK (provider IN ('gitlab', 'github')),
    CONSTRAINT git_connections_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    CONSTRAINT git_connections_project_id_fkey FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
    CONSTRAINT git_connections_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX idx_git_connections_workspace_id ON git_connections USING btree (workspace_id);
CREATE TRIGGER update_git_connections_updated_at BEFORE UPDATE ON git_connections FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Every webhook call received, kept for 7 days, for checking the connection.
CREATE TABLE git_deliveries (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    connection_id uuid NOT NULL,
    event_type character varying(64) DEFAULT '' NOT NULL,
    success boolean NOT NULL,
    status_code integer DEFAULT 200 NOT NULL,
    message text DEFAULT '' NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT git_deliveries_pkey PRIMARY KEY (id),
    CONSTRAINT git_deliveries_connection_id_fkey FOREIGN KEY (connection_id) REFERENCES git_connections(id) ON DELETE CASCADE
);
CREATE INDEX idx_git_deliveries_connection_created ON git_deliveries USING btree (connection_id, created_at DESC);

-- The project's code activity feed: pushes, merge/pull requests and pipelines/workflow runs.
CREATE TABLE git_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    kind character varying(16) NOT NULL,
    action character varying(32) DEFAULT '' NOT NULL,
    ref character varying(255) DEFAULT '' NOT NULL,
    external_id character varying(64) DEFAULT '' NOT NULL,
    sha character varying(64) DEFAULT '' NOT NULL,
    title text DEFAULT '' NOT NULL,
    url character varying(2048) DEFAULT '' NOT NULL,
    commit_count integer DEFAULT 0 NOT NULL,
    author_name character varying(255) DEFAULT '' NOT NULL,
    author_username character varying(255) DEFAULT '' NOT NULL,
    author_avatar character varying(2048) DEFAULT '' NOT NULL,
    task_ids uuid[] DEFAULT '{}'::uuid[] NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT git_events_pkey PRIMARY KEY (id),
    CONSTRAINT git_events_project_id_fkey FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);
CREATE INDEX idx_git_events_project_created ON git_events USING btree (project_id, created_at DESC);

-- Commits and merge/pull requests that mention a task code.
CREATE TABLE task_git_links (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    task_id uuid NOT NULL,
    project_id uuid NOT NULL,
    kind character varying(16) NOT NULL,
    external_id character varying(64) NOT NULL,
    title text DEFAULT '' NOT NULL,
    url character varying(2048) DEFAULT '' NOT NULL,
    ref character varying(255) DEFAULT '' NOT NULL,
    sha character varying(64) DEFAULT '' NOT NULL,
    state character varying(32) DEFAULT '' NOT NULL,
    pipeline_status character varying(32) DEFAULT '' NOT NULL,
    author_name character varying(255) DEFAULT '' NOT NULL,
    author_username character varying(255) DEFAULT '' NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT task_git_links_pkey PRIMARY KEY (id),
    CONSTRAINT task_git_links_unique UNIQUE (task_id, kind, external_id),
    CONSTRAINT task_git_links_task_id_fkey FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
    CONSTRAINT task_git_links_project_id_fkey FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);
CREATE INDEX idx_task_git_links_project_sha ON task_git_links USING btree (project_id, sha);
CREATE TRIGGER update_task_git_links_updated_at BEFORE UPDATE ON task_git_links FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- +goose Down
DROP TABLE task_git_links;
DROP TABLE git_events;
DROP TABLE git_deliveries;
DROP TABLE git_connections;
