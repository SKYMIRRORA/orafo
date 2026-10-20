package harness

import "context"

// An admitted multi-stage invocation is one historical production. Its parent
// and every child generation are implementation Runs, not extra productions.
// Install history spans all versions and branches within the same project.
func (r *Repository) methodHistoricalRuns(ctx context.Context, scope Scope, skillID string) (int64, error) {
	var count int64
	err := r.Pool.QueryRow(ctx, `
WITH admitted AS (
 SELECT invocation_id, request#>>'{request,skillRef}' AS skill_ref
 FROM skill_invocation_admissions
 WHERE workspace_id::text=$1 AND project_id::text=$2 AND state='accepted'
 UNION ALL
 SELECT invocation_id, receipt#>>'{request,request,skillRef}' AS skill_ref
 FROM character_method_admissions
 WHERE workspace_id=$1 AND project_id=$2 AND state='accepted'
 UNION ALL
 SELECT invocation_id, receipt#>>'{request,request,skillRef}' AS skill_ref
 FROM story_method_invocation_admissions
 WHERE workspace_id::text=$1 AND project_id::text=$2 AND state='accepted'
 UNION ALL
 SELECT invocation_id, receipt#>>'{request,request,skillRef}' AS skill_ref
 FROM product_visual_method_admissions
 WHERE workspace_id::text=$1 AND project_id::text=$2 AND state='accepted'
 UNION ALL
 SELECT invocation_id, receipt#>>'{request,request,skillRef}' AS skill_ref
 FROM narration_method_admissions
 WHERE workspace_id::text=$1 AND project_id::text=$2 AND state='accepted'
 UNION ALL
 SELECT operation_id::text, receipt#>>'{request,method,skillRef}' AS skill_ref
 FROM reference_video_admissions
 WHERE workspace_id::text=$1 AND project_id::text=$2 AND state='accepted' AND receipt->'request' ? 'method' AND NOT(receipt->'request' ? 'boundary')
 UNION ALL
 SELECT invocation_id, receipt#>>'{request,request,skillRef}' AS skill_ref
 FROM research_method_admissions
 WHERE workspace_id=$1 AND project_id=$2 AND state='accepted'
 UNION ALL
 SELECT invocation_id, receipt#>>'{request,request,skillRef}' AS skill_ref FROM comic_method_admissions WHERE workspace_id::text=$1 AND project_id::text=$2 AND state='accepted'
 UNION ALL
 SELECT invocation_id,receipt#>>'{request,request,skillRef}' AS skill_ref FROM interview_method_admissions WHERE workspace_id::text=$1 AND project_id::text=$2 AND state='accepted'
 UNION ALL
 SELECT invocation_id,receipt#>>'{request,request,skillRef}' AS skill_ref FROM series_adaptation_admissions WHERE workspace_id::text=$1 AND project_id::text=$2 AND state='accepted'
 UNION ALL
 SELECT invocation_id, receipt#>>'{request,request,skillRef}' AS skill_ref FROM long_video_method_admissions WHERE workspace_id::text=$1 AND project_id::text=$2 AND state='accepted'
), invocation_runs AS (
 SELECT i.run_id FROM interview_method_invocations i JOIN admitted a ON a.invocation_id=i.invocation_id
 UNION
 SELECT g.run_id FROM series_adaptation_generations g JOIN admitted a ON a.invocation_id=g.invocation_id WHERE g.run_id IS NOT NULL
 UNION
 SELECT i.run_id FROM comic_method_invocations i JOIN admitted a ON a.invocation_id=i.invocation_id
 UNION ALL
 SELECT i.run_id FROM long_video_method_invocations i JOIN admitted a ON a.invocation_id=i.invocation_id
 UNION
 SELECT p.run_id FROM production_plans p JOIN admitted a ON a.invocation_id=p.id
 UNION
 SELECT g.run_id::text FROM narration_method_generations g JOIN admitted a ON a.invocation_id=g.invocation_id WHERE g.run_id IS NOT NULL
 UNION
 SELECT tr.run_id FROM production_task_runs tr
 JOIN production_tasks t ON t.id=tr.task_id
 JOIN admitted a ON a.invocation_id=t.plan_id
 UNION
 SELECT g.run_id FROM character_method_generations g JOIN admitted a ON a.invocation_id=g.invocation_id
 UNION
 SELECT g.run_id FROM research_method_generations g JOIN admitted a ON a.invocation_id=g.invocation_id
 UNION
 SELECT o.run_id FROM story_method_operations o JOIN admitted a ON a.invocation_id=o.invocation_id
 UNION
 SELECT b.run_id FROM product_visual_method_backgrounds b JOIN admitted a ON a.invocation_id=b.invocation_id
 UNION
 SELECT p.run_id FROM production_plans p JOIN product_visual_method_renders r ON r.render_id=p.id
 JOIN admitted a ON a.invocation_id=r.invocation_id
 UNION
 SELECT b.run_id FROM product_visual_render_bindings b
 JOIN product_visual_method_renders r ON r.render_id=b.plan_id
 JOIN admitted a ON a.invocation_id=r.invocation_id
)
SELECT
 (SELECT COUNT(*) FROM admitted WHERE split_part(skill_ref,'@',1)=$3)
 +
 (SELECT COUNT(*) FROM runtime_runs r
  WHERE r.workspace_id=$1 AND r.project_id=$2
  AND split_part(r.data->>'skillRef','@',1)=$3
  AND NOT EXISTS (SELECT 1 FROM invocation_runs i WHERE i.run_id=r.id))
`, scope.WorkspaceID, scope.ProjectID, skillID).Scan(&count)
	return count, err
}
