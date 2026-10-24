-- Original candidate -> original atomic script command provenance only.
-- Planning prose remains in production_artifacts/drama_agent_proposals;
-- canonical shots and links remain in the original ScriptDocument/entities.
CREATE TABLE drama_director_adoptions (
 command_id uuid PRIMARY KEY,
 plan_id text NOT NULL REFERENCES production_plans(id),
 artifact_id text NOT NULL UNIQUE REFERENCES production_artifacts(id),
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 request_hash text NOT NULL CHECK(request_hash ~ '^[a-f0-9]{64}$'),
 request jsonb NOT NULL,
 command jsonb NOT NULL,
 result jsonb,
 created_at timestamptz NOT NULL DEFAULT now(),
 applied_at timestamptz,
 CHECK ((result IS NULL) = (applied_at IS NULL))
);
CREATE INDEX drama_director_adoptions_scope ON drama_director_adoptions(project_id,branch_id,actor_id,created_at);
