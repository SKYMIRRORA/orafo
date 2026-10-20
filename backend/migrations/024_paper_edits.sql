CREATE TABLE paper_edits (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches, transcript_id uuid NOT NULL,
 transcript_revision bigint NOT NULL, source jsonb NOT NULL, transcript_document jsonb NOT NULL,
 specification jsonb NOT NULL, state text NOT NULL DEFAULT 'draft' CHECK(state IN ('draft','applied')),
 applied_command_id uuid, applied_plan jsonb, revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX paper_edits_scope ON paper_edits(project_id,branch_id,transcript_id,created_at);
