package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type ProjectRecipeCreated struct {
	ArtboardID  string   `json:"artboardId"`
	BoardItemID string   `json:"boardItemId"`
	LayerIDs    []string `json:"layerIds"`
}
type ProjectRecipeAcceptedReceipt struct {
	Kind          string               `json:"kind"`
	SchemaVersion int                  `json:"schemaVersion"`
	State         string               `json:"state"`
	Request       domain.Command       `json:"request"`
	RequestHash   string               `json:"requestHash"`
	Result        domain.Result        `json:"result"`
	Created       ProjectRecipeCreated `json:"created"`
	UndoneBy      *string              `json:"undoneBy"`
}

func recipeRejectionError(r TextRevisionRejectedReceipt) error {
	r.Kind = "project-recipe-command"
	return &domain.Error{Code: "recipe_rejected", Message: "原画板初始化已明确拒绝；可以重新预览新计划", Details: domain.Row{"recipeAdmission": r}}
}
func permanentProjectRecipeError(e error) bool {
	var d *domain.Error
	if !errors.As(e, &d) {
		return false
	}
	switch d.Code {
	case "recipe_changed", "recipe_source_changed", "recipe_output_conflict", "invalid_argument", "scope_mismatch", "not_found", "project_archived", "asset_missing", "checksum_mismatch":
		return true
	}
	return false
}
func (s *Store) ProjectRecipeCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (ProjectRecipeAcceptedReceipt, error) {
	var out ProjectRecipeAcceptedReceipt
	for _, v := range []string{project, branch, id} {
		if !domain.ValidProjectRecipeID(v) {
			return out, domain.E("invalid_argument", "需要规范的原命令与项目分支身份")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, project, branch); e != nil {
		return out, e
	}
	var semantic, payload, result []byte
	e = tx.QueryRow(ctx, `SELECT semantic_request,payload,result,request_hash,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type=$6`, id, p.WorkspaceID, project, branch, p.UserID, domain.ProjectRecipeCommand).Scan(&semantic, &payload, &result, &out.RequestHash, &out.UndoneBy)
	if e == nil {
		if len(semantic) == 0 || json.Unmarshal(semantic, &out.Request) != nil || out.Request.CommandID != id || out.Request.Type != domain.ProjectRecipeCommand || out.Request.WorkspaceID != p.WorkspaceID || out.Request.ProjectID != project || out.Request.BranchID != branch || out.Request.Actor != (domain.Actor{Kind: "user", ID: p.UserID}) || out.Request.SchemaVersion != 1 || len(out.Request.EditLeases) != 0 || !sameTextRevisionJSON(payload, out.Request.Payload) {
			return out, domain.E("recipe_receipt_unavailable", "原完整回执暂不可用，请保留原提交身份")
		}
		plan, err := domain.DecodeProjectRecipePayload(out.Request.Payload)
		if err != nil {
			return out, domain.E("recipe_receipt_unavailable", "原计划暂不可读取")
		}
		if e = json.Unmarshal(result, &out.Result); e != nil {
			return out, e
		}
		ids := plan.Request.OutputIDs
		out.Created = ProjectRecipeCreated{ids.ArtboardID, ids.BoardItemID, []string{ids.ImageLayerID}}
		elements, _ := plan.Design["elements"].([]any)
		if len(elements) == 2 {
			out.Created.LayerIDs = append(out.Created.LayerIDs, ids.TitleLayerID)
		}
		out.Kind = "project-recipe-command"
		out.SchemaVersion = 1
		out.State = "accepted"
		if e = s.CheckProject(ctx, p, project); e != nil {
			return ProjectRecipeAcceptedReceipt{}, e
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	rejected, e := textRevisionRejected(ctx, tx, id)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "暂未查到原回执；不能证明原请求从未提交")
	}
	if e != nil {
		return out, e
	}
	c := rejected.Request
	if c.Type != domain.ProjectRecipeCommand || c.CommandID != id || c.WorkspaceID != p.WorkspaceID || c.ProjectID != project || c.BranchID != branch || c.Actor != (domain.Actor{Kind: "user", ID: p.UserID}) {
		return out, domain.E("not_found", "原回执不在当前可见范围")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	return out, recipeRejectionError(rejected)
}
