-- Method receipts and editorial audit only; original domain rows hold the program.
-- Extend the existing complete original-command receipt allowlist without
-- changing or backfilling any historical request or receipt.
ALTER TABLE commands DROP CONSTRAINT commands_complete_request;
ALTER TABLE commands ADD CONSTRAINT commands_complete_request CHECK (
 command_request_json IS NULL OR (
  (type IN ('take.select','command.undo','comic.document.apply','interview.program.apply') OR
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
  (request->>'type' IN ('take.select','command.undo','comic.document.apply','interview.program.apply') OR
   (request->>'type'='entity.create' AND request#>>'{payload,type}'='product' AND
    COALESCE(request#>>'{payload,id}','') ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$' AND
    request_json::jsonb->>'type'='entity.create' AND
    request_json::jsonb#>>'{payload,type}'='product' AND
    request_json::jsonb#>>'{payload,id}'=request#>>'{payload,id}') IS TRUE)
  AND jsonb_typeof(request_json::jsonb)='object'
  AND NOT(request_json::jsonb ? 'editLeases')
 )
);
CREATE TABLE interview_method_admissions (
 invocation_id text PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL,
 branch_id uuid NOT NULL, actor_id uuid NOT NULL, canonical_request text NOT NULL,
 request_hash text NOT NULL, state text NOT NULL CHECK(state IN('accepted','rejected')),
 receipt jsonb NOT NULL, recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE interview_method_invocations (
 invocation_id text PRIMARY KEY REFERENCES interview_method_admissions(invocation_id),
 run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id), frozen jsonb NOT NULL,
 candidate jsonb, draft jsonb, draft_revision bigint NOT NULL DEFAULT 0,
 reviewed_digest text NOT NULL DEFAULT '', reviewed_checks_digest text NOT NULL DEFAULT '', reviewed_actor uuid,
 command_id uuid UNIQUE, package_command_id uuid UNIQUE, adopted_result jsonb, program_branch_id uuid UNIQUE,
 reason text NOT NULL DEFAULT '', control text NOT NULL DEFAULT '' CHECK(control IN('','pause','cancel')),
 revision bigint NOT NULL DEFAULT 1, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE interview_method_actions (
 message_id text PRIMARY KEY, invocation_id text NOT NULL REFERENCES interview_method_invocations(invocation_id),
 actor_id uuid NOT NULL, kind text NOT NULL CHECK(kind IN('save','review','adopt','pause','resume','cancel')),
 canonical_request text NOT NULL, request_hash text NOT NULL,
 state text NOT NULL CHECK(state IN('applied','rejected')), receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);

-- Immutable method admission and the original worker job commit together.
CREATE TABLE interview_method_audio_actions (
 operation_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES interview_method_invocations(invocation_id),
 actor_id uuid NOT NULL,
 sequence_key text NOT NULL CHECK(sequence_key IN('program','e1','e2','e3')),
 canonical_request text NOT NULL,
 request_hash text NOT NULL,
 state text NOT NULL CHECK(state IN('accepted','rejected')),
 job_id uuid UNIQUE REFERENCES media_exports(id) DEFERRABLE INITIALLY DEFERRED,
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL,
 CHECK((state='accepted')=(job_id IS NOT NULL))
);

CREATE TABLE interview_method_audio_reviews (
 operation_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES interview_method_invocations(invocation_id),
 actor_id uuid NOT NULL,
 audio_operation_id uuid NOT NULL REFERENCES interview_method_audio_actions(operation_id),
 canonical_request text NOT NULL,
 request_hash text NOT NULL,
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL
);

CREATE TABLE interview_method_cover_jobs (
 operation_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES interview_method_invocations(invocation_id),
 run_id text NOT NULL UNIQUE REFERENCES runtime_runs(id),
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL,
 state text NOT NULL CHECK(state IN('queued','running','unknown','delivered','cancelled')),
 candidate jsonb,
 CHECK((state='delivered')=(candidate IS NOT NULL))
);

CREATE TABLE interview_method_cover_reviews (
 operation_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES interview_method_invocations(invocation_id),
 cover_operation_id uuid NOT NULL REFERENCES interview_method_cover_jobs(operation_id),
 canonical_request text NOT NULL,
 request_hash text NOT NULL,
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL
);

-- The original asset.import, this full receipt and parent completion commit together.
CREATE TABLE interview_method_packages (
 operation_id uuid PRIMARY KEY,
 invocation_id text NOT NULL UNIQUE REFERENCES interview_method_invocations(invocation_id),
 command_id uuid NOT NULL UNIQUE REFERENCES commands(id),
 canonical_request text NOT NULL,
 request_hash text NOT NULL,
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL
);

-- Explicit failed publication attempts retain their original complete identity.
-- They create no media asset, command, parent completion or success outbox.
CREATE TABLE interview_method_package_rejections (
 operation_id uuid PRIMARY KEY,
 invocation_id text NOT NULL REFERENCES interview_method_invocations(invocation_id),
 canonical_request text NOT NULL,
 request_hash text NOT NULL,
 receipt jsonb NOT NULL,
 recorded_at timestamptz NOT NULL
);
