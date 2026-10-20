CREATE TABLE creative_collections (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL,
 project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches,
 definition jsonb NOT NULL,
 status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','archived')),
 revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX creative_collections_scope ON creative_collections(project_id,branch_id,created_at,id);
