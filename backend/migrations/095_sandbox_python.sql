-- Explicit, single-operation Python admission uses the existing Run, source
-- fence, outbox and immutable artifact tables. Legacy inspection stays fixed.
ALTER TABLE sandbox_inspections ADD COLUMN purpose text NOT NULL DEFAULT 'technical-inspect'
 CHECK(purpose IN ('technical-inspect','python-offline'));
ALTER TABLE sandbox_inspections ADD CONSTRAINT sandbox_python_request_binding CHECK(
 purpose<>'python-offline' OR COALESCE((
  parent_run_id IS NULL AND tool_call_id IS NULL AND
  jsonb_typeof(request->'code')='string' AND octet_length(request->>'code') BETWEEN 1 AND 32768 AND
  jsonb_typeof(request->'outputs')='array' AND jsonb_array_length(request->'outputs') BETWEEN 1 AND 3 AND
  manifest->>'purpose'='python-offline' AND manifest#>>'{python,profile}'='python-offline-v1' AND
  manifest#>>'{python,codeSHA256}' ~ '^[0-9a-f]{64}$' AND manifest#>>'{python,profileDigest}' ~ '^[0-9a-f]{64}$'
 ),false));
ALTER TABLE sandbox_artifacts DROP CONSTRAINT sandbox_artifacts_output_slot_check;
ALTER TABLE sandbox_artifacts ADD CONSTRAINT sandbox_artifacts_output_slot_check
 CHECK(output_slot IN ('report','contact-sheet','result-json','result-text','result-image'));
