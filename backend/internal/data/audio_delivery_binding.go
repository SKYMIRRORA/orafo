package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
)

func ValidateAudioDeliveryTargetSource(ref *domain.AudioDeliveryTargetSource) error {
	if ref == nil {
		return nil
	}
	if ref.Kind != "brief" || !domain.ValidID(ref.BriefID) || !domain.ValidID(ref.RequirementID) || ref.BriefRevision < 1 || ref.BriefRevision > 9007199254740991 {
		return domain.E("invalid_argument", "音频目标必须指向完整的固定简报修订与要求")
	}
	return nil
}

func briefAudioTargets(req domain.DeliverableRequirement) AudioDeliveryTargets {
	if req.AudioTargets == nil {
		return AudioDeliveryTargets{}
	}
	return AudioDeliveryTargets{IntegratedLUFS: req.AudioTargets.IntegratedLUFS, ToleranceLU: req.AudioTargets.ToleranceLU, MaxTruePeakDBTP: req.AudioTargets.MaxTruePeakDBTP}
}

// Called only on first admission, under the same transaction as the snapshot fence.
// A replay keeps the original target source even after the Brief is revised.
func ValidateAudioDeliveryBriefTargetsTx(ctx context.Context, q ProjectProductionQuery, project, branch string, targets AudioDeliveryTargets, ref *domain.AudioDeliveryTargetSource) error {
	if e := ValidateAudioDeliveryTargetSource(ref); e != nil {
		return e
	}
	if ref == nil {
		return nil
	}
	var raw []byte
	e := q.QueryRow(ctx, `SELECT to_jsonb(b) FROM briefs b WHERE id=$1 AND project_id=$2 AND branch_id=$3 FOR SHARE`, ref.BriefID, project, branch).Scan(&raw)
	if e != nil {
		return domain.E("audio_render_changed", "所选简报要求已不可用，请重新核对")
	}
	var brief domain.Row
	if json.Unmarshal(raw, &brief) != nil {
		return domain.E("audio_render_changed", "所选简报要求无法核验")
	}
	return validateAudioBriefTargets(brief, targets, ref)
}

func validateAudioBriefTargets(brief domain.Row, targets AudioDeliveryTargets, ref *domain.AudioDeliveryTargetSource) error {
	if ref == nil {
		return nil
	}
	bad := func() error {
		return domain.E("audio_render_changed", "简报修订、音频要求或目标已变化，请重新核对")
	}
	if domain.String(brief, "id") != ref.BriefID || int64(domain.Number(brief, "revision")) != ref.BriefRevision {
		return bad()
	}
	for _, req := range briefDocument(brief).Deliverables {
		if req.ID != ref.RequirementID {
			continue
		}
		want := briefAudioTargets(req)
		if deliveryExpectedKind(req) != "audio" || ValidateAudioDeliveryTargets(want) != nil || !sameAudioTargetValues(want, targets) {
			return bad()
		}
		return nil
	}
	return bad()
}
func sameAudioTargetValues(a, b AudioDeliveryTargets) bool {
	eq := func(x, y *float64) bool { return x == nil && y == nil || x != nil && y != nil && *x == *y }
	return eq(a.IntegratedLUFS, b.IntegratedLUFS) && eq(a.ToleranceLU, b.ToleranceLU) && eq(a.MaxTruePeakDBTP, b.MaxTruePeakDBTP)
}

// Delivery membership is checked by its caller. Unlike recovery receipts, a
// project editor can bind a teammate's successful output, never a foreign one.
func deliveryAudioRender(ctx context.Context, q querier, project, branch, id string) (domain.Row, domain.Snapshot, error) {
	var snap domain.Snapshot
	r, e := one(ctx, q, "media_exports", id, project, false)
	if e != nil {
		return nil, snap, e
	}
	var opt StoredAudioRenderOptionsV1
	bad := func() (domain.Row, domain.Snapshot, error) {
		return nil, snap, domain.E("delivery_incomplete", "只可绑定此分支已成功且证明完整的独立音频成品")
	}
	if strictValue(r["snapshot"], &snap) != nil || strictValue(r["options"], &opt) != nil || validateStoredAudioDelivery(snap, opt) != nil || domain.String(r, "state") != "succeeded" || snap.Project.ID != project || snap.Project.BranchID != branch || snap.Project.WorkspaceID != domain.String(r, "workspace_id") || opt.RequestIdentity.ID != id || opt.RequestIdentity.ActorID != domain.String(r, "actor_id") || domain.String(r, "request_hash") != audioDeliveryRequestHash(opt.RequestIdentity) {
		return bad()
	}
	a, e := one(ctx, q, "assets", domain.String(r, "asset_id"), project, false)
	if e != nil {
		return nil, snap, e
	}
	if e = validateDeliveryAudioReport(opt.RenderPlan, domain.DecodeRow(r["report"]), a); e != nil {
		return nil, snap, e
	}
	return r, snap, nil
}

func validateDeliveryAudioReport(plan domain.AudioRenderPlanV1, r, a domain.Row) error {
	raw, e := json.Marshal(r)
	if e != nil {
		return e
	}
	if domain.String(a, "mime_type") != "audio/wav" || domain.Number(a, "duration_ms") != float64(plan.Output.ProgramDurationTick) || domain.Number(a, "width") != 0 || domain.Number(a, "height") != 0 || domain.String(a, "project_id") != plan.Scope.ProjectID || domain.String(a, "workspace_id") != plan.Scope.WorkspaceID {
		return domain.E("delivery_incomplete", "实际音频文件范围或格式不符合固定计划")
	}
	return ValidateAudioDeliveryReportV1(plan, raw, domain.String(a, "sha256"), int64(domain.Number(a, "size")))
}

func deliveryRenderForBinding(ctx context.Context, q querier, project, branch, renderID, audioID string) (domain.Row, domain.Snapshot, error) {
	if audioID != "" {
		if renderID != "" {
			return nil, domain.Snapshot{}, domain.E("invalid_argument", "视频与音频导出身份不可同时使用")
		}
		return deliveryAudioRender(ctx, q, project, branch, audioID)
	}
	return deliveryRender(ctx, q, project, branch, renderID)
}

func deliveryAudioProof(req domain.DeliverableRequirement, draft, render domain.Row) *domain.DeliveryAudioProof {
	var opt StoredAudioRenderOptionsV1
	_ = strictValue(render["options"], &opt)
	r := domain.DecodeRow(render["report"])
	targets := briefAudioTargets(req)
	b, _ := json.Marshal(r)
	return &domain.DeliveryAudioProof{PlanDigest: opt.RenderPlan.PlanDigest, SnapshotDigest: opt.RenderPlan.Scope.SnapshotDigest, ProfileDigest: opt.RenderPlan.ExecutionProfile.Digest, ReportDigest: domain.RenderDigest(r), Report: r, Targets: domain.AudioDeliveryTargets(targets), TargetSource: domain.AudioDeliveryTargetSource{Kind: "brief", BriefID: domain.String(draft, "brief_id"), BriefRevision: int64(domain.Number(draft, "brief_revision")), RequirementID: req.ID}, TargetCheck: asRow(CheckAudioDeliveryTargets(targets, "succeeded", b))}
}

func addAudioDeliveryUseDependencies(g *deliveryUseGraph, f domain.DeliveryFile, render domain.Row, snap domain.Snapshot) error {
	var opt StoredAudioRenderOptionsV1
	if strictValue(render["options"], &opt) != nil || validateStoredAudioDelivery(snap, opt) != nil {
		return domain.E("delivery_use_unavailable", "音频计划与固定输入不一致")
	}
	if f.Audio == nil || f.Audio.PlanDigest != opt.RenderPlan.PlanDigest || f.Audio.SnapshotDigest != opt.RenderPlan.Scope.SnapshotDigest || f.Audio.ProfileDigest != opt.RenderPlan.ExecutionProfile.Digest || f.Audio.ReportDigest != domain.RenderDigest(domain.DecodeRow(render["report"])) || f.Audio.ReportDigest != domain.RenderDigest(f.Audio.Report) {
		return domain.E("delivery_use_unavailable", "固定交付的音频证明与原输出报告不一致")
	}
	assets, e := deliveryUseIndex(snap.Assets)
	if e != nil {
		return e
	}
	clips, e := deliveryUseIndex(snap.Clips)
	if e != nil {
		return e
	}
	takes, e := deliveryUseIndex(snap.Takes)
	if e != nil {
		return e
	}
	for _, u := range opt.RenderPlan.Usages {
		c, a, t := clips[u.UsageID], assets[u.AssetID], takes[u.TakeID]
		if c == nil || a == nil || t == nil || domain.String(c, "takeId") != u.TakeID || domain.String(t, "assetId") != u.AssetID || domain.String(c, "entityId") != u.EntityID || domain.String(t, "entityId") != u.EntityID || domain.String(c, "trackId") != u.TrackID || int64(domain.Number(c, "revision")) != u.UsageRevision || int64(domain.Number(t, "revision")) != u.TakeRevision || !deliveryUseScoped(c, snap.Project, false) || !deliveryUseScoped(t, snap.Project, false) || !deliveryUseScoped(a, snap.Project, true) {
			return domain.E("delivery_use_unavailable", "音频贡献片段、Take 与原件固定身份链损坏")
		}
		for _, s := range opt.RenderPlan.Sources {
			if s.AssetID == u.AssetID && (s.SHA256 != domain.String(a, "sha256") || s.Size != int64(domain.Number(a, "size"))) {
				return domain.E("delivery_use_unavailable", "音频计划原件字节不一致")
			}
		}
		d := deliveryUseAsset(f, a, "audio_render_clip", false)
		d.RenderSnapshotDigest = opt.RenderPlan.Scope.SnapshotDigest
		d.ResourceID = u.UsageID
		d.ResourceRevision = u.UsageRevision
		d.EntityID = u.EntityID
		d.TakeID = u.TakeID
		d.TakeRevision = u.TakeRevision
		d.TrackID = u.TrackID
		d.TimelineID = opt.RenderPlan.Scope.TimelineID
		d.StartTick = u.Program.StartTick
		d.DurationTick = u.Program.EndTick - u.Program.StartTick
		d.Timebase = 1000
		d.SourceTimebase = 1000
		d.RateNumerator = u.PlaybackRate.Numerator
		d.RateDenominator = u.PlaybackRate.Denominator
		start, end := u.Source.Start, u.Source.End
		d.AudioSourceStart = &start
		d.AudioSourceEnd = &end
		if e = g.add(d); e != nil {
			return e
		}
	}
	g.note(f.RequirementID, "audio_producer_lineage_scope", "按固定音频计划核对实际消费的声音输入；画面排除项未当作音频依赖，原件内部派生未推断", false)
	return nil
}

// The large-file allowance is specific to proven audio main files. Source ZIP
// originals retain their separate 100 MiB limit and ordinary imports are unchanged.
func AudioDeliveryPackageLimit(files []domain.DeliveryFile) (int64, error) {
	const limit int64 = 2 << 30
	var total int64
	audio := false
	for _, f := range files {
		if f.Kind == "audio" {
			audio = true
		}
	}
	if !audio {
		return 0, nil
	}
	for _, f := range files {
		if f.Kind == "audio" {
			audio = true
			if !domain.ValidID(f.AudioRenderID) || f.RenderID != "" || f.Audio == nil || f.MIMEType != "audio/wav" || f.Size <= 0 || f.Size > 1<<30 {
				return 0, domain.E("delivery_incomplete", "音频主件缺少独立成功输出证明或超过1 GiB")
			}
		}
		if f.Size < 0 || f.Size > limit || total > limit-f.Size {
			return 0, domain.E("delivery_too_large", "固定包超过2 GiB容量")
		}
		total += f.Size
	}
	if !audio {
		return 0, nil
	}
	if total > limit-(4<<20) {
		return 0, domain.E("delivery_too_large", "音频固定包需为清单与ZIP索引保留4 MiB，文件总量超过限额")
	}
	return limit, nil
}
