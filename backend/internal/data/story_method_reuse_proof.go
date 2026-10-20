package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

func ValidateStoryMethodReuseReceipt(v domain.StoryMethodReuseReceiptV1) error {
	if v.SchemaVersion != 1 || v.Kind != "story-method-action-receipt" || v.ActionType != "reuse-sample" || v.State != "applied" || v.Request == nil || v.Original == nil || v.RecordedAt == nil || v.InvocationID != v.Request.Action.InvocationID || v.MessageID != v.Request.Action.MessageID || v.Request.Validate() != nil {
		return storyActionConflict("原样片复用记录不完整")
	}
	c, h := domain.StoryMethodReuseCanonical(v.Scope, *v.Request)
	if c != v.CanonicalRequest || h != v.RequestHash {
		return storyActionConflict("原样片复用请求摘要不一致")
	}
	proof := *v.Original
	pin := proof.Digest
	proof.Digest = ""
	if proof.SchemaVersion != 1 || proof.Kind != "story-method-candidate-check" || !proof.Ready || proof.Role != "shot" || proof.Scope != v.Scope || proof.Request.Action.InvocationID != v.InvocationID || Hash(string(marshalJSON(proof))) != pin {
		return storyActionConflict("原样片候选证明无法核对")
	}
	return nil
}

// The caller supplies an actual persisted result, never caller-authored proof.
// A result owned by another item is legal only through an exact explicit reuse
// action from the accepted sample group to the same real coverage shot.
func StoryMethodCandidateOwnerTx(ctx context.Context, tx pgx.Tx, scope domain.StoryMethodSourceScopeV1, parent, group, item string, generation int, result string, proof domain.StoryMethodCandidateCheckV1) error {
	copy := proof
	copy.Digest = ""
	if proof.SchemaVersion != 1 || proof.Kind != "story-method-candidate-check" || !proof.Ready || proof.Scope != scope || proof.Request.Action.InvocationID != parent || Hash(string(marshalJSON(copy))) != proof.Digest {
		return storyActionConflict("原候选接收证明不完整")
	}
	if proof.Request.Action.GroupID == group && proof.Request.Action.ItemID == item && proof.Request.Action.Generation == generation {
		if proof.ImportedFrom != nil {
			return storyImportedCandidateOwnerTx(ctx, tx, scope, parent, group, item, generation, result, proof)
		}
		return nil
	}
	var raw []byte
	var canonical, hash, state string
	e := tx.QueryRow(ctx, `SELECT a.receipt,a.canonical_request,a.request_hash,a.state FROM story_method_result_reuses u JOIN story_method_actions a ON a.message_id=u.action_id JOIN story_method_items target ON target.id=u.item_id JOIN story_method_groups tg ON tg.id=target.group_id JOIN story_method_results r ON r.id=u.result_id JOIN story_method_items original ON original.id=r.item_id JOIN story_method_groups og ON og.id=original.group_id WHERE u.item_id=$1 AND u.generation=$2 AND u.result_id=$3 AND target.invocation_id=$4 AND target.group_id=$5 AND tg.stage_key='coverage' AND og.stage_key='sample' AND og.state='accepted' AND og.accepted_result_id IS NOT NULL AND original.state='accepted' AND original.selected_result_id=r.id AND original.entity_id=target.entity_id AND original.invocation_id=target.invocation_id`, item, generation, result, parent, group).Scan(&raw, &canonical, &hash, &state)
	if e != nil {
		return e
	}
	var receipt domain.StoryMethodReuseReceiptV1
	if json.Unmarshal(raw, &receipt) != nil || ValidateStoryMethodReuseReceipt(receipt) != nil || receipt.Scope != scope || receipt.InvocationID != parent || receipt.Request.Action.GroupID != group || receipt.Request.Action.ItemID != item || receipt.Request.Action.Generation != generation || receipt.Request.ResultID != result || receipt.CanonicalRequest != canonical || receipt.RequestHash != hash || state != "applied" || !reflect.DeepEqual(*receipt.Original, proof) {
		return storyActionConflict("原样片复用范围或完整内容无法核对")
	}
	if proof.ImportedFrom != nil {
		a := proof.Request.Action
		return storyImportedCandidateOwnerTx(ctx, tx, scope, parent, a.GroupID, a.ItemID, a.Generation, result, proof)
	}
	return nil
}
