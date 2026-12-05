-- +goose Up
-- A Jira import runs in two steps: the issues are read (from a CSV file or the Jira API) and kept
-- here with a summary of the statuses, priorities and people found; once the user has mapped them,
-- the import creates the tasks. Issues are cleared when the import ends.
CREATE TABLE jira_imports (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    created_by uuid,
    source character varying(8) NOT NULL,
    status character varying(16) DEFAULT 'fetching' NOT NULL,
    -- Jira site for the API source, used to link the imported tasks back to their issues.
    base_url character varying(512) DEFAULT '' NOT NULL,
    query text DEFAULT '' NOT NULL,
    file_name character varying(255) DEFAULT '' NOT NULL,
    issues jsonb DEFAULT '[]'::jsonb NOT NULL,
    summary jsonb DEFAULT '{}'::jsonb NOT NULL,
    result jsonb DEFAULT '{}'::jsonb NOT NULL,
    progress integer DEFAULT 0 NOT NULL,
    total integer DEFAULT 0 NOT NULL,
    error text DEFAULT '' NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT jira_imports_pkey PRIMARY KEY (id),
    CONSTRAINT jira_imports_source_check CHECK (source IN ('csv', 'api')),
    CONSTRAINT jira_imports_status_check CHECK (status IN ('fetching', 'ready', 'importing', 'done', 'failed')),
    CONSTRAINT jira_imports_project_id_fkey FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
    CONSTRAINT jira_imports_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX idx_jira_imports_project_id ON jira_imports USING btree (project_id, created_at DESC);
CREATE TRIGGER update_jira_imports_updated_at BEFORE UPDATE ON jira_imports FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Which task each imported Jira issue became, so importing again skips or updates it instead of
-- creating a duplicate.
CREATE TABLE jira_issue_links (
    project_id uuid NOT NULL,
    issue_key character varying(64) NOT NULL,
    task_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT jira_issue_links_pkey PRIMARY KEY (project_id, issue_key),
    CONSTRAINT jira_issue_links_project_id_fkey FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
    CONSTRAINT jira_issue_links_task_id_fkey FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
);
CREATE INDEX idx_jira_issue_links_task_id ON jira_issue_links USING btree (task_id);

-- +goose Down
DROP TABLE jira_issue_links;
DROP TABLE jira_imports;
