CREATE TABLE layer_animation_runs (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 digest text NOT NULL CHECK (length(digest)=64),
 state text NOT NULL CHECK (state IN ('prepared','running','succeeded','failed','unknown','cancelled')),
 spec jsonb NOT NULL,
 output jsonb,
 error text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX layer_animation_runs_scope ON layer_animation_runs(workspace_id,actor_id,project_id,branch_id);
