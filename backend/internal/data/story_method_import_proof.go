package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

func ValidateStoryMethodImportReceipt(v domain.StoryMethodImportReceiptV1) error {
	if v.SchemaVersion != 1 || v.Kind != "story-method-action-receipt" || v.ActionType != "import-candidate" || v.State != "applied" || v.Request == nil || v.Checker == nil || v.RecordedAt == nil || v.Request.Validate() != nil {
		return storyActionConflict("跨计划复用原回执不完整")
	}
	c, h := domain.StoryMethodImportCanonical(v.Scope, *v.Request)
	a := v.Request.Request.Action
	check := *v.Checker
	pin := check.Digest
	check.Digest = ""
	proof := check.Candidate
	cp := proof.Digest
	proof.Digest = ""
	if c != v.CanonicalRequest || h != v.RequestHash || v.InvocationID != a.InvocationID || v.MessageID != a.MessageID || v.ResultID != domain.StoryMethodDerivedID(a.MessageID, "result", "import-candidate") || v.Request.ExpectedCheckerDigest != pin || Hash(string(marshalJSON(check))) != pin || !check.Ready || check.Kind != "story-method-import-check" || !reflect.DeepEqual(check.Request, v.Request.Request) || !check.Candidate.Ready || proof.Scope != v.Scope || proof.Request.Action != a || proof.ImportedFrom == nil || Hash(string(marshalJSON(proof))) != cp {
		return storyActionConflict("跨计划复用完整请求或检查摘要不一致")
	}
	return nil
}

// An imported proof is usable only with its persisted new human acceptance and
// immutable original result. It cannot be forged by rewriting the proof's owner.
func storyImportedCandidateOwnerTx(ctx context.Context, tx pgx.Tx, scope domain.StoryMethodSourceScopeV1, parent, group, item string, generation int, result string, proof domain.StoryMethodCandidateCheckV1) error {
	var raw []byte
	var c, h, state string
	e := tx.QueryRow(ctx, `SELECT a.receipt,a.canonical_request,a.request_hash,a.state FROM story_method_results r JOIN story_method_actions a ON a.message_id=r.action_id WHERE r.id=$1 AND r.invocation_id=$2 AND r.group_id=$3 AND r.item_id=$4 AND r.generation=$5 AND r.checker_digest=$6`, result, parent, group, item, generation, proof.Digest).Scan(&raw, &c, &h, &state)
	if e != nil {
		return e
	}
	var receipt domain.StoryMethodImportReceiptV1
	if json.Unmarshal(raw, &receipt) != nil || ValidateStoryMethodImportReceipt(receipt) != nil || receipt.Scope != scope || receipt.CanonicalRequest != c || receipt.RequestHash != h || state != "applied" || receipt.ResultID != result || !reflect.DeepEqual(receipt.Checker.Candidate, proof) {
		return storyActionConflict("当前计划缺少这份素材的独立人工接收")
	}
	source := proof.ImportedFrom
	var originalRaw []byte
	var digest, entity, stage string
	e = tx.QueryRow(ctx, `SELECT r.proof,r.checker_digest,i.entity_id::text,g.stage_key FROM story_method_results r JOIN story_method_items i ON i.id=r.item_id JOIN story_method_groups g ON g.id=r.group_id JOIN production_plans p ON p.id=r.invocation_id WHERE r.id=$1 AND r.invocation_id=$2 AND p.workspace_id=$3 AND p.project_id=$4 AND p.branch_id=$5 AND p.actor_id=$6`, source.ResultID, source.InvocationID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, source.Scope.ActorID).Scan(&originalRaw, &digest, &entity, &stage)
	if e != nil {
		return e
	}
	var original domain.StoryMethodCandidateCheckV1
	if json.Unmarshal(originalRaw, &original) != nil || original.ImportedFrom != nil || !original.Ready || original.Digest != digest || digest != source.CheckerDigest || entity != source.EntityID || stage != source.Stage || original.Scope != source.Scope || original.Request.RunID != source.RunID || original.Request.TakeID != source.TakeID || original.InputDigest != source.InputDigest || original.Request.Action.SourceDigest != source.SourceDigest || original.AssetID != source.AssetID || original.SHA256 != source.SHA256 || original.Size != source.Size || original.Width != source.Width || original.Height != source.Height || original.MIME != source.MIME {
		return storyActionConflict("原计划的固定候选来源已不可核对")
	}
	original.Digest = ""
	if Hash(string(marshalJSON(original))) != digest {
		return storyActionConflict("原候选摘要已变化")
	}
	return nil
}
