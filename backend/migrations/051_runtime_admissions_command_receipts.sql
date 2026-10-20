-- Opt-in protected-image creation. Old generic Runs remain unverifiable.
CREATE TABLE runtime_run_admissions (
 run_id text PRIMARY KEY,
 profile text NOT NULL CHECK (profile='protected-image-edit'),
 workspace_id uuid NOT NULL, project_id uuid NOT NULL, branch_id uuid NOT NULL, actor_id uuid NOT NULL,
 request_json text NOT NULL CHECK (jsonb_typeof(request_json::jsonb)='object'),
 request_hash text NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
 state text NOT NULL CHECK (state IN ('accepted','rejected')),
 frozen_image_edit jsonb,
 input_digest text NOT NULL DEFAULT '',
 code text NOT NULL, message text NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now(),
 CHECK ((state='accepted' AND frozen_image_edit IS NOT NULL AND input_digest ~ '^[a-f0-9]{64}$' AND code='RUN_ACCEPTED')
 OR (state='rejected' AND frozen_image_edit IS NULL AND input_digest='' AND code IN ('IMAGE_EDIT_SOURCE_CHANGED','IMAGE_EDIT_INVALID')))
);
-- These exact bytes produced the existing fingerprint. Never reconstruct from JSONB.
ALTER TABLE commands ADD COLUMN command_request_json text;
ALTER TABLE commands ADD CONSTRAINT commands_complete_request CHECK (
 command_request_json IS NULL OR (type IN ('take.select','command.undo') AND
 jsonb_typeof(command_request_json::jsonb)='object' AND NOT(command_request_json::jsonb ? 'editLeases'))
);
ALTER TABLE text_revision_admissions ADD COLUMN request_json text;
ALTER TABLE text_revision_admissions ADD CONSTRAINT admissions_complete_request CHECK (
 request_json IS NULL OR (request->>'type' IN ('take.select','command.undo') AND
 jsonb_typeof(request_json::jsonb)='object' AND NOT(request_json::jsonb ? 'editLeases'))
);
