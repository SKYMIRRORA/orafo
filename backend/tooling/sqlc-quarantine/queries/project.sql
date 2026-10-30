-- name: ProjectByID :one
SELECT id, workspace_id, branch_id, board_id, timeline_id, name, kind, description, status, revision, created_at, updated_at FROM projects WHERE id = $1 AND workspace_id = $2;

-- name: ProjectEvents :many
SELECT e.seq, e.id, e.command_id, e.type, (e.payload || jsonb_build_object('branchId',c.branch_id))::jsonb AS payload, e.created_at FROM domain_events e JOIN commands c ON c.id=e.command_id WHERE e.project_id = $1 AND e.seq > $2 ORDER BY e.seq LIMIT 100;
