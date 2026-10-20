CREATE TABLE production_plans (
 id text PRIMARY KEY, run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id), workspace_id text NOT NULL, project_id text NOT NULL, branch_id text NOT NULL, actor_id text NOT NULL,
 revision bigint NOT NULL DEFAULT 1, spec jsonb NOT NULL, control text NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE production_plan_revisions (
 plan_id text NOT NULL REFERENCES production_plans(id), revision bigint NOT NULL, spec jsonb NOT NULL, actor_id text NOT NULL, reason text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(plan_id,revision)
);
CREATE TABLE production_tasks (
 id text PRIMARY KEY, plan_id text NOT NULL REFERENCES production_plans(id), local_id text NOT NULL, revision bigint NOT NULL DEFAULT 1, generation integer NOT NULL DEFAULT 1,
 run_id text NOT NULL REFERENCES runtime_runs(id), state text NOT NULL DEFAULT 'queued', control text NOT NULL DEFAULT '', reason text NOT NULL DEFAULT '', spec jsonb NOT NULL, frozen jsonb NOT NULL,
 assignee_id text NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(plan_id,local_id)
);
CREATE TABLE production_task_runs (
 task_id text NOT NULL REFERENCES production_tasks(id), generation integer NOT NULL, run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id), plan_revision bigint NOT NULL, spec jsonb NOT NULL, frozen jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(task_id,generation)
);
CREATE TABLE production_inputs (
 message_id text PRIMARY KEY, plan_id text NOT NULL REFERENCES production_plans(id), actor_id text NOT NULL, request_hash text NOT NULL, kind text NOT NULL, targets jsonb NOT NULL, expected_plan_revision bigint NOT NULL,
 payload jsonb NOT NULL, receipt text NOT NULL DEFAULT 'received', result jsonb NOT NULL DEFAULT '{}', received_at timestamptz NOT NULL DEFAULT now(), applied_at timestamptz
);
CREATE TABLE production_artifacts (
 id text PRIMARY KEY, task_id text NOT NULL REFERENCES production_tasks(id), generation integer NOT NULL, run_id text NOT NULL REFERENCES runtime_runs(id), kind text NOT NULL,
 refs jsonb NOT NULL DEFAULT '[]', report jsonb NOT NULL DEFAULT '{}', checks jsonb NOT NULL DEFAULT '[]', contract_passed boolean NOT NULL, source_revision bigint NOT NULL,
 disposition text NOT NULL DEFAULT 'delivered', created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(task_id,generation)
);
CREATE TABLE production_handoffs (
 id text PRIMARY KEY, task_id text NOT NULL REFERENCES production_tasks(id), generation integer NOT NULL, actor_id text NOT NULL, package jsonb NOT NULL, status text NOT NULL DEFAULT 'open',
 return_message_id text, created_at timestamptz NOT NULL DEFAULT now(), returned_at timestamptz
);
CREATE TABLE production_outbox (
 id bigserial PRIMARY KEY, plan_id text NOT NULL REFERENCES production_plans(id), message_id text NOT NULL DEFAULT '', workflow_id text NOT NULL, kind text NOT NULL,
 delivered_at timestamptz, attempts integer NOT NULL DEFAULT 0, last_error text NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(plan_id,kind,message_id,workflow_id)
);
CREATE INDEX production_plans_project ON production_plans(workspace_id,project_id,branch_id,created_at DESC);
CREATE INDEX production_tasks_plan ON production_tasks(plan_id,created_at,id);
CREATE INDEX production_inputs_pending ON production_inputs(plan_id,received_at) WHERE receipt='received';
