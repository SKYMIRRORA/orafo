package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"sort"
)

// The server renderer owner checks its exact supported layer/asset/font subset.
// This callback performs no render or write. Browsers cannot provide callbacks.
type ProductVisualDesignVerifier func(context.Context, pgx.Tx, ProductVisualMethodRecordV1, string, string, domain.ProductVisualDesignPropertiesV1, string, string) error

func productVisualDesignInvalid(message string) error {
	return domain.E("product_visual_design_invalid", message)
}
func productVisualDesignPrimitive(kind string) string {
	if kind == "design.create" {
		return "auxiliary-create"
	}
	return "product-visual-" + kind
}
func normalizeProductVisualDesignPlan(p domain.ProductVisualDesignPlanV1) domain.ProductVisualDesignPlanV1 {
	var body domain.Row
	if json.Unmarshal(p.Command.Payload, &body) == nil && body != nil {
		p.Command.Payload = marshalJSON(body)
	}
	return p
}
func validProductVisualDesignPlan(p domain.ProductVisualDesignPlanV1) error {
	if e := p.Request.Validate(); e != nil {
		return e
	}
	if e := p.Command.Validate(); e != nil {
		return e
	}
	cp := normalizeProductVisualDesignPlan(p)
	cp.Digest = ""
	if p.SchemaVersion != 1 || p.Kind != "product-visual-design-plan" || !domain.ValidSHA256(p.Digest) || domain.ProductVisualHash(cp) != p.Digest || len(p.Changes) == 0 || len(p.Command.EditLeases) != 0 || p.Command.CommandID != domain.ProductVisualDerivedID(p.Request.Action.MessageID, "command", p.Request.Kind) || p.Command.CorrelationID != p.Request.Action.MessageID || p.Command.BranchID != p.Request.Action.BranchID {
		return productVisualDesignInvalid("完整构图计划与原命令身份不一致")
	}
	return nil
}
func compileProductVisualDesign(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, r domain.ProductVisualDesignRequestV1, verify ProductVisualAssetVerifier, designVerify ProductVisualDesignVerifier) (out domain.ProductVisualDesignPlanV1, returned error) {
	if e := r.Validate(); e != nil {
		return out, e
	}
	if verify == nil || designVerify == nil {
		return out, domain.E("capability_unavailable", "原件或固定画板核对暂不可用")
	}
	projectID := domain.String(project, "id")
	record, e := ProductVisualMethodRecordTx(ctx, tx, p, projectID, r.Action.BranchID, r.Action.InvocationID)
	if e != nil {
		return out, e
	}
	if e = ValidateProductVisualMethodActionTx(ctx, tx, p, record, r.Action, verify); e != nil {
		return out, e
	}
	if record.SelectedBackground == nil {
		return out, productVisualDesignInvalid("先明确选择一张实际背景")
	}
	if e = VerifyProductVisualBackgroundTx(ctx, tx, p, record, *record.SelectedBackground, verify); e != nil {
		return out, e
	}
	found := false
	for _, o := range record.Plan.Outputs {
		found = found || o.Size == r.OutputSize
	}
	if !found {
		return out, productVisualDesignInvalid("本尺寸不在原完整计划中")
	}
	designID := domain.ProductVisualDerivedID(record.InvocationID, "design", r.OutputSize)
	productLayer := domain.ProductVisualDerivedID(record.InvocationID, "product-layer", r.OutputSize)
	backgroundLayer := domain.ProductVisualDerivedID(record.InvocationID, "background-layer", r.OutputSize)
	var bound string
	var selected []byte
	e = tx.QueryRow(ctx, `SELECT design_id::text,composed_background FROM product_visual_method_designs WHERE invocation_id=$1 AND output_size=$2`, record.InvocationID, r.OutputSize).Scan(&bound, &selected)
	if r.Kind == "design.create" {
		if e == nil {
			return out, productVisualDesignInvalid("原尺寸已有设计，请在该版本上明确修改")
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
	} else {
		if e != nil {
			return out, e
		}
		var pin domain.ProductVisualCandidateV1
		if bound != designID || json.Unmarshal(selected, &pin) != nil || pin != *record.SelectedBackground {
			return out, productVisualMethodConflict("原构图身份或固定背景不一致")
		}
		var currentRevision int64
		if e = tx.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, designID, p.WorkspaceID, projectID, r.Action.BranchID).Scan(&currentRevision); e != nil {
			return out, e
		}
		if currentRevision != r.ExpectedDesignRevision {
			return out, productVisualMethodConflict("原设计版本已改变，未覆盖后续修改")
		}
	}
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ProductVisualDerivedID(r.Action.MessageID, "command", r.Kind), CorrelationID: r.Action.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: projectID, BranchID: r.Action.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}}
	switch r.Kind {
	case "design.create":
		c.Type = "entity.create"
		c.Payload = marshalJSON(domain.Row{"id": designID, "type": "design", "title": "商品视觉 · " + r.OutputSize, "properties": r.Properties.Row()})
	case "design.update":
		c.Type = "entity.update"
		c.Payload = marshalJSON(domain.Row{"id": designID, "properties": r.Properties.Row()})
		c.ExpectedRevisions[designID] = r.ExpectedDesignRevision
	case "design.undo":
		c.Type = "command.undo"
		c.Payload = marshalJSON(domain.Row{"commandId": r.OriginalCommandID})
		c.ExpectedRevisions[designID] = r.ExpectedDesignRevision
	}
	if r.Properties != nil {
		if e = designVerify(ctx, tx, record, r.OutputSize, designID, *r.Properties, productLayer, backgroundLayer); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, "SAVEPOINT product_visual_design_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT product_visual_design_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT product_visual_design_preview")
	}()
	x := &commandTx{ctx: productVisualBrandContext(ctx, c, designID, r), tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution(productVisualDesignPrimitive(r.Kind))}
	if r.Kind == "design.undo" {
		if e = guardProductVisualDesignUndo(x, r, designID); e != nil {
			return out, e
		}
		if e = removeProductVisualUndoneDesignBinding(ctx, tx, r); e != nil {
			return out, e
		}
	}
	if e = x.apply(); e == nil {
		e = x.finishFilmPrimitive()
	}
	if e != nil {
		return out, e
	}
	if len(x.changes) == 0 {
		return out, domain.E("no_change", "本次图层没有变化")
	}
	for _, change := range x.changes {
		if change.ResourceType == "entity" && change.ResourceID == designID {
			continue
		}
		if change.ResourceType == "boardItem" && domain.String(change.After, "entity_id") == designID {
			continue
		}
		if change.ResourceType == "boardItem" && domain.String(change.Before, "entity_id") == designID {
			continue
		}
		return out, productVisualDesignInvalid("构图修改包含非本设计的资源")
	}
	reads := []domain.FilmResourceVersionV1{}
	for _, v := range x.film.reads {
		reads = append(reads, v)
	}
	sort.Slice(reads, func(i, j int) bool {
		return reads[i].ResourceType+reads[i].ResourceID < reads[j].ResourceType+reads[j].ResourceID
	})
	leases, e := x.requiredEditLeases()
	if e != nil {
		return out, e
	}
	x.c.Scope = normalizedFilmScope(x.c.Scope)
	out = domain.ProductVisualDesignPlanV1{SchemaVersion: 1, Kind: "product-visual-design-plan", Request: r, DesignID: designID, ProductLayerID: productLayer, BackgroundLayerID: backgroundLayer, Background: *record.SelectedBackground, Command: x.c, Changes: normalizedFilmChanges(x.changes), ReadResources: reads, RequiredEditLeases: leases}
	out = normalizeProductVisualDesignPlan(out)
	out.Digest = domain.ProductVisualHash(out)
	return out, nil
}
func (s *Store) PreviewProductVisualDesign(ctx context.Context, p Principal, project string, r domain.ProductVisualDesignRequestV1, verify ProductVisualAssetVerifier, designVerify ProductVisualDesignVerifier) (domain.ProductVisualDesignPlanV1, error) {
	var out domain.ProductVisualDesignPlanV1
	if e := r.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockProductVisualMethod(ctx, tx, r.Action.InvocationID); e != nil {
		return out, e
	}
	row, e := storyStepProject(ctx, tx, p, project, r.Action.BranchID)
	if e != nil {
		return out, e
	}
	return compileProductVisualDesign(ctx, tx, p, row, r, verify, designVerify)
}
func guardProductVisualDesignUndo(x *commandTx, r domain.ProductVisualDesignRequestV1, design string) error {
	var actor, invocation, state, canonical, hash string
	var raw, changes []byte
	var undone *string
	e := x.tx.QueryRow(x.ctx, `SELECT o.actor_id::text,o.invocation_id,o.state,o.canonical_request,o.request_hash,o.receipt,c.changes,c.undone_by::text FROM product_visual_method_commands o JOIN commands c ON c.id=o.command_id WHERE o.command_id=$1 AND c.workspace_id=$2 AND c.project_id=$3 AND c.branch_id=$4`, r.OriginalCommandID, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID).Scan(&actor, &invocation, &state, &canonical, &hash, &raw, &changes, &undone)
	if e != nil {
		return e
	}
	var receipt ProductVisualDesignReceiptV1
	if actor != x.p.UserID || invocation != r.Action.InvocationID || state != "applied" || undone != nil || Hash(canonical) != hash || json.Unmarshal(raw, &receipt) != nil || receipt.Request == nil || receipt.Request.Request.Kind == "design.undo" || receipt.Request.DesignID != design || receipt.Request.Request.OutputSize != r.OutputSize {
		return productVisualMethodConflict("仅能撤回自己在此方法、此尺寸的一次原构图修改")
	}
	var group []domain.Change
	if json.Unmarshal(changes, &group) != nil || !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(group)), marshalJSON(receipt.Request.Changes)) {
		return productVisualMethodUnverifiable("原完整变更组无法核对")
	}
	var rendered bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_renders WHERE invocation_id=$1 AND output_size=$2)`, r.Action.InvocationID, r.OutputSize).Scan(&rendered); e != nil {
		return e
	}
	if receipt.Request.Request.Kind == "design.create" && rendered {
		return productVisualMethodConflict("已有实际渲染依赖本设计，不能删除原件；请明确修改设计")
	}
	for _, change := range group {
		if change.After == nil {
			return productVisualDesignInvalid("原构图不支持递归恢复删除")
		}
		current, e := x.load(change.ResourceType, change.ResourceID, false)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(filmSemanticRow(current), filmSemanticRow(change.After)) {
			return productVisualMethodConflict("设计或伴随画板已有后续修改，未覆盖撤回")
		}
	}
	return nil
}

// Only deleting an original design-create command removes this derived binding.
// Preview invokes this inside its rollback-only savepoint; apply invokes it
// inside the same transaction as the original undo. No history is deleted.
func removeProductVisualUndoneDesignBinding(ctx context.Context, tx pgx.Tx, r domain.ProductVisualDesignRequestV1) error {
	if r.Kind != "design.undo" {
		return nil
	}
	var kind string
	if e := tx.QueryRow(ctx, `SELECT receipt->'request'->'request'->>'kind' FROM product_visual_method_commands WHERE command_id=$1 AND invocation_id=$2 AND state='applied'`, r.OriginalCommandID, r.Action.InvocationID).Scan(&kind); e != nil {
		return e
	}
	if kind == "design.create" {
		_, e := tx.Exec(ctx, `DELETE FROM product_visual_method_designs WHERE invocation_id=$1 AND output_size=$2`, r.Action.InvocationID, r.OutputSize)
		return e
	}
	return nil
}
