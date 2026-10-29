package harness

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

// ProjectCollaborationTaskMeta is an explicit metadata projection. A team
// assignment never receives a Run, task spec, frozen input, artifact or receipt.
type ProjectCollaborationTaskMeta struct {
	TaskID     string `json:"taskId"`
	Role       string `json:"role"`
	Name       string `json:"name"`
	Generation int    `json:"generation"`
	RunID      string `json:"runId"`
	State      string `json:"state"`
	// TargetObjectID is used only to prevent a team item from claiming an
	// unrelated execution. It is not part of the published metadata payload.
	TargetObjectID string `json:"-"`
}

type ProjectCollaborationPlanMeta struct {
	PlanID  string                         `json:"planId"`
	ActorID string                         `json:"actorId"`
	Profile string                         `json:"profile"`
	State   string                         `json:"state"`
	Tasks   []ProjectCollaborationTaskMeta `json:"tasks"`
}

type ProjectCollaborationPlanList struct {
	Plans    []ProjectCollaborationPlanMeta `json:"plans"`
	Coverage domain.TeamCoverage            `json:"coverage"`
}

// Professional text tasks retain their separate developer-only entry points.
// A project assignment does not create a metadata-sharing exception for them.
// The unsupported set is derived from drama.InitialTaskTypes/InitialRoleIDs so
// there is exactly one first-batch allowlist; a second hand-written copy would
// silently drift when the executable contract widens.
func projectCollaborationUnsupportedDramaTaskSQL() string {
	return `EXISTS(SELECT 1 FROM production_tasks dt LEFT JOIN drama_agent_task_bindings db ON db.task_id=dt.id AND db.generation=dt.generation WHERE dt.plan_id=p.id AND (db.task_type IS NULL OR db.task_type NOT IN (` + sqlIdentifiers(drama.InitialTaskTypes()) + `) OR db.role_id NOT IN (` + sqlIdentifiers(drama.InitialRoleIDs()) + `)))`
}

// sqlIdentifiers quotes fixed catalog identifiers as SQL string literals. The
// inputs are compile-time reviewed contract values, never user input.
func sqlIdentifiers(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "'" + strings.ReplaceAll(item, "'", "''") + "'"
	}
	return strings.Join(quoted, ",")
}

func projectCollaborationScopeValid(scope Scope) bool {
	return domain.ValidID(scope.WorkspaceID) && domain.ValidID(scope.ActorID) && domain.ValidID(scope.ProjectID) && domain.ValidID(scope.BranchID)
}

// Lock current membership and project scope in the caller's transaction. Neither
// a stored role nor an assignment/manager title grants access to these reads.
func projectCollaborationAuthorityTx(ctx context.Context, tx pgx.Tx, scope Scope, lock bool) error {
	if !projectCollaborationScopeValid(scope) {
		return domain.E("invalid_argument", "请选择当前用户的明确工程和分支")
	}
	var id string
	query := `SELECT m.user_id::text FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id JOIN branches b ON b.project_id=p.id AND b.workspace_id=p.workspace_id WHERE m.workspace_id::text=$1 AND m.user_id::text=$2 AND m.disabled_at IS NULL AND p.id::text=$3 AND b.id::text=$4`
	if lock {
		query += ` AND p.status<>'archived' FOR SHARE OF m,p,b`
	}
	err := tx.QueryRow(ctx, query, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.E("forbidden", "当前成员或工程分支已不可访问")
	}
	return err
}

func projectCollaborationSupportedProfile(profile string) bool {
	return profile == "production-v1" || profile == CollaborationProfile || profile == drama.Profile
}

func projectCollaborationRoleName(role string) string {
	for _, definition := range append(ProductionRoles(), CollaborationRoles()...) {
		if definition.ID == role {
			return definition.Name
		}
	}
	switch role {
	case "episode_writer":
		return "分集编剧"
	case "script_reviewer":
		return "独立审校"
	case "director":
		return "导演"
	}
	return role
}

// The query selects individual allowed columns, never a JSON payload that would
// later require sanitizing. Parent and child Runs must retain the original scope.
func projectCollaborationPlanMetaTx(ctx context.Context, tx pgx.Tx, scope Scope, planID string, lock bool) (ProjectCollaborationPlanMeta, error) {
	out := ProjectCollaborationPlanMeta{Tasks: []ProjectCollaborationTaskMeta{}}
	if !domain.ValidID(planID) {
		return out, pgx.ErrNoRows
	}
	query := `SELECT p.id,p.actor_id,COALESCE(p.spec#>>'{domainProfile,kind}','production-v1'),r.state FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id AND r.workspace_id=p.workspace_id AND r.project_id=p.project_id AND r.actor_id=p.actor_id WHERE p.id=$1 AND p.workspace_id=$2 AND p.actor_id=$3 AND p.project_id=$4 AND p.branch_id=$5 AND EXISTS(SELECT 1 FROM projects ap WHERE ap.id::text=p.project_id AND ap.workspace_id::text=p.workspace_id AND ap.status<>'archived') AND (COALESCE(p.spec#>>'{domainProfile,kind}','production-v1')<>'drama-agents-v1' OR NOT ` + projectCollaborationUnsupportedDramaTaskSQL() + `)`
	if lock {
		query += ` FOR SHARE OF p,r`
	}
	err := tx.QueryRow(ctx, query, planID, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID).Scan(&out.PlanID, &out.ActorID, &out.Profile, &out.State)
	if err != nil {
		return out, err
	}
	if !projectCollaborationSupportedProfile(out.Profile) {
		return ProjectCollaborationPlanMeta{}, pgx.ErrNoRows
	}
	rows, err := tx.Query(ctx, `SELECT t.id,COALESCE(t.spec->>'roleId',''),t.generation,t.run_id,t.state,COALESCE(t.spec->>'targetObjectId','') FROM production_tasks t JOIN production_task_runs g ON g.task_id=t.id AND g.generation=t.generation AND g.run_id=t.run_id JOIN runtime_runs r ON r.id=t.run_id AND r.workspace_id=$2 AND r.project_id=$3 AND r.actor_id=$4 WHERE t.plan_id=$1 ORDER BY t.created_at,t.id`, planID, scope.WorkspaceID, scope.ProjectID, scope.ActorID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var task ProjectCollaborationTaskMeta
		if err = rows.Scan(&task.TaskID, &task.Role, &task.Generation, &task.RunID, &task.State, &task.TargetObjectID); err != nil {
			return ProjectCollaborationPlanMeta{}, err
		}
		task.Name = projectCollaborationRoleName(task.Role)
		out.Tasks = append(out.Tasks, task)
	}
	return out, rows.Err()
}

// ListProjectCollaborationPlans only offers the requesting author's existing
// plans. Opening this list never prepares, admits, resumes or controls a Run.
// Coverage explicitly reports truncation; it is not a complete activity history.
func (r *Repository) ListProjectCollaborationPlans(ctx context.Context, scope Scope, limit int) (ProjectCollaborationPlanList, error) {
	out := ProjectCollaborationPlanList{Plans: []ProjectCollaborationPlanMeta{}}
	if !projectCollaborationScopeValid(scope) {
		return out, domain.E("invalid_argument", "请选择当前用户的明确工程和分支")
	}
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 50 {
		return out, domain.E("invalid_argument", "原执行列表每次最多读取50项")
	}
	out.Coverage.Limit = limit
	tx, err := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = projectCollaborationAuthorityTx(ctx, tx, scope, true); err != nil {
		return out, err
	}
	rows, err := tx.Query(ctx, `SELECT p.id FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id AND r.workspace_id=p.workspace_id AND r.project_id=p.project_id AND r.actor_id=p.actor_id WHERE p.workspace_id=$1 AND p.actor_id=$2 AND p.project_id=$3 AND p.branch_id=$4 AND COALESCE(p.spec#>>'{domainProfile,kind}','production-v1') IN ('production-v1','sandbox-research-v1','drama-agents-v1') AND (COALESCE(p.spec#>>'{domainProfile,kind}','production-v1')<>'drama-agents-v1' OR NOT `+projectCollaborationUnsupportedDramaTaskSQL()+`) ORDER BY p.created_at DESC,p.id DESC LIMIT $5`, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID, limit+1)
	if err != nil {
		return out, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return out, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(ids) > limit {
		out.Coverage.Truncated = true
		ids = ids[:limit]
	}
	for _, id := range ids {
		meta, readErr := projectCollaborationPlanMetaTx(ctx, tx, scope, id, true)
		if readErr != nil {
			return out, readErr
		}
		out.Plans = append(out.Plans, meta)
	}
	out.Coverage.Returned = len(out.Plans)
	return out, tx.Commit(ctx)
}

// ResolveProjectTeamExecution implements data.TeamExecutionResolver. An empty
// bindingActorID authorizes a NEW binding only for the current original author.
// A nonempty value is server-owned provenance: the data layer must first verify
// a persisted binding in the current item/project before requesting a fresh
// public metadata projection. It is never accepted from an HTTP query/body.
func (r *Repository) ResolveProjectTeamExecution(ctx context.Context, tx pgx.Tx, p data.Principal, projectID, branchID string, ref domain.TeamExecutionRef, bindingActorID string) (domain.TeamExecutionSummary, error) {
	out := domain.TeamExecutionSummary{TeamExecutionRef: ref}
	viewer := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: projectID, BranchID: branchID}
	if bindingActorID == "" && p.TokenScope != "" || !domain.ValidID(ref.PlanID) || !domain.ValidID(ref.TaskID) || ref.Generation < 1 {
		return out, domain.E("invalid_argument", "请使用当前成员身份和原任务代次")
	}
	// Team GET uses a read-only repeatable-read transaction; the original bind
	// command uses a write transaction and must hold fresh authority locks.
	lock := bindingActorID == ""
	if err := projectCollaborationAuthorityTx(ctx, tx, viewer, lock); err != nil {
		return out, err
	}
	producer := viewer
	if bindingActorID != "" {
		if !domain.ValidID(bindingActorID) {
			return out, domain.E("invalid_argument", "原执行发布者身份无效")
		}
		producer.ActorID = bindingActorID
		out.ActorID = bindingActorID
		if err := projectCollaborationAuthorityTx(ctx, tx, producer, false); err != nil {
			var denied *domain.Error
			if errors.As(err, &denied) && denied.Code == "forbidden" {
				return out, nil
			}
			return out, err
		}
	}
	meta, err := projectCollaborationPlanMetaTx(ctx, tx, producer, ref.PlanID, lock)
	if errors.Is(err, pgx.ErrNoRows) && bindingActorID != "" {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	for _, task := range meta.Tasks {
		if task.TaskID == ref.TaskID && task.Generation == ref.Generation {
			out.ActorID, out.Profile, out.Role, out.State, out.RunID, out.Available = meta.ActorID, meta.Profile, task.Role, task.State, task.RunID, true
			out.Name = task.Name
			out.TargetObjectID = task.TargetObjectID
			return out, nil
		}
	}
	if bindingActorID != "" {
		return out, nil
	}
	return out, pgx.ErrNoRows
}

// ResolveProjectTeamExecution keeps the authenticated HTTP composition on the
// existing Runtime service while all reads remain in the data caller's tx.
func (s *Service) ResolveProjectTeamExecution(ctx context.Context, tx pgx.Tx, p data.Principal, projectID, branchID string, ref domain.TeamExecutionRef, bindingActorID string) (domain.TeamExecutionSummary, error) {
	if s == nil || s.Repo == nil {
		return domain.TeamExecutionSummary{}, domain.E("unavailable", "原执行读取服务尚未配置")
	}
	return s.Repo.ResolveProjectTeamExecution(ctx, tx, p, projectID, branchID, ref, bindingActorID)
}
