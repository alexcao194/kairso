-- +goose Up
-- KPI and payroll are optional and off by default. Pay is computed from KPI, so payroll needs it.
ALTER TABLE workspaces ADD COLUMN kpi_enabled boolean DEFAULT false NOT NULL;
ALTER TABLE workspaces ADD COLUMN payroll_enabled boolean DEFAULT false NOT NULL;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_payroll_check CHECK (NOT payroll_enabled OR kpi_enabled);

-- +goose Down
ALTER TABLE workspaces DROP CONSTRAINT IF EXISTS workspaces_payroll_check;
ALTER TABLE workspaces DROP COLUMN IF EXISTS payroll_enabled;
ALTER TABLE workspaces DROP COLUMN IF EXISTS kpi_enabled;
