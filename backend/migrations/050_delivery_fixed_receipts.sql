-- Preserve the original Go JSON bytes used by the existing CommandLog hash.
-- Do not backfill old receipts from JSONB: raw payload ordering was not retained.
ALTER TABLE commands ADD COLUMN delivery_request_json text;
ALTER TABLE commands ADD CONSTRAINT commands_delivery_request CHECK (
 delivery_request_json IS NULL OR (
  type IN ('delivery.saveDraft','delivery.freeze','delivery.seal','delivery.useDecision','delivery.revokeUseDecision','review.decide')
  AND jsonb_typeof(delivery_request_json::jsonb)='object'
  AND NOT (delivery_request_json::jsonb ? 'editLeases')
 )
);
