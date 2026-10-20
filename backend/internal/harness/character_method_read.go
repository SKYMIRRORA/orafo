package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// Only this projection is shared with project readers. It deliberately has no
// canonical action/request, dependency-lock proof or media selection to replay.
type CharacterMethodViewV1 struct {
	SchemaVersion int                                   `json:"schemaVersion"`
	InvocationID  string                                `json:"invocationId"`
	Revision      int64                                 `json:"revision"`
	Stage         string                                `json:"stage"`
	State         string                                `json:"state"`
	Reason        string                                `json:"reason"`
	Control       string                                `json:"control"`
	CanAct        bool                                  `json:"canAct"`
	Source        domain.CharacterMethodSourceV1        `json:"source"`
	SourceDigest  string                                `json:"sourceDigest"`
	Input         domain.CharacterMethodInputV1         `json:"input"`
	InitialPlan   domain.CharacterMethodInitialPlanV1   `json:"initialPlan"`
	UsedBudget    domain.CharacterMethodBudgetUsageV1   `json:"usedBudget"`
	Items         []CharacterMethodItemViewV1           `json:"items"`
	Direction     *domain.CharacterMethodDirectionPinV1 `json:"direction,omitempty"`
	ViewPlan      *domain.CharacterMethodViewPlanV1     `json:"viewPlan,omitempty"`
	PackageID     string                                `json:"packageId,omitempty"`
}
type CharacterMethodItemViewV1 struct {
	ID          string                            `json:"id"`
	Kind        string                            `json:"kind"`
	Key         string                            `json:"key"`
	Spec        json.RawMessage                   `json:"spec"`
	Generation  int                               `json:"generation"`
	Revision    int64                             `json:"revision"`
	State       string                            `json:"state"`
	Reason      string                            `json:"reason"`
	RedoNote    string                            `json:"redoNote"`
	Generations []CharacterMethodGenerationViewV1 `json:"generations"`
}
type CharacterMethodGenerationViewV1 struct {
	Generation int                             `json:"generation"`
	RunID      string                          `json:"runId"`
	State      string                          `json:"state"`
	Reason     string                          `json:"reason"`
	Result     *CharacterMethodMediaResultV1   `json:"result,omitempty"`
	Review     *domain.CharacterMethodReviewV1 `json:"review,omitempty"`
}

func (r *Repository) CharacterMethodView(ctx context.Context, scope Scope, id string) (CharacterMethodViewV1, error) {
	out := CharacterMethodViewV1{SchemaVersion: 1, InvocationID: id, Items: []CharacterMethodItemViewV1{}}
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("CHARACTER_METHOD_INVALID", "角色方法身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var author string
	e = tx.QueryRow(ctx, `SELECT actor_id,control FROM production_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND spec->'domainProfile'->>'kind'=$5`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, domain.CharacterMethodProfileV1).Scan(&author, &out.Control)
	if e != nil {
		return out, e
	}
	// Scope permission was checked for the actual reader above. The original
	// author is used only to validate stored lineage, never as a mutation principal.
	record, e := data.CharacterMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: author}, scope.ProjectID, scope.BranchID, id, false)
	if e != nil {
		return out, e
	}
	out.Revision, out.Stage, out.State, out.Reason = record.Revision, record.Stage, record.State, record.Reason
	out.Source, out.SourceDigest, out.Input, out.InitialPlan, out.UsedBudget = record.Source, record.SourceDigest, record.Input, record.InitialPlan, record.UsedBudget
	var role string
	e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, scope.WorkspaceID, scope.ActorID).Scan(&role)
	if e != nil {
		return out, e
	}
	out.CanAct = scope.ActorID == author && (role == "owner" || role == "editor")
	rows, e := tx.Query(ctx, `SELECT id,kind,item_key,spec,generation,revision,state,reason,redo_note FROM character_method_items WHERE invocation_id=$1 ORDER BY ordinal,id`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		v := CharacterMethodItemViewV1{Generations: []CharacterMethodGenerationViewV1{}}
		if e = rows.Scan(&v.ID, &v.Kind, &v.Key, &v.Spec, &v.Generation, &v.Revision, &v.State, &v.Reason, &v.RedoNote); e != nil {
			rows.Close()
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for i := range out.Items {
		rows, e = tx.Query(ctx, `SELECT g.generation,g.run_id,g.state,g.reason,g.candidate,v.review FROM character_method_generations g LEFT JOIN character_method_reviews v ON v.item_id=g.item_id AND v.generation=g.generation WHERE g.item_id=$1 ORDER BY g.generation`, out.Items[i].ID)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var v CharacterMethodGenerationViewV1
			var result, review []byte
			if e = rows.Scan(&v.Generation, &v.RunID, &v.State, &v.Reason, &result, &review); e != nil {
				rows.Close()
				return out, e
			}
			if len(result) > 0 {
				if e = json.Unmarshal(result, &v.Result); e != nil {
					rows.Close()
					return out, e
				}
			}
			if len(review) > 0 {
				if e = json.Unmarshal(review, &v.Review); e != nil {
					rows.Close()
					return out, e
				}
			}
			out.Items[i].Generations = append(out.Items[i].Generations, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
	}
	var direction, plan []byte
	e = tx.QueryRow(ctx, `SELECT (SELECT selection FROM character_method_direction_selections WHERE invocation_id=$1),(SELECT plan FROM character_method_view_plans WHERE invocation_id=$1),COALESCE((SELECT id FROM character_method_packages WHERE invocation_id=$1),'')`, id).Scan(&direction, &plan, &out.PackageID)
	if e != nil {
		return out, e
	}
	if len(direction) > 0 {
		if e = json.Unmarshal(direction, &out.Direction); e != nil {
			return out, e
		}
	}
	if len(plan) > 0 {
		if e = json.Unmarshal(plan, &out.ViewPlan); e != nil {
			return out, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return CharacterMethodViewV1{}, e
	}
	return out, nil
}
