-- Freeze legacy runs once. Existing runs are never copied when creative facts
-- are branched; all subsequent worker operations use this persisted identity.
UPDATE runtime_runs r SET data=jsonb_set(r.data,'{scope,branchId}',to_jsonb(
 COALESCE((SELECT e.branch_id::text FROM creative_entities e
           WHERE e.id::text=r.data #>> '{scope,objectIds,0}' AND e.project_id=r.project_id::uuid LIMIT 1),
          (SELECT p.branch_id::text FROM projects p WHERE p.id=r.project_id::uuid))),true)
WHERE COALESCE(r.data #>> '{scope,branchId}','')=''
  AND EXISTS(SELECT 1 FROM projects p WHERE p.id=r.project_id::uuid);
CREATE INDEX runtime_runs_branch_idx ON runtime_runs(workspace_id,project_id,(data #>> '{scope,branchId}'),created_at DESC);
