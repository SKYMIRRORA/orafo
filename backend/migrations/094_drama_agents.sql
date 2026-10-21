-- Domain metadata only. Production owns task/run/generation and Runtime owns usage.
CREATE TABLE drama_agent_prepares (
 command_id text PRIMARY KEY, actor_id text NOT NULL, workspace_id text NOT NULL,
 project_id text NOT NULL, branch_id text NOT NULL, request_hash text NOT NULL,
 request jsonb NOT NULL, snapshot jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE drama_agent_plan_bindings (
 plan_id text PRIMARY KEY REFERENCES production_plans(id), request_hash text NOT NULL,
 prepare_command_id text NOT NULL UNIQUE REFERENCES drama_agent_prepares(command_id),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE drama_agent_task_bindings (
 task_id text NOT NULL, generation integer NOT NULL CHECK(generation>0),
 role_id text NOT NULL, task_type text NOT NULL, input_digest text NOT NULL CHECK(input_digest ~ '^[a-f0-9]{64}$'),
 binding jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(task_id,generation),
 FOREIGN KEY(task_id,generation) REFERENCES production_task_runs(task_id,generation)
);
CREATE TABLE drama_agent_tool_calls (
 task_id text NOT NULL, generation integer NOT NULL, call_id text NOT NULL,
 operation_id text NOT NULL, model_attempt_operation_id text NOT NULL REFERENCES runtime_attempts(operation_id),
 args_digest text NOT NULL, input_digest text NOT NULL, request jsonb NOT NULL,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','succeeded','failed')),
 result jsonb, error jsonb, created_at timestamptz NOT NULL DEFAULT now(), completed_at timestamptz,
 PRIMARY KEY(task_id,generation,call_id),
 FOREIGN KEY(task_id,generation) REFERENCES drama_agent_task_bindings(task_id,generation),
 CHECK ((status='pending') = (completed_at IS NULL)),
 CHECK (status<>'succeeded' OR result IS NOT NULL),
 CHECK (status<>'failed' OR error IS NOT NULL)
);
CREATE TABLE drama_agent_proposals (
 id text PRIMARY KEY, task_id text NOT NULL, generation integer NOT NULL,
 call_id text NOT NULL, operation_id text NOT NULL, input_digest text NOT NULL,
 payload jsonb NOT NULL, payload_digest text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(task_id,generation,call_id),
 FOREIGN KEY(task_id,generation) REFERENCES drama_agent_task_bindings(task_id,generation)
);
CREATE TABLE drama_agent_commands (
 command_id text PRIMARY KEY, plan_id text NOT NULL REFERENCES production_plans(id),
 actor_id text NOT NULL, method text NOT NULL, request_hash text NOT NULL, request jsonb NOT NULL,
 receipt jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE drama_agent_handoff_events (
 id text PRIMARY KEY, offer_id text NOT NULL, plan_id text NOT NULL REFERENCES production_plans(id),
 producer_task_id text NOT NULL, producer_generation integer NOT NULL,
 recipient_task_id text NOT NULL, recipient_generation integer NOT NULL,
 artifact_id text NOT NULL REFERENCES production_artifacts(id), purpose text NOT NULL,
 action text NOT NULL CHECK(action IN ('offer','validate','accept_for_context','reject')),
 command_id text NOT NULL UNIQUE REFERENCES drama_agent_commands(command_id),
 receipt jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(producer_task_id,producer_generation) REFERENCES production_task_runs(task_id,generation),
 FOREIGN KEY(recipient_task_id,recipient_generation) REFERENCES production_task_runs(task_id,generation),
 CHECK(purpose IN ('candidate_for_review','diagnostic_reference'))
);
CREATE UNIQUE INDEX drama_agent_handoff_offer_identity ON drama_agent_handoff_events
 (producer_task_id,producer_generation,artifact_id,recipient_task_id,recipient_generation,purpose) WHERE action='offer';
CREATE INDEX drama_agent_handoff_history ON drama_agent_handoff_events(offer_id,created_at);
CREATE TABLE drama_agent_findings (
 id text PRIMARY KEY, task_id text NOT NULL, generation integer NOT NULL,
 artifact_id text NOT NULL REFERENCES production_artifacts(id), local_id text NOT NULL,
 finding jsonb NOT NULL, finding_digest text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(task_id,generation,local_id),
 FOREIGN KEY(task_id,generation) REFERENCES drama_agent_task_bindings(task_id,generation)
);
CREATE TABLE drama_agent_reworks (
 id text PRIMARY KEY, command_id text NOT NULL UNIQUE REFERENCES drama_agent_commands(command_id),
 task_id text NOT NULL, generation integer NOT NULL, input_digest text NOT NULL,
 finding_ids jsonb NOT NULL, receipt jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(task_id,generation) REFERENCES drama_agent_task_bindings(task_id,generation)
);
CREATE TABLE drama_agent_finding_reviews (
 id text PRIMARY KEY, finding_id text NOT NULL REFERENCES drama_agent_findings(id),
 reviewer_task_id text NOT NULL, reviewer_generation integer NOT NULL,
 artifact_id text NOT NULL REFERENCES production_artifacts(id),
 decision jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(finding_id,reviewer_task_id,reviewer_generation),
 FOREIGN KEY(reviewer_task_id,reviewer_generation) REFERENCES drama_agent_task_bindings(task_id,generation)
);
