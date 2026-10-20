CREATE TABLE delivery_drafts (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches, brief_id uuid NOT NULL REFERENCES briefs,
 brief_revision bigint NOT NULL, brief_document jsonb NOT NULL, bindings jsonb NOT NULL DEFAULT '[]',
 revision bigint NOT NULL DEFAULT 1, updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(project_id,branch_id)
);
CREATE TABLE delivery_revisions (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches, ordinal integer NOT NULL CHECK(ordinal>0),
 draft_id uuid NOT NULL REFERENCES delivery_drafts, draft_revision bigint NOT NULL,
 brief_id uuid NOT NULL REFERENCES briefs, brief_revision bigint NOT NULL, project_revision bigint NOT NULL,
 brief_document jsonb NOT NULL, files jsonb NOT NULL, round_id uuid NOT NULL REFERENCES review_rounds,
 created_by uuid NOT NULL REFERENCES users, created_at timestamptz NOT NULL DEFAULT now(), revision bigint NOT NULL DEFAULT 1,
 UNIQUE(project_id,branch_id,ordinal)
);
CREATE TABLE delivery_packages (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches, delivery_revision_id uuid NOT NULL UNIQUE REFERENCES delivery_revisions,
 manifest jsonb NOT NULL, manifest_json text NOT NULL, manifest_sha256 text NOT NULL,
 created_by uuid NOT NULL REFERENCES users, created_at timestamptz NOT NULL DEFAULT now(), revision bigint NOT NULL DEFAULT 1
);
CREATE INDEX delivery_revision_branch ON delivery_revisions(project_id,branch_id,ordinal DESC);
