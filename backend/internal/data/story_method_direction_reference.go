package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
)

func storyDirectionCommand(ctx context.Context, tx pgx.Tx, p Principal, project string, r domain.StoryMethodStepRequestV1, source domain.StoryMethodSourceSnapshotV1) (domain.Command, error) {
	a := r.Action
	c := domain.Command{SchemaVersion: 1, CommandID: domain.StoryMethodDerivedID(a.MessageID, "command", r.Operation.Kind), CorrelationID: a.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}}
	var target string
	if e := tx.QueryRow(ctx, `SELECT entity_id::text FROM story_method_items WHERE id=$1 AND invocation_id=$2 AND group_id=$3`, a.ItemID, a.InvocationID, a.GroupID).Scan(&target); e != nil {
		return c, e
	}
	if r.Operation.Kind == "reference-retire" {
		v := r.Operation.RetireReference
		if v == nil || !domain.ValidProjectRecipeID(v.BindingID) || v.Revision < 1 || strings.TrimSpace(v.Reason) == "" || len(v.Reason) > 8000 {
			return c, storyActionConflict("请明确停止使用的本项参考和原因")
		}
		var valid bool
		e := tx.QueryRow(ctx, `SELECT b.revision=$5 AND b.spec->>'targetEntityId'=$6 AND b.spec->>'status'='confirmed' AND EXISTS(SELECT 1 FROM story_method_operations o JOIN commands c ON c.id=o.command_id WHERE o.invocation_id=$1 AND o.item_id=$2 AND o.state='succeeded' AND o.kind='reference-direction' AND c.type='reference.bind' AND c.payload->>'id'=$3) FROM reference_bindings b WHERE b.id=$3::uuid AND b.project_id=$4 AND b.branch_id=$7`, a.InvocationID, a.ItemID, v.BindingID, project, v.Revision, target, a.BranchID).Scan(&valid)
		if e != nil {
			return c, e
		}
		if !valid {
			return c, storyActionConflict("只能明确停止本项先前已用的原方向参考，不改变其他对象")
		}
		c.Type = "reference.confirm"
		c.Payload = marshalJSON(domain.Row{"id": v.BindingID, "decision": "rejected"})
		return c, nil
	}
	v := r.Operation.Direction
	if v == nil || !domain.ValidProjectRecipeID(v.BindingID) || !domain.ValidProjectRecipeID(v.ResultID) || strings.TrimSpace(v.Name) == "" || len([]rune(v.Name)) > 200 {
		return c, storyActionConflict("请选择已接收的人物方向并命名本镜固定参考")
	}
	var raw []byte
	var pin, subject string
	e := tx.QueryRow(ctx, `SELECT r.proof,r.checker_digest,i.entity_id::text FROM story_method_results r JOIN story_method_items i ON i.id=r.item_id AND i.selected_result_id=r.id JOIN story_method_groups g ON g.id=r.group_id WHERE r.id=$1 AND r.invocation_id=$2 AND g.stage_key='direction' AND g.state='accepted' AND g.accepted_result_id IS NOT NULL AND i.state='accepted'`, v.ResultID, a.InvocationID).Scan(&raw, &pin, &subject)
	if e != nil {
		return c, e
	}
	var proof domain.StoryMethodCandidateCheckV1
	if json.Unmarshal(raw, &proof) != nil || proof.Role != "direction" || proof.Digest != pin {
		return c, storyActionConflict("方向候选缺少原人工接收证明")
	}
	if e = StoryMethodCandidateOwnerTx(ctx, tx, storySourceIdentity(p, project, a.BranchID), a.InvocationID, proof.Request.Action.GroupID, proof.Request.Action.ItemID, proof.Request.Action.Generation, v.ResultID, proof); e != nil {
		return c, e
	}
	if e = StoryMethodMediaLineageTx(ctx, tx, p, project, a.BranchID, a.InvocationID, proof.Request.Action.SourceDigest, a.SourceDigest); e != nil {
		return c, e
	}
	revision := int64(0)
	role := ""
	for _, entity := range source.ReferencedEntities {
		if entity.ID == subject {
			revision = entity.Revision
			role = map[string]string{"character": "identity", "location": "scene", "prop": "object"}[entity.Type]
		}
	}
	linked := false
	for _, shot := range source.OrderedShots {
		if shot.Entity.ID == target {
			for _, requirement := range shot.Requirements {
				for _, block := range source.Document.Blocks {
					if requirement.Anchor.BlockID == block.ID && block.SpeakerEntityID == subject {
						linked = true
					}
				}
			}
		}
	}
	for _, ref := range source.Document.SubjectReferences {
		if ref.EntityID != subject {
			continue
		}
		for _, shot := range source.OrderedShots {
			if shot.Entity.ID != target {
				continue
			}
			for _, requirement := range shot.Requirements {
				for _, id := range ref.RequirementIDs {
					linked = linked || id == requirement.ID
				}
			}
		}
	}
	if revision < 1 || role == "" || !linked {
		return c, storyActionConflict("这份主体方向未由本镜原文明确关联；真实角色、场景与道具用途不得混淆")
	}
	var matches bool
	e = tx.QueryRow(ctx, `SELECT t.selected AND a.id=$6 AND a.sha256=$7 AND a.mime_type=$8 AND a.size=$9 FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.workspace_id=$3 AND t.project_id=$4 AND t.branch_id=$5 FOR SHARE OF t,a`, proof.Request.TakeID, subject, p.WorkspaceID, project, a.BranchID, proof.AssetID, proof.SHA256, proof.MIME, proof.Size).Scan(&matches)
	if e != nil {
		return c, e
	}
	if !matches || !in(proof.MIME, "image/png", "image/jpeg") {
		return c, storyActionConflict("已接收方向的采用或实际文件已变化")
	}
	c.Type = "reference.bind"
	c.Payload = marshalJSON(domain.Row{"id": v.BindingID, "spec": domain.ReferenceSpec{SourceEntityID: subject, TargetEntityID: target, Name: v.Name, Role: role, VersionPolicy: "fixed", SourceRevision: revision, TakeID: proof.Request.TakeID, Polarity: "include", Origin: "manual", Status: "confirmed", Explanation: "作者明确选择本镜原文关联主体的已接收方向；是否消费参考图由实际能力另行核对", Range: domain.ReferenceRange{Kind: "whole"}}})
	return c, nil
}
