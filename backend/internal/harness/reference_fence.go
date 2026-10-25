package harness

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// ReferenceFence carries the versions the user actually confirmed. It is
// optional for legacy asset-id callers and is immutable on an accepted Run.
type ReferenceFence struct {
	References []ProjectReferenceFence   `json:"references"`
	Target     *ShotReferenceTargetFence `json:"target,omitempty"`
}
type ProjectReferenceFence struct {
	EntityID      string                 `json:"entityId"`
	TakeID        string                 `json:"takeId"`
	AssetID       string                 `json:"assetId"`
	SourceVersion ReferenceSourceVersion `json:"sourceVersion"`
}
type ReferenceSourceVersion struct {
	EntityRevision          int64  `json:"entityRevision"`
	TakeRevision            int64  `json:"takeRevision"`
	SHA256                  string `json:"sha256"`
	BindingID               string `json:"bindingId,omitempty"`
	BindingRevision         int64  `json:"bindingRevision,omitempty"`
	LegacyBoardItemID       string `json:"legacyBoardItemId,omitempty"`
	LegacyBoardItemRevision int64  `json:"legacyBoardItemRevision,omitempty"`
}

func sameReferenceAssetRequest(old Run, in CreateRunRequest) bool {
	// Only the explicit target protocol gives a zero-image set a meaning.
	// Its empty slice is omitted in the historical Run JSON representation.
	if old.ReferenceFence != nil && old.ReferenceFence.Target != nil && in.ReferenceFence != nil && in.ReferenceFence.Target != nil && len(old.ReferenceAssetIDs) == 0 && len(in.ReferenceAssetIDs) == 0 {
		return true
	}
	return string(marshal(old.ReferenceAssetIDs)) == string(marshal(in.ReferenceAssetIDs))
}

func referenceFenceError() error {
	return &RuntimeError{"REFERENCE_FENCE_CONFLICT", "参考原件、固定绑定版本或当前权限已变化，请刷新并重新确认；本次未继续派发制作"}
}
func validateReferenceFence(in CreateRunRequest) error {
	if in.ReferenceFence == nil {
		return nil
	}
	fence := in.ReferenceFence
	if err := validateShotReferenceTarget(fence.Target); err != nil {
		return err
	}
	if in.Modality != "image" || in.ImageEdit != nil || len(in.ReferenceInputs) > 0 || fence.References == nil || len(fence.References) > 3 || len(fence.References) != len(in.ReferenceAssetIDs) {
		return referenceFenceError()
	}
	seen := map[string]bool{}
	for i, ref := range fence.References {
		v := ref.SourceVersion
		if !personalID(ref.EntityID) || !personalID(ref.TakeID) || !personalID(ref.AssetID) || ref.AssetID != in.ReferenceAssetIDs[i] || seen[ref.AssetID] || v.EntityRevision < 1 || v.EntityRevision > 9007199254740991 || v.TakeRevision < 1 || v.TakeRevision > 9007199254740991 || !domain.ValidSHA256(strings.ToLower(v.SHA256)) || (v.BindingID != "" && (!personalID(v.BindingID) || v.BindingRevision < 1 || v.BindingRevision > 9007199254740991)) || (v.BindingID == "" && v.BindingRevision != 0) {
			return referenceFenceError()
		}
		if (v.LegacyBoardItemID != "" && (!personalID(v.LegacyBoardItemID) || v.LegacyBoardItemRevision < 1 || v.LegacyBoardItemRevision > 9007199254740991 || v.BindingID != "")) || (v.LegacyBoardItemID == "" && v.LegacyBoardItemRevision != 0) {
			return referenceFenceError()
		}
		seen[ref.AssetID] = true
	}
	return nil
}

func lockReferenceFence(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.ReferenceFence == nil {
		return nil
	}
	if run.ImageEdit != nil || len(run.ReferenceInputs) > 0 {
		return referenceFenceError()
	}
	if err := validateReferenceFence(CreateRunRequest{Modality: run.Modality, ReferenceAssetIDs: run.ReferenceAssetIDs, ReferenceFence: run.ReferenceFence}); err != nil {
		return err
	}
	// reference.bind/update/delete take the same project aggregate lock before
	// changing the binding. Membership and row locks also cover direct revokes,
	// source edits and asset/take changes until the Run/outbox commit.
	if err := projectAuthoringAuthority(ctx, tx, run.Scope); err != nil {
		return err
	}
	if err := validateBranch(ctx, tx, run.Scope, true); err != nil {
		return err
	}
	props, err := shotPropReferencesTx(ctx, tx, run)
	if err != nil {
		return err
	}
	propBindings := map[string]bool{}
	for _, p := range props {
		propBindings[p.BindingID] = true
	}
	for _, ref := range run.ReferenceFence.References {
		v := ref.SourceVersion
		// The complete shot set already checked the exact child entity/Take,
		// fixed snapshot and (when foreign) its server-verified original. Other
		// references retain the original same-project contract below.
		if propBindings[v.BindingID] {
			continue
		}
		var entityRevision, takeRevision int64
		var selected bool
		var status, sha, mime, kind string
		err := tx.QueryRow(ctx, `SELECT e.revision,t.revision,t.selected,t.status,a.sha256,a.mime_type,e.type FROM creative_entities e JOIN takes t ON t.entity_id=e.id AND t.project_id=e.project_id AND t.workspace_id=e.workspace_id AND t.branch_id=e.branch_id JOIN assets a ON a.id=t.asset_id AND a.project_id=e.project_id AND a.workspace_id=e.workspace_id WHERE e.id=$1 AND e.workspace_id=$2 AND e.project_id=$3 AND e.branch_id=$4 AND t.id=$5 AND a.id=$6 FOR SHARE OF e,t,a`, ref.EntityID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, ref.TakeID, ref.AssetID).Scan(&entityRevision, &takeRevision, &selected, &status, &sha, &mime, &kind)
		if err != nil || entityRevision != v.EntityRevision || takeRevision != v.TakeRevision || status == "rejected" || !strings.EqualFold(sha, v.SHA256) || mime != "image/png" && mime != "image/jpeg" {
			return referenceFenceError()
		}
		if kind == "prop" && len(run.Scope.ObjectIDs) == 1 {
			var targetKind string
			if err := tx.QueryRow(ctx, `SELECT type FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, run.Scope.ObjectIDs[0], run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&targetKind); err != nil {
				return referenceFenceError()
			}
			if targetKind == "shot" && (run.ReferenceFence.Target == nil || !propBindings[v.BindingID]) {
				return referenceFenceError()
			}
		}
		if v.BindingID == "" {
			if !selected {
				return referenceFenceError()
			}
			if v.LegacyBoardItemID != "" {
				var boardRevision int64
				err = tx.QueryRow(ctx, `SELECT b.revision FROM board_items b JOIN creative_entities e ON e.id=b.entity_id AND e.project_id=b.project_id AND e.workspace_id=b.workspace_id AND e.branch_id=b.branch_id WHERE b.id=$1 AND b.entity_id=$2 AND b.workspace_id=$3 AND b.project_id=$4 AND b.branch_id=$5 AND e.type='reference' AND e.properties->'tags' ? 'orafo:reference' FOR SHARE OF b,e`, v.LegacyBoardItemID, ref.EntityID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&boardRevision)
				if err != nil || boardRevision != v.LegacyBoardItemRevision {
					return referenceFenceError()
				}
			}
			continue
		}
		var revision int64
		var specRaw, frozenRaw []byte
		var confirmed bool
		err = tx.QueryRow(ctx, `SELECT revision,spec,source_snapshot,confirmed_by IS NOT NULL FROM reference_bindings WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND source_entity_id=$5 AND target_entity_id IS NULL FOR SHARE`, v.BindingID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, ref.EntityID).Scan(&revision, &specRaw, &frozenRaw, &confirmed)
		var spec domain.ReferenceSpec
		var frozen struct {
			EntityID       string `json:"entityId"`
			EntityRevision int64  `json:"entityRevision"`
			TakeID         string `json:"takeId"`
			TakeRevision   int64  `json:"takeRevision"`
			Asset          struct {
				ID     string `json:"id"`
				SHA256 string `json:"sha256"`
			} `json:"asset"`
		}
		if err != nil || revision != v.BindingRevision || !confirmed || json.Unmarshal(specRaw, &spec) != nil || json.Unmarshal(frozenRaw, &frozen) != nil || spec.SourceEntityID != ref.EntityID || spec.TargetEntityID != "" || spec.TakeID != ref.TakeID || spec.Status != "confirmed" || spec.Polarity != "include" || spec.VersionPolicy != "fixed" || spec.Role != "object" || spec.Range.Kind != "whole" || !strings.HasPrefix(spec.Name, "项目参考 · ") || frozen.EntityID != ref.EntityID || frozen.EntityRevision != spec.SourceRevision || frozen.TakeID != ref.TakeID || frozen.TakeRevision < 1 || frozen.Asset.ID != ref.AssetID || !strings.EqualFold(frozen.Asset.SHA256, v.SHA256) {
			return referenceFenceError()
		}
	}
	return nil
}

// checkReferenceFenceDispatch is only for a newly owned, not-yet-sent attempt.
// Recovery of an existing attempt must keep its original receipt, even if the
// reference is later withdrawn. This transaction ends before any network send;
// it narrows the local wait window without claiming database/network atomicity.
func (r *Repository) checkReferenceFenceDispatch(ctx context.Context, run Run) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Private Story dispatch owns its Production parent before project/member
	// locks, as at admission. Recheck its complete original source (including
	// character/location references) before the local prop-only verifier.
	if storyReferenceEnabled(run) {
		if err = lockProductionDomainAttempt(ctx, tx, run); err != nil {
			return err
		}
	}
	// Keep the same project/member/source -> Run lock order as admission.
	if err = lockReferenceFence(ctx, tx, run); err != nil {
		return err
	}
	if run.ReferenceFence == nil {
		if err = projectAuthoringAuthority(ctx, tx, run.Scope); err != nil {
			return err
		}
		if err = validateBranch(ctx, tx, run.Scope, true); err != nil {
			return err
		}
	}
	if storyReferenceEnabled(run) {
		if _, err = shotPropReferencesTx(ctx, tx, run); err != nil {
			return err
		}
	}
	if err = checkFilmPropDispatchTx(ctx, tx, run); err != nil {
		return err
	}
	current, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, run.ID))
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(current.ReferenceFence, run.ReferenceFence) || !reflect.DeepEqual(current.ReferenceAssetIDs, run.ReferenceAssetIDs) || !reflect.DeepEqual(current.FilmContinuity, run.FilmContinuity) || !reflect.DeepEqual(current.Scope, run.Scope) || current.Modality != run.Modality {
		return referenceFenceError()
	}
	if storyReferenceEnabled(run) && (!reflect.DeepEqual(current.StoryMethodMedia, run.StoryMethodMedia) || !reflect.DeepEqual(current.ProductionDomain, run.ProductionDomain)) {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "原媒体的完整固定身份不一致")
	}
	if current.Control != "" || current.State != Running {
		return &RuntimeError{"CONTROL_PENDING", "原运行已停止新派发，保留原任务与参考快照"}
	}
	if current.PlanRevision != run.PlanRevision {
		return &RuntimeError{"PLAN_SUPERSEDED", "原运行计划已变化，本次没有发送旧参考"}
	}
	return tx.Commit(ctx)
}
