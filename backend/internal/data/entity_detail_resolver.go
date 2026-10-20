package data

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"orafo/internal/domain"
)

func resolveDetailPin(ctx context.Context, q querier, projectID, branchID, entityID string, p domain.DetailPin) (domain.ResolvedDetailPin, error) {
	out := domain.ResolvedDetailPin{IdentityVersionID: p.IdentityVersionID, StateVersionIDs: append([]string{}, p.StateVersionIDs...), Versions: []domain.Row{}, Effective: map[string]domain.DetailValue{}, Sources: map[string]domain.Row{}}
	if e := domain.ValidateDetailPinShape(p); e != nil {
		return out, e
	}
	rr, e := rows(ctx, q, `SELECT to_jsonb(e) FROM creative_entities e WHERE id=$1 AND project_id=$2 AND branch_id=$3`, entityID, projectID, branchID)
	if e != nil {
		return out, e
	}
	if len(rr) != 1 {
		return out, domain.E("source_unavailable", "实体资料的源对象已不可读取")
	}
	entityType := domain.String(rr[0], "type")
	ids := append([]string{p.IdentityVersionID}, p.StateVersionIDs...)
	kinds := map[string]bool{}
	for i, id := range ids {
		v, e := detailVersion(ctx, q, projectID, branchID, id)
		if e != nil {
			return out, e
		}
		kind := domain.String(v, "kind")
		if domain.String(v, "entity_id") != entityID || (i == 0 && kind != "identity") || (i > 0 && kind == "identity") || kinds[kind] {
			return out, domain.E("scope_mismatch", "身份和状态必须来自同一实体，且每种状态只能选一个版本")
		}
		kinds[kind] = true
		status, e := detailDecision(ctx, q, projectID, branchID, id)
		if e != nil {
			return out, e
		}
		if status != "confirmed" {
			return out, domain.E("source_unconfirmed", "所选资料版本尚未确认或已经撤回")
		}
		body, e := detailBody(v)
		if e != nil {
			return out, e
		}
		if e = domain.ValidateDetailBody(entityType, kind, body); e != nil {
			return out, e
		}
		source, e := detailSource(ctx, q, projectID, branchID, entityID, body.SourceTakeID)
		if e != nil {
			return out, e
		}
		if domain.DetailContentHash(kind, body, source) != domain.String(v, "content_hash") {
			return out, domain.E("source_changed", "固定资料内容或原件校验不一致")
		}
		label := fmt.Sprintf("%s · %s v%.0f", domain.DetailKindLabel(kind), body.Name, domain.Number(v, "version_number"))
		for key, value := range body.Fields {
			path := kind + "." + key
			out.Effective[path] = value
			out.Sources[path] = domain.Row{"versionId": id, "documentId": v["document_id"], "field": key, "label": label, "sourceNature": body.SourceNature, "sourceNote": body.SourceNote}
		}
		out.Versions = append(out.Versions, domain.Row{"id": id, "documentId": v["document_id"], "kind": kind, "number": v["version_number"], "hash": v["content_hash"], "name": body.Name, "sourceTakeId": body.SourceTakeID, "source": source})
	}
	locks, e := rows(ctx, q, `SELECT to_jsonb(c) FROM constraints c WHERE project_id=$1 AND branch_id=$2 AND entity_id=$3 AND enabled`, projectID, branchID, entityID)
	if e != nil {
		return out, e
	}
	for key, value := range p.Overrides {
		original, ok := out.Effective[key]
		if !ok || strings.HasPrefix(key, "identity.") {
			return out, domain.E("invalid_argument", "覆盖字段不属于所选状态版本")
		}
		source := out.Sources[key]
		lockPath := "entityDetails." + domain.String(source, "documentId") + "." + domain.String(source, "field")
		for _, lock := range locks {
			if domain.String(lock, "field") == lockPath && !reflect.DeepEqual(original, value) {
				return out, &domain.Error{Code: "constraint_violation", Message: "此状态字段受保护，请在实际来源修订保护", Details: domain.Row{"constraintId": lock["id"], "field": key, "source": source}}
			}
		}
		out.Effective[key] = value
		out.Sources[key] = domain.Row{"versionId": source["versionId"], "documentId": source["documentId"], "field": source["field"], "label": "仅此目标覆盖；原状态仍为 " + domain.String(source, "label")}
	}
	out.Text = domain.DetailEffectiveText(out.Effective, out.Sources)
	digest, _ := json.Marshal(domain.Row{"versions": out.Versions, "effective": out.Effective, "sources": out.Sources})
	out.Digest = Hash(string(digest))
	return out, nil
}

func validateDetailBinding(ctx context.Context, q querier, projectID, branchID string, spec domain.ReferenceSpec) (*domain.ResolvedDetailPin, error) {
	if spec.CharacterPackagePin != nil {
		if e := validateCharacterPackageBinding(ctx, q, projectID, branchID, spec); e != nil {
			return nil, e
		}
	}
	if spec.DetailPin == nil {
		return nil, nil
	}
	resolved, e := resolveDetailPin(ctx, q, projectID, branchID, spec.SourceEntityID, *spec.DetailPin)
	if e != nil {
		return nil, e
	}
	if spec.VersionPolicy != "fixed" {
		return nil, domain.E("invalid_argument", "带实体资料版本的引用必须固定原件；动态媒体引用请另行明确核对")
	}
	// A selected identity plate must agree with the actual identity image sent.
	if spec.Role == "identity" && len(resolved.Versions) > 0 {
		take := domain.String(resolved.Versions[0], "sourceTakeId")
		if take != "" && take != spec.TakeID && spec.CharacterPackagePin == nil {
			return nil, domain.E("source_changed", "身份资料固定原件与此身份引用Take不同，请明确核对并修订绑定")
		}
	}
	briefs, e := rows(ctx, q, `SELECT to_jsonb(b) FROM briefs b WHERE project_id=$1 AND branch_id=$2`, projectID, branchID)
	if e != nil {
		return nil, e
	}
	if len(briefs) > 0 {
		d := briefDocument(briefs[0])
		targets := []string{spec.SourceEntityID}
		if spec.TargetEntityID != "" {
			targets = append(targets, spec.TargetEntityID)
		}
		for _, fact := range d.Facts {
			if fact.Status != "confirmed" || !strings.HasPrefix(fact.Field, "entityDetails.") || (fact.SubjectEntityID != "" && !relevant([]string{fact.SubjectEntityID}, targets)) {
				continue
			}
			key := strings.TrimPrefix(fact.Field, "entityDetails.")
			if value, ok := resolved.Effective[key]; ok && domain.DetailValueText(value) != fact.Value {
				return nil, &domain.Error{Code: "fact_conflict", Message: "固定实体资料与简报已确认事实不同，不能自动选用较新内容", Details: domain.Row{"factId": fact.ID, "field": key, "briefValue": fact.Value, "detailValue": value}}
			}
		}
		for _, c := range d.Constraints {
			if c.Status != "active" || c.Level != "hard" || !relevant(c.EntityIDs, targets) {
				continue
			}
			key := strings.TrimPrefix(c.Field, "entityDetails.")
			if !strings.HasPrefix(c.Field, "entityDetails.") {
				continue
			}
			value, ok := resolved.Effective[key]
			if !ok || domain.DetailValueText(value) != c.Value {
				return nil, &domain.Error{Code: "constraint_violation", Message: "实体引用与简报硬保护不一致，请先修订实际约束来源", Details: domain.Row{"constraintId": c.ID, "field": key, "requiredValue": c.Value, "actual": value}}
			}
		}
	}
	return &resolved, nil
}

func detailProtectedField(field string) (documentID, key string, ok bool) {
	parts := strings.Split(field, ".")
	if len(parts) == 3 && parts[0] == "entityDetails" && domain.ValidID(parts[1]) && parts[2] != "" {
		return parts[1], parts[2], true
	}
	return "", "", false
}
func (x *commandTx) validateDetailConstraint(r domain.Row) error {
	docID, key, ok := detailProtectedField(domain.String(r, "field"))
	if !ok {
		return domain.E("invalid_argument", "实体细节保护字段路径无效")
	}
	doc, e := x.load("entityDetailDocument", docID, true)
	if e != nil {
		return e
	}
	if domain.String(doc, "entity_id") != domain.String(r, "entityId") {
		return domain.E("scope_mismatch", "字段保护必须属于本实体资料")
	}
	v, e := detailVersion(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, domain.String(doc, "draft_version_id"))
	if e != nil {
		return e
	}
	body, e := detailBody(v)
	if e != nil {
		return e
	}
	if _, ok := body.Fields[key]; !ok {
		return domain.E("invalid_argument", "资料维度没有此字段")
	}
	if strings.TrimSpace(domain.String(r, "reason")) == "" {
		return domain.E("invalid_argument", "设置或解除资料字段保护需要说明原因")
	}
	return nil
}

// Shared guard runs after every command, including branch merge and undo.
func (x *commandTx) guardEntityDetails() error {
	for _, c := range x.changes {
		if isDetailResource(c.ResourceType) && c.After != nil {
			if e := x.validateNewDetailRow(c.ResourceType, c.After); e != nil {
				return e
			}
		}
		if c.ResourceType == "entityDetailVersion" || c.ResourceType == "entityDetailDecision" {
			if c.Before != nil {
				return domain.E("immutable_version", "已保存资料版本和确认决定不可覆写或删除")
			}
		}
		if c.ResourceType != "entityDetailDocument" || c.After == nil {
			continue
		}
		if c.Before != nil && (c.After["entity_id"] != c.Before["entity_id"] || c.After["kind"] != c.Before["kind"]) {
			return domain.E("scope_mismatch", "资料实体与维度不可改变")
		}
		if c.Before == nil || c.Before["draft_version_id"] == c.After["draft_version_id"] {
			continue
		}
		oldID, newID := domain.String(c.Before, "draft_version_id"), domain.String(c.After, "draft_version_id")
		if oldID == "" || newID == "" {
			continue
		}
		old, e := detailVersion(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, oldID)
		if e != nil {
			return e
		}
		current, e := detailVersion(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, newID)
		if e != nil {
			return e
		}
		a, e := detailBody(old)
		if e != nil {
			return e
		}
		b, e := detailBody(current)
		if e != nil {
			return e
		}
		locks, e := rows(x.ctx, x.tx, `SELECT to_jsonb(c) FROM constraints c WHERE project_id=$1 AND branch_id=$2 AND entity_id=$3 AND enabled`, x.c.ProjectID, x.c.BranchID, c.After["entity_id"])
		if e != nil {
			return e
		}
		// A merge cannot remove a lock and edit its protected value in one command.
		for _, change := range x.changes {
			if change.ResourceType == "constraint" && change.Before != nil && change.Before["enabled"] == true && change.Before["entity_id"] == c.After["entity_id"] {
				locks = append(locks, change.Before)
			}
		}
		for _, lock := range locks {
			docID, key, ok := detailProtectedField(domain.String(lock, "field"))
			if ok && docID == c.ResourceID && !reflect.DeepEqual(a.Fields[key], b.Fields[key]) {
				return &domain.Error{Code: "constraint_violation", Message: "字段已锁定，请先在保护来源解除并说明原因", Details: domain.Row{"constraintId": lock["id"], "field": key, "documentId": docID}}
			}
		}
	}
	// All references changed by an ordinary command must satisfy pin semantics.
	for _, c := range x.changes {
		if c.ResourceType != "referenceBinding" || c.After == nil {
			continue
		}
		var spec domain.ReferenceSpec
		if e := strictValue(c.After["spec"], &spec); e != nil {
			return e
		}
		if e := x.checkCharacterPackageReferenceTransition(c.Before, spec); e != nil {
			return e
		}
		if e := checkLockedDetailTransition(x.ctx, x.tx, x.c.ProjectID, domain.String(c.After, "branch_id"), c.Before, spec); e != nil {
			return e
		}
		if spec.DetailPin == nil || spec.Status != "confirmed" {
			continue
		}
		if _, e := validateDetailBinding(x.ctx, x.tx, x.c.ProjectID, domain.String(c.After, "branch_id"), spec); e != nil {
			return e
		}
	}
	return nil
}

func detailVersionIDs(p domain.DetailPin) []string {
	out := append([]string{p.IdentityVersionID}, p.StateVersionIDs...)
	sort.Strings(out)
	return out
}
