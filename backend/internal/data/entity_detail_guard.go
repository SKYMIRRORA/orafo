package data

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

func checkDetailBodyBrief(ctx context.Context, q querier, projectID, branchID, entityID, kind string, b domain.DetailBody) error {
	rr, e := rows(ctx, q, `SELECT to_jsonb(b) FROM briefs b WHERE project_id=$1 AND branch_id=$2`, projectID, branchID)
	if e != nil {
		return e
	}
	if len(rr) == 0 {
		return nil
	}
	d := briefDocument(rr[0])
	prefix := "entityDetails." + kind + "."
	for _, c := range d.Constraints {
		if c.Status != "active" || c.Level != "hard" || !strings.HasPrefix(c.Field, prefix) || !relevant(c.EntityIDs, []string{entityID}) {
			continue
		}
		key := strings.TrimPrefix(c.Field, prefix)
		value, ok := b.Fields[key]
		if !ok || domain.DetailValueText(value) != c.Value {
			return &domain.Error{Code: "constraint_violation", Message: "此资料字段与简报硬保护不一致，请在简报明确修订来源", Details: domain.Row{"constraintId": c.ID, "field": key, "requiredValue": c.Value, "actual": value}}
		}
	}
	for _, f := range d.Facts {
		if f.Status != "confirmed" || !strings.HasPrefix(f.Field, prefix) || (f.SubjectEntityID != "" && f.SubjectEntityID != entityID) {
			continue
		}
		if value, ok := b.Fields[strings.TrimPrefix(f.Field, prefix)]; ok && domain.DetailValueText(value) != f.Value {
			return &domain.Error{Code: "fact_conflict", Message: "资料与简报已确认事实冲突，请先核对两份来源", Details: domain.Row{"factId": f.ID, "field": f.Field, "briefValue": f.Value, "actual": value}}
		}
	}
	return nil
}

func (x *commandTx) validateNewDetailRow(kind string, r domain.Row) error {
	project, branch, entity := domain.String(r, "project_id"), domain.String(r, "branch_id"), domain.String(r, "entity_id")
	ee, e := rows(x.ctx, x.tx, `SELECT to_jsonb(e) FROM creative_entities e WHERE id=$1 AND project_id=$2 AND branch_id=$3`, entity, project, branch)
	if e != nil {
		return e
	}
	if len(ee) != 1 {
		return domain.E("source_unavailable", "资料所属实体不存在于当前方案")
	}
	if kind == "entityDetailVersion" {
		b, e := detailBody(r)
		if e != nil {
			return e
		}
		if e = domain.ValidateDetailBody(domain.String(ee[0], "type"), domain.String(r, "kind"), b); e != nil {
			return e
		}
		source, e := detailSource(x.ctx, x.tx, project, branch, entity, b.SourceTakeID)
		if e != nil {
			return e
		}
		if domain.DetailContentHash(domain.String(r, "kind"), b, source) != domain.String(r, "content_hash") {
			return domain.E("source_changed", "资料内容或原件校验不符")
		}
		docs, e := rows(x.ctx, x.tx, `SELECT to_jsonb(d) FROM entity_detail_documents d WHERE id=$1 AND project_id=$2 AND branch_id=$3`, r["document_id"], project, branch)
		if e != nil {
			return e
		}
		if len(docs) != 1 || docs[0]["entity_id"] != r["entity_id"] || docs[0]["kind"] != r["kind"] {
			return domain.E("scope_mismatch", "资料版本归属不符")
		}
	} else if kind == "entityDetailDecision" {
		v, e := detailVersion(x.ctx, x.tx, project, branch, domain.String(r, "version_id"))
		if e != nil {
			return e
		}
		if v["document_id"] != r["document_id"] || v["entity_id"] != r["entity_id"] {
			return domain.E("scope_mismatch", "确认决定的版本归属不符")
		}
	} else if kind == "entityDetailDocument" {
		for _, key := range []string{"draft_version_id", "confirmed_version_id"} {
			id := domain.String(r, key)
			if id == "" {
				continue
			}
			v, e := detailVersion(x.ctx, x.tx, project, branch, id)
			if e != nil {
				return e
			}
			if v["document_id"] != r["id"] || v["entity_id"] != r["entity_id"] || v["kind"] != r["kind"] {
				return domain.E("scope_mismatch", "资料头指针的版本不属于此资料")
			}
			if key == "confirmed_version_id" {
				status, e := detailDecision(x.ctx, x.tx, project, branch, id)
				if e != nil {
					return e
				}
				if status != "confirmed" {
					return domain.E("source_unconfirmed", "资料头指针没有有效确认")
				}
			}
		}
	}
	return nil
}

// Replacing a pin does not make a lock on its existing state disappear.
func checkLockedDetailTransition(ctx context.Context, q querier, projectID, branchID string, before domain.Row, next domain.ReferenceSpec) error {
	if before == nil {
		return nil
	}
	var old domain.ReferenceSpec
	if e := strictValue(before["spec"], &old); e != nil {
		return e
	}
	if old.DetailPin == nil {
		return nil
	}
	locks, e := rows(ctx, q, `SELECT to_jsonb(c) FROM constraints c WHERE project_id=$1 AND branch_id=$2 AND entity_id=$3 AND enabled`, projectID, branchID, old.SourceEntityID)
	if e != nil {
		return e
	}
	if len(locks) == 0 {
		return nil
	}
	var resolved *domain.ResolvedDetailPin
	if next.DetailPin != nil {
		value, e := resolveDetailPin(ctx, q, projectID, branchID, next.SourceEntityID, *next.DetailPin)
		if e != nil {
			return e
		}
		resolved = &value
	}
	for _, id := range detailVersionIDs(*old.DetailPin) {
		v, e := detailVersion(ctx, q, projectID, branchID, id)
		if e != nil {
			return e
		}
		body, e := detailBody(v)
		if e != nil {
			return e
		}
		for _, lock := range locks {
			docID, key, ok := detailProtectedField(domain.String(lock, "field"))
			if !ok || docID != domain.String(v, "document_id") {
				continue
			}
			path := domain.String(v, "kind") + "." + key
			original := body.Fields[key]
			if override, ok := old.DetailPin.Overrides[path]; ok {
				original = override
			}
			if resolved == nil || !reflect.DeepEqual(original, resolved.Effective[path]) {
				return &domain.Error{Code: "constraint_violation", Message: "替换资料版本不能绕过原绑定的字段保护，请先明确解除来源保护", Details: domain.Row{"constraintId": lock["id"], "field": path, "documentId": docID}}
			}
		}
	}
	return nil
}
