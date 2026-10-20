CREATE TABLE runtime_context_snapshots (
 id uuid PRIMARY KEY,
 run_id text NOT NULL REFERENCES runtime_runs(id),
 workspace_id text NOT NULL, project_id text NOT NULL, branch_id text NOT NULL, actor_id text NOT NULL,
 target_step integer NOT NULL CHECK(target_step>0), plan_revision bigint NOT NULL,
 source_digest text NOT NULL, algorithm text NOT NULL,
 memory_ids jsonb NOT NULL DEFAULT '[]', payload jsonb NOT NULL,
 payload_deleted boolean NOT NULL DEFAULT false, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(run_id,target_step,plan_revision,source_digest,algorithm)
);
CREATE INDEX runtime_context_snapshots_memory ON runtime_context_snapshots USING gin(memory_ids);
