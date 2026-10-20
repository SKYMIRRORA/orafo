ALTER TABLE briefs ADD COLUMN document jsonb;
CREATE TABLE brief_revisions (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches, brief_id uuid NOT NULL REFERENCES briefs,
 brief_revision bigint NOT NULL, document jsonb NOT NULL, source text NOT NULL,
 actor_id uuid NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), revision bigint NOT NULL DEFAULT 1,
 UNIQUE(brief_id,brief_revision)
);
CREATE TABLE requirement_changes (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches, brief_id uuid NOT NULL REFERENCES briefs,
 base_revision bigint NOT NULL, base_document jsonb NOT NULL, proposed_document jsonb NOT NULL,
 source text NOT NULL, decisions jsonb NOT NULL DEFAULT '{}', status text NOT NULL DEFAULT 'proposed',
 impact jsonb NOT NULL DEFAULT '[]', actor_id uuid NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 revision bigint NOT NULL DEFAULT 1
);
CREATE TABLE reference_bindings (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL, project_id uuid NOT NULL REFERENCES projects,
 branch_id uuid NOT NULL REFERENCES branches, source_entity_id uuid NOT NULL,
 target_entity_id uuid, spec jsonb NOT NULL, source_snapshot jsonb NOT NULL,
 confirmed_by uuid, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 revision bigint NOT NULL DEFAULT 1
);
CREATE INDEX reference_bindings_scope ON reference_bindings(project_id,branch_id);
CREATE INDEX brief_revisions_scope ON brief_revisions(brief_id,brief_revision DESC);
