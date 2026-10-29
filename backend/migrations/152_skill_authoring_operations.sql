-- Original authoring intent/receipts only. runtime_skill_versions remains the
-- sole authority for method definitions and status; no Run or install is made.
CREATE TABLE runtime_skill_authoring_operations (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects,
 actor_id uuid NOT NULL REFERENCES users,
 kind text NOT NULL CHECK(kind IN ('version.save','version.status','version.copy')),
 request_hash text NOT NULL,
 request jsonb NOT NULL CHECK(jsonb_typeof(request)='object'),
 result jsonb NOT NULL CHECK(jsonb_typeof(result)='object'),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX skill_authoring_operations_scope ON runtime_skill_authoring_operations(workspace_id,project_id,actor_id,id);
