package data

import (
	"fmt"
	"orafo/internal/domain"
	"strings"
)

func validateEntityDetailArchive(s domain.Snapshot, kinds map[string]string) error {
	fail := func(s string) error { return domain.E("invalid_archive", s) }
	entities, docs, versions, takes, assets := map[string]domain.Row{}, map[string]domain.Row{}, map[string]domain.Row{}, map[string]domain.Row{}, map[string]domain.Row{}
	identities := map[string]bool{}
	for _, r := range s.Entities {
		entities[domain.String(r, "id")] = r
	}
	for _, r := range s.Takes {
		takes[domain.String(r, "id")] = r
	}
	for _, r := range s.Assets {
		assets[domain.String(r, "id")] = r
	}
	for _, r := range s.EntityDetailDocuments {
		id, entity, kind := domain.String(r, "id"), domain.String(r, "entityId"), domain.String(r, "kind")
		if kinds[entity] != "entity" || len(domain.DetailFields(domain.String(entities[entity], "type"), kind)) == 0 {
			return fail("实体资料所属对象或维度无效")
		}
		if kind == "identity" {
			if identities[entity] {
				return fail("同一实体有重复身份资料")
			}
			identities[entity] = true
		}
		docs[id] = r
	}
	for _, r := range s.EntityDetailVersions {
		doc := docs[domain.String(r, "documentId")]
		if doc == nil || r["entityId"] != doc["entityId"] || r["kind"] != doc["kind"] || domain.Number(r, "versionNumber") < 1 || domain.Number(r, "revision") != 1 {
			return fail("实体资料版本归属或序号无效")
		}
		b, e := detailBody(r)
		if e != nil {
			return e
		}
		if e = domain.ValidateDetailBody(domain.String(entities[domain.String(r, "entityId")], "type"), domain.String(r, "kind"), b); e != nil {
			return e
		}
		source := domain.DecodeRow(r["sourceSnapshot"])
		if domain.DetailContentHash(domain.String(r, "kind"), b, source) != domain.String(r, "contentHash") {
			return fail("实体资料固定内容hash不符")
		}
		if b.SourceTakeID != "" {
			take := takes[b.SourceTakeID]
			asset := assets[domain.String(take, "assetId")]
			if take == nil || asset == nil || take["entityId"] != r["entityId"] || source["takeId"] != take["id"] || source["assetId"] != asset["id"] || source["sha256"] != asset["sha256"] || source["mimeType"] != asset["mimeType"] || domain.Number(source, "size") != domain.Number(asset, "size") {
				return fail("实体资料原件及字节来源不完整")
			}
		} else if len(source) > 0 {
			return fail("无原件的资料不能伪造素材证据")
		}
		versions[domain.String(r, "id")] = r
	}
	decisions := map[string]domain.Row{}
	for _, r := range s.EntityDetailDecisions {
		version := versions[domain.String(r, "versionId")]
		if version == nil || r["documentId"] != version["documentId"] || r["entityId"] != version["entityId"] || (r["action"] != "confirmed" && r["action"] != "withdrawn") || domain.Number(r, "decisionNumber") < 1 || domain.Number(r, "revision") != 1 {
			return fail("资料确认历史身份无效")
		}
		old := decisions[domain.String(r, "versionId")]
		if old == nil || domain.Number(r, "decisionNumber") > domain.Number(old, "decisionNumber") {
			decisions[domain.String(r, "versionId")] = r
		}
	}
	for _, r := range s.EntityDetailDocuments {
		for _, key := range []string{"draftVersionId", "confirmedVersionId"} {
			id := domain.String(r, key)
			if id == "" {
				continue
			}
			v := versions[id]
			if v == nil || v["documentId"] != r["id"] {
				return fail("资料头指针没有对应固定版本")
			}
			if key == "confirmedVersionId" && domain.String(decisions[id], "action") != "confirmed" {
				return fail("可引用资料头没有有效确认记录")
			}
		}
	}
	for _, r := range s.ReferenceBindings {
		var spec domain.ReferenceSpec
		if e := strictValue(r["spec"], &spec); e != nil {
			return e
		}
		if spec.DetailPin == nil {
			continue
		}
		seen := map[string]bool{}
		for i, id := range append([]string{spec.DetailPin.IdentityVersionID}, spec.DetailPin.StateVersionIDs...) {
			v := versions[id]
			kind := domain.String(v, "kind")
			if v == nil || v["entityId"] != spec.SourceEntityID || (i == 0 && kind != "identity") || (i > 0 && kind == "identity") || seen[kind] {
				return fail("引用中的固定实体资料不完整或串到其他实体")
			}
			seen[kind] = true
		}
	}
	for _, r := range s.Constraints {
		docID, key, ok := detailProtectedField(domain.String(r, "field"))
		if !ok {
			continue
		}
		d := docs[docID]
		if d == nil || d["entityId"] != r["entityId"] {
			return fail("资料字段保护来源缺失")
		}
		found := false
		for _, f := range domain.DetailFields(domain.String(entities[domain.String(d, "entityId")], "type"), domain.String(d, "kind")) {
			found = found || f.Key == key
		}
		if !found {
			return fail("资料保护字段不属于该维度")
		}
	}
	return nil
}

func (x *commandTx) importEntityDetails(s domain.Snapshot, ids map[string]string) error {
	for _, raw := range s.EntityDetailDocuments {
		r := fromAPI(domain.DecodeRow(remapArchive(raw, ids)))
		if e := x.insert("entityDetailDocument", domain.Row{"id": r["id"], "entity_id": r["entity_id"], "kind": r["kind"], "draft_version_id": r["draft_version_id"], "confirmed_version_id": nil}); e != nil {
			return e
		}
		x.c.ExpectedRevisions[domain.String(r, "id")] = 1
	}
	for _, raw := range s.EntityDetailVersions {
		r := fromAPI(domain.DecodeRow(remapArchive(raw, ids)))
		prior := []domain.Row{}
		for _, d := range s.EntityDetailDecisions {
			if d["versionId"] == raw["id"] {
				prior = append(prior, d)
			}
		}
		audit := domain.Row{"sourceProjectId": s.Project.ID, "sourceVersionId": raw["id"], "sourceContentHash": raw["contentHash"], "sourceDecisions": prior, "prior": raw["sourceAudit"]}
		if e := x.insert("entityDetailVersion", domain.Row{"id": r["id"], "document_id": r["document_id"], "entity_id": r["entity_id"], "kind": r["kind"], "version_number": r["version_number"], "body": r["body"], "source_snapshot": r["source_snapshot"], "content_hash": r["content_hash"], "source_audit": audit, "actor_id": x.p.UserID}); e != nil {
			return e
		}
	}
	// Source decisions are attribution only. No destination approval is created.
	return nil
}

func remapDetailField(field string, ids map[string]string) string {
	id, key, ok := detailProtectedField(field)
	if ok && ids[id] != "" {
		return "entityDetails." + ids[id] + "." + key
	}
	return field
}

// Divergent branches can each create v2. A newly imported immutable row receives
// an unused local display number, retaining its original number as source audit.
func (x *commandTx) prepareDetailMergeRow(kind string, row domain.Row) error {
	if kind != "entityDetailVersion" && kind != "entityDetailDecision" {
		return nil
	}
	column := "version_number"
	if kind == "entityDetailDecision" {
		column = "decision_number"
	}
	var max int64
	if e := x.tx.QueryRow(x.ctx, fmt.Sprintf("SELECT COALESCE(MAX(%s),0) FROM %s WHERE document_id=$1", column, tableNames[kind]), row["document_id"]).Scan(&max); e != nil {
		return e
	}
	number := int64(domain.Number(row, column))
	if number <= max {
		var exists bool
		if e := x.tx.QueryRow(x.ctx, fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s WHERE document_id=$1 AND %s=$2)", tableNames[kind], column), row["document_id"], number).Scan(&exists); e != nil {
			return e
		}
		if exists {
			return domain.E("merge_conflict", "资料版本序号与目标已存历史冲突；不可改写固定版本，请在目标保存新修订")
		}
	}
	return nil
}

// The project lock serializes numbering across copies of the same logical document.
// Parallel branches retain stable numbers when their immutable versions are merged.
func (x *commandTx) nextDetailNumber(documentID, table, column string) (int64, error) {
	var n int64
	e := x.tx.QueryRow(x.ctx, fmt.Sprintf(`SELECT COALESCE(MAX(v.%s),0)+1 FROM %s v WHERE v.project_id=$2 AND (v.document_id=$1 OR v.document_id IN (SELECT b.resource_id FROM branch_identities b WHERE b.project_id=$2 AND b.resource_type='entityDetailDocument' AND b.logical_id=(SELECT a.logical_id FROM branch_identities a WHERE a.resource_id=$1)))`, column, table), documentID, x.c.ProjectID).Scan(&n)
	return n, e
}

func isDetailResource(kind string) bool { return strings.HasPrefix(kind, "entityDetail") }
