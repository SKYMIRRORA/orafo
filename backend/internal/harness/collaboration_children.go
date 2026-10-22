package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/sandbox"
)

// Child admission acquires the same parent barrier in the child's OWN local
// transaction, before project/source locks. No callback holds a parent lock.
// Ordinary sandbox/web Runs have no outbox binding and retain their own policy.
func (r *Repository) CheckCollaborationChildAdmissionTx(ctx context.Context, tx pgx.Tx, scope Scope, childID string) error {
	var parentID string
	e := tx.QueryRow(ctx, `SELECT parent_run_id FROM collaboration_tool_admission_outbox WHERE child_run_id=$1`, childID).Scan(&parentID)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	parent, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, parentID))
	if e != nil {
		return e
	}
	if !collaborationSameScope(parent.Scope, scope) {
		return collaborationError("COLLABORATION_CHILD_SCOPE_MISMATCH", "工具子运行不能跨作者、项目或分支")
	}
	return r.checkCollaborationRunTx(ctx, tx, parent)
}
func (r *Repository) CheckCollaborationChildAdmission(ctx context.Context, run Run) error {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = r.CheckCollaborationChildAdmissionTx(ctx, tx, run.Scope, run.ID); e != nil {
		return e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT intent FROM collaboration_tool_admission_outbox WHERE child_run_id=$1`, run.ID).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	var intent CollaborationToolIntent
	if json.Unmarshal(raw, &intent) != nil {
		return collaborationError("COLLABORATION_CHILD_BINDING_INVALID", "原工具子执行载荷无法核对")
	}
	switch intent.Name {
	case "web.read":
		if run.WebRead == nil || !reflect.DeepEqual(run.WebRead.URLs, []string{intent.URL}) {
			return collaborationError("COLLABORATION_CHILD_BINDING_INVALID", "网页子运行未绑定原批准URL")
		}
	case "python.execute.approved":
		if !validSandboxPythonBinding(run.SandboxInspection) || run.SandboxInspection.Python.CodeSHA256 != sandbox.Sum([]byte(intent.Python.Code)) || !reflect.DeepEqual(run.SandboxInspection.Python.Outputs, intent.Python.Outputs) || !reflect.DeepEqual(run.SandboxInspection.AssetIDs, intent.Python.AssetIDs) {
			return collaborationError("COLLABORATION_CHILD_BINDING_INVALID", "Python子运行与原代码、原件或输出槽不同")
		}
	default:
		return collaborationError("COLLABORATION_CHILD_BINDING_INVALID", "内部工具子身份不属于已实现工具")
	}
	return nil
}
func (a *Activities) reconcileCollaborationChildStops(ctx context.Context, planID string) error {
	var raw []byte
	var control string
	e := a.Repo.Pool.QueryRow(ctx, `SELECT p.spec,p.control FROM production_plans p JOIN collaboration_plans c ON c.plan_id=p.id WHERE p.id=$1`, planID).Scan(&raw, &control)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	if control != "cancel" {
		return nil
	}
	rows, e := a.Repo.Pool.Query(ctx, `SELECT o.child_run_id,o.name,r.data FROM collaboration_tool_admission_outbox o JOIN runtime_runs r ON r.id=o.parent_run_id WHERE o.plan_id=$1 AND NOT o.stop_proven ORDER BY o.child_run_id`, planID)
	if e != nil {
		return e
	}
	type child struct {
		id, name string
		scope    Scope
	}
	children := []child{}
	for rows.Next() {
		var id, name string
		var data []byte
		if e = rows.Scan(&id, &name, &data); e != nil {
			rows.Close()
			return e
		}
		var run Run
		if e = json.Unmarshal(data, &run); e != nil {
			rows.Close()
			return e
		}
		children = append(children, child{id, name, run.Scope})
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, child := range children {
		var exists bool
		if e = a.Repo.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs WHERE id=$1)`, child.id).Scan(&exists); e != nil {
			return e
		}
		proven := !exists // The parent's durable barrier fences any later DB admission.
		if exists && a.CollaborationTools != nil && a.CollaborationTools.ControlChild != nil {
			proven, e = a.CollaborationTools.ControlChild(ctx, child.scope, CollaborationChildControl{ChildRunID: child.id, Name: child.name, Control: "cancel", MessageID: collaborationChildID(planID, 0, child.id, "cancel")})
			if e != nil {
				continue
			}
		}
		if proven {
			if _, e = a.Repo.Pool.Exec(ctx, `UPDATE collaboration_tool_admission_outbox SET stop_proven=true WHERE child_run_id=$1`, child.id); e != nil {
				return e
			}
		}
	}
	return nil
}
