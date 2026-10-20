CREATE TABLE IF NOT EXISTS runtime_skill_versions (
 id text NOT NULL,version text NOT NULL,workspace_id text NOT NULL,project_id text NOT NULL,actor_id text NOT NULL,
 status text NOT NULL,definition jsonb NOT NULL,validation jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(id,version)
);
