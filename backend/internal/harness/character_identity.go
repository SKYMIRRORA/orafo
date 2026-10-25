package harness

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func identityRuntimeError(message string) error {
	return &RuntimeError{"CHARACTER_IDENTITY_INVALID", message}
}
func (s *Service) freezeCharacterIdentity(ctx context.Context, run *Run) error {
	if run.Modality != "image" {
		return nil
	}
	p := data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}
	store := &data.Store{Pool: s.Repo.Pool}
	if len(run.Scope.ObjectIDs) != 1 {
		for _, target := range run.Scope.ObjectIDs {
			if _, e := store.CharacterIdentityBinding(ctx, p, run.Scope.ProjectID, run.Scope.BranchID, target); e == nil {
				return identityRuntimeError("固定人物仅支持明确的单角色候选，不能混用多目标")
			}
		}
		return nil
	}
	binding, e := store.CharacterIdentityBinding(ctx, p, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0])
	if e != nil {
		var de *domain.Error
		if errors.As(e, &de) && de.Code == "not_found" {
			return nil
		}
		return e
	}
	if e = validateIdentityImageRequest(*run, binding); e != nil {
		return e
	}
	if e = store.CheckCharacterIdentityVersion(ctx, p, binding.Version); e != nil {
		return identityRuntimeError("固定人物原件已撤回或不能核对，请读取原人物版本")
	}
	run.CharacterIdentity = &binding
	return nil
}
func validateIdentityImageRequest(run Run, binding domain.CharacterIdentityBinding) error {
	if run.Modality != "image" || run.Mode != "delegate" || run.Budget.MaxImages != 1 || run.ImageCapabilityID != gateway.SeedreamReferenceCapability || run.ImageProvider != "" || run.ImageEdit != nil || run.SkillRef != "" || run.Method != nil || run.FrozenPrompt != nil || len(run.ReferenceInputs) > 0 || len(run.ReferenceAssetIDs) != 1 || run.ReferenceAssetIDs[0] != binding.ReferenceAssetID || !strings.HasPrefix(run.Goal, binding.GenerationPrefix) || len(strings.TrimSpace(strings.TrimPrefix(run.Goal, binding.GenerationPrefix))) == 0 {
		return identityRuntimeError("此角色已固定人物版本；请按原人物入口报价，使用完整基准原图与不变量制作单张候选")
	}
	return nil
}
func (a *Activities) prepareCharacterIdentity(ctx context.Context, run Run, req *gateway.Request) error {
	if run.Modality != "image" {
		return nil
	}
	p := data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}
	store := &data.Store{Pool: a.Repo.Pool}
	if run.CharacterIdentity == nil {
		// Alternate admission routes cannot drop a binding created before the Run.
		// Existing paid/queued Runs created before a later binding remain intact.
		for _, target := range run.Scope.ObjectIDs {
			b, e := store.CharacterIdentityBinding(ctx, p, run.Scope.ProjectID, run.Scope.BranchID, target)
			if e != nil {
				var de *domain.Error
				if errors.As(e, &de) && de.Code == "not_found" {
					continue
				}
				return identityRuntimeError("人物绑定状态无法核对，保留原任务")
			}
			// A later explicit rebind must not make a Run created after the first
			// binding look like a legacy pre-binding Run.
			var firstBound time.Time
			if e = a.Repo.Pool.QueryRow(ctx, `SELECT min(created_at) FROM character_identity_bindings WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND target_entity_id=$4`, p.WorkspaceID, b.ProjectID, b.BranchID, b.TargetEntityID).Scan(&firstBound); e != nil {
				return identityRuntimeError("原人物首次绑定时间无法核对，保留原任务")
			}
			if !run.CreatedAt.Before(firstBound) {
				return identityRuntimeError("此人物已绑定固定基准，请从创作工具的长期人物入口核对版本后制作")
			}
		}
		return nil
	}
	binding := *run.CharacterIdentity
	saved, e := store.CharacterIdentityBindingReceipt(ctx, p, binding.ID)
	if e != nil || !reflect.DeepEqual(saved, binding) {
		return identityRuntimeError("原人物绑定无法核对，保留原任务且不派发")
	}
	if len(run.Scope.ObjectIDs) != 1 || binding.ProjectID != run.Scope.ProjectID || binding.BranchID != run.Scope.BranchID || binding.TargetEntityID != run.Scope.ObjectIDs[0] {
		return identityRuntimeError("原人物绑定与任务目标不一致")
	}
	if e = validateIdentityImageRequest(run, binding); e != nil {
		return e
	}
	if e = store.CheckCharacterIdentityVersion(ctx, p, binding.Version); e != nil {
		return identityRuntimeError("人物基准原件已撤回或已变化；保留原Run，不重新派发")
	}
	if req.ImageReferences == nil || len(req.ImageReferences.Images) != 1 || req.ImageReferences.Images[0].SHA256 != binding.Version.Source.SHA256 || req.ImageReferences.Images[0].MIME != binding.Version.Source.MIME || req.ImageReferencePlan == nil {
		return identityRuntimeError("实际派发没有消费固定人物基准的完整原图")
	}
	// Identity role is explicit on this route; the original provider adapter still
	// receives the same verified original bytes and order.
	req.ImageReferences.Images[0].Role = "identity"
	return nil
}
func characterIdentityProvenance(run Run, source map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range source {
		if k != "characterIdentity" {
			out[k] = v
		}
	}
	if run.CharacterIdentity == nil {
		return out
	}
	b := run.CharacterIdentity
	out["characterIdentity"] = domain.Row{"schemaVersion": 1, "bindingId": b.ID, "identityId": b.IdentityID, "versionId": b.VersionID, "versionNumber": b.Version.Number, "source": b.Version.Source, "referenceAssetId": b.ReferenceAssetID, "referenceTakeId": b.ReferenceTakeID, "invariants": b.Version.Invariants, "reviewNote": b.Version.ReviewNote, "runId": run.ID, "adoption": "candidate_only", "quality": "requires_human_review"}
	return out
}
