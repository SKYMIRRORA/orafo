-- Existing-program paper edits reuse the CommandLog identity/admission boundary.
ALTER TABLE commands DROP CONSTRAINT commands_semantic_request_text;
ALTER TABLE commands ADD CONSTRAINT commands_semantic_request_text CHECK (
 semantic_request IS NULL OR (type IN ('content.revision.apply','content.revision.undo','project.recipe.instantiate','paperEdit.existing.apply','paperEdit.existing.undo') AND jsonb_typeof(semantic_request)='object' AND NOT semantic_request ? 'editLeases')
);
ALTER TABLE text_revision_admissions DROP CONSTRAINT text_revision_admissions_code_check;
ALTER TABLE text_revision_admissions ADD CONSTRAINT text_revision_admissions_code_check CHECK (code IN (
 'text_revision_changed','text_revision_blocked','revision_conflict','undo_conflict','constraint_violation','not_found','not_undoable','invalid_argument','no_change','text_revision_speech_link_missing','structured_script_required',
 'recipe_changed','recipe_source_changed','recipe_output_conflict','scope_mismatch','project_archived','asset_missing','checksum_mismatch',
 'paper_existing_changed','paper_existing_source_changed','paper_existing_unsupported','paper_existing_alignment_required','paper_existing_partial_segment','paper_existing_companion_changed','paper_existing_companion_conflict','paper_existing_companion_required','paper_existing_caption_conflict','paper_existing_output_conflict','track_locked','timeline_overlap','source_range_exceeded','source_precision','track_media_mismatch'
));
