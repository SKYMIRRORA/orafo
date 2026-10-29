-- A dedicated contract on the original Production/Run state machines.
CREATE TABLE IF NOT EXISTS collaboration_prepares (
 command_id text PRIMARY KEY, workspace_id text NOT NULL, project_id text NOT NULL,
 branch_id text NOT NULL, actor_id text NOT NULL, request_hash text NOT NULL,
 input_digest text NOT NULL, data jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS collaboration_plans (
 plan_id text PRIMARY KEY REFERENCES production_plans(id), prepare_id text NOT NULL REFERENCES collaboration_prepares(command_id),
 admitted jsonb NOT NULL, used_calls integer NOT NULL DEFAULT 0, reserved_tokens bigint NOT NULL DEFAULT 0,
 reserved_credits bigint NOT NULL DEFAULT 0, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS collaboration_contexts (
 run_id text PRIMARY KEY REFERENCES runtime_runs(id), plan_id text NOT NULL REFERENCES collaboration_plans(plan_id),
 task_id text NOT NULL REFERENCES production_tasks(id), generation integer NOT NULL,
 input_digest text NOT NULL, context jsonb NOT NULL, result jsonb, result_step integer,
 UNIQUE(task_id,generation)
);
CREATE TABLE IF NOT EXISTS collaboration_call_reservations (
 operation_id text PRIMARY KEY, plan_id text NOT NULL REFERENCES collaboration_plans(plan_id),
 run_id text NOT NULL REFERENCES runtime_runs(id), input_tokens integer NOT NULL,
 output_tokens integer NOT NULL, credits bigint NOT NULL, request_sha256 text NOT NULL, render_sha256 text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS collaboration_tool_admission_outbox (
 child_run_id text PRIMARY KEY, parent_run_id text NOT NULL REFERENCES runtime_runs(id),
 plan_id text NOT NULL REFERENCES collaboration_plans(plan_id), name text NOT NULL,
 request_hash text NOT NULL, intent jsonb NOT NULL, state text NOT NULL DEFAULT 'planned',
 stop_proven boolean NOT NULL DEFAULT false, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS collaboration_tool_receipts (
 run_id text NOT NULL REFERENCES runtime_runs(id), step integer NOT NULL, call_id text NOT NULL,
 name text NOT NULL, request_hash text NOT NULL, child_run_id text NOT NULL DEFAULT '',
 state text NOT NULL DEFAULT 'claimed', result jsonb, result_sha256 text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(), completed_at timestamptz,
 PRIMARY KEY(run_id,step,call_id)
);
CREATE INDEX IF NOT EXISTS collaboration_context_plan ON collaboration_contexts(plan_id,task_id,generation);
