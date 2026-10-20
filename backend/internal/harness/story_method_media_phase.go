package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func checkStoryMethodMediaPhaseTx(ctx context.Context, tx pgx.Tx, scope Scope, in StoryMethodMediaRequestV1, source domain.StoryMethodMediaSourceV1) error {
	var visual string
	if e := tx.QueryRow(ctx, `SELECT input->>'visual' FROM story_method_invocations WHERE invocation_id=$1`, in.Action.InvocationID).Scan(&visual); e != nil {
		return e
	}
	if source.Stage == "direction" || visual == "still" {
		if in.Generation.Kind != "image" {
			return invocationError("STORY_METHOD_MEDIA_INVALID", "本阶段按已确认的静帧路线制作")
		}
		return nil
	}
	rows, e := tx.Query(ctx, `SELECT proof,checker_digest FROM story_method_results WHERE invocation_id=$1 AND group_id=$2 AND item_id=$3 AND generation<=$4 AND proof->>'role'='first-frame' ORDER BY accepted_at,id`, in.Action.InvocationID, in.Action.GroupID, in.Action.ItemID, in.Action.Generation)
	if e != nil {
		return e
	}
	proofs := []StoryMethodCandidateCheckV1{}
	for rows.Next() {
		var raw []byte
		var pin string
		if e = rows.Scan(&raw, &pin); e != nil {
			rows.Close()
			return e
		}
		var p StoryMethodCandidateCheckV1
		if json.Unmarshal(raw, &p) != nil || !p.Ready || p.Role != "first-frame" || p.Digest != pin || p.Scope != domain.StoryMethodSourceScopeV1(invocationIdentity(scope)) || p.Request.Action.InvocationID != in.Action.InvocationID || p.Request.Action.GroupID != in.Action.GroupID || p.Request.Action.ItemID != in.Action.ItemID {
			rows.Close()
			return invocationError("STORY_METHOD_UNVERIFIABLE", "原首帧确认记录不完整")
		}
		p.Digest = ""
		if textRevisionHash(p) != pin {
			rows.Close()
			return invocationError("STORY_METHOD_UNVERIFIABLE", "原首帧确认摘要不一致")
		}
		p.Digest = pin
		proofs = append(proofs, p)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if in.Generation.Kind == "image" {
		if len(proofs) > 0 {
			return invocationError("STORY_METHOD_MEDIA_INVALID", "本项首帧已明确接收，不能自动重新制作；请保留原首帧继续视频")
		}
		return nil
	}
	if len(proofs) != 1 || source.Image == nil || source.Image.Role != "firstFrame" || source.Image.TakeID != proofs[0].Request.TakeID || source.Image.AssetID != proofs[0].AssetID || source.Image.SHA256 != proofs[0].SHA256 {
		return invocationError("STORY_METHOD_MEDIA_INVALID", "视频必须使用本项已经明确接收并固定引用的唯一首帧")
	}
	return nil
}
