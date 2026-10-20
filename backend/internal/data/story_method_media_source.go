package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// The caller holds Production before project/member locks. checkAction is true
// only for a new action; an admitted Run uses the same original source without
// pretending that its now-incremented UI revisions are still current.
func ResolveStoryMethodMediaTx(ctx context.Context, tx pgx.Tx, p Principal, project string, action domain.StoryMethodActionIdentityV1, target domain.FilmEntityRefV1, binding *domain.FilmRevisionRefV1, checkAction bool) (domain.StoryMethodMediaSourceV1, error) {
	return resolveStoryMethodMediaTx(ctx, tx, p, project, action, target, binding, nil, "", checkAction)
}
func ResolveStoryMethodMediaReferencesTx(ctx context.Context, tx pgx.Tx, p Principal, project string, action domain.StoryMethodActionIdentityV1, target domain.FilmEntityRefV1, binding *domain.FilmRevisionRefV1, references *domain.StoryReferenceSelectionV1, modality string, checkAction bool) (domain.StoryMethodMediaSourceV1, error) {
	return resolveStoryMethodMediaTx(ctx, tx, p, project, action, target, binding, references, modality, checkAction)
}
func resolveStoryMethodMediaTx(ctx context.Context, tx pgx.Tx, p Principal, project string, action domain.StoryMethodActionIdentityV1, target domain.FilmEntityRefV1, binding *domain.FilmRevisionRefV1, references *domain.StoryReferenceSelectionV1, modality string, checkAction bool) (domain.StoryMethodMediaSourceV1, error) {
	out := domain.StoryMethodMediaSourceV1{SchemaVersion: 1, Kind: "story-method-media-source", Blocks: []domain.ScriptBlock{}, Requirements: []domain.ScriptRequirement{}}
	if e := action.Validate(); e != nil {
		return out, e
	}
	if e := storySourceAccess(ctx, tx, p, project, action.BranchID, false); e != nil {
		return out, e
	}
	var workspace, projectID, branch, actor, stage, groupState, itemState, control, digest string
	var iv, gv, tv int64
	var generation int
	var entity *string
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT p.workspace_id::text,p.project_id::text,p.branch_id::text,p.actor_id::text,i.revision,i.control,g.stage_key,g.revision,g.state,t.revision,t.generation,t.state,t.entity_id::text,s.snapshot,s.snapshot_digest FROM story_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN story_method_groups g ON g.invocation_id=i.invocation_id JOIN story_method_items t ON t.group_id=g.id JOIN story_method_source_lineage s ON s.id=i.source_head_id WHERE i.invocation_id=$1 AND g.id=$2 AND t.id=$3`, action.InvocationID, action.GroupID, action.ItemID).Scan(&workspace, &projectID, &branch, &actor, &iv, &control, &stage, &gv, &groupState, &tv, &generation, &itemState, &entity, &raw, &digest)
	if e != nil {
		return out, e
	}
	if workspace != p.WorkspaceID || projectID != project || branch != action.BranchID || actor != p.UserID {
		return out, domain.E("not_found", "当前身份不能读取这份方法原输入")
	}
	if entity == nil || *entity != target.EntityID || generation != action.Generation || digest != action.SourceDigest {
		return out, storyActionConflict("原目标、代次或来源已经变化")
	}
	if checkAction && (iv != action.ExpectedInvocationRevision || gv != action.ExpectedGroupRevision || tv != action.ExpectedItemRevision || control != "" || groupState == "blocked" || groupState == "accepted" || itemState != "waiting_input") {
		return out, storyActionConflict("此阶段尚未就绪或原操作仍需核对")
	}
	if stage != "direction" && stage != "sample" && stage != "coverage" {
		return out, domain.E("story_method_action_invalid", "此阶段不接受图像或视频制作")
	}
	var predecessorReady bool
	e = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM story_method_groups beforeGroup JOIN story_method_groups currentGroup ON currentGroup.invocation_id=beforeGroup.invocation_id WHERE currentGroup.id=$1 AND beforeGroup.ordinal<currentGroup.ordinal AND (beforeGroup.state<>'accepted' OR beforeGroup.accepted_result_id IS NULL))`, action.GroupID).Scan(&predecessorReady)
	if e != nil {
		return out, e
	}
	if !predecessorReady {
		return out, storyActionConflict("前序阶段仍等待作者明确确认")
	}
	var snapshot domain.StoryMethodSourceSnapshotV1
	if json.Unmarshal(raw, &snapshot) != nil {
		return out, storyActionConflict("原稿记录无法核对")
	}
	pin, e := domain.StoryMethodSnapshotDigest(snapshot)
	if e != nil || pin != digest {
		return out, storyActionConflict("原稿摘要不一致")
	}
	current, e := ResolveStoryMethodSourceTx(ctx, tx, p, project, branch, snapshot.Source)
	if e != nil {
		return out, e
	}
	pin, e = domain.StoryMethodSnapshotDigest(current)
	if e != nil || pin != digest {
		return out, storyActionConflict("原稿存在方法外修改，未替换原输入")
	}
	found := false
	if stage == "direction" {
		for _, v := range snapshot.ReferencedEntities {
			if v.ID == target.EntityID && v.Revision == target.Revision && (v.Type == "character" || v.Type == "location" || v.Type == "prop") {
				out.Target = v
				found = true
			}
		}
		out.Blocks = append(out.Blocks, snapshot.Document.Blocks...)
	} else {
		for _, shot := range snapshot.OrderedShots {
			if shot.Entity.ID == target.EntityID && shot.Entity.Revision == target.Revision {
				out.Target = shot.Entity
				out.Requirements = append(out.Requirements, shot.Requirements...)
				ids := map[string]bool{}
				for _, r := range shot.Requirements {
					ids[r.Anchor.BlockID] = true
				}
				for _, b := range snapshot.Document.Blocks {
					if ids[b.ID] {
						out.Blocks = append(out.Blocks, b)
					}
				}
				found = true
			}
		}
	}
	if !found {
		return out, storyActionConflict("实际原稿没有这份目标及版本")
	}
	for _, ref := range snapshot.Document.SubjectReferences {
		included := stage == "direction" && ref.EntityID == target.EntityID
		for _, requirement := range out.Requirements {
			for _, id := range ref.RequirementIDs {
				included = included || id == requirement.ID
			}
		}
		if included {
			for _, entity := range snapshot.ReferencedEntities {
				if entity.ID == ref.EntityID && entity.Type == ref.Kind {
					out.Subjects = append(out.Subjects, entity)
				}
			}
		}
	}
	out.Identity = snapshot.Identity
	out.Source = snapshot.Source
	out.SourceDigest = digest
	out.ImageContext, e = domainImageContextTx(ctx, tx, action.InvocationID, "story-short")
	if e != nil {
		return out, e
	}
	// New fixed Story policy selects only the direction subject. The complete
	// original script remains pinned by the immutable source lineage/digest.
	if (out.ImageContext == domain.StoryStageVisualContextV1 || out.ImageContext == domain.StoryStageVisualContextV2 || out.ImageContext == domain.StorySeedreamVisualContextV1) && stage == "direction" {
		out.Blocks = []domain.ScriptBlock{}
	}
	out.Stage = stage
	if out.ImageContext == domain.StorySeedreamVisualContextV1 && modality == "image" {
		if references == nil || binding != nil {
			return out, domain.E("story_reference_invalid", "新图像方法需要明确的完整参考集合，不能混用旧单图选择。")
		}
		set, err := resolveStoryReferenceSetTx(ctx, tx, p, project, branch, target.EntityID, *references)
		if err != nil {
			return out, err
		}
		out.ReferenceSet = &set
		out.Digest = Hash(string(marshalJSON(out)))
		return out, nil
	}
	if references != nil {
		return out, domain.E("story_reference_invalid", "旧方法或视频首帧不能静默使用新参考适配器。")
	}
	if binding != nil {
		image, e := resolveFixedProductionImage(ctx, tx, p, project, branch, target.EntityID, binding)
		if e != nil {
			return out, e
		}
		out.Image = &image
	}
	if e = validateProductionImageDependenciesTx(ctx, tx, project, branch, target.EntityID, out.Image); e != nil {
		return out, e
	}
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
