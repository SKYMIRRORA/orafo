-- Opt-in story-short domain execution. Original objects, Runs, commands and
-- media remain in their existing authoritative tables. No legacy row rewrite.
CREATE TABLE story_method_invocation_admissions (
  invocation_id text PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id),
  project_id uuid NOT NULL REFERENCES projects(id),
  branch_id uuid NOT NULL REFERENCES branches(id),
  actor_id uuid NOT NULL REFERENCES users(id),
  canonical_request text NOT NULL,
  request_hash text NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
  state text NOT NULL CHECK (state IN ('accepted','rejected')),
  receipt jsonb NOT NULL,
  recorded_at timestamptz NOT NULL DEFAULT now(),
  CHECK (receipt->>'kind' = 'story-method-admission'),
  CHECK (receipt->>'state' = state)
);
CREATE INDEX story_method_admission_scope ON story_method_invocation_admissions(workspace_id,project_id,branch_id,actor_id,recorded_at);

CREATE TABLE story_method_invocations (
  invocation_id text PRIMARY KEY REFERENCES production_plans(id),
  admission_id text NOT NULL UNIQUE REFERENCES story_method_invocation_admissions(invocation_id),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  definition jsonb NOT NULL,
  dependency_lock jsonb NOT NULL,
  input jsonb NOT NULL,
  budget jsonb NOT NULL,
  max_concurrent integer NOT NULL CHECK (max_concurrent BETWEEN 1 AND 4),
  source_head_id uuid,
	initial_source_digest text NOT NULL CHECK (initial_source_digest ~ '^[0-9a-f]{64}$'),
  control text NOT NULL DEFAULT '' CHECK (control IN ('','pause','cancel')),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE story_method_groups (
  id uuid PRIMARY KEY,
  invocation_id text NOT NULL REFERENCES story_method_invocations(invocation_id),
  stage_key text NOT NULL CHECK (stage_key IN ('structure','direction','sample','coverage','sound-edit','package')),
  ordinal integer NOT NULL CHECK (ordinal BETWEEN 0 AND 5),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  state text NOT NULL CHECK (state IN ('blocked','waiting_input','running','waiting_review','accepted','paused','failed','unknown','cancelled')),
  blockers jsonb NOT NULL DEFAULT '[]',
  accepted_result_id uuid,
  UNIQUE(invocation_id,stage_key),
  UNIQUE(invocation_id,ordinal)
);
CREATE TABLE story_method_items (
  id uuid PRIMARY KEY,
  invocation_id text NOT NULL REFERENCES story_method_invocations(invocation_id),
  group_id uuid NOT NULL REFERENCES story_method_groups(id),
  item_key text NOT NULL,
  ordinal integer NOT NULL CHECK (ordinal >= 0),
  kind text NOT NULL,
  entity_id uuid,
  requirement_ids jsonb NOT NULL,
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  generation integer NOT NULL DEFAULT 1 CHECK (generation > 0),
  state text NOT NULL CHECK (state IN ('blocked','waiting_input','queued','running','waiting_review','accepted','paused','failed','unknown','cancelled')),
  run_id text REFERENCES runtime_runs(id),
  selected_result_id uuid,
  reason text NOT NULL DEFAULT '',
  UNIQUE(group_id,item_key)
);
CREATE TABLE story_method_actions (
  message_id uuid PRIMARY KEY,
  invocation_id text NOT NULL REFERENCES story_method_invocations(invocation_id),
  actor_id uuid NOT NULL REFERENCES users(id),
  canonical_request text NOT NULL,
  request_hash text NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
  state text NOT NULL CHECK (state IN ('received','applied','rejected')),
  receipt jsonb NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  applied_at timestamptz,
  CHECK (receipt->>'kind' = 'story-method-action-receipt'),
  CHECK (receipt->>'state' = state)
);
CREATE TABLE story_method_operations (
  id uuid PRIMARY KEY,
  invocation_id text NOT NULL REFERENCES story_method_invocations(invocation_id),
  action_id uuid NOT NULL REFERENCES story_method_actions(message_id),
  item_id uuid NOT NULL REFERENCES story_method_items(id),
  generation integer NOT NULL CHECK (generation > 0),
  kind text NOT NULL,
  command_id uuid UNIQUE,
  run_id text UNIQUE,
  canonical_request text NOT NULL,
  request_hash text NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
  source_digest text NOT NULL,
  state text NOT NULL CHECK (state IN ('prepared','running','waiting_review','succeeded','failed','unknown','cancelled')),
  result jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((command_id IS NOT NULL)::integer + (run_id IS NOT NULL)::integer = 1),
  UNIQUE(action_id,item_id,generation,kind)
);
-- Accepted and durably rejected media actions both own their derived Run ID.
-- Ordinary/other typed Run entrypoints cannot reuse a rejected method identity.
CREATE TABLE story_method_media_admissions (
  run_id text PRIMARY KEY,
  action_id uuid NOT NULL UNIQUE REFERENCES story_method_actions(message_id),
  invocation_id text NOT NULL REFERENCES story_method_invocations(invocation_id),
  request_hash text NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$')
);
CREATE TABLE story_method_item_generations (
  item_id uuid NOT NULL REFERENCES story_method_items(id),
  generation integer NOT NULL CHECK (generation > 0),
  source_digest text NOT NULL,
  operation_ids jsonb NOT NULL DEFAULT '[]',
  result_ids jsonb NOT NULL DEFAULT '[]',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY(item_id,generation)
);
CREATE TABLE story_method_source_lineage (
  id uuid PRIMARY KEY,
  invocation_id text NOT NULL REFERENCES story_method_invocations(invocation_id),
  previous_id uuid REFERENCES story_method_source_lineage(id),
  action_id uuid REFERENCES story_method_actions(message_id),
  source_id uuid REFERENCES story_method_sources(source_id),
  snapshot jsonb NOT NULL,
  snapshot_digest text NOT NULL CHECK (snapshot_digest ~ '^[0-9a-f]{64}$'),
  command_id uuid REFERENCES commands(id),
  effect_hash text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(invocation_id,action_id)
);
ALTER TABLE story_method_invocations ADD CONSTRAINT story_method_source_head_fk FOREIGN KEY(source_head_id) REFERENCES story_method_source_lineage(id);

CREATE TABLE story_method_results (
  id uuid PRIMARY KEY,
  invocation_id text NOT NULL REFERENCES story_method_invocations(invocation_id),
  group_id uuid NOT NULL REFERENCES story_method_groups(id),
  item_id uuid REFERENCES story_method_items(id),
  generation integer NOT NULL CHECK (generation > 0),
  action_id uuid NOT NULL REFERENCES story_method_actions(message_id),
  actor_id uuid NOT NULL REFERENCES users(id),
  checker_digest text NOT NULL CHECK (checker_digest ~ '^[0-9a-f]{64}$'),
  proof jsonb NOT NULL,
  reason text NOT NULL CHECK (length(btrim(reason)) > 0),
  accepted_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(action_id,group_id,item_id,generation)
);
ALTER TABLE story_method_groups ADD CONSTRAINT story_method_group_result_fk FOREIGN KEY(accepted_result_id) REFERENCES story_method_results(id);
ALTER TABLE story_method_items ADD CONSTRAINT story_method_item_result_fk FOREIGN KEY(selected_result_id) REFERENCES story_method_results(id);

CREATE TABLE story_method_budget_allocations (
  operation_id uuid PRIMARY KEY REFERENCES story_method_operations(id),
  invocation_id text NOT NULL REFERENCES story_method_invocations(invocation_id),
  allocation jsonb NOT NULL,
  actual jsonb,
  state text NOT NULL CHECK (state IN ('reserved','consumed','confirmed_unused','unknown')),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE story_method_packages (
  id uuid PRIMARY KEY,
  invocation_id text NOT NULL REFERENCES story_method_invocations(invocation_id),
  action_id uuid NOT NULL UNIQUE REFERENCES story_method_actions(message_id),
  checker_digest text NOT NULL CHECK (checker_digest ~ '^[0-9a-f]{64}$'),
  manifest jsonb NOT NULL,
  manifest_sha256 text NOT NULL CHECK (manifest_sha256 ~ '^[0-9a-f]{64}$'),
  created_at timestamptz NOT NULL DEFAULT now()
);

-- Explicit reuse keeps the original accepted sample result immutable. It does
-- not manufacture a second candidate or restart its successful Run.
CREATE TABLE story_method_result_reuses (
 item_id uuid NOT NULL REFERENCES story_method_items(id),
 generation integer NOT NULL CHECK(generation>=1),
 result_id uuid NOT NULL REFERENCES story_method_results(id),
 action_id uuid NOT NULL UNIQUE REFERENCES story_method_actions(message_id),
 PRIMARY KEY(item_id,generation)
);

-- A deliberate binding to real branch timeline/tracks and the audio object
-- created by the original entity.create command. It is not a Film origin.
CREATE TABLE story_method_edit_contexts (
 invocation_id text PRIMARY KEY REFERENCES story_method_invocations(invocation_id),
 item_id uuid NOT NULL UNIQUE REFERENCES story_method_items(id),
 action_id uuid NOT NULL UNIQUE REFERENCES story_method_actions(message_id),
 audio_entity_id uuid REFERENCES creative_entities(id),
 selection jsonb NOT NULL
);
