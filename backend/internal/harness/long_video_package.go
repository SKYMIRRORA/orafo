package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

type longVideoPackagePrepared struct {
	Plan     data.LongVideoPackagePlanV1
	Material data.LongVideoPackageMaterialV1
	Covers   []LongVideoCoverReviewReceiptV1
	Asset    domain.Row
}

func (s *LongVideoLocal) packagePrincipal(ctx context.Context, scope Scope) (p data.Principal, e error) {
	p = data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	if s == nil || s.Store == nil || s.Repo == nil || s.Assets == nil {
		return p, domain.E("long_video_package_unavailable", "完整交付服务尚未配置")
	}
	e = s.Repo.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, scope.WorkspaceID, scope.ActorID).Scan(&p.Role)
	if e != nil {
		return
	}
	if !data.CanEdit(p) {
		e = domain.E("forbidden", "当前身份不能登记完整交付包")
	}
	return
}
func (s *LongVideoLocal) packageCoversTx(ctx context.Context, tx pgx.Tx, scope Scope, in data.LongVideoPackageRequestV1, m data.LongVideoPackageMaterialV1) (out []LongVideoCoverReviewReceiptV1, e error) {
	out = []LongVideoCoverReviewReceiptV1{}
	for _, v := range m.Variants {
		old, err := scanLongVideoCoverReview(tx.QueryRow(ctx, `SELECT `+longVideoCoverReviewColumns+` FROM long_video_method_cover_reviews WHERE operation_id=$1`, v.Selection.CoverReviewID))
		if err != nil {
			return out, err
		}
		if old.Scope != longVideoCoverScope(scope) || old.Request.Plan.Request.InvocationID != in.InvocationID || old.Request.Plan.VariantBranchID != v.Selection.VariantBranchID {
			return out, domain.E("long_video_package_incomplete", "每版都需要自己的真实封面独立核对")
		}
		fresh, err := s.previewCoverReviewTx(ctx, tx, scope, old.Request.Plan.Request)
		if err != nil {
			return out, err
		}
		historical := old.Request.Plan
		fresh.MethodRevision = 0
		fresh.Digest = ""
		historical.MethodRevision = 0
		historical.Digest = ""
		if !reflect.DeepEqual(fresh, historical) {
			return out, domain.E("long_video_package_changed", "原封面、当前构图或原画板在核对后发生变化")
		}
		matched := false
		for _, f := range v.Files {
			if f.Kind == "cover" && f.AssetID == fresh.Candidate.AssetID && f.SHA256 == fresh.Candidate.SHA256 && f.Size == fresh.Candidate.Bytes {
				matched = true
			}
		}
		if !matched {
			return out, domain.E("long_video_package_changed", "固定交付封面没有绑定本版已核对的实际图片")
		}
		found := false
		for _, d := range v.SourceSnapshot.Entities {
			if domain.String(d, "id") == fresh.DesignID && domain.String(d, "type") == "design" && domain.LongVideoMethodHash(d["properties"]) == fresh.Candidate.DesignDigest {
				found = true
			}
		}
		if !found {
			return out, domain.E("long_video_package_incomplete", "本版源工程没有保留同一原封面画板")
		}
		out = append(out, old)
	}
	return out, nil
}
func (s *LongVideoLocal) preparePackage(ctx context.Context, scope Scope, in data.LongVideoPackageRequestV1) (out longVideoPackagePrepared, e error) {
	if e = in.Validate(); e != nil {
		return
	}
	if in.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	p, e := s.packagePrincipal(ctx, scope)
	if e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out.Material, e = data.LongVideoPackageMaterialTx(s.sourceContext(ctx), tx, p, scope.ProjectID, in)
	if e != nil {
		return out, e
	}
	out.Covers, e = s.packageCoversTx(ctx, tx, scope, in, out.Material)
	if e != nil {
		return out, e
	}
	var pending bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM long_video_method_cover_jobs WHERE invocation_id=$1 AND state IN('queued','running','unknown'))`, in.InvocationID).Scan(&pending); e != nil {
		return out, e
	}
	if pending {
		return out, domain.E("long_video_package_incomplete", "仍有原封面任务未决，请先查询原结果")
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return s.buildPackage(ctx, p, scope, in, out)
}
func longVideoPackageJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b) + "\n"
}
func (s *LongVideoLocal) buildPackage(ctx context.Context, p data.Principal, scope Scope, in data.LongVideoPackageRequestV1, out longVideoPackagePrepared) (longVideoPackagePrepared, error) {
	m := out.Material
	manifest := data.LongVideoPackageManifestV1{SchemaVersion: 1, Kind: "long-video-fixed-package", InvocationID: in.InvocationID, Scope: longVideoCoverScope(scope), Name: in.Name, SourceDigest: m.SourceDigest, DraftDigest: m.DraftDigest, Variants: []data.LongVideoPackageVariantV1{}, Files: []data.LongVideoPackageFileV1{}}
	inputs := map[string]assets.LongVideoPackageInputFile{}
	text := func(path, mime, body string) {
		copy := body
		manifest.Files = append(manifest.Files, data.LongVideoPackageFileV1{Path: path, MIMEType: mime, SHA256: data.Hash(body), Bytes: int64(len([]byte(body)))})
		inputs[path] = assets.LongVideoPackageInputFile{Text: &copy}
	}
	for i, v := range m.Variants {
		prefix := v.Variant.Output.ShortKey + "/" + v.Variant.Output.Format + "/"
		review := out.Covers[i]
		text(prefix+"fixed-delivery.json", "application/json", v.ManifestJSON)
		text(prefix+"cover-review.json", "application/json", longVideoPackageJSON(review))
		text(prefix+"editable-captions.json", "application/json", longVideoPackageJSON(v.RenderSnapshot.Captions))
		text(prefix+"source-map.json", "application/json", longVideoPackageJSON(v.RenderSnapshot.PaperEdits))
		for _, f := range v.Files {
			ext := map[string]string{"video": "video.mp4", "subtitles": "subtitles.srt", "cover": "cover.png", "source-project": "source.orafo.zip", "notes": "notes.txt"}[f.Kind]
			if ext == "" {
				return out, domain.E("long_video_package_invalid", "完整包角色无效")
			}
			file, e := s.Assets.Resolve(ctx, p, f.AssetID)
			if e != nil {
				return out, e
			}
			name := prefix + ext
			manifest.Files = append(manifest.Files, data.LongVideoPackageFileV1{Path: name, MIMEType: f.MIMEType, SHA256: f.SHA256, Bytes: f.Size, AssetID: f.AssetID})
			inputs[name] = assets.LongVideoPackageInputFile{Path: file}
		}
		manifest.Variants = append(manifest.Variants, data.LongVideoPackageVariantV1{ShortKey: v.Variant.Output.ShortKey, Format: v.Variant.Output.Format, BranchID: v.Selection.VariantBranchID, DeliveryRevisionID: v.Selection.DeliveryRevisionID, DeliveryManifestSHA256: v.ManifestSHA256, CoverReviewID: v.Selection.CoverReviewID, CoverReviewHash: review.RequestHash, GraphSHA256: data.LongVideoFinalGraphDigest(v.RenderSnapshot), SourceSnapshotSHA256: v.SourceSummary.SnapshotSHA256})
	}
	asset, e := s.Assets.PrepareLongVideoPackage(ctx, p, manifest, inputs)
	if e != nil {
		return out, e
	}
	asset["id"] = domain.LongVideoMethodID(in.InvocationID, "package-asset")
	out.Asset = asset
	first := m.Variants[0]
	design := out.Covers[0].Request.Plan.DesignID
	snap := first.Variant.Snapshot
	cmd := domain.Command{SchemaVersion: 1, CommandID: domain.LongVideoMethodID(in.InvocationID, "package-command"), CorrelationID: in.InvocationID, WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: first.Selection.VariantBranchID, Actor: domain.Actor{Kind: "user", ID: scope.ActorID}, Type: "asset.import", Scope: domain.Scope{EntityIDs: []string{design}}, ExpectedRevisions: map[string]int64{scope.ProjectID: snap.Project.Revision, first.Selection.VariantBranchID: snap.Project.BranchHeadRevision}}
	cmd.Payload = marshal(domain.Row{"asset": asset, "take": domain.Row{"id": domain.LongVideoMethodID(in.InvocationID, "package-take"), "entity_id": design, "asset_id": asset["id"], "label": in.Name, "selected": false, "provenance": domain.Row{"kind": "long-video-fixed-package", "invocationId": in.InvocationID, "manifestSHA256": data.Hash(longVideoPackageJSON(manifest))}}})
	out.Plan = data.LongVideoPackagePlanV1{SchemaVersion: 1, Kind: "long-video-fixed-package-preview", Request: in, Scope: manifest.Scope, Manifest: manifest, ManifestSHA256: data.Hash(longVideoPackageJSON(manifest)), ArchiveSHA256: domain.String(asset, "sha256"), ArchiveBytes: int64(domain.Number(asset, "size")), Command: cmd, RequiredEditLeases: []domain.LeaseResource{}}
	out.Plan.Digest = data.LongVideoPackagePlanDigest(out.Plan)
	if e = out.Plan.Validate(); e != nil {
		return out, e
	}
	return out, s.Assets.VerifyLongVideoPackage(ctx, p, asset, out.Plan)
}
func (s *LongVideoLocal) PreviewPackage(ctx context.Context, scope Scope, in data.LongVideoPackageRequestV1) (data.LongVideoPackagePlanV1, error) {
	out, e := s.preparePackage(ctx, scope, in)
	return out.Plan, e
}
func (s *LongVideoLocal) publishPackage(ctx context.Context, scope Scope, plan data.LongVideoPackagePlanV1, leases []domain.EditLeaseProof) (out data.LongVideoPackageReceiptV1, e error) {
	p, e := s.packagePrincipal(ctx, scope)
	if e != nil {
		return out, e
	}
	if e = plan.Validate(); e != nil {
		return
	}
	q := plan.Request
	recover := func() (data.LongVideoPackageReceiptV1, error) {
		old, e := s.Store.LongVideoPackageReceipt(ctx, p, scope.ProjectID, scope.BranchID, q.InvocationID, q.OperationID)
		if e == nil && old.State != "not_found" && old.CanonicalRequest != string(marshal(plan)) {
			e = domain.E("idempotency_conflict", "原完整版本包不能替换预览")
		}
		return old, e
	}
	out, e = recover()
	if e != nil || out.State != "not_found" {
		return
	}
	prepared, e := s.preparePackage(ctx, scope, q)
	if e != nil {
		if old, readErr := recover(); readErr == nil && old.State != "not_found" {
			return old, nil
		}
		return out, e
	}
	if !reflect.DeepEqual(prepared.Plan, plan) {
		return out, domain.E("long_video_package_changed", "实际版本、完整文件或原包预览已变化")
	}
	verify := func(ctx context.Context, tx pgx.Tx, p data.Principal, plan data.LongVideoPackagePlanV1) error {
		now, e := data.LongVideoPackageMaterialTx(s.sourceContext(ctx), tx, p, scope.ProjectID, q)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(now, prepared.Material) {
			return domain.E("long_video_package_changed", "登记前真实固定版本已经变化")
		}
		covers, e := s.packageCoversTx(ctx, tx, scope, q, now)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(covers, prepared.Covers) {
			return domain.E("long_video_package_changed", "登记前独立封面核对已经变化")
		}
		return s.Assets.VerifyLongVideoPackage(ctx, p, prepared.Asset, plan)
	}
	complete := func(ctx context.Context, tx pgx.Tx, plan data.LongVideoPackagePlanV1) error {
		parent, e := lockProduction(ctx, tx, q.InvocationID)
		if e != nil {
			return e
		}
		if parent.DomainProfile == nil || parent.DomainProfile.Kind != domain.LongVideoMethodProfileV1 || parent.DomainProfile.InvocationID != q.InvocationID || longVideoCoverScope(parent.Scope) != longVideoCoverScope(scope) || parent.Control != "" {
			return domain.E("long_video_package_changed", "原父制作身份或状态不同")
		}
		var state State
		if e = tx.QueryRow(ctx, `SELECT state FROM runtime_runs WHERE id=$1 FOR UPDATE`, parent.RunID).Scan(&state); e != nil {
			return e
		}
		if state.Terminal() {
			return domain.E("long_video_package_changed", "原制作已经结束")
		}
		return productionRunState(ctx, tx, parent.RunID, Succeeded, "全部短片比例的实际成片、字幕、独立封面和完整源工程已形成固定包")
	}
	return s.Store.PublishLongVideoPackage(ctx, p, scope.ProjectID, plan, leases, verify, complete)
}
