-- +goose Up
-- Two more automatic status rules: a pushed commit moves a backlog/todo task to in progress, and a
-- merge request closed without merging moves its review task back to in progress.
ALTER TABLE git_connections
    ADD COLUMN rule_push_in_progress boolean DEFAULT true NOT NULL,
    ADD COLUMN rule_mr_closed_in_progress boolean DEFAULT true NOT NULL;

-- +goose Down
ALTER TABLE git_connections
    DROP COLUMN rule_mr_closed_in_progress,
    DROP COLUMN rule_push_in_progress;
