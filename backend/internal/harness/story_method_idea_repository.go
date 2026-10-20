package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

func (s *Service) PreviewStoryMethodIdea(ctx context.Context, scope Scope, in StoryMethodIdeaRequestV1) (StoryMethodIdeaPreviewV1, error) {
	var out StoryMethodIdeaPreviewV1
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
	run, e := s.prepareStoryMethodIdeaTx(ctx, tx, scope, in)
	if e != nil {
		return out, e
	}
	return storyMethodIdeaPreview(run)
}
func storyIdeaCanonical(scope Scope, in CreateStoryMethodIdeaV1) (string, string) {
	raw := marshal(struct {
		Scope   SkillInvocationScopeV1  `json:"scope"`
		Request CreateStoryMethodIdeaV1 `json:"request"`
	}{invocationIdentity(scope), in})
	return string(raw), imageHash(raw)
}
func scanStoryIdea(row rowScanner) (StoryMethodIdeaReceiptV1, error) {
	var out StoryMethodIdeaReceiptV1
	var canonical, hash, state string
	var raw []byte
	if e := row.Scan(&canonical, &hash, &state, &raw); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "story-method-action-receipt" || out.ActionType != "create-idea-run" || out.State != state || (state != "applied" && state != "rejected") || out.Request == nil || out.RecordedAt == nil || out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原故事结构准入证明不完整")
	}
	c, h := storyIdeaCanonical(invocationScope(out.Scope), *out.Request)
	if c != canonical || h != hash || out.Request.Request.validate(invocationScope(out.Scope)) != nil || !domain.ValidSHA256(out.Request.ExpectedPreviewDigest) || out.InvocationID != out.Request.Request.Action.InvocationID || out.MessageID != out.Request.Request.Action.MessageID {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原故事结构准入字节不一致")
	}
	if state == "rejected" {
		if out.Preview != nil || out.Code != "STORY_METHOD_IDEA_REJECTED" || out.Message == "" {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原故事结构拒绝证明不完整")
		}
	} else {
		if out.Preview == nil {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原故事结构预览缺失")
		}
		p := *out.Preview
		p.Digest = ""
		if out.Preview.Digest != out.Request.ExpectedPreviewDigest || textRevisionHash(p) != out.Preview.Digest || !reflect.DeepEqual(out.Preview.Selection.Request, out.Request.Request) || out.Preview.Scope != out.Scope {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原故事结构预览身份不一致")
		}
	}
	return out, nil
}
func (r *Repository) StoryMethodIdeaReceipt(ctx context.Context, scope Scope, parent, message string) (StoryMethodIdeaReceiptV1, error) {
	out := StoryMethodIdeaReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "create-idea-run", State: "not_found", Scope: invocationIdentity(scope), InvocationID: parent, MessageID: message}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(message) {
		return out, invocationError("STORY_METHOD_IDEA_INVALID", "原故事结构身份不完整")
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
	v, e := scanStoryIdea(r.Pool.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM story_method_actions WHERE message_id=$1`, message))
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
func (s *Service) createStoryMethodIdea(ctx context.Context, scope Scope, in CreateStoryMethodIdeaV1) (StoryMethodIdeaReceiptV1, error) {
	var out StoryMethodIdeaReceiptV1
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPreviewDigest) {
		return out, invocationError("STORY_METHOD_IDEA_INVALID", "请先核对实际故事结构输入")
	}
	canonical, hash := storyIdeaCanonical(scope, in)
	old, e := s.Repo.StoryMethodIdeaReceipt(ctx, scope, in.Request.Action.InvocationID, in.Request.Action.MessageID)
	if e != nil {
		return out, e
	}
	if old.State != "not_found" {
		if old.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原故事结构身份必须保留完整请求")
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
	old, e = scanStoryIdea(tx.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if old.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原故事结构身份已绑定另一请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = storyMethodLiveTx(ctx, tx, scope, a.InvocationID, s.Gateway); e != nil {
		return out, e
	}
	run, e := s.prepareStoryMethodIdeaTx(ctx, tx, scope, in.Request)
	if e != nil {
		return out, e
	}
	preview, e := storyMethodIdeaPreview(run)
	if e != nil {
		return out, e
	}
	if preview.Digest != in.ExpectedPreviewDigest {
		return out, invocationError("STORY_METHOD_SOURCE_CHANGED", "原故事结构预览或服务配置已经变化")
	}
	want := storyMethodAllocationV1{ProviderOperations: 1, OutputTokens: in.Request.Budget.MaxOutputTokens}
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
		return out, invocationError("IDEMPOTENCY_CONFLICT", "原故事结构身份已被另一入口使用")
	}
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM story_method_operations WHERE invocation_id=$1 AND state IN('prepared','running','unknown'))`, a.InvocationID).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("STORY_METHOD_ACTIVE_CONFLICT", "本方法原操作仍待核对，不能另发故事请求")
	}

	at := time.Now().UTC()
	out = StoryMethodIdeaReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "create-idea-run", State: "applied", Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Preview: &preview, RecordedAt: &at}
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
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_operations(id,invocation_id,action_id,item_id,generation,kind,run_id,canonical_request,request_hash,source_digest,state) VALUES($1,$2,$3,$4,$5,'creative-idea',$6,$7,$8,$9,'prepared')`, op, a.InvocationID, a.MessageID, a.ItemID, a.Generation, run.ID, canonical, hash, a.SourceDigest); e != nil {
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
	if e = appendEvent(ctx, tx, run.ID, "run.accepted", map[string]any{"kind": "story-method-idea", "invocationId": a.InvocationID, "operationId": op, "candidateOnly": true}); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
