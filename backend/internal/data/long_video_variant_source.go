package data

import (
	"context"
	"encoding/json"
	"math/big"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Server-only material for local cover/delivery work. It resolves the original
// adoption and current independent branch, never a client-built document.
type LongVideoVariantMaterialV1 struct {
	Scope          LongVideoMethodScopeV1         `json:"scope"`
	InvocationID   string                         `json:"invocationId"`
	MethodRevision int64                          `json:"methodRevision"`
	AdoptionDigest string                         `json:"adoptionDigest"`
	Source         domain.LongVideoMethodSourceV1 `json:"source"`
	Output         domain.LongVideoOutputV1       `json:"output"`
	Snapshot       domain.Snapshot                `json:"-"`
	SnapshotDigest string                         `json:"snapshotDigest"`
}

func ResolveLongVideoVariantTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, inv, target string, newWork bool) (out LongVideoVariantMaterialV1, e error) {
	if !domain.ValidID(target) {
		return out, domain.E("long_video_variant_invalid", "需要真实独立短片方案")
	}
	record, frozen, e := longVideoRecordWithSourceTx(ctx, tx, p, project, branch, inv, newWork, newWork)
	if e != nil {
		return out, e
	}
	if record.AdoptedResult == nil || record.CommandID == "" || record.Draft == nil {
		return out, domain.E("long_video_adoption_required", "先采用已独立核对的短片作者稿")
	}
	if newWork {
		if record.Control != "" {
			return out, domain.E("long_video_method_stopped", "原制作已暂停或结束")
		}
		if record.DeadlineReached {
			return out, domain.E("long_video_method_expired", "原制作时限已结束，已有方案与原文件仍可在项目中编辑")
		}
		if e = longVideoLiveMethodTx(ctx, tx, frozen); e != nil {
			return out, e
		}
	}
	receipt, e := scanLongVideoAction(tx.QueryRow(ctx, `SELECT `+longVideoActionColumns+` FROM long_video_method_actions WHERE invocation_id=$1 AND kind='adopt' AND state='applied'`, inv))
	if e != nil {
		return out, e
	}
	if receipt.Plan == nil || receipt.Command == nil || receipt.Result == nil || receipt.Scope != record.Scope || receipt.Command.CommandID != record.CommandID || receipt.Command.Type != "longVideo.program.apply" || receipt.Plan.Digest != longVideoAdoptionDigest(*receipt.Plan) || receipt.Plan.SourceDigest != frozen.Source.Digest || !reflect.DeepEqual(*receipt.Result, *record.AdoptedResult) {
		return out, domain.E("long_video_record_unverifiable", "原结构采用回执无法核对")
	}
	var stored []byte
	if e = tx.QueryRow(ctx, `SELECT result FROM commands WHERE id=$1 AND project_id=$2 AND branch_id=$3 AND workspace_id=$4 AND type='longVideo.program.apply'`, record.CommandID, project, branch, p.WorkspaceID).Scan(&stored); e != nil {
		return out, e
	}
	var original domain.Result
	if json.Unmarshal(stored, &original) != nil || !reflect.DeepEqual(original, *receipt.Result) {
		return out, domain.E("long_video_record_unverifiable", "原命令回执与方法采用结果不同")
	}
	found := false
	for _, item := range receipt.Plan.LongVideo.Outputs {
		if item.BranchID == target {
			out.Output = item
			found = true
			break
		}
	}
	if !found {
		return out, domain.E("long_video_variant_invalid", "方案不属于这次原短片采用")
	}
	if e = longVideoMethodAccess(ctx, tx, p, project, target, newWork); e != nil {
		return out, e
	}
	out.Snapshot, e = snapshotWithUseRecords(ctx, tx, project, true, target)
	if e != nil {
		return out, e
	}
	if out.Snapshot.Project.WorkspaceID != p.WorkspaceID || out.Snapshot.Project.BranchID != target || out.Snapshot.Project.TimelineID != out.Output.TimelineID {
		return out, domain.E("long_video_variant_changed", "原独立时间线身份已变化")
	}
	out.Scope = record.Scope
	out.InvocationID = inv
	out.MethodRevision = record.Revision
	out.AdoptionDigest = receipt.Plan.Digest
	out.Source = frozen.Source
	out.SnapshotDigest = domain.LongVideoMethodHash(out.Snapshot)
	return out, nil
}

// A cover chooses an actual current media usage. Changing an independent cut
// or crop changes the material digest and therefore invalidates the old plan.
func LongVideoCoverUsage(material LongVideoVariantMaterialV1, usageID string, tick int64) (clip domain.Row, visual domain.ClipVisual, start, end int64, e error) {
	if !domain.ValidID(usageID) || tick < 0 {
		return nil, visual, 0, 0, domain.E("long_video_cover_invalid", "需要实际短片片段与原片选帧时间")
	}
	for _, row := range material.Snapshot.Clips {
		if domain.String(row, "id") == usageID {
			clip = fromAPI(row)
			break
		}
	}
	if clip == nil || domain.String(clip, "kind") != "media" || domain.String(clip, "take_id") != material.Output.TakeID || domain.String(clip, "entity_id") != material.Output.EntityID {
		return nil, visual, 0, 0, domain.E("long_video_cover_changed", "所选片段不再引用本次原片")
	}
	var take domain.Row
	for _, row := range material.Snapshot.Takes {
		if domain.String(row, "id") == material.Output.TakeID {
			take = fromAPI(row)
			break
		}
	}
	if take == nil || domain.String(take, "asset_id") != material.Source.Media.AssetID {
		return nil, visual, 0, 0, domain.E("long_video_source_changed", "独立方案的实际原片引用已变化")
	}
	from, to, err := storyClipSourceMS(clip)
	if err != nil {
		return nil, visual, 0, 0, err
	}
	wanted := new(big.Rat).SetInt64(tick)
	if wanted.Cmp(from) < 0 || wanted.Cmp(to) >= 0 || !from.IsInt() || !to.IsInt() || !from.Num().IsInt64() || !to.Num().IsInt64() {
		return nil, visual, 0, 0, domain.E("long_video_cover_invalid", "选帧须在当前切口内；分数毫秒切口请先在时间线明确调整")
	}
	start, end = from.Num().Int64(), to.Num().Int64()
	v, err := domain.ClipVisualFrom(clip["visual"])
	if err != nil {
		return nil, visual, 0, 0, err
	}
	visual = domain.DefaultClipVisual()
	if v != nil {
		visual = *v
	}
	return clip, visual, start, end, nil
}
