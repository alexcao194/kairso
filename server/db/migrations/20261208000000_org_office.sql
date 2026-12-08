-- +goose Up
-- Custom roles: named roles a workspace defines on top of holder/admin/member. Each carries
-- permission keys (internal/features/access) that its members get in addition to what their
-- built-in role grants. A member may hold any number of custom roles.
CREATE TABLE custom_roles (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid NOT NULL,
    name character varying(64) NOT NULL,
    description text DEFAULT '' NOT NULL,
    color character varying(16) DEFAULT 'blue' NOT NULL,
    permissions text[] DEFAULT '{}'::text[] NOT NULL,
    position integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT custom_roles_pkey PRIMARY KEY (id),
    CONSTRAINT custom_roles_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX uq_custom_roles_name ON custom_roles USING btree (workspace_id, lower(name));
CREATE TRIGGER update_custom_roles_updated_at BEFORE UPDATE ON custom_roles FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE workspace_member_roles (
    role_id uuid NOT NULL,
    workspace_id uuid NOT NULL,
    user_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT workspace_member_roles_pkey PRIMARY KEY (role_id, user_id),
    CONSTRAINT workspace_member_roles_role_id_fkey FOREIGN KEY (role_id) REFERENCES custom_roles(id) ON DELETE CASCADE,
    CONSTRAINT workspace_member_roles_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    CONSTRAINT workspace_member_roles_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX idx_workspace_member_roles_member ON workspace_member_roles USING btree (workspace_id, user_id);

-- Org chart: a tree of units (departments, teams) and people. A person appears at most once.
CREATE TABLE org_nodes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid NOT NULL,
    parent_id uuid,
    kind character varying(16) NOT NULL,
    name character varying(128) DEFAULT '' NOT NULL,
    title character varying(128) DEFAULT '' NOT NULL,
    user_id uuid,
    color character varying(16) DEFAULT '' NOT NULL,
    position integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT org_nodes_pkey PRIMARY KEY (id),
    CONSTRAINT org_nodes_kind_check CHECK (kind IN ('unit', 'person')),
    CONSTRAINT org_nodes_person_check CHECK ((kind = 'person') = (user_id IS NOT NULL)),
    CONSTRAINT org_nodes_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    CONSTRAINT org_nodes_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES org_nodes(id) ON DELETE CASCADE,
    CONSTRAINT org_nodes_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX idx_org_nodes_workspace ON org_nodes USING btree (workspace_id);
CREATE UNIQUE INDEX uq_org_nodes_person ON org_nodes USING btree (workspace_id, user_id) WHERE user_id IS NOT NULL;
CREATE TRIGGER update_org_nodes_updated_at BEFORE UPDATE ON org_nodes FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Office map: buildings hold floors; a floor's furniture is a JSON layout; people sit at seats.
CREATE TABLE office_buildings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid NOT NULL,
    name character varying(128) NOT NULL,
    position integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT office_buildings_pkey PRIMARY KEY (id),
    CONSTRAINT office_buildings_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
);
CREATE INDEX idx_office_buildings_workspace ON office_buildings USING btree (workspace_id);
CREATE TRIGGER update_office_buildings_updated_at BEFORE UPDATE ON office_buildings FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE office_floors (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid NOT NULL,
    building_id uuid NOT NULL,
    name character varying(128) NOT NULL,
    position integer DEFAULT 0 NOT NULL,
    width integer DEFAULT 1600 NOT NULL,
    height integer DEFAULT 1000 NOT NULL,
    layout jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT office_floors_pkey PRIMARY KEY (id),
    CONSTRAINT office_floors_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    CONSTRAINT office_floors_building_id_fkey FOREIGN KEY (building_id) REFERENCES office_buildings(id) ON DELETE CASCADE
);
CREATE INDEX idx_office_floors_building ON office_floors USING btree (building_id);
CREATE TRIGGER update_office_floors_updated_at BEFORE UPDATE ON office_floors FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- One seat per member per workspace. item_id is the layout item (a chair) the seat snaps to, or
-- NULL when the person stands at a free spot of the floor.
CREATE TABLE office_seats (
    workspace_id uuid NOT NULL,
    user_id uuid NOT NULL,
    floor_id uuid NOT NULL,
    x double precision NOT NULL,
    y double precision NOT NULL,
    item_id character varying(64),
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT office_seats_pkey PRIMARY KEY (workspace_id, user_id),
    CONSTRAINT office_seats_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
    CONSTRAINT office_seats_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT office_seats_floor_id_fkey FOREIGN KEY (floor_id) REFERENCES office_floors(id) ON DELETE CASCADE
);
CREATE INDEX idx_office_seats_floor ON office_seats USING btree (floor_id);
CREATE UNIQUE INDEX uq_office_seats_item ON office_seats USING btree (floor_id, item_id) WHERE item_id IS NOT NULL;

-- A member who leaves a workspace loses their custom roles, org chart card and seat there.
-- +goose StatementBegin
CREATE FUNCTION cleanup_workspace_member_org() RETURNS trigger AS $$
BEGIN
    DELETE FROM workspace_member_roles WHERE workspace_id = OLD.workspace_id AND user_id = OLD.user_id;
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
CREATE TRIGGER cleanup_workspace_member_org AFTER DELETE ON workspace_users FOR EACH ROW EXECUTE FUNCTION cleanup_workspace_member_org();

-- +goose Down
DROP TRIGGER IF EXISTS cleanup_workspace_member_org ON workspace_users;
DROP FUNCTION IF EXISTS cleanup_workspace_member_org();
DROP TABLE office_seats;
DROP TABLE office_floors;
DROP TABLE office_buildings;
DROP TABLE org_nodes;
DROP TABLE workspace_member_roles;
DROP TABLE custom_roles;
