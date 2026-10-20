-- Experiment plans and outputs are not project documents or project assets.
-- Child work still uses runtime_runs/runtime_outbox and the creative workflow.
CREATE TABLE runtime_prompt_experiment_plans (
 id text PRIMARY KEY,
 workspace_id text NOT NULL,
 project_id text NOT NULL,
 branch_id text NOT NULL,
 actor_id text NOT NULL,
 input_hash text NOT NULL,
 payload jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_prompt_experiment_plans_scope ON runtime_prompt_experiment_plans(workspace_id,project_id,created_at DESC);
CREATE TABLE runtime_prompt_experiments (
 id text PRIMARY KEY,
 plan_id text NOT NULL UNIQUE REFERENCES runtime_prompt_experiment_plans(id),
 workspace_id text NOT NULL,
 project_id text NOT NULL,
 branch_id text NOT NULL,
 actor_id text NOT NULL,
 revision bigint NOT NULL DEFAULT 1,
 stopped boolean NOT NULL DEFAULT false,
 request_limit integer NOT NULL CHECK(request_limit BETWEEN 2 AND 32),
 output_token_limit integer NOT NULL CHECK(output_token_limit BETWEEN 2 AND 524288),
 payload jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_prompt_experiments_scope ON runtime_prompt_experiments(workspace_id,project_id,created_at DESC);
CREATE TABLE runtime_prompt_experiment_samples (
 id text PRIMARY KEY,
 experiment_id text NOT NULL REFERENCES runtime_prompt_experiments(id),
 case_id text NOT NULL,
 side text NOT NULL CHECK(side IN ('baseline','candidate')),
 repetition integer NOT NULL CHECK(repetition BETWEEN 1 AND 4),
 run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id),
 preview_id text NOT NULL REFERENCES runtime_prompt_previews(id),
 UNIQUE(experiment_id,case_id,side,repetition)
);
CREATE TABLE runtime_prompt_experiment_results (
 id text PRIMARY KEY,
 sample_id text NOT NULL REFERENCES runtime_prompt_experiment_samples(id),
 operation_id text NOT NULL UNIQUE,
 mime_type text NOT NULL CHECK(mime_type IN ('text/plain','text/markdown')),
 name text NOT NULL,
 sha256 text NOT NULL,
 size_bytes integer NOT NULL CHECK(size_bytes BETWEEN 1 AND 2097152),
 content bytea NOT NULL CHECK(octet_length(content)<=2097152),
 deleted boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_prompt_experiment_results_sample ON runtime_prompt_experiment_results(sample_id,created_at);
CREATE TABLE runtime_prompt_experiment_commands (
 id text PRIMARY KEY,
 workspace_id text NOT NULL,
 project_id text NOT NULL,
 actor_id text NOT NULL,
 experiment_id text NOT NULL,
 kind text NOT NULL,
 payload_hash text NOT NULL,
 result jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_prompt_experiment_commands_scope ON runtime_prompt_experiment_commands(workspace_id,project_id,experiment_id,created_at);
CREATE TABLE runtime_prompt_experiment_reviews (
 id text PRIMARY KEY,
 experiment_id text NOT NULL REFERENCES runtime_prompt_experiments(id),
 case_id text NOT NULL,
 repetition integer NOT NULL,
 actor_id text NOT NULL,
 revision bigint NOT NULL DEFAULT 1,
 blind boolean NOT NULL,
 a_side text NOT NULL CHECK(a_side IN ('baseline','candidate')),
 revealed_at timestamptz,
 judgment text NOT NULL DEFAULT '',
 reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(experiment_id,case_id,repetition,actor_id)
);
CREATE TABLE runtime_prompt_experiment_audit (
 id bigserial PRIMARY KEY,
 experiment_id text NOT NULL REFERENCES runtime_prompt_experiments(id),
 actor_id text NOT NULL,
 kind text NOT NULL,
 payload jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_prompt_experiment_audit_scope ON runtime_prompt_experiment_audit(experiment_id,id);
CREATE TABLE runtime_prompt_experiment_transfers (
 id text PRIMARY KEY REFERENCES runtime_prompt_experiment_commands(id),
 experiment_id text NOT NULL REFERENCES runtime_prompt_experiments(id),
 result_id text NOT NULL REFERENCES runtime_prompt_experiment_results(id),
 payload jsonb NOT NULL,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','applied','blocked')),
 attempts integer NOT NULL DEFAULT 0,
 next_attempt_at timestamptz NOT NULL DEFAULT now(),
 last_error text NOT NULL DEFAULT '',
 output_ref text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_prompt_experiment_transfers_pending ON runtime_prompt_experiment_transfers(next_attempt_at) WHERE status='pending';
