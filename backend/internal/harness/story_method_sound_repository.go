package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"time"
)

func (s *Service) PreviewStoryMethodSound(ctx context.Context, scope Scope, in StoryMethodSoundRequestV1) (StoryMethodSoundPreviewV1, error) {
	var out StoryMethodSoundPreviewV1
	if e := in.validate(scope); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storyMethodLock(ctx, tx, in.Action.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if e = checkProjectProduction(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = storyMethodLiveTx(ctx, tx, scope, in.Action.InvocationID, s.Gateway); e != nil {
		return out, e
	}
	source, e := data.ResolveStoryMethodSoundTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, in.Action, in.Document, true)
	if e != nil {
		return out, e
	}
	// Original speech pin reads are read-only while the original project lock
	// keeps its complete document/reading inputs stable. No provider dispatch.
	run, e := s.prepareStoryMethodSound(ctx, scope, in, source)
	if e != nil {
		return out, e
	}
	return storyMethodSoundPreview(run), nil
}
func storySoundCanonical(scope Scope, in CreateStoryMethodSoundV1) (string, string) {
	raw := marshal(struct {
		Scope   SkillInvocationScopeV1   `json:"scope"`
		Request CreateStoryMethodSoundV1 `json:"request"`
	}{invocationIdentity(scope), in})
	return string(raw), imageHash(raw)
}
func scanStorySound(row rowScanner) (StoryMethodSoundReceiptV1, error) {
	var out StoryMethodSoundReceiptV1
	var canonical, hash, state string
	var raw []byte
	if e := row.Scan(&canonical, &hash, &state, &raw); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "story-method-action-receipt" || out.ActionType != "create-sound-run" || out.State != state || (state != "applied" && state != "rejected") || out.Request == nil || out.RecordedAt == nil || out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原声音准入证明不完整")
	}
	c, h := storySoundCanonical(invocationScope(out.Scope), *out.Request)
	if c != canonical || h != hash || out.Request.Request.validate(invocationScope(out.Scope)) != nil || !domain.ValidSHA256(out.Request.ExpectedPreviewDigest) || out.InvocationID != out.Request.Request.Action.InvocationID || out.MessageID != out.Request.Request.Action.MessageID {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原声音准入字节不一致")
	}
	if state == "rejected" {
		if out.Preview != nil || out.Code != "STORY_METHOD_SOUND_REJECTED" || out.Message == "" {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原声音拒绝证明不完整")
		}
	} else {
		if out.Preview == nil {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原声音预览缺失")
		}
		p := *out.Preview
		p.Digest = ""
		if out.Preview.Digest != out.Request.ExpectedPreviewDigest || textRevisionHash(p) != out.Preview.Digest || !reflect.DeepEqual(out.Preview.Selection.Request, out.Request.Request) || out.Preview.Selection.Scope != out.Scope {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原声音预览身份不一致")
		}
	}
	return out, nil
}
func (r *Repository) StoryMethodSoundReceipt(ctx context.Context, scope Scope, parent, message string) (StoryMethodSoundReceiptV1, error) {
	out := StoryMethodSoundReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "create-sound-run", State: "not_found", Scope: invocationIdentity(scope), InvocationID: parent, MessageID: message}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(message) {
		return out, invocationError("STORY_METHOD_SOUND_INVALID", "原声音身份不完整")
	}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e := r.Pool.QueryRow(ctx, `SELECT actor_id::text FROM production_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	v, e := scanStorySound(r.Pool.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM story_method_actions WHERE message_id=$1`, message))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if v.Scope != out.Scope || v.InvocationID != parent {
		return out, pgx.ErrNoRows
	}
	return v, nil
}
func (s *Service) createStoryMethodSound(ctx context.Context, scope Scope, in CreateStoryMethodSoundV1) (StoryMethodSoundReceiptV1, error) {
	var out StoryMethodSoundReceiptV1
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPreviewDigest) {
		return out, invocationError("STORY_METHOD_SOUND_INVALID", "请先核对实际声音输入")
	}
	canonical, hash := storySoundCanonical(scope, in)
	old, e := s.Repo.StoryMethodSoundReceipt(ctx, scope, in.Request.Action.InvocationID, in.Request.Action.MessageID)
	if e != nil {
		return out, e
	}
	if old.State != "not_found" {
		if old.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原声音身份必须保留完整请求")
		}
		return old, nil
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	a := in.Request.Action
	if e = storyMethodLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if e = checkProjectProduction(ctx, tx, scope); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "story-method-action:"+a.MessageID); e != nil {
		return out, e
	}
	old, e = scanStorySound(tx.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原声音身份已绑定另一请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = storyMethodLiveTx(ctx, tx, scope, a.InvocationID, s.Gateway); e != nil {
		return out, e
	}
	source, e := data.ResolveStoryMethodSoundTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, a, in.Request.Document, true)
	if e != nil {
		return out, e
	}
	run, e := s.prepareStoryMethodSound(ctx, scope, in.Request, source)
	if e != nil {
		return out, e
	}
	preview := storyMethodSoundPreview(run)
	if preview.Digest != in.ExpectedPreviewDigest {
		return out, invocationError("STORY_METHOD_SOURCE_CHANGED", "原声音预览或服务配置已经变化")
	}
	want := storyMethodAllocationV1{LocalOperations: 1}
	if in.Request.Kind == "speech-segment" {
		// prepareStoryMethodSound above validates the complete original sound Run.
		// The speech adapter produces audio, not textual output tokens. Preserve
		// the request compatibility field and every historical allocation.
		want = storyMethodAllocationV1{ProviderOperations: 1, SpeechSegments: 1}
	}
	allocation, e := reserveStoryMethodAllocation(ctx, tx, a.InvocationID, want)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "runtime-text-run:"+run.ID); e != nil {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_model_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_runs WHERE id=$1 UNION ALL SELECT 1 FROM runtime_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_text_revision_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_story_outline_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_film_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM story_method_media_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM character_method_media_admissions WHERE run_id=$1)`, run.ID).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("IDEMPOTENCY_CONFLICT", "原声音身份已被另一入口使用")
	}
	if e = s.Repo.rejectDuplicateSpeech(ctx, tx, run); e != nil {
		return out, e
	}
	// A cancelled Run with an unresolved provider attempt still owns this input.
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs r JOIN runtime_attempts a ON a.run_id=r.id WHERE r.workspace_id=$1 AND r.project_id=$2 AND r.data#>>'{scope,branchId}'=$3 AND (r.data#>>'{speechSegment,documentId}'=$4 OR r.data#>>'{speechAssembly,documentId}'=$4) AND a.status IN('dispatching','unknown_outcome','accepted_pending'))`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, in.Request.Document.ID).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("STORY_METHOD_ACTIVE_CONFLICT", "原声音外部结果仍待核对，不能另发")
	}
	at := time.Now().UTC()
	out = StoryMethodSoundReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "create-sound-run", State: "applied", Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Preview: &preview, RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_actions(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt,applied_at) VALUES($1,$2,$3,$4,$5,'applied',$6,$7)`, a.MessageID, a.InvocationID, scope.ActorID, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_media_admissions(run_id,action_id,invocation_id,request_hash) VALUES($1,$2,$3,$4)`, run.ID, a.MessageID, a.InvocationID, hash); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,'queued',$6)`, run.ID, scope.WorkspaceID, scope.ProjectID, scope.ActorID, run.SessionID, marshal(run)); e != nil {
		return out, e
	}
	op := run.ProductionDomain.OperationID
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_operations(id,invocation_id,action_id,item_id,generation,kind,run_id,canonical_request,request_hash,source_digest,state) VALUES($1,$2,$3,$4,$5,'creative-sound',$6,$7,$8,$9,'prepared')`, op, a.InvocationID, a.MessageID, a.ItemID, a.Generation, run.ID, canonical, hash, a.SourceDigest); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_budget_allocations(operation_id,invocation_id,allocation,state) VALUES($1,$2,$3,'reserved')`, op, a.InvocationID, marshal(allocation)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_item_generations SET operation_ids=operation_ids||$3::jsonb WHERE item_id=$1 AND generation=$2`, a.ItemID, a.Generation, marshal([]string{op})); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state='queued',run_id=$2,revision=revision+1,reason='' WHERE id=$1`, a.ItemID, run.ID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_groups SET state='running',revision=revision+1 WHERE id=$1`, a.GroupID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, a.InvocationID); e != nil {
		return out, e
	}
	if e = appendEvent(ctx, tx, run.ID, "run.accepted", map[string]any{"kind": "story-method-sound", "invocationId": a.InvocationID, "operationId": op, "candidateOnly": true}); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
