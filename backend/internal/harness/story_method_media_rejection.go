package harness

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

func rejectStoryMethodRunReuse(ctx context.Context, tx pgx.Tx, id string) error {
	var exists bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM story_method_media_admissions WHERE run_id=$1)`, id).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return invocationError("IDEMPOTENCY_CONFLICT", "原运行身份属于一份已保存的方法操作")
	}
	return nil
}
func storyMethodMediaKnownRejection(err error) bool {
	var code string
	var d *domain.Error
	var r *RuntimeError
	if errors.As(err, &d) {
		code = d.Code
	}
	if errors.As(err, &r) {
		code = r.Code
	}
	switch code {
	case "story_reference_invalid", "story_method_action_conflict", "story_method_source_changed", "story_method_action_invalid", "film_source_changed", "film_step_invalid", "STORY_METHOD_SOURCE_CHANGED", "STORY_METHOD_MEDIA_INVALID", "STORY_METHOD_BUDGET_EXCEEDED", "STORY_METHOD_ACTIVE_CONFLICT":
		return true
	}
	return false
}
func (s *Service) CreateStoryMethodMedia(ctx context.Context, scope Scope, in CreateStoryMethodMediaV1) (StoryMethodMediaReceiptV1, error) {
	out, e := s.createStoryMethodMedia(ctx, scope, in)
	if e == nil || !storyMethodMediaKnownRejection(e) {
		return out, e
	}
	// Malformed identities are not durable business admissions. The original
	// parent/scope must be readable and still writable before recording rejection.
	if in.Request.validate(scope) != nil || !domain.ValidSHA256(in.ExpectedPreviewDigest) {
		return out, e
	}
	return s.rejectStoryMethodMedia(ctx, scope, in, e)
}
func (s *Service) rejectStoryMethodMedia(ctx context.Context, scope Scope, in CreateStoryMethodMediaV1, cause error) (StoryMethodMediaReceiptV1, error) {
	var out StoryMethodMediaReceiptV1
	a := in.Request.Action
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storyMethodLock(ctx, tx, a.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	var owned bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_plans WHERE id=$1 AND actor_id=$2 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5)`, a.InvocationID, scope.ActorID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&owned)
	if e != nil {
		return out, e
	}
	if !owned {
		return out, pgx.ErrNoRows
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "story-method-action:"+a.MessageID); e != nil {
		return out, e
	}
	canonical, hash := storyMethodMediaCanonical(scope, in)
	prior, e := scanStoryMethodMediaReceipt(tx.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if prior.CanonicalRequest != canonical {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "此原身份已绑定其他操作")
		}
		return prior, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	runID := domain.StoryMethodDerivedID(a.MessageID, "run", "media")
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "runtime-text-run:"+runID); e != nil {
		return out, e
	}
	var occupied bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_model_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_runs WHERE id=$1 UNION ALL SELECT 1 FROM runtime_text_revision_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_story_outline_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_film_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM story_method_media_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM character_method_media_admissions WHERE run_id=$1)`, runID).Scan(&occupied)
	if e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("IDEMPOTENCY_CONFLICT", "原运行身份已被其他请求占用")
	}
	at := time.Now().UTC()
	out = StoryMethodMediaReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "create-media-run", State: "rejected", Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: "STORY_METHOD_MEDIA_REJECTED", Message: cause.Error(), RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_actions(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt) VALUES($1,$2,$3,$4,$5,'rejected',$6)`, a.MessageID, a.InvocationID, scope.ActorID, canonical, hash, marshal(out)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_media_admissions(run_id,action_id,invocation_id,request_hash) VALUES($1,$2,$3,$4)`, runID, a.MessageID, a.InvocationID, hash); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
