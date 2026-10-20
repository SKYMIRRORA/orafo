CREATE TABLE creative_decision_requests (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL,
 plan_id text NOT NULL REFERENCES production_plans(id), task_id text NOT NULL REFERENCES production_tasks(id),
 generation integer NOT NULL CHECK(generation>0), matter text NOT NULL CHECK(matter IN ('visual.palette','visual.lighting')),
 revision bigint NOT NULL CHECK(revision>0), data jsonb NOT NULL,
 UNIQUE(task_id,generation,matter)
);
CREATE TABLE creative_decision_receipts (
 message_id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL, actor_id uuid NOT NULL,
 request_id uuid NOT NULL, canonical_request text NOT NULL, request_hash text NOT NULL CHECK(length(request_hash)=64),
 state text NOT NULL CHECK(state IN ('accepted','rejected')), receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX creative_decision_scope ON creative_decision_requests(workspace_id,project_id,branch_id,id);
CREATE TABLE creative_decision_consumptions (
 operation_id text NOT NULL, request_id uuid NOT NULL REFERENCES creative_decision_requests(id),
 run_id text NOT NULL, proof jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(operation_id,request_id)
);
