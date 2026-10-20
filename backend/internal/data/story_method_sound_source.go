package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Caller holds the original parent before project/member. Admission checks
// exact user-visible revisions; running work checks immutable consumed bytes.
func ResolveStoryMethodSoundTx(ctx context.Context, tx pgx.Tx, p Principal, project string, a domain.StoryMethodActionIdentityV1, document domain.FilmRevisionRefV1, admission bool) (domain.StoryMethodSoundSourceV1, error) {
	var out domain.StoryMethodSoundSourceV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	if !domain.ValidProjectRecipeID(document.ID) || document.Revision < 1 {
		return out, storyActionConflict("请选择当前声音文稿及其版本")
	}
	var actor, ws, pr, branch, groupState, itemState, control, digest, entity, sound string
	var iv, gv, tv int64
	var generation int
	var snapshot []byte
	e := tx.QueryRow(ctx, `SELECT p.actor_id::text,p.workspace_id::text,p.project_id::text,p.branch_id::text,i.revision,g.revision,t.revision,t.generation,g.state,t.state,i.control,s.snapshot_digest,s.snapshot,c.audio_entity_id::text,i.input->>'sound' FROM story_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN story_method_groups g ON g.invocation_id=i.invocation_id JOIN story_method_items t ON t.group_id=g.id JOIN story_method_source_lineage s ON s.id=i.source_head_id JOIN story_method_edit_contexts c ON c.invocation_id=i.invocation_id AND c.item_id=t.id WHERE i.invocation_id=$1 AND g.id=$2 AND g.stage_key='sound-edit' AND t.id=$3`, a.InvocationID, a.GroupID, a.ItemID).Scan(&actor, &ws, &pr, &branch, &iv, &gv, &tv, &generation, &groupState, &itemState, &control, &digest, &snapshot, &entity, &sound)
	if e != nil {
		return out, e
	}
	if actor != p.UserID || ws != p.WorkspaceID || pr != project || branch != a.BranchID {
		return out, domain.E("not_found", "原声音阶段不可读取")
	}
	if sound != "voice" || digest != a.SourceDigest || generation != a.Generation || control != "" || groupState == "accepted" || groupState == "blocked" {
		return out, storyActionConflict("原声音阶段或来源已变化")
	}
	if admission && (iv != a.ExpectedInvocationRevision || gv != a.ExpectedGroupRevision || tv != a.ExpectedItemRevision || itemState != "waiting_input") {
		return out, storyActionConflict("请先核对原声音操作及当前阶段")
	}
	if admission {
		var pending bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM story_method_operations WHERE invocation_id=$1 AND state IN('prepared','running','unknown'))`, a.InvocationID).Scan(&pending); e != nil {
			return out, e
		}
		if pending {
			return out, storyActionConflict("本方法还有原操作待核对，不能另发声音")
		}
	}
	var original domain.StoryMethodSourceSnapshotV1
	if json.Unmarshal(snapshot, &original) != nil {
		return out, storyActionConflict("原故事来源不可读取")
	}
	current, e := ResolveStoryMethodSourceTx(ctx, tx, p, project, a.BranchID, original.Source)
	if e != nil {
		return out, e
	}
	pin, e := domain.StoryMethodSnapshotDigest(current)
	if e != nil || pin != digest {
		return out, storyActionConflict("原故事有方法外变更，未替换已核对输入")
	}
	row, e := filmRow(ctx, tx, "creative_entities", entity, project, a.BranchID)
	if e != nil {
		return out, e
	}
	out.Entity = filmEntity(row)
	if out.Entity.Type != "audio" {
		return out, storyActionConflict("原声音目标类型不一致")
	}
	row, e = filmRow(ctx, tx, "speech_documents", document.ID, project, a.BranchID)
	if e != nil {
		return out, e
	}
	if domain.String(row, "entity_id") != entity || int64(domain.Number(row, "revision")) != document.Revision {
		return out, storyActionConflict("原声音文稿或版本已变化")
	}
	doc, e := decodeSpeech(row)
	if e != nil {
		return out, e
	}
	out.SchemaVersion = 1
	out.Identity = domain.FilmIdentityV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID}
	out.SourceDigest = digest
	out.Document = domain.FrozenFilmSpeechDocumentV1{ID: document.ID, Revision: document.Revision, EntityID: entity, Document: doc}
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
