package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func init() {
	for kind, table := range map[string]string{"entityDetailDocument": "entity_detail_documents", "entityDetailVersion": "entity_detail_versions", "entityDetailDecision": "entity_detail_decisions"} {
		tableNames[kind] = table
		branchResourceTables[kind] = table
	}
	next := []string{}
	for _, kind := range branchInsertOrder {
		if kind == "referenceBinding" {
			next = append(next, "entityDetailDocument", "entityDetailVersion", "entityDetailDecision")
		}
		next = append(next, kind)
	}
	branchInsertOrder = next
}

func detailBody(row domain.Row) (domain.DetailBody, error) {
	var b domain.DetailBody
	e := strictValue(row["body"], &b)
	return b, e
}
func detailSource(ctx context.Context, q querier, projectID, branchID, entityID, takeID string) (domain.Row, error) {
	if takeID == "" {
		return domain.Row{}, nil
	}
	rr, e := rows(ctx, q, `SELECT jsonb_build_object('takeId',t.id,'assetId',a.id,'sha256',a.sha256,'mimeType',a.mime_type,'size',a.size,'width',a.width,'height',a.height,'name',a.name) FROM takes t JOIN assets a ON a.id=t.asset_id JOIN creative_entities e ON e.id=t.entity_id WHERE t.id=$1 AND t.entity_id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND a.project_id=$3 AND e.branch_id=$4`, takeID, entityID, projectID, branchID)
	if e != nil {
		return nil, e
	}
	if len(rr) != 1 {
		return nil, domain.E("source_unavailable", "所选原件不存在或不属于本实体和方案")
	}
	r := rr[0]
	if !strings.HasPrefix(domain.String(r, "mimeType"), "image/") {
		return nil, domain.E("port_type_mismatch", "实体视觉资料的原件需要真实图片")
	}
	r["url"] = "/api/v1/assets/" + domain.String(r, "assetId") + "/file"
	return r, nil
}
func detailVersion(ctx context.Context, q querier, projectID, branchID, id string) (domain.Row, error) {
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "资料版本ID无效")
	}
	rr, e := rows(ctx, q, `SELECT to_jsonb(v) FROM entity_detail_versions v WHERE id=$1 AND project_id=$2 AND branch_id=$3`, id, projectID, branchID)
	if e != nil {
		return nil, e
	}
	if len(rr) != 1 {
		return nil, domain.E("source_unavailable", "资料版本不在本项目方案或已不可读取")
	}
	return rr[0], nil
}
func detailDecision(ctx context.Context, q querier, projectID, branchID, versionID string) (string, error) {
	var action string
	e := q.QueryRow(ctx, `SELECT action FROM entity_detail_decisions WHERE project_id=$1 AND branch_id=$2 AND version_id=$3 ORDER BY decision_number DESC LIMIT 1`, projectID, branchID, versionID).Scan(&action)
	if errors.Is(e, pgx.ErrNoRows) {
		return "draft", nil
	}
	return action, e
}

func (x *commandTx) saveEntityDetails() error {
	r, e := payload(x.c, "id", "entityId", "kind", "body")
	if e != nil {
		return e
	}
	id, entityID, kind := domain.String(r, "id"), domain.String(r, "entityId"), domain.String(r, "kind")
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "资料文档ID无效")
	}
	if e = x.scoped(entityID); e != nil {
		return e
	}
	entity, e := x.load("entity", entityID, false)
	if e != nil {
		return e
	}
	var body domain.DetailBody
	if e = strictValue(r["body"], &body); e != nil {
		return e
	}
	if e = domain.ValidateDetailBody(domain.String(entity, "type"), kind, body); e != nil {
		return e
	}
	if e = checkDetailBodyBrief(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, entityID, kind, body); e != nil {
		return e
	}
	before, e := x.load("entityDetailDocument", id, true)
	exists := e == nil
	if e != nil {
		var de *domain.Error
		if !errors.As(e, &de) || de.Code != "not_found" {
			return e
		}
	}
	if exists && (domain.String(before, "entity_id") != entityID || domain.String(before, "kind") != kind) {
		return domain.E("scope_mismatch", "资料所属实体与维度不可更换")
	}
	if !exists && kind == "identity" {
		var count int
		if e = x.tx.QueryRow(x.ctx, `SELECT count(*) FROM entity_detail_documents WHERE entity_id=$1 AND kind='identity'`, entityID).Scan(&count); e != nil {
			return e
		}
		if count > 0 {
			return domain.E("revision_conflict", "该实体已有身份资料，请读取现有身份后修改")
		}
	}
	source, e := detailSource(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, entityID, body.SourceTakeID)
	if e != nil {
		return e
	}
	if exists && domain.String(before, "draft_version_id") != "" {
		old, e := detailVersion(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, domain.String(before, "draft_version_id"))
		if e != nil {
			return e
		}
		oldBody, e := detailBody(old)
		if e != nil {
			return e
		}
		if reflect.DeepEqual(oldBody, body) && domain.DetailContentHash(kind, body, source) == domain.String(old, "content_hash") {
			return domain.E("no_change", "资料没有未保存修改")
		}
	}
	if !exists {
		if e = x.insert("entityDetailDocument", domain.Row{"id": id, "entity_id": entityID, "kind": kind}); e != nil {
			return e
		}
		before, e = x.load("entityDetailDocument", id, false)
		if e != nil {
			return e
		}
	}
	var n int64
	if n, e = x.nextDetailNumber(id, "entity_detail_versions", "version_number"); e != nil {
		return e
	}
	versionID := domain.ID()
	if e = x.insert("entityDetailVersion", domain.Row{"id": versionID, "document_id": id, "entity_id": entityID, "kind": kind, "version_number": n, "body": asRow(body), "source_snapshot": source, "content_hash": domain.DetailContentHash(kind, body, source), "actor_id": x.p.UserID}); e != nil {
		return e
	}
	return x.update("entityDetailDocument", before, domain.Row{"draft_version_id": versionID, "updated_at": Now()})
}

func (x *commandTx) decideEntityDetails(withdraw bool) error {
	r, e := payload(x.c, "id", "versionId", "reason")
	if e != nil {
		return e
	}
	doc, e := x.load("entityDetailDocument", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	entityID := domain.String(doc, "entity_id")
	if e = x.scoped(entityID); e != nil {
		return e
	}
	if _, e = x.load("entity", entityID, false); e != nil {
		return e
	}
	v, e := detailVersion(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, domain.String(r, "versionId"))
	if e != nil {
		return e
	}
	if domain.String(v, "document_id") != domain.String(doc, "id") {
		return domain.E("scope_mismatch", "所选版本不属于此资料")
	}
	reason := strings.TrimSpace(domain.String(r, "reason"))
	if len(reason) > 4000 {
		return domain.E("invalid_argument", "决定说明过长")
	}
	state, e := detailDecision(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, domain.String(v, "id"))
	if e != nil {
		return e
	}
	action := "confirmed"
	if withdraw {
		action = "withdrawn"
		if state != "confirmed" {
			return domain.E("no_change", "此版本目前不是可引用版本")
		}
		if reason == "" {
			return domain.E("invalid_argument", "撤回资料确认需要原因")
		}
	} else {
		if domain.String(doc, "draft_version_id") != domain.String(v, "id") {
			return domain.E("revision_conflict", "只能确认当前已保存草稿；请核对所选版本")
		}
		if state == "confirmed" {
			return domain.E("no_change", "此资料版本已经确认")
		}
		if state == "withdrawn" {
			return domain.E("source_unconfirmed", "已撤回的版本不能重新批准；请更正并保存新版本")
		}
		body, e := detailBody(v)
		if e != nil {
			return e
		}
		if body.SourceNature == "unspecified" || strings.TrimSpace(body.SourceNote) == "" {
			return domain.E("source_unconfirmed", "先说明资料来源或人工创作意图，再确认可引用版本")
		}
		source, e := detailSource(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, entityID, body.SourceTakeID)
		if e != nil {
			return e
		}
		if domain.DetailContentHash(domain.String(v, "kind"), body, source) != domain.String(v, "content_hash") {
			return domain.E("source_changed", "原件证据与已保存版本不一致")
		}
	}
	var n int64
	if n, e = x.nextDetailNumber(domain.String(doc, "id"), "entity_detail_decisions", "decision_number"); e != nil {
		return e
	}
	if e = x.insert("entityDetailDecision", domain.Row{"id": domain.ID(), "document_id": doc["id"], "version_id": v["id"], "entity_id": entityID, "action": action, "reason": reason, "actor_id": x.p.UserID, "decision_number": n}); e != nil {
		return e
	}
	patch := domain.Row{"updated_at": Now()}
	if !withdraw {
		patch["confirmed_version_id"] = v["id"]
	} else if doc["confirmed_version_id"] == v["id"] {
		patch["confirmed_version_id"] = nil
	}
	return x.update("entityDetailDocument", doc, patch)
}

func (s *Store) EntityDetails(ctx context.Context, p Principal, projectID, branchID, entityID string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, projectID); e != nil {
		return nil, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, projectID, branchID); e != nil {
		return nil, e
	}
	ee, e := rows(ctx, tx, `SELECT to_jsonb(e) FROM creative_entities e WHERE id=$1 AND project_id=$2 AND branch_id=$3`, entityID, projectID, branchID)
	if e != nil {
		return nil, e
	}
	if len(ee) != 1 {
		return nil, domain.E("not_found", "实体不存在于本方案")
	}
	kind := domain.String(ee[0], "type")
	if len(domain.DetailFields(kind, "identity")) == 0 {
		return nil, domain.E("invalid_argument", "此工作面仅适用于角色、商品和场景")
	}
	out := domain.Row{"entity": API(ee[0]), "branchId": branchID, "definitions": map[string]any{}}
	defs := out["definitions"].(map[string]any)
	for _, k := range []string{"identity", "costume", "expression", "pose", "productVariant", "environment"} {
		if f := domain.DetailFields(kind, k); len(f) > 0 {
			defs[k] = domain.Row{"label": domain.DetailKindLabel(k), "fields": f}
		}
	}
	for key, table := range map[string]string{"documents": "entity_detail_documents", "versions": "entity_detail_versions", "decisions": "entity_detail_decisions", "constraints": "constraints"} {
		rr, e := rows(ctx, tx, fmt.Sprintf("SELECT to_jsonb(t) FROM %s t WHERE project_id=$1 AND branch_id=$2 AND entity_id=$3", table), projectID, branchID, entityID)
		if e != nil {
			return nil, e
		}
		aa := []domain.Row{}
		for _, r := range rr {
			aa = append(aa, API(r))
		}
		out[key] = aa
	}
	refs, e := rows(ctx, tx, `SELECT to_jsonb(r) FROM reference_bindings r WHERE project_id=$1 AND branch_id=$2 AND source_entity_id=$3 ORDER BY created_at,id`, projectID, branchID, entityID)
	if e != nil {
		return nil, e
	}
	rr := []domain.Row{}
	for _, r := range refs {
		rr = append(rr, API(r))
	}
	out["references"] = rr
	takes, e := rows(ctx, tx, `SELECT to_jsonb(t)||jsonb_build_object('asset',to_jsonb(a)-'storage_key') FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.project_id=$1 AND t.branch_id=$2 AND t.entity_id=$3 ORDER BY t.created_at,t.id`, projectID, branchID, entityID)
	if e != nil {
		return nil, e
	}
	aa := []domain.Row{}
	for _, r := range takes {
		take := API(r)
		asset := API(domain.DecodeRow(r["asset"]))
		asset["url"] = "/api/v1/assets/" + domain.String(asset, "id") + "/file"
		take["asset"] = asset
		aa = append(aa, take)
	}
	out["takes"] = aa
	return out, tx.Commit(ctx)
}

// SELECT-only receipt retrieval remains available to a current viewer.
func (s *Store) EntityDetailCommandReceipt(ctx context.Context, p Principal, projectID, branchID, id string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, projectID); e != nil {
		return nil, e
	}
	if _, e := branchRow(ctx, s.Pool, projectID, branchID); e != nil {
		return nil, e
	}
	var typ, actor string
	var raw []byte
	e := s.Pool.QueryRow(ctx, `SELECT type,actor_id,result FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, id, p.WorkspaceID, projectID, branchID).Scan(&typ, &actor, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "原命令回执尚未找到；不能据此认定此前未提交")
	}
	if e != nil {
		return nil, e
	}
	if !strings.HasPrefix(typ, "entityDetails.") && typ != "constraint.set" {
		return nil, domain.E("not_found", "该命令不属于实体资料工作面")
	}
	var result domain.Result
	if e = json.Unmarshal(raw, &result); e != nil {
		return nil, e
	}
	return domain.Row{"commandId": id, "type": typ, "actorId": actor, "result": result}, nil
}
