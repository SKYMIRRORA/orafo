CREATE TABLE IF NOT EXISTS runtime_runs (
 id text PRIMARY KEY, workspace_id text NOT NULL, project_id text NOT NULL, actor_id text NOT NULL,
 session_id text NOT NULL, state text NOT NULL CHECK(state IN ('queued','running','waiting_input','waiting_approval','waiting_external','pausing','paused','cancel_requested','cancelled','succeeded','failed','interrupted')),
 revision bigint NOT NULL DEFAULT 1, plan_revision bigint NOT NULL DEFAULT 1,
 control text NOT NULL DEFAULT '', reason text NOT NULL DEFAULT '', step integer NOT NULL DEFAULT 0,
 data jsonb NOT NULL, result jsonb NOT NULL DEFAULT '{}', created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS runtime_runs_project_idx ON runtime_runs(workspace_id,project_id,created_at DESC);
CREATE TABLE IF NOT EXISTS runtime_events (
 event_id text PRIMARY KEY,run_id text NOT NULL REFERENCES runtime_runs(id),seq bigint NOT NULL,event_type text NOT NULL,schema_version integer NOT NULL DEFAULT 1,
 payload jsonb NOT NULL,occurred_at timestamptz NOT NULL DEFAULT now(),UNIQUE(run_id,seq)
);
CREATE TABLE IF NOT EXISTS runtime_inputs (
 message_id text PRIMARY KEY,run_id text NOT NULL REFERENCES runtime_runs(id),kind text NOT NULL,text text NOT NULL DEFAULT '',expected_plan_revision bigint NOT NULL,
 receipt text NOT NULL DEFAULT 'received',reason text NOT NULL DEFAULT '',received_at timestamptz NOT NULL DEFAULT now(),applied_at timestamptz
);
CREATE TABLE IF NOT EXISTS runtime_outbox (
 id bigserial PRIMARY KEY,run_id text NOT NULL REFERENCES runtime_runs(id),kind text NOT NULL,message_id text NOT NULL DEFAULT '',delivered_at timestamptz,
 attempts integer NOT NULL DEFAULT 0,last_error text NOT NULL DEFAULT '',created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(run_id,kind,message_id)
);
CREATE TABLE IF NOT EXISTS runtime_attempts (
 operation_id text PRIMARY KEY,run_id text NOT NULL REFERENCES runtime_runs(id),step integer NOT NULL,status text NOT NULL,
 request jsonb NOT NULL,render jsonb NOT NULL,result jsonb NOT NULL DEFAULT '{}',error jsonb,
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),UNIQUE(run_id,step)
);
CREATE TABLE IF NOT EXISTS runtime_budget (
 operation_id text PRIMARY KEY REFERENCES runtime_attempts(operation_id),run_id text NOT NULL REFERENCES runtime_runs(id),images integer NOT NULL DEFAULT 0,
 token_limit integer NOT NULL,status text NOT NULL,actual_input_tokens integer,actual_output_tokens integer,price_certainty text NOT NULL DEFAULT 'unknown',updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS runtime_checkpoints (
 run_id text NOT NULL REFERENCES runtime_runs(id),step integer NOT NULL,snapshot jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(run_id,step)
);
CREATE TABLE IF NOT EXISTS runtime_memories (
 id text PRIMARY KEY,workspace_id text NOT NULL,project_id text NOT NULL,actor_id text NOT NULL,
 kind text NOT NULL CHECK(kind IN ('preference','lesson','reference')),predicate text NOT NULL,value text NOT NULL,
 source text NOT NULL,status text NOT NULL CHECK(status IN ('candidate','confirmed','contested','disabled','deleted')),
 revision bigint NOT NULL DEFAULT 1,supersedes text,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS runtime_memory_scope_idx ON runtime_memories(workspace_id,project_id,status);
CREATE TABLE IF NOT EXISTS runtime_prompt_revisions (
 id text NOT NULL,revision bigint NOT NULL,workspace_id text NOT NULL,project_id text NOT NULL,actor_id text NOT NULL,
 status text NOT NULL,definition jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(id,revision)
);
