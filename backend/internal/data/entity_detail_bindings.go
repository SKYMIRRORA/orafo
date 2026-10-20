package data

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type DetailBindingRequest struct {
	BindingIDs []string         `json:"bindingIds"`
	DetailPin  domain.DetailPin `json:"detailPin"`
}
type DetailBindingPreview struct {
	EntityID          string                   `json:"entityId"`
	BindingIDs        []string                 `json:"bindingIds"`
	ExpectedRevisions map[string]int64         `json:"expectedRevisions"`
	Scope             domain.Scope             `json:"scope"`
	Items             []domain.Row             `json:"items"`
	Resolved          domain.ResolvedDetailPin `json:"resolved"`
	Digest            string                   `json:"digest"`
}

func previewDetailBindings(ctx context.Context, q querier, projectID, branchID, entityID string, req DetailBindingRequest) (DetailBindingPreview, error) {
	out := DetailBindingPreview{EntityID: entityID, BindingIDs: append([]string{}, req.BindingIDs...), ExpectedRevisions: map[string]int64{}, Scope: domain.Scope{EntityIDs: []string{entityID}}, Items: []domain.Row{}}
	if !domain.ValidID(entityID) || len(req.BindingIDs) == 0 || len(req.BindingIDs) > 100 {
		return out, domain.E("invalid_argument", "选择1–100个明确引用")
	}
	seen := map[string]bool{}
	entities := map[string]bool{entityID: true}
	sort.Strings(out.BindingIDs)
	for _, id := range out.BindingIDs {
		if !domain.ValidID(id) || seen[id] {
			return out, domain.E("invalid_argument", "引用ID无效或重复")
		}
		seen[id] = true
		rr, e := rows(ctx, q, `SELECT to_jsonb(r) FROM reference_bindings r WHERE id=$1 AND project_id=$2 AND branch_id=$3`, id, projectID, branchID)
		if e != nil {
			return out, e
		}
		if len(rr) != 1 {
			return out, domain.E("not_found", "所选引用不在本方案")
		}
		row := rr[0]
		var spec domain.ReferenceSpec
		if e = strictValue(row["spec"], &spec); e != nil {
			return out, e
		}
		if spec.SourceEntityID != entityID || spec.Status != "confirmed" {
			return out, domain.E("scope_mismatch", "只可更新本实体已确认的引用")
		}
		previous := spec.DetailPin
		spec.DetailPin = &req.DetailPin
		if e := checkLockedDetailTransition(ctx, q, projectID, branchID, row, spec); e != nil {
			return out, e
		}
		resolved, e := validateDetailBinding(ctx, q, projectID, branchID, spec)
		if e != nil {
			return out, e
		}
		out.Resolved = *resolved
		var before any
		if previous != nil {
			prior, err := resolveDetailPin(ctx, q, projectID, branchID, entityID, *previous)
			if err == nil {
				before = prior
			} else {
				before = domain.Row{"pin": previous, "unavailable": err.Error()}
			}
		}
		title := "项目级引用"
		if spec.TargetEntityID != "" {
			targets, e := rows(ctx, q, `SELECT to_jsonb(e) FROM creative_entities e WHERE id=$1 AND project_id=$2 AND branch_id=$3`, spec.TargetEntityID, projectID, branchID)
			if e != nil {
				return out, e
			}
			if len(targets) != 1 {
				return out, domain.E("target_deleted", "引用目标已经不存在")
			}
			title = domain.String(targets[0], "title")
			if !entities[spec.TargetEntityID] {
				entities[spec.TargetEntityID] = true
				out.Scope.EntityIDs = append(out.Scope.EntityIDs, spec.TargetEntityID)
			}
		}
		out.ExpectedRevisions[id] = int64(domain.Number(row, "revision"))
		out.Items = append(out.Items, domain.Row{"bindingId": id, "name": spec.Name, "targetEntityId": spec.TargetEntityID, "targetTitle": title, "takeId": spec.TakeID, "before": before, "after": resolved, "revision": row["revision"]})
	}
	// Hard requirements and field locks are part of the preview evidence. An
	// intervening change forces another explicit preview instead of rebasing.
	guards, e := rows(ctx, q, `SELECT jsonb_build_object('id',id,'revision',revision) FROM briefs WHERE project_id=$1 AND branch_id=$2 UNION ALL SELECT jsonb_build_object('id',id,'revision',revision) FROM constraints WHERE project_id=$1 AND branch_id=$2 ORDER BY 1`, projectID, branchID)
	if e != nil {
		return out, e
	}
	raw, _ := json.Marshal(domain.Row{"projectId": projectID, "branchId": branchID, "entityId": entityID, "pin": req.DetailPin, "items": out.Items, "guards": guards})
	out.Digest = Hash(string(raw))
	return out, nil
}
func (s *Store) PreviewEntityDetailBindings(ctx context.Context, p Principal, projectID, branchID, entityID string, req DetailBindingRequest) (DetailBindingPreview, error) {
	if e := s.CheckProject(ctx, p, projectID); e != nil {
		return DetailBindingPreview{}, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return DetailBindingPreview{}, e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, projectID, branchID); e != nil {
		return DetailBindingPreview{}, e
	}
	out, e := previewDetailBindings(ctx, tx, projectID, branchID, entityID, req)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (x *commandTx) applyEntityDetailBindings() error {
	r, e := payload(x.c, "entityId", "bindingIds", "detailPin", "previewDigest")
	if e != nil {
		return e
	}
	var req DetailBindingRequest
	if e = strictValue(domain.Row{"bindingIds": r["bindingIds"], "detailPin": r["detailPin"]}, &req); e != nil {
		return e
	}
	entityID := domain.String(r, "entityId")
	preview, e := previewDetailBindings(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, entityID, req)
	if e != nil {
		return e
	}
	if domain.String(r, "previewDigest") == "" || domain.String(r, "previewDigest") != preview.Digest {
		return domain.E("preview_changed", "引用、保护或资料已变化；原选择保留，请重新核对差异")
	}
	for _, id := range preview.Scope.EntityIDs {
		if e = x.scoped(id); e != nil {
			return e
		}
	}
	for _, id := range preview.BindingIDs {
		before, e := x.load("referenceBinding", id, true)
		if e != nil {
			return e
		}
		var spec domain.ReferenceSpec
		if e = strictValue(before["spec"], &spec); e != nil {
			return e
		}
		spec.DetailPin = &req.DetailPin
		resolved, e := validateDetailBinding(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID, spec)
		if e != nil {
			return e
		}
		frozen := domain.DecodeRow(before["source_snapshot"])
		frozen["entityDetails"] = asRow(*resolved)
		if e = x.update("referenceBinding", before, domain.Row{"spec": asRow(spec), "source_snapshot": frozen, "updated_at": Now()}); e != nil {
			return e
		}
	}
	return nil
}
