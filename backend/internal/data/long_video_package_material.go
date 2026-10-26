package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"strings"
)

type LongVideoPackageSelectionV1 struct {
	VariantBranchID    string `json:"variantBranchId"`
	DeliveryRevisionID string `json:"deliveryRevisionId"`
	CoverReviewID      string `json:"coverReviewId"`
}
type LongVideoPackageRequestV1 struct {
	SchemaVersion    int                           `json:"schemaVersion"`
	InvocationID     string                        `json:"invocationId"`
	BranchID         string                        `json:"branchId"`
	OperationID      string                        `json:"operationId"`
	ExpectedRevision int64                         `json:"expectedRevision"`
	Name             string                        `json:"name"`
	Variants         []LongVideoPackageSelectionV1 `json:"variants"`
}

func (v *LongVideoPackageSelectionV1) UnmarshalJSON(b []byte) error {
	type raw LongVideoPackageSelectionV1
	return domain.StrictFilmJSON(b, (*raw)(v), []string{"variantBranchId", "deliveryRevisionId", "coverReviewId"})
}
func (v *LongVideoPackageRequestV1) UnmarshalJSON(b []byte) error {
	type raw LongVideoPackageRequestV1
	return domain.StrictFilmJSON(b, (*raw)(v), []string{"schemaVersion", "invocationId", "branchId", "operationId", "expectedRevision", "name", "variants"})
}
func (v LongVideoPackageRequestV1) Validate() error {
	if v.SchemaVersion != 1 || v.ExpectedRevision < 1 || strings.TrimSpace(v.Name) == "" || len([]rune(v.Name)) > 120 || strings.ContainsRune(v.Name, 0) || len(v.Variants) < 1 || len(v.Variants) > 6 {
		return domain.E("long_video_package_invalid", "需要原制作身份、名称和全部固定短片版本")
	}
	for _, id := range []string{v.InvocationID, v.BranchID, v.OperationID} {
		if !domain.ValidID(id) {
			return domain.E("long_video_package_invalid", "固定包原身份无效")
		}
	}
	seen := map[string]bool{}
	for _, s := range v.Variants {
		if !domain.ValidID(s.VariantBranchID) || !domain.ValidID(s.DeliveryRevisionID) || !domain.ValidID(s.CoverReviewID) || seen[s.VariantBranchID] {
			return domain.E("long_video_package_invalid", "每个独立版本需要唯一原固定交付与封面核对")
		}
		seen[s.VariantBranchID] = true
	}
	return nil
}

// Server-only actual material. A client can select existing fixed delivery IDs,
// but cannot supply snapshots, files, captions, review or completion facts.
type LongVideoPackageVariantMaterialV1 struct {
	Selection      LongVideoPackageSelectionV1
	Variant        LongVideoVariantMaterialV1
	Files          []domain.DeliveryFile
	ManifestJSON   string
	ManifestSHA256 string
	RenderID       string
	RenderSnapshot domain.Snapshot
	SourceSnapshot domain.Snapshot
	SourceSummary  domain.DeliverySourceSummary
}
type LongVideoPackageMaterialV1 struct {
	Scope          LongVideoMethodScopeV1
	MethodRevision int64
	SourceDigest   string
	DraftDigest    string
	Variants       []LongVideoPackageVariantMaterialV1
}

func LongVideoPackageMaterialTx(ctx context.Context, tx pgx.Tx, p Principal, project string, in LongVideoPackageRequestV1) (out LongVideoPackageMaterialV1, e error) {
	if e = in.Validate(); e != nil {
		return
	}
	record, frozen, e := longVideoRecordWithSourceTx(ctx, tx, p, project, in.BranchID, in.InvocationID, true, true)
	if e != nil {
		return out, e
	}
	if record.Revision != in.ExpectedRevision || record.AdoptedResult == nil || record.Draft == nil || record.ReviewedDigest != record.DraftDigest {
		return out, domain.E("long_video_package_changed", "原方法或独立作者核对已经变化")
	}
	if len(in.Variants) != frozen.Request.Input.Count*len(frozen.Request.Input.Formats) {
		return out, domain.E("long_video_package_incomplete", "全部短片与横竖比例必须分别完成交付")
	}
	out = LongVideoPackageMaterialV1{Scope: record.Scope, MethodRevision: record.Revision, SourceDigest: frozen.Source.Digest, DraftDigest: record.DraftDigest, Variants: []LongVideoPackageVariantMaterialV1{}}
	all := []LongVideoVariantMaterialV1{}
	for _, sel := range in.Variants {
		v, err := ResolveLongVideoVariantTx(ctx, tx, p, project, in.BranchID, in.InvocationID, sel.VariantBranchID, true)
		if err != nil {
			return out, err
		}
		m := LongVideoPackageVariantMaterialV1{Selection: sel, Variant: v}
		all = append(all, v)
		delivery, err := one(ctx, tx, "delivery_revisions", sel.DeliveryRevisionID, project, false)
		if err != nil {
			return out, err
		}
		if domain.String(delivery, "branch_id") != sel.VariantBranchID {
			return out, domain.E("scope_mismatch", "固定交付不属于所选独立版本")
		}
		if err = tx.QueryRow(ctx, `SELECT manifest_json,manifest_sha256 FROM delivery_packages WHERE delivery_revision_id=$1`, sel.DeliveryRevisionID).Scan(&m.ManifestJSON, &m.ManifestSHA256); err != nil {
			return out, err
		}
		m.Files = deliveryFiles(delivery["files"])
		var manifest domain.Row
		if Hash(m.ManifestJSON) != m.ManifestSHA256 || json.Unmarshal([]byte(m.ManifestJSON), &manifest) != nil || domain.String(manifest, "deliveryRevisionId") != sel.DeliveryRevisionID || domain.String(manifest, "branchId") != sel.VariantBranchID || domain.String(manifest, "projectId") != project || domain.String(manifest, "workspaceId") != p.WorkspaceID || !reflect.DeepEqual(deliveryFiles(manifest["files"]), m.Files) {
			return out, domain.E("long_video_package_unverifiable", "原固定交付清单无法完整核对")
		}
		var approved bool
		if err = tx.QueryRow(ctx, `SELECT status='approved' AND purpose='project' FROM review_rounds WHERE id=$1 AND project_id=$2 AND branch_id=$3`, domain.String(delivery, "round_id"), project, sel.VariantBranchID).Scan(&approved); err != nil {
			return out, err
		}
		if !approved {
			return out, domain.E("delivery_review_required", "原固定交付需要完成独立审核")
		}
		required, err := rows(ctx, tx, `SELECT to_jsonb(r) FROM reviewer_requirements r WHERE round_id=$1 AND required`, delivery["round_id"])
		if err != nil {
			return out, err
		}
		if len(required) == 0 {
			return out, domain.E("delivery_review_required", "原固定交付缺少指定审核人")
		}
		for _, r := range required {
			var role string
			if err = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, domain.String(r, "reviewer_id")).Scan(&role); err != nil {
				return out, err
			}
			if role != "owner" && role != "editor" && role != "reviewer" {
				return out, domain.E("delivery_review_required", "原指定审核人权限已变化")
			}
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM review_decisions WHERE round_id=$1 AND reviewer_id=$2 AND decision='approved')`, delivery["round_id"], domain.String(r, "reviewer_id")).Scan(&approved); err != nil {
				return out, err
			}
			if !approved {
				return out, domain.E("delivery_review_required", "原指定审核尚未通过")
			}
		}
		useGraph, _, err := fixedDeliveryUseGraph(ctx, tx, project, sel.VariantBranchID, delivery)
		if err != nil {
			return out, err
		}
		useContext, err := deliveryUseContext(delivery["use_context"])
		if err != nil {
			return out, err
		}
		useCheck, _, err := evaluateDeliveryUse(ctx, tx, p, project, sel.VariantBranchID, sel.DeliveryRevisionID, useGraph, useContext, "download", true)
		if err != nil {
			return out, err
		}
		if err = requireDeliveryUse(useCheck); err != nil {
			return out, err
		}
		kinds := map[string]domain.DeliveryFile{}
		for _, file := range m.Files {
			if _, exists := kinds[file.Kind]; exists {
				return out, domain.E("long_video_package_incomplete", "每个独立版本的交付角色必须唯一")
			}
			switch file.Kind {
			case "video", "subtitles", "cover", "source-project", "notes":
			default:
				return out, domain.E("long_video_package_incomplete", "独立短片交付角色不同")
			}
			kinds[file.Kind] = file
		}
		for _, kind := range []string{"video", "subtitles", "cover", "source-project"} {
			if _, ok := kinds[kind]; !ok {
				return out, domain.E("long_video_package_incomplete", "每版需实际成片、字幕、封面和可编辑工程")
			}
		}
		video, sub, source, cover := kinds["video"], kinds["subtitles"], kinds["source-project"], kinds["cover"]
		if !domain.ValidID(video.RenderID) || sub.RenderID != video.RenderID || source.RenderID != video.RenderID || video.DurationMs < frozen.Request.Input.MinDurationTick || video.DurationMs > frozen.Request.Input.MaxDurationTick {
			return out, domain.E("long_video_package_changed", "成片、字幕、源工程必须绑定同一次真实最终导出及授权时长")
		}
		width, height := 1080, 1920
		if v.Output.Format == "horizontal" {
			width, height = 1920, 1080
		}
		if video.Width != width || video.Height != height || cover.Width != width || cover.Height != height {
			return out, domain.E("long_video_package_changed", "真实成片或封面尺寸与独立比例不同")
		}
		var render domain.Row
		render, m.RenderSnapshot, err = deliveryRender(ctx, tx, project, sel.VariantBranchID, video.RenderID)
		if err != nil {
			return out, err
		}
		m.RenderID = video.RenderID
		currentInput, err := longVideoCurrentRenderGraph(ctx, tx, render, v.Snapshot)
		if err != nil {
			return out, err
		}
		if LongVideoFinalGraphDigest(m.RenderSnapshot) != LongVideoFinalGraphDigest(currentInput) {
			return out, domain.E("long_video_package_changed", "时间线、字幕、声音或封面画板已经改动，请重新导出并审核该版本")
		}
		m.SourceSnapshot, m.SourceSummary, err = DeliverySourceProject(m.RenderSnapshot)
		if err != nil {
			return out, err
		}
		if source.Source == nil || source.Source.SnapshotSHA256 != m.SourceSummary.SnapshotSHA256 {
			return out, domain.E("long_video_package_changed", "原源工程没有绑定同一完整可编辑图")
		}
		for _, file := range m.Files {
			var sha, mime string
			var size int64
			if err = tx.QueryRow(ctx, `SELECT sha256,size,mime_type FROM assets WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, file.AssetID, p.WorkspaceID, project).Scan(&sha, &size, &mime); err != nil {
				return out, err
			}
			if sha != file.SHA256 || size != file.Size || mime != file.MIMEType {
				return out, domain.E("long_video_package_changed", "原实际交付文件身份不同")
			}
		}
		out.Variants = append(out.Variants, m)
	}
	if e = ValidateLongVideoFinalContexts(frozen.Request.Input, all); e != nil {
		return out, e
	}
	return out, nil
}
