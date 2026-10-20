-- Character asset packages use the existing Production parent/outbox and Run
-- lineage. This migration creates no alternate scheduler or provider queue.
CREATE TABLE character_method_admissions (
 invocation_id text PRIMARY KEY, workspace_id text NOT NULL, project_id text NOT NULL,
 branch_id text NOT NULL, actor_id text NOT NULL, canonical_request text NOT NULL,
 request_hash text NOT NULL, state text NOT NULL CHECK(state IN('accepted','rejected')),
 receipt jsonb NOT NULL, recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE character_method_invocations (
 invocation_id text PRIMARY KEY REFERENCES production_plans(id),
 admission_id text NOT NULL UNIQUE REFERENCES character_method_admissions(invocation_id),
 definition jsonb NOT NULL, dependency_lock jsonb NOT NULL, initial_plan jsonb NOT NULL,
 source jsonb NOT NULL, source_digest text NOT NULL, source_request jsonb NOT NULL,
 input jsonb NOT NULL, used_budget jsonb NOT NULL DEFAULT '{}',
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 stage text NOT NULL DEFAULT 'identity' CHECK(stage IN('identity','direction','view-plan','images','consistency','package','complete')),
 state text NOT NULL DEFAULT 'waiting_input', reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE character_method_source_lineage (
 id text PRIMARY KEY, invocation_id text NOT NULL REFERENCES character_method_invocations(invocation_id),
 ordinal integer NOT NULL CHECK(ordinal>0), source jsonb NOT NULL, source_digest text NOT NULL,
 source_request jsonb NOT NULL, command_id uuid, action_id text NOT NULL DEFAULT '',
 recorded_at timestamptz NOT NULL DEFAULT now(), UNIQUE(invocation_id,ordinal)
);
CREATE TABLE character_method_actions (
 message_id text PRIMARY KEY, invocation_id text NOT NULL REFERENCES character_method_invocations(invocation_id),
 actor_id text NOT NULL, kind text NOT NULL, canonical_request text NOT NULL, request_hash text NOT NULL,
 state text NOT NULL CHECK(state IN('received','applied','rejected')),
 operation_id text NOT NULL UNIQUE, command_id uuid UNIQUE, command jsonb,
 receipt jsonb NOT NULL, received_at timestamptz NOT NULL DEFAULT now(), applied_at timestamptz
);
CREATE TABLE character_method_items (
 id text PRIMARY KEY, invocation_id text NOT NULL REFERENCES character_method_invocations(invocation_id),
 kind text NOT NULL CHECK(kind IN('identity-proposal','direction','view')), item_key text NOT NULL,
 spec jsonb NOT NULL, generation integer NOT NULL DEFAULT 1 CHECK(generation>0),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0), state text NOT NULL DEFAULT 'waiting_input',
 reason text NOT NULL DEFAULT '', redo_note text NOT NULL DEFAULT '', ordinal integer NOT NULL,
 UNIQUE(invocation_id,kind,item_key)
);
-- Rejected media admission also permanently reserves its derived Run identity.
CREATE TABLE character_method_media_admissions (
 run_id text PRIMARY KEY, message_id text NOT NULL UNIQUE REFERENCES character_method_actions(message_id),
 invocation_id text NOT NULL REFERENCES character_method_invocations(invocation_id),
 state text NOT NULL CHECK(state IN('applied','rejected')), recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE character_method_generations (
 item_id text NOT NULL REFERENCES character_method_items(id), generation integer NOT NULL CHECK(generation>0),
 invocation_id text NOT NULL REFERENCES character_method_invocations(invocation_id),
 operation_id text NOT NULL UNIQUE, action_id text NOT NULL UNIQUE REFERENCES character_method_actions(message_id),
 run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id), source_digest text NOT NULL,
 frozen jsonb NOT NULL, state text NOT NULL DEFAULT 'queued',
 candidate jsonb, reason text NOT NULL DEFAULT '', local_registered boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz,
 PRIMARY KEY(item_id,generation)
);
CREATE TABLE character_method_direction_selections (
 invocation_id text PRIMARY KEY REFERENCES character_method_invocations(invocation_id),
 action_id text NOT NULL UNIQUE REFERENCES character_method_actions(message_id),
 item_id text NOT NULL, generation integer NOT NULL, selection jsonb NOT NULL,
 FOREIGN KEY(item_id,generation) REFERENCES character_method_generations(item_id,generation),
 selected_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE character_method_view_plans (
 invocation_id text PRIMARY KEY REFERENCES character_method_invocations(invocation_id),
 action_id text NOT NULL UNIQUE REFERENCES character_method_actions(message_id),
 digest text NOT NULL, plan jsonb NOT NULL, confirmed_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE character_method_reviews (
 id text PRIMARY KEY, invocation_id text NOT NULL REFERENCES character_method_invocations(invocation_id),
 action_id text NOT NULL UNIQUE REFERENCES character_method_actions(message_id),
 item_id text NOT NULL, generation integer NOT NULL, reviewer_id text NOT NULL,
 decision text NOT NULL CHECK(decision IN('accepted','rejected')), review jsonb NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now(), UNIQUE(item_id,generation),
 FOREIGN KEY(item_id,generation) REFERENCES character_method_generations(item_id,generation)
);
CREATE TABLE character_method_packages (
 id text PRIMARY KEY, invocation_id text NOT NULL UNIQUE REFERENCES character_method_invocations(invocation_id),
 action_id text NOT NULL UNIQUE REFERENCES character_method_actions(message_id),
 workspace_id text NOT NULL, project_id text NOT NULL, branch_id text NOT NULL, character_id uuid NOT NULL,
 name text NOT NULL, version text NOT NULL, manifest jsonb NOT NULL, manifest_digest text NOT NULL,
 asset_id uuid NOT NULL REFERENCES assets(id), sha256 text NOT NULL, size bigint NOT NULL CHECK(size>0),
 published_by text NOT NULL, published_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(project_id,branch_id,character_id,name,version)
);
CREATE INDEX character_method_admissions_scope ON character_method_admissions(workspace_id,project_id,branch_id,recorded_at DESC);
CREATE INDEX character_method_actions_parent ON character_method_actions(invocation_id,received_at,message_id);
CREATE INDEX character_method_items_parent ON character_method_items(invocation_id,kind,ordinal,id);
CREATE INDEX character_method_generations_parent ON character_method_generations(invocation_id,state,created_at);
CREATE INDEX character_method_packages_scope ON character_method_packages(workspace_id,project_id,branch_id,published_at DESC);

-- Complete original reuse evidence stays private to this adapter. The ordinary
-- commands_complete_request constraint remains unchanged. Never backfill history.
CREATE TABLE character_method_reuse_requests (
 command_id uuid PRIMARY KEY REFERENCES commands(id),
 package_id text NOT NULL REFERENCES character_method_packages(id),
 canonical_request text NOT NULL CHECK(jsonb_typeof(canonical_request::jsonb)='object' AND NOT(canonical_request::jsonb ? 'editLeases')),
 recorded_at timestamptz NOT NULL DEFAULT now()
);
