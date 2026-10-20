CREATE TABLE skill_invocation_admissions (
 invocation_id text PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 state text NOT NULL CHECK (state IN ('accepted','rejected')),
 request jsonb NOT NULL,
 canonical_request text NOT NULL,
 request_hash text NOT NULL CHECK (length(request_hash)=64),
 preview jsonb,
 code text NOT NULL,
 message text NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX skill_invocation_project ON skill_invocation_admissions(workspace_id,project_id,branch_id,recorded_at);
-- Chosen output and consumed input are immutable within one stage generation.
CREATE TABLE skill_invocation_selected (
 task_id text NOT NULL REFERENCES production_tasks(id),
 generation integer NOT NULL CHECK(generation>0),
 invocation_id text NOT NULL REFERENCES skill_invocation_admissions(invocation_id),
 artifact_id text NOT NULL REFERENCES production_artifacts(id),
 proof jsonb NOT NULL,
 PRIMARY KEY(task_id,generation)
);
CREATE TABLE skill_invocation_consumed (
 task_id text NOT NULL REFERENCES production_tasks(id),
 generation integer NOT NULL CHECK(generation>0),
 run_id text NOT NULL REFERENCES runtime_runs(id),
 invocation_id text NOT NULL REFERENCES skill_invocation_admissions(invocation_id),
 proof jsonb NOT NULL,
 PRIMARY KEY(task_id,generation),
 UNIQUE(run_id)
);
CREATE TABLE skill_invocation_inputs (
 message_id text PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES skill_invocation_admissions(invocation_id),
 actor_id uuid NOT NULL REFERENCES users(id),
 request jsonb NOT NULL,
 canonical_request text NOT NULL,
 request_hash text NOT NULL CHECK(length(request_hash)=64),
 received_at timestamptz NOT NULL DEFAULT now()
);
