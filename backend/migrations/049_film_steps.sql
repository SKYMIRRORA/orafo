-- Story outlines reuse the CommandLog identity/admission boundary.
ALTER TABLE commands DROP CONSTRAINT commands_semantic_request_text;
ALTER TABLE commands ADD CONSTRAINT commands_semantic_request_text CHECK (
 semantic_request IS NULL OR (type IN ('content.revision.apply','content.revision.undo','project.recipe.instantiate','paperEdit.existing.apply','paperEdit.existing.undo','script.outline.apply','script.outline.undo','film.step.apply') AND jsonb_typeof(semantic_request)='object' AND NOT semantic_request ? 'editLeases')
);
ALTER TABLE text_revision_admissions DROP CONSTRAINT text_revision_admissions_code_check;
ALTER TABLE text_revision_admissions ADD CONSTRAINT text_revision_admissions_code_check CHECK (code IN (
 'text_revision_changed','text_revision_blocked','revision_conflict','undo_conflict','constraint_violation','not_found','not_undoable','invalid_argument','no_change','text_revision_speech_link_missing','structured_script_required',
 'recipe_changed','recipe_source_changed','recipe_output_conflict','scope_mismatch','project_archived','asset_missing','checksum_mismatch',
 'paper_existing_changed','paper_existing_source_changed','paper_existing_unsupported','paper_existing_alignment_required','paper_existing_partial_segment','paper_existing_companion_changed','paper_existing_companion_conflict','paper_existing_companion_required','paper_existing_caption_conflict','paper_existing_output_conflict','track_locked','timeline_overlap','source_range_exceeded','source_precision','track_media_mismatch','story_outline_changed','story_outline_output_conflict','film_source_changed','film_step_conflict','film_step_invalid'
));

-- Accepted film admissions remain in the original Run, never a second scheduler.
CREATE TABLE runtime_film_run_admissions (
 run_id text PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 request jsonb NOT NULL CHECK(jsonb_typeof(request)='object'),
 request_hash text NOT NULL CHECK(request_hash ~ '^[a-f0-9]{64}$'),
 code text NOT NULL CHECK(code IN ('FILM_SOURCE_CHANGED','FILM_GENERATION_INVALID')),
 message text NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_film_run_admissions_scope_idx ON runtime_film_run_admissions(workspace_id,project_id,branch_id,actor_id);
CREATE INDEX commands_film_source_idx ON commands(project_id,branch_id,(payload->'request'->'source'->>'scriptDocumentId')) WHERE type='film.step.apply';