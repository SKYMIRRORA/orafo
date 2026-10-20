-- Story outlines reuse the CommandLog identity/admission boundary.
ALTER TABLE commands DROP CONSTRAINT commands_semantic_request_text;
ALTER TABLE commands ADD CONSTRAINT commands_semantic_request_text CHECK (
 semantic_request IS NULL OR (type IN ('content.revision.apply','content.revision.undo','project.recipe.instantiate','paperEdit.existing.apply','paperEdit.existing.undo','script.outline.apply','script.outline.undo') AND jsonb_typeof(semantic_request)='object' AND NOT semantic_request ? 'editLeases')
);
ALTER TABLE text_revision_admissions DROP CONSTRAINT text_revision_admissions_code_check;
ALTER TABLE text_revision_admissions ADD CONSTRAINT text_revision_admissions_code_check CHECK (code IN (
 'text_revision_changed','text_revision_blocked','revision_conflict','undo_conflict','constraint_violation','not_found','not_undoable','invalid_argument','no_change','text_revision_speech_link_missing','structured_script_required',
 'recipe_changed','recipe_source_changed','recipe_output_conflict','scope_mismatch','project_archived','asset_missing','checksum_mismatch',
 'paper_existing_changed','paper_existing_source_changed','paper_existing_unsupported','paper_existing_alignment_required','paper_existing_partial_segment','paper_existing_companion_changed','paper_existing_companion_conflict','paper_existing_companion_required','paper_existing_caption_conflict','paper_existing_output_conflict','track_locked','timeline_overlap','source_range_exceeded','source_precision','track_media_mismatch','story_outline_changed','story_outline_output_conflict'
));

-- Merge into the next coordinated story migration. Not a formal migration.
-- Accepted admissions are derived from the immutable request in runtime_runs;
-- this table retains only confirmed, durable creation rejections.
CREATE TABLE runtime_story_outline_run_admissions (
  run_id text PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces(id),
  project_id uuid NOT NULL REFERENCES projects(id),
  branch_id uuid NOT NULL REFERENCES branches(id),
  actor_id uuid NOT NULL REFERENCES users(id),
  request jsonb NOT NULL CHECK (jsonb_typeof(request)='object'),
  request_hash text NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
  code text NOT NULL CHECK (code IN ('STORY_OUTLINE_SOURCE_CONFLICT','STORY_OUTLINE_CONTEXT_TOO_LARGE')),
  message text NOT NULL,
  recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_story_outline_admissions_scope_idx ON runtime_story_outline_run_admissions(workspace_id,project_id,branch_id,actor_id);

-- A typed immutable proposal is a candidate, never another run state machine.
-- IDs come from the server's original run/operation/tool identity, not the model.
CREATE TABLE runtime_story_outline_proposals (
  id uuid PRIMARY KEY,
  run_id text NOT NULL REFERENCES runtime_runs(id),
  workspace_id uuid NOT NULL REFERENCES workspaces(id),
  project_id uuid NOT NULL REFERENCES projects(id),
  branch_id uuid NOT NULL REFERENCES branches(id),
  actor_id uuid NOT NULL REFERENCES users(id),
  plan_revision bigint NOT NULL CHECK (plan_revision > 0),
  operation_id text NOT NULL REFERENCES runtime_attempts(operation_id),
  tool_call_id text NOT NULL CHECK (length(tool_call_id) BETWEEN 1 AND 200),
  input_digest text NOT NULL CHECK (input_digest ~ '^[a-f0-9]{64}$'),
  request_hash text NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
  input jsonb NOT NULL CHECK (jsonb_typeof(input)='object'),
  proposal jsonb NOT NULL CHECK (jsonb_typeof(proposal)='object'),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(run_id,plan_revision),
  UNIQUE(operation_id,tool_call_id)
);
CREATE INDEX runtime_story_outline_proposals_scope_idx ON runtime_story_outline_proposals(workspace_id,project_id,branch_id,actor_id);

-- Proposal queries show real applied groups without mutating the original proposal.
CREATE INDEX commands_story_outline_proposal_idx ON commands (
 workspace_id,project_id,branch_id,actor_id,
 (payload->'request'->'proposal'->>'runId'),
 (payload->'request'->'proposal'->>'proposalId'),created_at,id
) WHERE type='script.outline.apply';
