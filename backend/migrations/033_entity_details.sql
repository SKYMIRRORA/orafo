CREATE TABLE entity_detail_documents (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects, branch_id uuid NOT NULL REFERENCES branches,
 entity_id uuid NOT NULL, kind text NOT NULL CHECK(kind IN ('identity','costume','expression','pose','productVariant','environment')),
 draft_version_id uuid, confirmed_version_id uuid,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX entity_detail_one_identity ON entity_detail_documents(entity_id) WHERE kind='identity';
CREATE INDEX entity_detail_documents_scope ON entity_detail_documents(project_id,branch_id,entity_id);
CREATE TABLE entity_detail_versions (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects, branch_id uuid NOT NULL REFERENCES branches,
 document_id uuid NOT NULL REFERENCES entity_detail_documents DEFERRABLE INITIALLY DEFERRED,
 entity_id uuid NOT NULL, kind text NOT NULL,
 version_number bigint NOT NULL CHECK(version_number>0), body jsonb NOT NULL,
 source_snapshot jsonb NOT NULL DEFAULT '{}', content_hash text NOT NULL CHECK(length(content_hash)=64),
 source_audit jsonb NOT NULL DEFAULT '{}', actor_id uuid NOT NULL,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision=1), created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(document_id,version_number)
);
CREATE INDEX entity_detail_versions_scope ON entity_detail_versions(project_id,branch_id,document_id,version_number DESC);
CREATE TABLE entity_detail_decisions (
 id uuid PRIMARY KEY, workspace_id uuid NOT NULL REFERENCES workspaces,
 project_id uuid NOT NULL REFERENCES projects, branch_id uuid NOT NULL REFERENCES branches,
 document_id uuid NOT NULL REFERENCES entity_detail_documents DEFERRABLE INITIALLY DEFERRED,
 version_id uuid NOT NULL REFERENCES entity_detail_versions DEFERRABLE INITIALLY DEFERRED,
 entity_id uuid NOT NULL, action text NOT NULL CHECK(action IN ('confirmed','withdrawn')),
 reason text NOT NULL DEFAULT '', actor_id uuid NOT NULL,
 decision_number bigint NOT NULL CHECK(decision_number>0),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision=1), created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(document_id,decision_number)
);
CREATE INDEX entity_detail_decisions_scope ON entity_detail_decisions(project_id,branch_id,version_id,decision_number DESC);
