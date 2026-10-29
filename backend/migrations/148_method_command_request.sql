-- Preserve exact typed intent in the existing method command ledger. Old
-- rows remain NULL and cannot be represented as complete recovery proofs.
ALTER TABLE runtime_method_commands ADD COLUMN request jsonb;
ALTER TABLE runtime_method_commands ADD CONSTRAINT method_command_request_object CHECK(request IS NULL OR jsonb_typeof(request)='object');
