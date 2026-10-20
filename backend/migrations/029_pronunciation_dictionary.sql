CREATE TABLE pronunciation_dictionaries (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 document jsonb NOT NULL,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(project_id,branch_id)
);
CREATE INDEX pronunciation_dictionaries_scope ON pronunciation_dictionaries(workspace_id,project_id,branch_id);
