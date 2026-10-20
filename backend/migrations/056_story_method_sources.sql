-- Explicit immutable inclusion proof for saved scripts. No legacy command,
-- Film source, Run, production plan or business projection is rewritten.
CREATE TABLE story_method_sources (
 source_id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 project_id uuid NOT NULL REFERENCES projects(id),
 branch_id uuid NOT NULL REFERENCES branches(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 canonical_request text NOT NULL,
 request_hash text NOT NULL CHECK(request_hash ~ '^[a-f0-9]{64}$'),
 receipt jsonb NOT NULL,
 state text NOT NULL CHECK(state IN ('accepted','rejected')),
 recorded_at timestamptz NOT NULL,
 CHECK(jsonb_typeof(canonical_request::jsonb)='object'),
 CHECK(receipt->>'state'=state AND receipt->>'sourceId'=source_id::text),
 CHECK(receipt->>'kind'='story-method-source-receipt' AND receipt->>'schemaVersion'='1')
);
CREATE INDEX story_method_sources_scope ON story_method_sources(workspace_id,project_id,branch_id,actor_id,source_id);
