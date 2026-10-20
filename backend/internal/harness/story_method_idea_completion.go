package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
	"reflect"
)

// This proof is immutable and read without obtaining a parent lock: Transition
// already owns the Run lock. All candidate publication takes parent first.
func storyMethodIdeaCompletionTx(ctx context.Context, tx pgx.Tx, run Run, to State) (bool, error) {
	if run.StoryMethodIdea == nil || (to != Running && to != Succeeded) {
		return false, nil
	}
	if e := validateStoryMethodIdeaRun(run); e != nil {
		return false, e
	}
	p, e := scanStoryProposal(tx.QueryRow(ctx, `SELECT `+storyProposalColumns+` FROM runtime_story_outline_proposals WHERE run_id=$1 AND plan_revision=$2`, run.ID, run.PlanRevision))
	if e != nil {
		return false, e
	}
	if p.Scope != storyOutlineIdentity(run.Scope) || !reflect.DeepEqual(p.Input, run.StoryOutlineSelection.Input) {
		return false, invocationError("STORY_METHOD_UNVERIFIABLE", "原结构候选不属于本次完整输入")
	}
	var status string
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT status,result FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2 AND step=1`, p.OperationID, run.ID).Scan(&status, &raw); e != nil {
		return false, e
	}
	var result gateway.Result
	if json.Unmarshal(raw, &result) != nil || status != "succeeded" || result.Outcome != "story_method_outline_candidate" || run.Result.Outcome != result.Outcome {
		return false, nil
	}
	return true, nil
}
