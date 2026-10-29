-- Complete original receipts for the seven existing ordinary timeline commands.
-- Preserve prior product/prop/reference/novel kinds; do not backfill old requests.
ALTER TABLE commands DROP CONSTRAINT commands_complete_request;
ALTER TABLE commands ADD CONSTRAINT commands_complete_request CHECK (
 command_request_json IS NULL OR (
  (type IN ('take.select','command.undo','comic.document.apply','interview.program.apply','longVideo.program.apply','graphic.clip.apply','take.clear','reference.bind','reference.update','reference.delete','board.item.delete','take.reuse','novel.episode.link','novel.episode.prop.reuse') OR
   (type='entity.create' AND payload->>'type'='product' AND
    COALESCE(payload->>'id','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND
    command_request_json::jsonb->>'type'='entity.create' AND command_request_json::jsonb#>>'{payload,type}'='product' AND command_request_json::jsonb#>>'{payload,id}'=payload->>'id') IS TRUE OR
   (type IN ('timeline.edit','clip.upsert','clip.replaceTake','clip.audio.fades.set','caption.upsert','caption.delete','track.update') AND command_request_json::jsonb->>'type'=type AND command_request_json::jsonb->'payload'=payload) IS TRUE OR
   (type IN ('entityDetails.save','entityDetails.confirm') AND command_request_json::jsonb->>'type'=type AND command_request_json::jsonb->'payload'=payload AND jsonb_typeof(command_request_json::jsonb#>'{scope,entityIds}')='array' AND jsonb_array_length(command_request_json::jsonb#>'{scope,entityIds}')=1 AND COALESCE(command_request_json::jsonb#>>'{scope,entityIds,0}','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND (type='entityDetails.confirm' OR payload->>'entityId'=command_request_json::jsonb#>>'{scope,entityIds,0}')) IS TRUE OR
   (prop_receipt AND type IN ('entity.create','entity.update') AND COALESCE(payload->>'id','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND (type='entity.update' OR payload->>'type'='prop')) IS TRUE)
  AND jsonb_typeof(command_request_json::jsonb)='object' AND NOT(command_request_json::jsonb ? 'editLeases')
 )
);
ALTER TABLE text_revision_admissions DROP CONSTRAINT admissions_complete_request;
ALTER TABLE text_revision_admissions ADD CONSTRAINT admissions_complete_request CHECK (
 request_json IS NULL OR (
  (request->>'type' IN ('take.select','command.undo','comic.document.apply','interview.program.apply','longVideo.program.apply','graphic.clip.apply','take.clear','reference.bind','reference.update','reference.delete','board.item.delete','take.reuse','novel.episode.link','novel.episode.prop.reuse') OR
   (request->>'type'='entity.create' AND request#>>'{payload,type}'='product' AND COALESCE(request#>>'{payload,id}','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND request_json::jsonb->>'type'='entity.create' AND request_json::jsonb#>>'{payload,type}'='product' AND request_json::jsonb#>>'{payload,id}'=request#>>'{payload,id}') IS TRUE OR
   (request->>'type' IN ('timeline.edit','clip.upsert','clip.replaceTake','clip.audio.fades.set','caption.upsert','caption.delete','track.update') AND request_json::jsonb->>'type'=request->>'type' AND request_json::jsonb->'payload'=(request->'payload')) IS TRUE OR
   (request->>'type' IN ('entityDetails.save','entityDetails.confirm') AND request_json::jsonb->>'type'=request->>'type' AND request_json::jsonb->'payload'=(request->'payload') AND jsonb_typeof(request_json::jsonb#>'{scope,entityIds}')='array' AND jsonb_array_length(request_json::jsonb#>'{scope,entityIds}')=1 AND COALESCE(request_json::jsonb#>>'{scope,entityIds,0}','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND (request->>'type'='entityDetails.confirm' OR (request->'payload')->>'entityId'=request_json::jsonb#>>'{scope,entityIds,0}')) IS TRUE OR
   (prop_receipt AND request->>'type' IN ('entity.create','entity.update') AND COALESCE(request#>>'{payload,id}','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND (request->>'type'='entity.update' OR request#>>'{payload,type}'='prop')) IS TRUE)
  AND jsonb_typeof(request_json::jsonb)='object' AND NOT(request_json::jsonb ? 'editLeases')
 )
);
