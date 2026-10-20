package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Authoritative permission is established by the caller under parent/project
// locks. Only these real non-structural commands may advance a media proof's
// source. An arbitrary old snapshot or an external edit is not sufficient.
func StoryMethodMediaLineageTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, parent, original, current string) error {
	var head string
	if e := tx.QueryRow(ctx, `SELECT source_head_id::text FROM story_method_invocations WHERE invocation_id=$1`, parent).Scan(&head); e != nil {
		return e
	}
	seen := map[string]bool{}
	for n := 0; n <= 4096; n++ {
		if seen[head] {
			return storyActionConflict("原件推进记录存在循环")
		}
		seen[head] = true
		var previous, action, command *string
		var raw []byte
		var digest, effect string
		if e := tx.QueryRow(ctx, `SELECT previous_id::text,action_id::text,command_id::text,snapshot,snapshot_digest,effect_hash FROM story_method_source_lineage WHERE id=$1 AND invocation_id=$2`, head, parent).Scan(&previous, &action, &command, &raw, &digest, &effect); e != nil {
			return e
		}
		var snapshot domain.StoryMethodSourceSnapshotV1
		if json.Unmarshal(raw, &snapshot) != nil {
			return storyActionConflict("原件推进记录不可读取")
		}
		pin, e := domain.StoryMethodSnapshotDigest(snapshot)
		if e != nil || pin != digest || digest != current {
			return storyActionConflict("原件推进摘要不一致")
		}
		if digest == original {
			return nil
		}
		if previous == nil || action == nil || command == nil {
			return storyActionConflict("候选不是当前原件的可验证前序")
		}
		receipt, e := scanStoryStepReceipt(tx.QueryRow(ctx, `SELECT `+storyStepReceiptColumns+` FROM story_method_actions WHERE message_id=$1`, *action))
		if e != nil {
			return e
		}
		if receipt.State != "applied" || receipt.InvocationID != parent || receipt.Scope != storySourceIdentity(p, project, branch) || receipt.Request.Command.CommandID != *command || receipt.Request.AfterSourceDigest != digest || Hash(string(marshalJSON(receipt.Request.Changes))) != effect {
			return storyActionConflict("原件推进缺少完整原命令证明")
		}
		if !in(receipt.Request.Command.Type, "take.select", "reference.bind", "reference.confirm", "coverage.confirm") {
			return storyActionConflict("结构或其它来源已变化，不能沿用旧媒体核对")
		}
		if receipt.Request.BeforeSource == nil {
			return storyActionConflict("媒体来源链不能跳过原结构来源")
		}
		if pin, e = domain.StoryMethodSnapshotDigest(*receipt.Request.BeforeSource); e != nil {
			return e
		}
		current = pin
		head = *previous
	}
	return storyActionConflict("原件推进记录超过已授权的操作上限")
}

func storySelectedResultCommand(ctx context.Context, tx pgx.Tx, p Principal, project string, r domain.StoryMethodStepRequestV1, source domain.StoryMethodSourceSnapshotV1) (domain.Command, error) {
	a := r.Action
	c := domain.Command{SchemaVersion: 1, CommandID: domain.StoryMethodDerivedID(a.MessageID, "command", r.Operation.Kind), CorrelationID: a.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}}
	result := ""
	if r.Operation.Adopt != nil {
		result = r.Operation.Adopt.ResultID
	}
	if r.Operation.Coverage != nil {
		result = r.Operation.Coverage.ResultID
	}
	if !domain.ValidProjectRecipeID(result) {
		return c, storyActionConflict("请选择这一项已明确接收的结果")
	}
	var target, pin string
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT i.entity_id::text,r.checker_digest,r.proof FROM story_method_items i JOIN story_method_results r ON r.id=i.selected_result_id AND r.invocation_id=i.invocation_id WHERE i.id=$1 AND i.invocation_id=$2 AND r.id=$3 AND i.state='accepted'`, a.ItemID, a.InvocationID, result).Scan(&target, &pin, &raw)
	if e != nil {
		return c, e
	}
	var proof domain.StoryMethodCandidateCheckV1
	if json.Unmarshal(raw, &proof) != nil || proof.SchemaVersion != 1 || proof.Kind != "story-method-candidate-check" || !proof.Ready || !in(proof.Role, "direction", "shot") || proof.Scope != storySourceIdentity(p, project, a.BranchID) || proof.Request.Action.InvocationID != a.InvocationID || proof.Digest != pin {
		return c, storyActionConflict("原候选接收证明不完整")
	}
	copy := proof
	copy.Digest = ""
	if Hash(string(marshalJSON(copy))) != pin {
		return c, storyActionConflict("原候选接收摘要不一致")
	}
	if e = StoryMethodCandidateOwnerTx(ctx, tx, storySourceIdentity(p, project, a.BranchID), a.InvocationID, a.GroupID, a.ItemID, a.Generation, result, proof); e != nil {
		return c, e
	}
	if e = StoryMethodMediaLineageTx(ctx, tx, p, project, a.BranchID, a.InvocationID, proof.Request.Action.SourceDigest, a.SourceDigest); e != nil {
		return c, e
	}
	var same, selected bool
	e = tx.QueryRow(ctx, `SELECT a.id=$6 AND a.sha256=$7 AND a.mime_type=$8 AND a.size=$9 AND a.width=$10 AND a.height=$11 AND a.duration_ms=$12,t.selected FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.workspace_id=$3 AND t.project_id=$4 AND t.branch_id=$5 FOR SHARE OF t,a`, proof.Request.TakeID, target, p.WorkspaceID, project, a.BranchID, proof.AssetID, proof.SHA256, proof.MIME, proof.Size, proof.Width, proof.Height, proof.DurationMS).Scan(&same, &selected)
	if e != nil {
		return c, e
	}
	if !same {
		return c, storyActionConflict("原候选实际素材发生变化")
	}
	if r.Operation.Kind == "take-select" {
		c.Type = "take.select"
		c.Payload = marshalJSON(domain.Row{"id": proof.Request.TakeID})
		return c, nil
	}
	v := r.Operation.Coverage
	if v == nil || !selected || !domain.ValidProjectRecipeID(v.LinkID) || v.Reason == "" || len(v.Reason) > 8000 {
		return c, storyActionConflict("请先采用本镜头结果，再逐项核对真实原文覆盖")
	}
	found := false
	for _, s := range source.OrderedShots {
		if s.Entity.ID == target {
			for _, l := range s.Links {
				if l.ID == v.LinkID && !l.Deleted {
					found = true
				}
			}
		}
	}
	if !found {
		return c, storyActionConflict("覆盖关联不属于本项真实镜头")
	}
	c.Type = "coverage.confirm"
	c.Payload = marshalJSON(domain.Row{"id": source.Source.ScriptDocumentID, "linkId": v.LinkID, "takeId": proof.Request.TakeID, "reason": v.Reason})
	return c, nil
}
