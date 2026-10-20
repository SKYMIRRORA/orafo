package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"reflect"
)

// Quality rejection is a human decision about one successful original output.
// It opens a new item generation but never changes that output or sends a Run.
func (s *Service) ControlStoryMethodItem(ctx context.Context, scope Scope, in StoryMethodControlV1) (StoryMethodControlReceiptV1, error) {
	if e := in.validate(scope); e != nil {
		return StoryMethodControlReceiptV1{}, e
	}
	if in.Kind != "reject-candidate-redo" {
		return s.controlStoryMethodItem(ctx, scope, in, nil, nil)
	}
	// POST replay keeps the same authoring permission contract as the original
	// controls. A downgraded original actor may still use the scoped GET receipt.
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return StoryMethodControlReceiptV1{}, e
	}
	e = projectAuthoringAuthority(ctx, tx, scope)
	if e == nil {
		e = validateBranch(ctx, tx, scope, false)
	}
	_ = tx.Rollback(ctx)
	if e != nil {
		return StoryMethodControlReceiptV1{}, e
	}
	old, e := s.Repo.StoryMethodControlReceipt(ctx, scope, in.Action.InvocationID, in.Action.MessageID)
	if e != nil {
		return old, e
	}
	if old.State != "not_found" {
		c, _ := storyControlCanonical(scope, in)
		if c != old.CanonicalRequest {
			return StoryMethodControlReceiptV1{}, invocationError("IDEMPOTENCY_CONFLICT", "原拒绝身份已经绑定其他候选或原因")
		}
		return old, nil
	}
	check, e := s.CheckStoryMethodCandidate(ctx, scope, StoryMethodCandidateRequestV1{Action: in.Action, RunID: in.RunID, TakeID: in.CandidateTakeID})
	if e == nil && check.Digest != in.ExpectedCheckerDigest {
		e = invocationError("STORY_METHOD_REVIEW_CONFLICT", "刚核对的原候选已变化，请重新查看原图；未准备重做")
	}
	// Infrastructure failures remain unknown. The original transaction persists
	// only existing typed domain rejections; it never converts a 503 into rejection.
	return s.controlStoryMethodItem(ctx, scope, in, &check, e)
}

func validateStoryQualityControlReceipt(v StoryMethodControlReceiptV1) error {
	bad := func() error {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "原质量拒绝与实际候选证明不一致")
	}
	if v.Request.Kind != "reject-candidate-redo" || v.State != "applied" {
		if v.RejectedCandidate != nil {
			return bad()
		}
		return nil
	}
	q := v.RejectedCandidate
	if q == nil || !q.Ready || q.Request.Action != v.Request.Action || q.Request.RunID != v.Request.RunID || q.Request.TakeID != v.Request.CandidateTakeID || q.Digest != v.Request.ExpectedCheckerDigest || v.Generation != v.Request.Action.Generation+1 || v.ItemState != "waiting_input" {
		return bad()
	}
	copy := *q
	copy.Digest = ""
	if textRevisionHash(copy) != q.Digest || invocationIdentity(invocationScope(v.Scope)) != v.Scope || q.Scope.WorkspaceID != v.Scope.WorkspaceID || q.Scope.ProjectID != v.Scope.ProjectID || q.Scope.BranchID != v.Scope.BranchID || q.Scope.ActorID != v.Scope.ActorID {
		return bad()
	}
	return nil
}

func (s *Service) checkStoryQualityRedoTx(ctx context.Context, tx pgx.Tx, scope Scope, in StoryMethodControlV1, checked *StoryMethodCandidateCheckV1) error {
	if checked == nil {
		return invocationError("STORY_METHOD_REVIEW_CONFLICT", "缺少原候选的完整核对证明")
	}
	fresh, run, e := s.storyMethodCandidateTx(ctx, tx, scope, StoryMethodCandidateRequestV1{Action: in.Action, RunID: in.RunID, TakeID: in.CandidateTakeID})
	if e != nil {
		return e
	}
	fresh.Ready = true
	fresh.Checks = checked.Checks
	fresh.Digest = textRevisionHash(fresh)
	if !reflect.DeepEqual(fresh, *checked) || fresh.Digest != in.ExpectedCheckerDigest {
		return invocationError("STORY_METHOD_REVIEW_CONFLICT", "核对后原候选、来源或范围已变化")
	}
	var adopted, accepted bool
	e = tx.QueryRow(ctx, `SELECT selected OR status<>'candidate' FROM takes WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 FOR SHARE`, in.CandidateTakeID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&adopted)
	if e != nil {
		return e
	}
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM story_method_results WHERE invocation_id=$1 AND item_id=$2 AND generation=$3 AND (proof#>>'{request,runId}'=$4 OR proof#>>'{request,takeId}'=$5))`, in.Action.InvocationID, in.Action.ItemID, in.Action.Generation, in.RunID, in.CandidateTakeID).Scan(&accepted)
	if e != nil {
		return e
	}
	if adopted || accepted {
		return invocationError("STORY_METHOD_REVIEW_CONFLICT", "这份候选已经采用或人工接受，不能按未接受候选覆盖重做")
	}
	if run.StoryMethodMedia == nil {
		return invocationError("STORY_METHOD_REVIEW_CONFLICT", "此操作只支持原媒体候选")
	}
	// This only records an author's rejection and opens a waiting-input generation.
	// It neither needs future media quota nor reserves or refunds anything. Actual
	// media preview/admission retain their own budget gates for the next request.
	return nil
}
