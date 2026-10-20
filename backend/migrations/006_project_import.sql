CREATE TABLE project_imports (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL UNIQUE REFERENCES projects,
 source_project_id uuid NOT NULL,
 source_revision bigint NOT NULL,
 archive_sha256 text NOT NULL,
 imported_by uuid NOT NULL REFERENCES users,
 id_map jsonb NOT NULL,
 source_snapshot jsonb NOT NULL,
 source_audit jsonb NOT NULL DEFAULT '{}',
 warnings jsonb NOT NULL DEFAULT '[]',
 created_at timestamptz NOT NULL DEFAULT now()
);
