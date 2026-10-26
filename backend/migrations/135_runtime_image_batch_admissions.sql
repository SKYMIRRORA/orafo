-- Runtime admission receipts, never project documents or portable snapshots.
-- Capacity slots and original Run/attempt/credit holds remain their own authority.
CREATE TABLE runtime_image_batch_admissions (
 batch_id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches,
 actor_id uuid NOT NULL REFERENCES users,
 request_digest text NOT NULL CHECK(length(request_digest)=64),
 request jsonb NOT NULL,
 receipt jsonb NOT NULL,
 state text NOT NULL CHECK(state IN ('accepted','rejected')),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE runtime_image_batch_items (
 batch_id uuid NOT NULL REFERENCES runtime_image_batch_admissions,
 ordinal integer NOT NULL CHECK(ordinal BETWEEN 0 AND 3),
 run_id text NOT NULL UNIQUE REFERENCES runtime_runs,
 operation_id text NOT NULL UNIQUE,
 binding jsonb NOT NULL,
 PRIMARY KEY(batch_id,ordinal)
);
CREATE INDEX runtime_image_batch_scope ON runtime_image_batch_admissions(workspace_id,project_id,branch_id,actor_id);
