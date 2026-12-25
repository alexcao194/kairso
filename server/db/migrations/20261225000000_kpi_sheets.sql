-- +goose Up
-- Who controls and who approves the KPI sheets of a unit's people. A person takes, for each of
-- the two roles, the nearest unit above them that has it set.
ALTER TABLE org_nodes
    ADD COLUMN kpi_controller_id uuid,
    ADD COLUMN kpi_approver_id uuid,
    ADD CONSTRAINT org_nodes_kpi_controller_id_fkey FOREIGN KEY (kpi_controller_id) REFERENCES users(id) ON DELETE SET NULL,
    ADD CONSTRAINT org_nodes_kpi_approver_id_fkey FOREIGN KEY (kpi_approver_id) REFERENCES users(id) ON DELETE SET NULL,
    ADD CONSTRAINT org_nodes_kpi_unit_check CHECK (kind = 'unit' OR (kpi_controller_id IS NULL AND kpi_approver_id IS NULL));

-- A member's KPI sheet of one month. The row exists from the first signature on and keeps the
-- figures as signed; removing the last signature removes it (the sheet is live again).
CREATE TABLE kpi_sheets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid NOT NULL,
    member_id uuid NOT NULL,
    month date NOT NULL,
    snapshot jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT kpi_sheets_pkey PRIMARY KEY (id),
    CONSTRAINT uq_kpi_sheets_member_month UNIQUE (workspace_id, member_id, month),
    CONSTRAINT kpi_sheets_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    CONSTRAINT kpi_sheets_member_id_fkey FOREIGN KEY (member_id) REFERENCES users(id) ON DELETE CASCADE
);

-- The name is a snapshot, so the sheet reads the same if the signer is renamed or leaves.
CREATE TABLE kpi_sheet_signatures (
    sheet_id uuid NOT NULL,
    role text NOT NULL,
    user_id uuid,
    name text NOT NULL,
    signed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT kpi_sheet_signatures_pkey PRIMARY KEY (sheet_id, role),
    CONSTRAINT kpi_sheet_signatures_role_check CHECK (role IN ('performer', 'controller', 'approver')),
    CONSTRAINT kpi_sheet_signatures_sheet_id_fkey FOREIGN KEY (sheet_id) REFERENCES kpi_sheets(id) ON DELETE CASCADE,
    CONSTRAINT kpi_sheet_signatures_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL
);

-- A member who leaves also stops being anyone's KPI controller or approver.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cleanup_workspace_member_org() RETURNS trigger AS $$
BEGIN
    DELETE FROM workspace_member_roles WHERE workspace_id = OLD.workspace_id AND user_id = OLD.user_id;
    UPDATE org_nodes SET kpi_controller_id = NULL WHERE workspace_id = OLD.workspace_id AND kpi_controller_id = OLD.user_id;
    UPDATE org_nodes SET kpi_approver_id = NULL WHERE workspace_id = OLD.workspace_id AND kpi_approver_id = OLD.user_id;
    -- Reports of the leaving person move up to their manager before the card goes.
    UPDATE org_nodes c SET parent_id = p.parent_id
    FROM org_nodes p
    WHERE p.workspace_id = OLD.workspace_id AND p.user_id = OLD.user_id AND c.parent_id = p.id;
    DELETE FROM org_nodes WHERE workspace_id = OLD.workspace_id AND user_id = OLD.user_id;
    DELETE FROM office_seats WHERE workspace_id = OLD.workspace_id AND user_id = OLD.user_id;
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cleanup_workspace_member_org() RETURNS trigger AS $$
BEGIN
    DELETE FROM workspace_member_roles WHERE workspace_id = OLD.workspace_id AND user_id = OLD.user_id;
    UPDATE org_nodes c SET parent_id = p.parent_id
    FROM org_nodes p
    WHERE p.workspace_id = OLD.workspace_id AND p.user_id = OLD.user_id AND c.parent_id = p.id;
    DELETE FROM org_nodes WHERE workspace_id = OLD.workspace_id AND user_id = OLD.user_id;
    DELETE FROM office_seats WHERE workspace_id = OLD.workspace_id AND user_id = OLD.user_id;
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
DROP TABLE kpi_sheet_signatures;
DROP TABLE kpi_sheets;
ALTER TABLE org_nodes DROP CONSTRAINT org_nodes_kpi_unit_check, DROP COLUMN kpi_controller_id, DROP COLUMN kpi_approver_id;
