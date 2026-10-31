-- Batch2 durable keyword/tsvector chunk index for knowledge retrieve.
-- Not a vector/embedding store. Engine remains keyword stand-in (local_keyword_standin).
-- Chunks are written only when current explicit model_input permission is allowed.
CREATE TABLE knowledge_retrieve_chunks (
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  knowledge_id uuid NOT NULL,
  chunk_id text NOT NULL,
  field text NOT NULL CHECK (char_length(field) BETWEEN 1 AND 40),
  body text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 4000),
  search_text text NOT NULL,
  search_vector tsvector NOT NULL,
  purpose text NOT NULL CHECK (purpose = 'model_input'),
  document_revision bigint NOT NULL CHECK (document_revision >= 1),
  document_digest text NOT NULL CHECK (document_digest ~ '^[a-f0-9]{64}$'),
  permission_revision bigint NOT NULL CHECK (permission_revision >= 1),
  permission_digest text NOT NULL CHECK (permission_digest ~ '^[a-f0-9]{64}$'),
  indexed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, chunk_id),
  FOREIGN KEY (workspace_id, knowledge_id) REFERENCES knowledge_memes(workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX knowledge_retrieve_chunks_fts ON knowledge_retrieve_chunks USING gin (search_vector);
CREATE INDEX knowledge_retrieve_chunks_knowledge ON knowledge_retrieve_chunks (workspace_id, knowledge_id);
CREATE INDEX knowledge_retrieve_chunks_workspace_purpose ON knowledge_retrieve_chunks (workspace_id, purpose);