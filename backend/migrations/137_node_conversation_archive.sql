-- Private transcript organization is independent of accepted turns and Runs.
ALTER TABLE node_conversations ADD COLUMN archived boolean NOT NULL DEFAULT false;
ALTER TABLE node_conversations ADD COLUMN metadata_revision bigint NOT NULL DEFAULT 1 CHECK(metadata_revision>0);
ALTER TABLE node_conversation_snapshots ADD COLUMN archive_filter boolean NOT NULL DEFAULT false;
CREATE INDEX node_conversations_archive_scope ON node_conversations(workspace_id,actor_id,project_id,branch_id,archived,updated_at DESC,id);
CREATE TABLE node_conversation_archive_operations (
 workspace_id uuid NOT NULL, actor_id uuid NOT NULL, operation_id uuid NOT NULL,
 project_id uuid NOT NULL, branch_id uuid NOT NULL, target_object_id uuid NOT NULL,
 conversation_id uuid NOT NULL REFERENCES node_conversations(id),
 request_digest text NOT NULL CHECK(length(request_digest)=64),
 receipt jsonb NOT NULL, recorded_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,actor_id,operation_id)
);
CREATE INDEX node_conversation_archive_operations_thread ON node_conversation_archive_operations(workspace_id,actor_id,conversation_id,recorded_at DESC);
