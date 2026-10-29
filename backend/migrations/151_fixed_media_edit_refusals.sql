-- Preserve every released refusal rule, then narrowly admit the new original
-- clip.replaceTake proof families. This does not authorize new command types.
ALTER TABLE text_revision_admissions DROP CONSTRAINT text_revision_admissions_code_check;
ALTER TABLE text_revision_admissions ADD CONSTRAINT text_revision_admissions_code_check CHECK (
 code IN (
  'text_revision_changed','text_revision_blocked','revision_conflict','undo_conflict','constraint_violation','not_found','not_undoable','invalid_argument','no_change','text_revision_speech_link_missing','structured_script_required',
  'recipe_changed','recipe_source_changed','recipe_output_conflict','scope_mismatch','project_archived','asset_missing','checksum_mismatch',
  'paper_existing_changed','paper_existing_source_changed','paper_existing_unsupported','paper_existing_alignment_required','paper_existing_partial_segment','paper_existing_companion_changed','paper_existing_companion_conflict','paper_existing_companion_required','paper_existing_caption_conflict','paper_existing_output_conflict','track_locked','timeline_overlap','source_range_exceeded','source_precision','track_media_mismatch','story_outline_changed','story_outline_output_conflict','film_source_changed','film_step_conflict','film_step_invalid'
 ) OR (
  (request->>'type' IN ('reference.bind','reference.update','reference.delete')) IS TRUE
  AND code IN ('source_changed','source_unavailable','port_type_mismatch','control_unsupported','range_invalid','anchor_changed','confirmation_required')
 ) OR (
  (request->>'type'='clip.replaceTake' AND request->'payload' ? 'changeSet') IS TRUE
  AND code IN ('unsupported_operation','changeset_unsupported')
 ) OR (
  (request->>'type'='clip.replaceTake' AND request->'payload' ? 'mediaReview') IS TRUE
  AND code IN ('media_review_invalid','media_review_conflict','media_review_source_changed','media_review_range_uncovered','media_review_source_unavailable','media_review_source_too_large','media_review_source_busy')
 )
);
