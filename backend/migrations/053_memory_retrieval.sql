ALTER TABLE runtime_memories ADD COLUMN context jsonb;
ALTER TABLE runtime_memories ADD COLUMN confirmed_by text;
ALTER TABLE runtime_memories ADD COLUMN reviewed_at timestamptz;
ALTER TABLE runtime_memories ADD CONSTRAINT runtime_memory_context_object CHECK(context IS NULL OR (jsonb_typeof(context)='object' AND context->>'schemaVersion'='1'));
CREATE TABLE runtime_memory_retrievals (
 id text PRIMARY KEY,workspace_id text NOT NULL,project_id text NOT NULL,actor_id text NOT NULL,
 branch_id text NOT NULL,run_id text NOT NULL DEFAULT '',step integer NOT NULL DEFAULT 0,
 request_hash text NOT NULL CHECK(length(request_hash)=64),payload jsonb NOT NULL,
 memory_ids jsonb NOT NULL DEFAULT '[]',payload_deleted boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtime_memory_retrieval_scope ON runtime_memory_retrievals(workspace_id,project_id,actor_id,created_at DESC);
CREATE INDEX runtime_memory_retrieval_refs ON runtime_memory_retrievals USING gin(memory_ids);
CREATE INDEX runtime_memory_context_branch ON runtime_memories(workspace_id,project_id,(context->>'branchId'),status);
