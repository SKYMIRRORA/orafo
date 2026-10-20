package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"time"
)

func storyMethodMediaCanonical(scope Scope, in CreateStoryMethodMediaV1) (string, string) {
	raw := marshal(struct {
		Scope   SkillInvocationScopeV1   `json:"scope"`
		Request CreateStoryMethodMediaV1 `json:"request"`
	}{invocationIdentity(scope), in})
	return string(raw), imageHash(raw)
}
func storyMethodMediaPreview(run Run) StoryMethodMediaPreviewV1 {
	v := StoryMethodMediaPreviewV1{SchemaVersion: 1, Kind: "story-method-media-preview", Selection: *run.StoryMethodMedia, RunID: run.ID, OperationID: run.ProductionDomain.OperationID}
	v.Digest = textRevisionHash(v)
	return v
}

// Rechecks only immutable method installation/configuration, not the original
// pre-edit source reference. Current source comes from verified lineage.
func storyMethodLiveTx(ctx context.Context, tx pgx.Tx, scope Scope, id string, g *gateway.Gateway) error {
	if e := storyMethodOpenTx(ctx, tx, id); e != nil {
		return e
	}
	var raw []byte
	var enabled, withinDeadline bool
	e := tx.QueryRow(ctx, `SELECT i.dependency_lock,EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=i.dependency_lock->>'installId' AND s.status='enabled' AND s.dependency_lock_id=i.dependency_lock->>'id'),now()<i.created_at+make_interval(secs=>(i.budget->>'maxDurationSeconds')::integer) FROM story_method_invocations i WHERE invocation_id=$1`, id).Scan(&raw, &enabled, &withinDeadline)
	if e != nil {
		return e
	}
	if !enabled {
		return invocationError("METHOD_SELECTION_CONFLICT", "原固定方法安装已不可执行")
	}
	if !withinDeadline {
		return invocationError("STORY_METHOD_BUDGET_EXCEEDED", "本次方法时限已到，原记录仍可核对")
	}
	var pin MethodDependencyLock
	if json.Unmarshal(raw, &pin) != nil {
		return invocationError("METHOD_LOCK_INVALID", "原方法依赖记录无效")
	}
	skill, e := methodSkillTx(ctx, tx, scope, pin.SkillRef, true)
	if e != nil {
		return e
	}
	if skill.DomainExecution == nil || skill.DomainExecution.Kind != "story-short" || skill.DomainExecution.Story == nil || methodSkillHash(skill) != pin.SkillHash {
		return invocationError("METHOD_LOCK_INVALID", "原方法内容已不可核对")
	}
	if g != nil {
		current, issues := methodDependencies(skill, g)
		if len(issues) > 0 || current.Digest != pin.Digest {
			return invocationError("METHOD_CONFIGURATION_CONFLICT", "当前服务配置与固定依赖不一致")
		}
	}
	return nil
}
func (s *Service) PreviewStoryMethodMedia(ctx context.Context, scope Scope, in StoryMethodMediaRequestV1) (StoryMethodMediaPreviewV1, error) {
	var out StoryMethodMediaPreviewV1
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
	source, e := data.ResolveStoryMethodMediaReferencesTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, in.Action, in.Target, in.Generation.ImageBinding, in.Generation.ReferenceSet, in.Generation.Kind, true)
	if e != nil {
		return out, e
	}
	if e = checkStoryMethodMediaPhaseTx(ctx, tx, scope, in, source); e != nil {
		return out, e
	}
	if e = tx.Rollback(ctx); e != nil {
		return out, e
	}
	// Actual image bytes are authorized, decoded and compared outside DB locks.
	run, e := s.prepareStoryMethodMedia(ctx, scope, in, source)
	if e != nil {
		return out, e
	}
	// The byte/source preparation above must not keep a database lock. Check
	// remaining quota under the original parent lock after it finishes; this
	// preview is read-only and admission repeats allocation in its own transaction.
	tx, e = s.Repo.Pool.Begin(ctx)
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
	if e = storyMethodLiveTx(ctx, tx, scope, in.Action.InvocationID, s.Gateway); e != nil {
		return out, e
	}
	if storyReferenceEnabled(run) {
		current, e := data.ResolveStoryMethodMediaReferencesTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, in.Action, in.Target, in.Generation.ImageBinding, in.Generation.ReferenceSet, in.Generation.Kind, true)
		if e != nil {
			return out, e
		}
		if current.Digest != source.Digest {
			return out, invocationError("STORY_METHOD_SOURCE_CHANGED", "原参考在读取字节期间发生变化，请重新核对预览")
		}
	}
	if _, e = reserveStoryMethodMediaBudget(ctx, tx, in.Action.InvocationID, run); e != nil {
		return out, e
	}
	return storyMethodMediaPreview(run), nil
}
func scanStoryMethodMediaReceipt(row rowScanner) (StoryMethodMediaReceiptV1, error) {
	var out StoryMethodMediaReceiptV1
	var raw []byte
	var canonical, hash, state string
	if e := row.Scan(&canonical, &hash, &state, &raw); e != nil {
		return out, e
	}
	if e := json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.SchemaVersion != 1 || out.Kind != "story-method-action-receipt" || out.ActionType != "create-media-run" || out.Request == nil || out.CanonicalRequest != canonical || out.RequestHash != hash || out.State != state || imageHash([]byte(canonical)) != hash || out.RecordedAt == nil || out.MessageID != out.Request.Request.Action.MessageID || out.InvocationID != out.Request.Request.Action.InvocationID {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原媒体准入记录不完整")
	}
	c, h := storyMethodMediaCanonical(Scope{WorkspaceID: out.Scope.WorkspaceID, ProjectID: out.Scope.ProjectID, BranchID: out.Scope.BranchID, ActorID: out.Scope.ActorID}, *out.Request)
	if c != canonical || h != hash {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原媒体请求与回执字节不一致")
	}
	if state == "applied" {
		if out.Preview == nil || out.Code != "STORY_METHOD_MEDIA_ACCEPTED" || out.Preview.Selection.Request.Action != out.Request.Request.Action || !reflect.DeepEqual(out.Preview.Selection.Request, out.Request.Request) || out.Preview.Digest != out.Request.ExpectedPreviewDigest {
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原媒体受理证明不完整")
		}
	} else if state != "rejected" || out.Preview != nil || out.Code != "STORY_METHOD_MEDIA_REJECTED" {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原媒体终态不可核对")
	}
	return out, nil
}
func (r *Repository) StoryMethodMediaReceipt(ctx context.Context, scope Scope, invocation, message string) (StoryMethodMediaReceiptV1, error) {
	out := StoryMethodMediaReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "create-media-run", State: "not_found", Scope: invocationIdentity(scope), InvocationID: invocation, MessageID: message, Code: "STORY_METHOD_ACTION_NOT_FOUND", Message: "原身份尚无记录；仅显式操作可继续原请求"}
	if !domain.ValidProjectRecipeID(invocation) || !domain.ValidProjectRecipeID(message) {
		return out, pgx.ErrNoRows
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var match bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5)`, invocation, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID).Scan(&match)
	if e != nil {
		return out, e
	}
	if !match {
		return out, pgx.ErrNoRows
	}
	saved, e := scanStoryMethodMediaReceipt(tx.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM story_method_actions WHERE message_id=$1`, message))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if saved.Scope != out.Scope || saved.InvocationID != invocation {
		return out, pgx.ErrNoRows
	}
	return saved, nil
}

type storyMethodAllocationV1 struct {
	ProviderOperations int `json:"providerOperations"`
	Images             int `json:"images"`
	Videos             int `json:"videos"`
	SpeechSegments     int `json:"speechSegments"`
	OutputTokens       int `json:"outputTokens"`
	LocalOperations    int `json:"localOperations"`
}

func reserveStoryMethodMediaBudget(ctx context.Context, tx pgx.Tx, id string, run Run) (storyMethodAllocationV1, error) {
	// Only a verified image/video Run can use media allocation. The generic Run
	// budget keeps its original compatibility field; it is not text usage.
	if e := validateStoryMethodMediaRun(run); e != nil {
		return storyMethodAllocationV1{}, e
	}
	if run.ProductionDomain.InvocationID != id {
		return storyMethodAllocationV1{}, invocationError("STORY_METHOD_MEDIA_INVALID", "媒体预算必须属于原制作任务")
	}
	want := storyMethodAllocationV1{ProviderOperations: 1, Images: run.Budget.MaxImages, Videos: run.Budget.MaxVideos}
	return reserveStoryMethodAllocation(ctx, tx, id, want)
}
func reserveStoryMethodAllocation(ctx context.Context, tx pgx.Tx, id string, want storyMethodAllocationV1) (storyMethodAllocationV1, error) {
	var raw []byte
	if e := tx.QueryRow(ctx, `SELECT budget FROM story_method_invocations WHERE invocation_id=$1`, id).Scan(&raw); e != nil {
		return want, e
	}
	var cap domain.StoryMethodBudgetV1
	if e := json.Unmarshal(raw, &cap); e != nil {
		return want, e
	}
	var used storyMethodAllocationV1
	e := tx.QueryRow(ctx, `SELECT COALESCE(sum((allocation->>'providerOperations')::bigint),0),COALESCE(sum((allocation->>'images')::bigint),0),COALESCE(sum((allocation->>'videos')::bigint),0),COALESCE(sum((allocation->>'speechSegments')::bigint),0),COALESCE(sum((allocation->>'outputTokens')::bigint),0),COALESCE(sum((allocation->>'localOperations')::bigint),0) FROM story_method_budget_allocations WHERE invocation_id=$1 AND state<>'confirmed_unused'`, id).Scan(&used.ProviderOperations, &used.Images, &used.Videos, &used.SpeechSegments, &used.OutputTokens, &used.LocalOperations)
	if e != nil {
		return want, e
	}
	if used.ProviderOperations+want.ProviderOperations > cap.MaxProviderOperations || used.Images+want.Images > cap.MaxImages || used.Videos+want.Videos > cap.MaxVideos || used.SpeechSegments+want.SpeechSegments > cap.MaxSpeechSegments || used.LocalOperations+want.LocalOperations > cap.MaxLocalOperations || int64(used.OutputTokens+want.OutputTokens) > cap.MaxOutputTokens {
		return want, invocationError("STORY_METHOD_BUDGET_EXCEEDED", "剩余额度不足；未知请求仍保留原额度")
	}
	return want, nil
}
func (s *Service) createStoryMethodMedia(ctx context.Context, scope Scope, in CreateStoryMethodMediaV1) (out StoryMethodMediaReceiptV1, err error) {
	if e := in.Request.validate(scope); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPreviewDigest) {
		return out, invocationError("STORY_METHOD_MEDIA_INVALID", "请先核对本项完整制作输入")
	}
	// Recovery happens before a new source preview, so known acceptance survives
	// later source/install changes. This call never sends an external request.
	existing, e := s.Repo.StoryMethodMediaReceipt(ctx, scope, in.Request.Action.InvocationID, in.Request.Action.MessageID)
	if e == nil && existing.State != "not_found" {
		c, _ := storyMethodMediaCanonical(scope, in)
		if c != existing.CanonicalRequest {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原操作身份已经绑定其他输入")
		}
		return existing, nil
	}
	if e != nil {
		return out, e
	}
	preview, e := s.PreviewStoryMethodMedia(ctx, scope, in.Request)
	if e != nil {
		return out, e
	}
	run, e := s.prepareStoryMethodMedia(ctx, scope, in.Request, preview.Selection.Source)
	if e != nil {
		return out, e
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
	canonical, hash := storyMethodMediaCanonical(scope, in)
	existing, e = scanStoryMethodMediaReceipt(tx.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if existing.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原操作身份已经绑定其他输入")
		}
		return existing, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = storyMethodLiveTx(ctx, tx, scope, a.InvocationID, s.Gateway); e != nil {
		return out, e
	}
	current, e := data.ResolveStoryMethodMediaReferencesTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, a, in.Request.Target, in.Request.Generation.ImageBinding, in.Request.Generation.ReferenceSet, in.Request.Generation.Kind, true)
	if e != nil {
		return out, e
	}
	if e = checkStoryMethodMediaPhaseTx(ctx, tx, scope, in.Request, current); e != nil {
		return out, e
	}
	if current.Digest != preview.Selection.Source.Digest || preview.Digest != in.ExpectedPreviewDigest {
		return out, invocationError("STORY_METHOD_SOURCE_CHANGED", "原预览与当前固定来源不一致，未创建任务")
	}
	allocation, e := reserveStoryMethodMediaBudget(ctx, tx, a.InvocationID, run)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "runtime-text-run:"+run.ID); e != nil {
		return out, e
	}
	var occupied bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_model_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_runs WHERE id=$1 UNION ALL SELECT 1 FROM runtime_text_revision_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_story_outline_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_film_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM story_method_media_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM character_method_media_admissions WHERE run_id=$1)`, run.ID).Scan(&occupied)
	if e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("IDEMPOTENCY_CONFLICT", "原运行身份已被其他入口占用")
	}
	// This lock is shared with Film's existing per-target exclusion. Neither path
	// may start a second unresolved request against this exact target/kind.
	filmKind := "shot-" + run.Modality
	if current.Stage == "direction" {
		filmKind = "direction-image"
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "film-target:"+scope.ProjectID+":"+scope.BranchID+":"+current.Target.ID+":"+filmKind); e != nil {
		return out, e
	}
	var active bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs r WHERE r.workspace_id=$1 AND r.project_id=$2 AND r.data#>>'{scope,branchId}'=$3 AND r.data#>>'{scope,objectIds,0}'=$4 AND (r.data#>>'{filmSelection,request,generation,kind}'=$5 OR r.data#>>'{storyMethodMedia,request,generation,kind}'=$6) AND (r.state NOT IN ('succeeded','failed','cancelled') OR EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=r.id AND a.status IN ('dispatching','unknown_outcome','accepted_pending'))))`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, current.Target.ID, filmKind, run.Modality).Scan(&active)
	if e != nil {
		return out, e
	}
	if active {
		return out, invocationError("STORY_METHOD_ACTIVE_CONFLICT", "本项已有未明确结束的原制作，请先核对")
	}
	at := time.Now().UTC()
	out = StoryMethodMediaReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "create-media-run", State: "applied", Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Preview: &preview, Code: "STORY_METHOD_MEDIA_ACCEPTED", Message: "原媒体请求已保存；候选生成与人工接收仍待核对", RecordedAt: &at}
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
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_operations(id,invocation_id,action_id,item_id,generation,kind,run_id,canonical_request,request_hash,source_digest,state) VALUES($1,$2,$3,$4,$5,'creative-media',$6,$7,$8,$9,'prepared')`, op, a.InvocationID, a.MessageID, a.ItemID, a.Generation, run.ID, canonical, hash, a.SourceDigest); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_budget_allocations(operation_id,invocation_id,allocation,state) VALUES($1,$2,$3,'reserved')`, op, a.InvocationID, marshal(allocation)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_item_generations(item_id,generation,source_digest,operation_ids) VALUES($1,$2,$3,$4) ON CONFLICT(item_id,generation) DO UPDATE SET operation_ids=story_method_item_generations.operation_ids||EXCLUDED.operation_ids`, a.ItemID, a.Generation, a.SourceDigest, marshal([]string{op})); e != nil {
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
	if e = appendEvent(ctx, tx, run.ID, "run.accepted", map[string]any{"kind": "story-method-media", "invocationId": a.InvocationID, "operationId": op, "sourceDigest": a.SourceDigest, "candidateOnly": true}); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
