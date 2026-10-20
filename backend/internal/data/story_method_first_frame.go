package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
)

// This narrow operation compiles the original reference.bind command from one
// persisted, explicitly accepted first-frame result. No arbitrary ReferenceSpec
// or provider input is accepted from the caller.
func storyFirstFrameCommand(ctx context.Context, tx pgx.Tx, p Principal, project string, r domain.StoryMethodStepRequestV1, source domain.StoryMethodSourceSnapshotV1) (domain.Command, error) {
	a, v := r.Action, r.Operation.FirstFrame
	c := domain.Command{SchemaVersion: 1, CommandID: domain.StoryMethodDerivedID(a.MessageID, "command", r.Operation.Kind), CorrelationID: a.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: "reference.bind", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}}
	if v == nil || r.Operation.Validate() != nil || !domain.ValidProjectRecipeID(v.BindingID) || !domain.ValidProjectRecipeID(v.ResultID) || strings.TrimSpace(v.Name) == "" || len([]rune(v.Name)) > 200 {
		return c, domain.E("story_method_action_invalid", "请明确选择本项已接收的首帧并命名固定引用")
	}
	var target, digest string
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT i.entity_id::text,r.checker_digest,r.proof FROM story_method_items i JOIN story_method_results r ON r.item_id=i.id AND r.invocation_id=i.invocation_id AND r.group_id=i.group_id WHERE i.id=$1 AND i.invocation_id=$2 AND r.id=$3 AND r.generation<=i.generation`, a.ItemID, a.InvocationID, v.ResultID).Scan(&target, &digest, &raw)
	if e != nil {
		return c, e
	}
	var proof domain.StoryMethodCandidateCheckV1
	if json.Unmarshal(raw, &proof) != nil || proof.SchemaVersion != 1 || proof.Kind != "story-method-candidate-check" || proof.Role != "first-frame" || !proof.Ready || proof.Digest != digest || proof.Scope != storySourceIdentity(p, project, a.BranchID) || proof.Request.Action.InvocationID != a.InvocationID || proof.Request.Action.GroupID != a.GroupID || proof.Request.Action.ItemID != a.ItemID || proof.Request.Action.Generation > a.Generation {
		return c, storyActionConflict("原首帧没有本项的完整人工接收证明")
	}
	copy := proof
	copy.Digest = ""
	if Hash(string(marshalJSON(copy))) != digest {
		return c, storyActionConflict("原首帧核对摘要不一致")
	}
	var revision int64
	var found bool
	for _, s := range source.OrderedShots {
		if s.Entity.ID == target {
			revision = s.Entity.Revision
			found = true
		}
	}
	if !found {
		return c, storyActionConflict("首帧目标不属于这份原稿的真实镜头")
	}
	var same bool
	e = tx.QueryRow(ctx, `SELECT a.id=$6 AND a.sha256=$7 AND a.mime_type=$8 AND a.size=$9 FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.workspace_id=$3 AND t.project_id=$4 AND t.branch_id=$5 FOR SHARE OF t,a`, proof.Request.TakeID, target, p.WorkspaceID, project, a.BranchID, proof.AssetID, proof.SHA256, proof.MIME, proof.Size).Scan(&same)
	if e != nil {
		return c, e
	}
	if !same || !in(proof.MIME, "image/png", "image/jpeg") {
		return c, storyActionConflict("原首帧实际文件或归属已经变化")
	}
	spec := domain.ReferenceSpec{SourceEntityID: target, TargetEntityID: target, Name: v.Name, Role: "firstFrame", VersionPolicy: "fixed", SourceRevision: revision, TakeID: proof.Request.TakeID, Polarity: "include", Origin: "manual", Status: "confirmed", Explanation: "作者已接收本项原首帧候选并明确绑定", Range: domain.ReferenceRange{Kind: "whole"}}
	c.Payload = marshalJSON(domain.Row{"id": v.BindingID, "spec": spec})
	return c, nil
}
func storyFirstFrameReads(x *commandTx) error {
	var body struct {
		Spec domain.ReferenceSpec `json:"spec"`
	}
	if e := json.Unmarshal(x.c.Payload, &body); e != nil {
		return e
	}
	take, e := x.load("take", body.Spec.TakeID, false)
	if e != nil {
		return e
	}
	_, e = x.load("asset", domain.String(take, "asset_id"), false)
	return e
}
