-- The ordinary delivery workbench edits only the existing Brief document before
-- selecting fixed outputs. Preserve its exact original request for GET-only
-- recovery; do not expand this column to arbitrary command families.
ALTER TABLE commands DROP CONSTRAINT commands_delivery_request;
ALTER TABLE commands ADD CONSTRAINT commands_delivery_request CHECK (
 delivery_request_json IS NULL OR (
  type IN ('brief.updateDocument','delivery.saveDraft','delivery.freeze','delivery.seal','delivery.useDecision','delivery.revokeUseDecision','review.decide')
  AND jsonb_typeof(delivery_request_json::jsonb)='object'
  AND NOT (delivery_request_json::jsonb ? 'editLeases')
 )
);
