-- Runtime proposal facts only. Business text and CommandLog remain authoritative.
CREATE TABLE runtime_text_revision_run_admissions (
 run_id text PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 request jsonb NOT NULL CHECK (jsonb_typeof(request)='object'),
 request_hash text NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
 code text NOT NULL, message text NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE runtime_text_revision_proposals (
 id uuid PRIMARY KEY,
 run_id text NOT NULL REFERENCES runtime_runs(id),
 plan_revision bigint NOT NULL CHECK (plan_revision > 0),
 operation_id text NOT NULL REFERENCES runtime_attempts(operation_id),
 tool_call_id text NOT NULL CHECK (length(tool_call_id) BETWEEN 1 AND 200),
 selection_digest text NOT NULL CHECK (selection_digest ~ '^[0-9a-f]{64}$'),
 request_hash text NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
 preview jsonb NOT NULL CHECK (jsonb_typeof(preview)='object'),
 proposed_command jsonb NOT NULL CHECK (jsonb_typeof(proposed_command)='object'),
 bound_at timestamptz, bound_by uuid, resolution jsonb,
 CHECK ((bound_at IS NULL AND bound_by IS NULL) OR (bound_at IS NOT NULL AND bound_by IS NOT NULL)),
 CHECK (resolution IS NULL OR (bound_at IS NOT NULL AND jsonb_typeof(resolution)='object')),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (run_id,plan_revision),
 UNIQUE (run_id,plan_revision,operation_id,tool_call_id)
);
