CREATE TABLE transcription_jobs (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches, actor_id uuid NOT NULL, source jsonb NOT NULL,
 state text NOT NULL DEFAULT 'queued' CHECK(state IN ('queued','preparing','dispatching','unknown_outcome','receipt_saved','ready','failed','cancelled')),
 language text NOT NULL DEFAULT '', granularity text NOT NULL CHECK(granularity IN ('sentence','word')),
 receipt jsonb, error_code text NOT NULL DEFAULT '', error_message text NOT NULL DEFAULT '',
 provider_request_id text NOT NULL DEFAULT '', dispatched_at timestamptz, request_started_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), revision bigint NOT NULL DEFAULT 1
);
CREATE INDEX transcription_jobs_scope ON transcription_jobs(project_id,branch_id,created_at);
CREATE TABLE transcripts (
 id uuid PRIMARY KEY REFERENCES transcription_jobs, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches, source jsonb NOT NULL, document jsonb NOT NULL,
 revision bigint NOT NULL DEFAULT 1, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE transcript_revisions (
 id uuid PRIMARY KEY, transcript_id uuid NOT NULL REFERENCES transcripts, workspace_id uuid NOT NULL,
 project_id uuid NOT NULL REFERENCES projects, branch_id uuid NOT NULL REFERENCES branches,
 transcript_revision bigint NOT NULL, document jsonb NOT NULL, actor_id uuid NOT NULL,
 reason text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(transcript_id,transcript_revision)
);
ALTER TABLE captions ADD COLUMN source_anchor jsonb NOT NULL DEFAULT '{}';
