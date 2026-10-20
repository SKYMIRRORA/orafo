-- One typed domain profile on the existing Production workflow. No scheduler
-- or alternate paid-job table: generations refer to original Runs/ASR jobs.
CREATE TABLE narration_method_admissions (
 invocation_id text PRIMARY KEY,
 workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL, actor_id uuid NOT NULL,
 canonical_request text NOT NULL, request_hash text NOT NULL CHECK(length(request_hash)=64),
 state text NOT NULL CHECK(state IN('accepted','rejected')),
 receipt jsonb NOT NULL, recorded_at timestamptz NOT NULL
);
CREATE TABLE narration_method_invocations (
 invocation_id text PRIMARY KEY REFERENCES production_plans(id),
 workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL, actor_id uuid NOT NULL,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 stage text NOT NULL DEFAULT 'source' CHECK(stage IN('source','reading','audition','alignment-mix','package','complete')),
 plan jsonb NOT NULL, definition jsonb NOT NULL, dependency_lock jsonb NOT NULL,
 draft jsonb NOT NULL DEFAULT '{}',
 tts_spent integer NOT NULL DEFAULT 0 CHECK(tts_spent>=0),
 asr_spent integer NOT NULL DEFAULT 0 CHECK(asr_spent>=0),
 asr_milliseconds_spent bigint NOT NULL DEFAULT 0 CHECK(asr_milliseconds_spent>=0),
 mixes_spent integer NOT NULL DEFAULT 0 CHECK(mixes_spent>=0),
 commands_spent integer NOT NULL DEFAULT 0 CHECK(commands_spent>=0),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX narration_method_project_history ON narration_method_invocations(workspace_id,project_id,branch_id,created_at,invocation_id);
CREATE TABLE narration_method_revisions (
 invocation_id text NOT NULL REFERENCES narration_method_invocations,
 revision bigint NOT NULL CHECK(revision>0),
 snapshot jsonb NOT NULL, actor_id uuid NOT NULL, message_id uuid,
 created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(invocation_id,revision)
);
CREATE TABLE narration_method_actions (
 message_id uuid PRIMARY KEY, invocation_id text NOT NULL REFERENCES narration_method_invocations,
 kind text NOT NULL, state text NOT NULL CHECK(state IN('received','applied','rejected')),
 canonical_request text NOT NULL, request_hash text NOT NULL CHECK(length(request_hash)=64),
 receipt jsonb NOT NULL, recorded_at timestamptz NOT NULL
);
CREATE TABLE narration_method_generations (
 operation_id uuid PRIMARY KEY, invocation_id text NOT NULL REFERENCES narration_method_invocations,
 item_id uuid NOT NULL, generation integer NOT NULL CHECK(generation>0),
 kind text NOT NULL CHECK(kind IN('tts','asr','assembly','mix')),
 run_id uuid, transcription_job_id uuid,
 state text NOT NULL CHECK(state IN('queued','running','unknown','delivered','failed','cancelled')),
 source_digest text NOT NULL CHECK(length(source_digest)=64), pin jsonb NOT NULL,
 result jsonb, reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(invocation_id,item_id,generation), UNIQUE(run_id), UNIQUE(transcription_job_id),
 CHECK((kind='asr' AND transcription_job_id IS NOT NULL AND run_id IS NULL) OR (kind<>'asr' AND run_id IS NOT NULL AND transcription_job_id IS NULL))
);
CREATE TABLE narration_method_packages (
 package_id uuid PRIMARY KEY, invocation_id text NOT NULL REFERENCES narration_method_invocations,
 revision bigint NOT NULL, manifest jsonb NOT NULL, manifest_sha256 text NOT NULL CHECK(length(manifest_sha256)=64),
 accepted_by uuid NOT NULL, accepted_at timestamptz NOT NULL,
 asset_id uuid NOT NULL REFERENCES assets,take_id uuid NOT NULL REFERENCES takes,command_id uuid NOT NULL REFERENCES commands,sha256 text NOT NULL CHECK(length(sha256)=64),size bigint NOT NULL CHECK(size>0 AND size<=1073741824),UNIQUE(invocation_id,revision)
);

-- A reservation joins the existing command transaction; it is not a job queue.
CREATE TABLE narration_method_steps (
 message_id uuid PRIMARY KEY REFERENCES narration_method_actions,
 invocation_id text NOT NULL REFERENCES narration_method_invocations,
 command_id uuid NOT NULL UNIQUE
);

-- Actual local mix publication, joined to the original Creative operation.
-- Asset/import and this proof commit atomically under the same parent lock.
CREATE TABLE narration_method_audio_publications (
 operation_id uuid PRIMARY KEY REFERENCES narration_method_generations,
 invocation_id text NOT NULL REFERENCES narration_method_invocations,
 run_id uuid NOT NULL UNIQUE, asset_id uuid NOT NULL REFERENCES assets,
 take_id uuid NOT NULL REFERENCES takes, command_id uuid NOT NULL REFERENCES commands,
 proof jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
