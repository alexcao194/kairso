-- +goose Up
-- The KPI of one member in one month once it is closed: snapshot is the real figures, adjusted
-- what a manager changed by hand (exports and payroll use it; the real figures stay as they are).
-- A month is closed when a manager saves or downloads it, or by the server on the 5th of the
-- next month. closed_by NULL = the server.
CREATE TABLE kpi_closings (
    workspace_id uuid NOT NULL,
    member_id uuid NOT NULL,
    month date NOT NULL,
    snapshot jsonb NOT NULL,
    closed_at timestamp with time zone DEFAULT now() NOT NULL,
    closed_by uuid,
    adjusted jsonb,
    adjusted_at timestamp with time zone,
    adjusted_by uuid,
    CONSTRAINT kpi_closings_pkey PRIMARY KEY (workspace_id, member_id, month),
    CONSTRAINT kpi_closings_adjusted_check CHECK ((adjusted IS NULL) = (adjusted_at IS NULL)),
    CONSTRAINT kpi_closings_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    CONSTRAINT kpi_closings_member_id_fkey FOREIGN KEY (member_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT kpi_closings_closed_by_fkey FOREIGN KEY (closed_by) REFERENCES users(id) ON DELETE SET NULL,
    CONSTRAINT kpi_closings_adjusted_by_fkey FOREIGN KEY (adjusted_by) REFERENCES users(id) ON DELETE SET NULL
);
CREATE INDEX idx_kpi_closings_month ON kpi_closings (workspace_id, month);

-- Monthly salary, valid from a month until the next row: a raise does not change past months.
CREATE TABLE member_salaries (
    workspace_id uuid NOT NULL,
    member_id uuid NOT NULL,
    from_month date NOT NULL,
    amount bigint NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by uuid,
    CONSTRAINT member_salaries_pkey PRIMARY KEY (workspace_id, member_id, from_month),
    CONSTRAINT member_salaries_amount_check CHECK (amount >= 0),
    CONSTRAINT member_salaries_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    CONSTRAINT member_salaries_member_id_fkey FOREIGN KEY (member_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT member_salaries_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL
);

-- Payroll parameters, valid from a month on like salaries. No row = 170 hours, KPI 85, 10% tax.
CREATE TABLE payroll_settings (
    workspace_id uuid NOT NULL,
    from_month date NOT NULL,
    standard_hours double precision NOT NULL,
    standard_kpi double precision NOT NULL,
    tax_percent double precision NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by uuid,
    CONSTRAINT payroll_settings_pkey PRIMARY KEY (workspace_id, from_month),
    CONSTRAINT payroll_settings_values_check CHECK (standard_hours > 0 AND standard_kpi > 0 AND tax_percent >= 0 AND tax_percent <= 100),
    CONSTRAINT payroll_settings_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    CONSTRAINT payroll_settings_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL
);

CREATE TABLE payroll_notes (
    workspace_id uuid NOT NULL,
    member_id uuid NOT NULL,
    month date NOT NULL,
    note text NOT NULL,
    CONSTRAINT payroll_notes_pkey PRIMARY KEY (workspace_id, member_id, month),
    CONSTRAINT payroll_notes_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    CONSTRAINT payroll_notes_member_id_fkey FOREIGN KEY (member_id) REFERENCES users(id) ON DELETE CASCADE
);

-- Bank accounts a member gave to one workspace. Per workspace, so another workspace the person
-- belongs to never sees them.
CREATE TABLE member_bank_accounts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    workspace_id uuid NOT NULL,
    member_id uuid NOT NULL,
    bank_name text NOT NULL,
    account_number text NOT NULL,
    account_holder text NOT NULL,
    branch text DEFAULT '' NOT NULL,
    is_primary boolean DEFAULT false NOT NULL,
    CONSTRAINT member_bank_accounts_pkey PRIMARY KEY (id),
    CONSTRAINT member_bank_accounts_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    CONSTRAINT member_bank_accounts_member_id_fkey FOREIGN KEY (member_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX uq_member_bank_accounts_primary ON member_bank_accounts (workspace_id, member_id) WHERE is_primary;
CREATE UNIQUE INDEX uq_member_bank_accounts_number ON member_bank_accounts (workspace_id, member_id, lower(bank_name), account_number);

-- +goose Down
DROP TABLE member_bank_accounts;
DROP TABLE payroll_notes;
DROP TABLE payroll_settings;
DROP TABLE member_salaries;
DROP TABLE kpi_closings;
