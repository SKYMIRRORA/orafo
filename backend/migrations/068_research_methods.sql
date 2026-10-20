-- Research writing retains one original Production parent and Creative Run
-- scheduler. These tables store scoped input/proof, not another task queue.
CREATE TABLE research_method_admissions (
 invocation_id text PRIMARY KEY, workspace_id text NOT NULL, project_id text NOT NULL,
 branch_id text NOT NULL, actor_id text NOT NULL, canonical_request text NOT NULL,
 request_hash text NOT NULL CHECK(length(request_hash)=64),
 state text NOT NULL CHECK(state IN('accepted','rejected')), receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE research_method_invocations (
 invocation_id text PRIMARY KEY REFERENCES production_plans(id),
 admission_id text NOT NULL UNIQUE REFERENCES research_method_admissions(invocation_id),
 definition jsonb NOT NULL, dependency_lock jsonb NOT NULL, initial_plan jsonb NOT NULL,
 current_plan jsonb NOT NULL, source_preview jsonb NOT NULL,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0), records_revision bigint NOT NULL DEFAULT 1 CHECK(records_revision>0),
 stage text NOT NULL DEFAULT 'claims' CHECK(stage IN('sources','claims','outline','draft','check-translate','package','complete')),
 state text NOT NULL DEFAULT 'waiting_input', reason text NOT NULL DEFAULT '',
 lifecycle text NOT NULL DEFAULT 'active' CHECK(lifecycle IN('active','ending','ended','complete')),
 working_state jsonb NOT NULL, working_digest text NOT NULL CHECK(length(working_digest)=64),
 used_budget jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE research_method_actions (
 message_id text PRIMARY KEY, invocation_id text NOT NULL REFERENCES research_method_invocations(invocation_id),
 actor_id text NOT NULL, kind text NOT NULL, canonical_request text NOT NULL,
 request_hash text NOT NULL CHECK(length(request_hash)=64),
 state text NOT NULL CHECK(state IN('received','applied','rejected')),
 operation_id text NOT NULL UNIQUE, command_id uuid UNIQUE, command jsonb,
 receipt jsonb NOT NULL, recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE research_method_revisions (
 invocation_id text NOT NULL REFERENCES research_method_invocations(invocation_id),
 revision bigint NOT NULL CHECK(revision>0), action_id text REFERENCES research_method_actions(message_id),
 current_plan jsonb NOT NULL, source_preview jsonb NOT NULL, working_state jsonb NOT NULL,
 working_digest text NOT NULL CHECK(length(working_digest)=64), recorded_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(invocation_id,revision)
);
CREATE TABLE research_method_budget_allocations (
 operation_id text PRIMARY KEY, invocation_id text NOT NULL REFERENCES research_method_invocations(invocation_id),
 action_id text REFERENCES research_method_actions(message_id), allocation jsonb NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE research_method_model_admissions (
 run_id text PRIMARY KEY, message_id text NOT NULL UNIQUE REFERENCES research_method_actions(message_id),
 invocation_id text NOT NULL REFERENCES research_method_invocations(invocation_id),
 state text NOT NULL CHECK(state IN('applied','rejected')), recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE research_method_generations (
 item_id text NOT NULL, generation integer NOT NULL CHECK(generation>0),
 invocation_id text NOT NULL REFERENCES research_method_invocations(invocation_id),
 action_id text NOT NULL UNIQUE REFERENCES research_method_actions(message_id),
 operation_id text NOT NULL UNIQUE, run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id),
 task_key text NOT NULL, frozen jsonb NOT NULL, source_digest text NOT NULL,
 state text NOT NULL DEFAULT 'queued', candidate jsonb, reason text NOT NULL DEFAULT '',
 local_registered boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz,
 PRIMARY KEY(item_id,generation)
);
CREATE TABLE research_method_packages (
 id text PRIMARY KEY, invocation_id text NOT NULL REFERENCES research_method_invocations(invocation_id),
 action_id text NOT NULL UNIQUE REFERENCES research_method_actions(message_id),
 workspace_id text NOT NULL, project_id text NOT NULL, branch_id text NOT NULL,
 name text NOT NULL, version text NOT NULL, manifest jsonb NOT NULL,
 manifest_digest text NOT NULL CHECK(length(manifest_digest)=64),
 asset_id uuid NOT NULL REFERENCES assets(id), sha256 text NOT NULL CHECK(length(sha256)=64), size bigint NOT NULL CHECK(size>0),
 published_by text NOT NULL, published_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(invocation_id,name,version)
);
CREATE INDEX research_method_admissions_scope ON research_method_admissions(workspace_id,project_id,branch_id,recorded_at DESC,invocation_id);
CREATE INDEX research_method_actions_parent ON research_method_actions(invocation_id,recorded_at,message_id);
CREATE INDEX research_method_generations_parent ON research_method_generations(invocation_id,state,created_at);
