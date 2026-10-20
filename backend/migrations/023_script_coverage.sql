CREATE TABLE script_documents (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 entity_id uuid NOT NULL REFERENCES creative_entities(id),
 original_document jsonb NOT NULL,
 document jsonb NOT NULL,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(branch_id,entity_id)
);
CREATE INDEX script_documents_scope ON script_documents(project_id,branch_id);
CREATE TABLE script_revisions (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 script_id uuid NOT NULL,
 revision bigint NOT NULL,
 command_id uuid NOT NULL,
 actor_id uuid NOT NULL,
 snapshot jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(script_id,revision)
);
CREATE INDEX script_revisions_scope ON script_revisions(project_id,branch_id,script_id,revision);
