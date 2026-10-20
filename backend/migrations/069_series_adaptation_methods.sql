-- One bounded profile on the original Production workflow. This adds no job
-- scheduler, provider endpoint or implicit cross-version retry mechanism.
CREATE TABLE series_adaptation_admissions (
 invocation_id text PRIMARY KEY,
 workspace_id uuid NOT NULL,project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL,actor_id uuid NOT NULL,
 canonical_request text NOT NULL,request_hash text NOT NULL CHECK(length(request_hash)=64),
 state text NOT NULL CHECK(state IN('accepted','rejected')),
 receipt jsonb NOT NULL,recorded_at timestamptz NOT NULL
);
CREATE TABLE series_adaptation_invocations (
 invocation_id text PRIMARY KEY REFERENCES production_plans(id),
 workspace_id uuid NOT NULL,project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL,actor_id uuid NOT NULL,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 stage text NOT NULL DEFAULT 'source' CHECK(stage IN('source','matrix','adaptation','sample','production','package','complete')),
 control text NOT NULL DEFAULT '' CHECK(control IN('','paused','ending','ended')),
 plan jsonb NOT NULL,definition jsonb NOT NULL,dependency_lock jsonb NOT NULL,
 draft jsonb NOT NULL DEFAULT '{}',spent jsonb NOT NULL DEFAULT '{}',
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX series_adaptation_history ON series_adaptation_invocations(workspace_id,project_id,branch_id,created_at,invocation_id);
CREATE TABLE series_adaptation_revisions (
 invocation_id text NOT NULL REFERENCES series_adaptation_invocations,
 revision bigint NOT NULL CHECK(revision>0),snapshot jsonb NOT NULL,
 actor_id uuid NOT NULL,operation_id uuid,created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(invocation_id,revision)
);
CREATE TABLE series_adaptation_actions (
 operation_id uuid PRIMARY KEY,invocation_id text NOT NULL REFERENCES series_adaptation_invocations,
 kind text NOT NULL,state text NOT NULL CHECK(state IN('received','applied','rejected')),
 canonical_request text NOT NULL,request_hash text NOT NULL CHECK(length(request_hash)=64),
 receipt jsonb NOT NULL,recorded_at timestamptz NOT NULL
);
CREATE TABLE series_adaptation_variants (
 invocation_id text NOT NULL REFERENCES series_adaptation_invocations,variant_key uuid NOT NULL,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 spec jsonb NOT NULL,adaptation jsonb,accepted_plan_digest text,
 candidate jsonb,review jsonb,adopted jsonb,
 PRIMARY KEY(invocation_id,variant_key),
 CHECK(accepted_plan_digest IS NULL OR length(accepted_plan_digest)=64)
);
CREATE TABLE series_adaptation_generations (
 operation_id uuid PRIMARY KEY,invocation_id text NOT NULL REFERENCES series_adaptation_invocations,
 variant_key uuid NOT NULL,item_id uuid NOT NULL,generation integer NOT NULL CHECK(generation>0),
 kind text NOT NULL CHECK(kind IN('translation','tts','asr','clean-program','video','board','package')),
 run_id text,transcription_job_id uuid,
 state text NOT NULL CHECK(state IN('queued','running','unknown','delivered','failed','cancelled')),
 source_digest text NOT NULL CHECK(length(source_digest)=64),pin jsonb NOT NULL,
 result jsonb,reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(invocation_id,item_id,generation),UNIQUE(run_id),UNIQUE(transcription_job_id),
 CHECK((kind='asr' AND transcription_job_id IS NOT NULL AND run_id IS NULL) OR (kind<>'asr' AND run_id IS NOT NULL AND transcription_job_id IS NULL))
);
CREATE TABLE series_adaptation_steps (
 operation_id uuid PRIMARY KEY REFERENCES series_adaptation_actions,
 invocation_id text NOT NULL REFERENCES series_adaptation_invocations,command_id uuid NOT NULL UNIQUE
);
CREATE TABLE series_adaptation_packages (
 package_id uuid PRIMARY KEY,invocation_id text NOT NULL REFERENCES series_adaptation_invocations,
 revision bigint NOT NULL CHECK(revision>0),manifest jsonb NOT NULL,manifest_sha256 text NOT NULL CHECK(length(manifest_sha256)=64),
 state text NOT NULL CHECK(state IN('partial','complete')),accepted_by uuid NOT NULL,accepted_at timestamptz NOT NULL,
 asset_id uuid NOT NULL REFERENCES assets,take_id uuid NOT NULL REFERENCES takes,command_id uuid NOT NULL REFERENCES commands,
 sha256 text NOT NULL CHECK(length(sha256)=64),size bigint NOT NULL CHECK(size>0 AND size<=1073741824),
 UNIQUE(invocation_id,revision)
);
