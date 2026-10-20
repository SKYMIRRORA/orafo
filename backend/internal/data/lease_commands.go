package data

import (
	"context"
	"reflect"
	"sort"

	"orafo/internal/domain"
)

// This private context is only used by the read-only command inspection service.
// Execute rolls back the entire trial transaction before exposing requirements.
type leaseInspectionKey struct{}
type leaseInspection struct{ Required []domain.LeaseResource }

func (s *Store) RequiredEditLeases(ctx context.Context, p Principal, c domain.Command) (domain.LeaseRequirements, error) {
	inspection := &leaseInspection{Required: []domain.LeaseResource{}}
	result, e := s.Execute(context.WithValue(ctx, leaseInspectionKey{}, inspection), p, c)
	return domain.LeaseRequirements{CommandID: c.CommandID, BranchID: c.BranchID, Required: inspection.Required, Replayed: result.Replayed}, e
}
func (x *commandTx) requiredEditLeases() ([]domain.LeaseResource, error) {
	resources := map[string]domain.LeaseResource{}
	add := func(kind, id, title, branch string) {
		if branch == x.c.BranchID && id != "" {
			resources[kind+":"+id] = domain.LeaseResource{ResourceKind: kind, ResourceID: id, Title: title, BranchID: branch}
		}
	}
	for _, change := range x.changes {
		row := change.After
		if row == nil {
			row = change.Before
		}
		if row == nil {
			continue
		}
		branch := domain.String(row, "branch_id")
		if branch != x.c.BranchID {
			continue
		} // A newly forked independent branch has no existing editor to exclude.
		switch change.ResourceType {
		case "clip", "track", "caption":
			if graphicEvidenceOnly(change) {
				continue
			}
			// Invalidation changes evidence only, never subtitle content/timing or
			// a usage. Ordinary source correction must not seize the timeline.
			if change.ResourceType == "caption" && transcriptCaptionInvalidation(change) {
				continue
			}
			add("timeline", domain.String(row, "timeline_id"), "时间线", branch)
		case "timeline":
			if change.Before != nil {
				add("timeline", change.ResourceID, domain.String(row, "name"), branch)
			}
		case "entity":
			if change.Before == nil {
				continue
			}
			if comicChange(change) {
				add("document", change.ResourceID, domain.String(row, "title"), branch)
			}
			before := domain.DecodeRow(change.Before["properties"])
			after := domain.DecodeRow(change.After["properties"])
			if !reflect.DeepEqual(before["editRecipe"], after["editRecipe"]) {
				add("mask", change.ResourceID, domain.String(row, "title"), branch)
			} else if change.After == nil {
				var known bool
				if e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM edit_leases WHERE project_id=$1 AND resource_kind='mask' AND resource_id=$2)`, x.c.ProjectID, change.ResourceID).Scan(&known); e != nil {
					return nil, e
				}
				if known {
					add("mask", change.ResourceID, domain.String(row, "title"), branch)
				}
			}
		case "take":
			if change.Before != nil && !reflect.DeepEqual(change.Before["selected"], change.After["selected"]) {
				entity := domain.String(row, "entity_id")
				var known bool
				if e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM edit_leases WHERE project_id=$1 AND resource_kind='mask' AND resource_id=$2)`, x.c.ProjectID, entity).Scan(&known); e != nil {
					return nil, e
				}
				if known {
					var title string
					x.tx.QueryRow(x.ctx, `SELECT title FROM creative_entities WHERE id=$1`, entity).Scan(&title)
					add("mask", entity, title, branch)
				}
			}
		}
	}
	out := make([]domain.LeaseResource, 0, len(resources))
	for _, r := range resources {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ResourceKind == out[j].ResourceKind {
			return out[i].ResourceID < out[j].ResourceID
		}
		return out[i].ResourceKind < out[j].ResourceKind
	})
	return out, nil
}
func (x *commandTx) checkEditLeases(required []domain.LeaseResource) error {
	proofs := map[string]domain.EditLeaseProof{}
	for _, proof := range x.c.EditLeases {
		key := proof.ResourceKind + ":" + proof.ResourceID
		if _, ok := proofs[key]; ok || !domain.ValidID(proof.ResourceID) || !domain.ValidID(proof.ClientID) || proof.Generation < 1 || !collaborationToken.MatchString(proof.Token) {
			return domain.E("invalid_argument", "编辑租约证明无效或重复")
		}
		proofs[key] = proof
	}
	for _, resource := range required {
		proof, ok := proofs[resource.ResourceKind+":"+resource.ResourceID]
		if !ok {
			return &domain.Error{Code: "lease_required", Message: "此修改需要取得编辑控制，作品尚未提交", Details: domain.Row{"required": required}}
		}
		var valid bool
		e := x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM edit_leases l JOIN memberships m ON m.user_id=l.holder_user_id AND m.workspace_id=l.workspace_id JOIN collaboration_clients c ON c.id=l.holder_client_id WHERE l.project_id=$1 AND l.workspace_id=$2 AND l.branch_id=$3 AND l.resource_kind=$4 AND l.resource_id=$5 AND l.holder_user_id=$6 AND l.holder_client_id=$7 AND l.generation=$8 AND l.token_hash=$9 AND l.expires_at>clock_timestamp() AND m.disabled_at IS NULL AND m.role IN ('owner','editor') AND m.revision=l.holder_membership_revision AND c.user_id=l.holder_user_id AND c.project_id=l.project_id AND c.branch_id=l.branch_id AND c.expires_at>clock_timestamp())`, x.c.ProjectID, x.p.WorkspaceID, x.c.BranchID, resource.ResourceKind, resource.ResourceID, x.p.UserID, proof.ClientID, proof.Generation, Hash(proof.Token)).Scan(&valid)
		if e != nil {
			return e
		}
		if !valid {
			return &domain.Error{Code: "lease_lost", Message: "此窗口的编辑控制已到期、断线或被接管；保留草稿并重新核对版本", Details: domain.Row{"resource": resource, "required": required}}
		}
		delete(proofs, resource.ResourceKind+":"+resource.ResourceID)
	}
	if len(proofs) > 0 {
		return domain.E("scope_mismatch", "命令附带了实际修改范围之外的编辑租约")
	}
	return nil
}
