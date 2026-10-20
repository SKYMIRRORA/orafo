-- Comic heads remain original creative_entities. Only original audit and lease allowlists extend.
ALTER TABLE commands DROP CONSTRAINT commands_complete_request;
ALTER TABLE commands ADD CONSTRAINT commands_complete_request CHECK (
 command_request_json IS NULL OR (
  (type IN ('take.select','command.undo','comic.document.apply') OR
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
  (request->>'type' IN ('take.select','command.undo','comic.document.apply') OR
   (request->>'type'='entity.create' AND request#>>'{payload,type}'='product' AND
    COALESCE(request#>>'{payload,id}','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND
    request_json::jsonb->>'type'='entity.create' AND
    request_json::jsonb#>>'{payload,type}'='product' AND
    request_json::jsonb#>>'{payload,id}'=request#>>'{payload,id}') IS TRUE)
  AND jsonb_typeof(request_json::jsonb)='object'
  AND NOT(request_json::jsonb ? 'editLeases')
 )
);

ALTER TABLE edit_leases DROP CONSTRAINT edit_leases_resource_kind_check;
ALTER TABLE edit_leases ADD CONSTRAINT edit_leases_resource_kind_check CHECK(resource_kind IN ('timeline','mask','document'));
ALTER TABLE edit_takeover_requests DROP CONSTRAINT edit_takeover_requests_resource_kind_check;
ALTER TABLE edit_takeover_requests ADD CONSTRAINT edit_takeover_requests_resource_kind_check CHECK(resource_kind IN ('timeline','mask','document'));
