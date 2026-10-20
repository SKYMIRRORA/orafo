CREATE TABLE brand_kits (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id), branch_id uuid NOT NULL REFERENCES branches(id),
 name text NOT NULL, document jsonb NOT NULL, published_id uuid,
 archived boolean NOT NULL DEFAULT false, source_audit jsonb NOT NULL DEFAULT '{}', revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX brand_kits_scope ON brand_kits(workspace_id, project_id, branch_id);
CREATE TABLE brand_kit_revisions (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id), branch_id uuid NOT NULL REFERENCES branches(id),
 kit_id uuid NOT NULL REFERENCES brand_kits(id), number bigint NOT NULL,
 name text NOT NULL, document jsonb NOT NULL, body_hash text NOT NULL,
 note text NOT NULL, actor_id uuid NOT NULL, command_id uuid NOT NULL,
 revision bigint NOT NULL DEFAULT 1, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(kit_id,number)
);
CREATE TABLE project_brand_kit_pins (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id), branch_id uuid NOT NULL REFERENCES branches(id),
 kit_id uuid NOT NULL, document jsonb NOT NULL, revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(project_id,branch_id,kit_id)
);
CREATE INDEX project_brand_kit_pins_scope ON project_brand_kit_pins(project_id,branch_id);
ALTER TABLE upload_sessions DROP CONSTRAINT upload_sessions_kind_check;
ALTER TABLE upload_sessions ADD CONSTRAINT upload_sessions_kind_check CHECK(kind IN ('image','audio','video','text','brand-svg'));
