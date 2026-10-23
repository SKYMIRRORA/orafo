-- Extend immutable original-command recovery to native reference operations.
-- Preserve all released kinds and legacy NULL records; never infer or backfill
-- old request text from today's binding projection.
ALTER TABLE commands DROP CONSTRAINT commands_complete_request;
ALTER TABLE commands ADD CONSTRAINT commands_complete_request CHECK (
 command_request_json IS NULL OR (
  (type IN ('take.select','command.undo','comic.document.apply','interview.program.apply','longVideo.program.apply','graphic.clip.apply','take.clear','reference.bind','reference.update','reference.delete','board.item.delete') OR
   (type='entity.create' AND payload->>'type'='product' AND
    COALESCE(payload->>'id','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND
    command_request_json::jsonb->>'type'='entity.create' AND
    command_request_json::jsonb#>>'{payload,type}'='product' AND
    command_request_json::jsonb#>>'{payload,id}'=payload->>'id') IS TRUE)
  AND jsonb_typeof(command_request_json::jsonb)='object'
  AND NOT(command_request_json::jsonb ? 'editLeases')
 )
);
ALTER TABLE text_revision_admissions DROP CONSTRAINT admissions_complete_request;
ALTER TABLE text_revision_admissions ADD CONSTRAINT admissions_complete_request CHECK (
 request_json IS NULL OR (
  (request->>'type' IN ('take.select','command.undo','comic.document.apply','interview.program.apply','longVideo.program.apply','graphic.clip.apply','take.clear','reference.bind','reference.update','reference.delete','board.item.delete') OR
   (request->>'type'='entity.create' AND request#>>'{payload,type}'='product' AND
    COALESCE(request#>>'{payload,id}','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND
    request_json::jsonb->>'type'='entity.create' AND
    request_json::jsonb#>>'{payload,type}'='product' AND
    request_json::jsonb#>>'{payload,id}'=request#>>'{payload,id}') IS TRUE)
  AND jsonb_typeof(request_json::jsonb)='object'
  AND NOT(request_json::jsonb ? 'editLeases')
 )
);

-- Keep the released refusal codes and allow additional deterministic reference
-- refusals only for the three native reference operations covered above.
ALTER TABLE text_revision_admissions DROP CONSTRAINT text_revision_admissions_code_check;
ALTER TABLE text_revision_admissions ADD CONSTRAINT text_revision_admissions_code_check CHECK (
 code IN (
  'text_revision_changed','text_revision_blocked','revision_conflict','undo_conflict','constraint_violation','not_found','not_undoable','invalid_argument','no_change','text_revision_speech_link_missing','structured_script_required',
  'recipe_changed','recipe_source_changed','recipe_output_conflict','scope_mismatch','project_archived','asset_missing','checksum_mismatch',
  'paper_existing_changed','paper_existing_source_changed','paper_existing_unsupported','paper_existing_alignment_required','paper_existing_partial_segment','paper_existing_companion_changed','paper_existing_companion_conflict','paper_existing_companion_required','paper_existing_caption_conflict','paper_existing_output_conflict','track_locked','timeline_overlap','source_range_exceeded','source_precision','track_media_mismatch','story_outline_changed','story_outline_output_conflict','film_source_changed','film_step_conflict','film_step_invalid'
 ) OR (
  (request->>'type' IN ('reference.bind','reference.update','reference.delete')) IS TRUE AND
  code IN ('source_changed','source_unavailable','port_type_mismatch','control_unsupported','range_invalid','anchor_changed','confirmation_required')
 )
);
