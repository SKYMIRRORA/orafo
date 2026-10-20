package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
)

type ProductVisualSourceArchiveBuilder func(context.Context, data.Principal, domain.Snapshot, domain.Row, any) (*os.File, error)
type productVisualPackageMaterial struct {
	Record    data.ProductVisualMethodRecordV1
	Snapshot  domain.Snapshot
	Summary   domain.DeliverySourceSummary
	Audit     domain.Row
	Outputs   []domain.ProductVisualPackageOutputV1
	CreatedAt string
}
type PreparedProductVisualPackageV1 = data.PreparedProductVisualPackageV1

func (s *ProductVisualLocal) packageMaterialTx(ctx context.Context, tx pgx.Tx, p data.Principal, project string, in domain.ProductVisualPackageRequestV1) (productVisualPackageMaterial, error) {
	var out productVisualPackageMaterial
	if e := in.Validate(); e != nil {
		return out, e
	}
	r, e := data.ProductVisualMethodRecordTx(ctx, tx, p, project, in.Action.BranchID, in.Action.InvocationID)
	if e != nil {
		return out, e
	}
	if e = data.ValidateProductVisualMethodActionTx(ctx, tx, p, r, in.Action, s.Assets.VerifyProductVisualAsset); e != nil {
		return out, e
	}
	if r.SelectedBackground == nil {
		return out, domain.E("product_visual_package_incomplete", "还没有明确选择实际背景")
	}
	if e = data.VerifyProductVisualBackgroundTx(ctx, tx, p, r, *r.SelectedBackground, s.Assets.VerifyProductVisualAsset); e != nil {
		return out, e
	}
	var pending bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_backgrounds WHERE invocation_id=$1 AND state IN('queued','running','waiting_external')) OR EXISTS(SELECT 1 FROM product_visual_method_commands WHERE invocation_id=$1 AND state='received') OR EXISTS(SELECT 1 FROM product_visual_method_renders v JOIN product_visual_render_bindings b ON b.plan_id=v.render_id JOIN runtime_runs r ON r.id=b.run_id WHERE v.invocation_id=$1 AND v.output IS NULL AND r.state NOT IN('failed','cancelled')) OR EXISTS(SELECT 1 FROM product_visual_method_package_operations WHERE invocation_id=$1 AND state='received' AND message_id<>$2) OR EXISTS(SELECT 1 FROM runtime_attempts a JOIN product_visual_method_backgrounds b ON b.run_id=a.run_id WHERE b.invocation_id=$1 AND a.status IN('dispatching','unknown_outcome','accepted_pending'))`, r.InvocationID, in.Action.MessageID).Scan(&pending); e != nil {
		return out, e
	}
	if pending {
		return out, domain.E("product_visual_package_incomplete", "仍有待完成或结果不明的原操作，请先查询原记录")
	}
	out.Record = r
	out.Outputs = []domain.ProductVisualPackageOutputV1{}
	for _, size := range r.Plan.Outputs {
		var raw []byte
		// Authoring revision is the durable total order, including multiple human
		// reviews within one timestamp. Never resurrect an older accepted record.
		e = tx.QueryRow(ctx, `SELECT v.review FROM product_visual_method_reviews v JOIN product_visual_method_renders o ON o.render_id=v.render_id JOIN product_visual_method_actions a ON a.kind='output.review' AND a.state='accepted' AND a.receipt->'request'->'review'->>'id'=v.review_id::text WHERE v.invocation_id=$1 AND o.output_size=$2 ORDER BY (a.receipt->>'revision')::bigint DESC LIMIT 1`, r.InvocationID, size.Size).Scan(&raw)
		if e == pgx.ErrNoRows {
			return out, domain.E("product_visual_package_incomplete", "每个尺寸都需要实际PNG与完整人工检查")
		}
		if e != nil {
			return out, e
		}
		var review domain.ProductVisualReviewV1
		if json.Unmarshal(raw, &review) != nil || review.Decision != "accepted" {
			return out, domain.E("product_visual_package_incomplete", "最近一次检查未接受此尺寸，旧接受记录不能代替")
		}
		if e = s.verifyMethodOutputTx(ctx, tx, p, r, review.Output); e != nil {
			return out, e
		}
		if e = domain.ValidateProductVisualReviewV1(r.Source, r.Plan, review.Output, review); e != nil {
			return out, e
		}
		out.Outputs = append(out.Outputs, domain.ProductVisualPackageOutputV1{Path: "png/" + size.Size + ".png", Output: review.Output, Review: review})
	}
	out.Snapshot, out.Summary, out.Audit, e = data.ProductVisualSourceProjectTx(ctx, tx, p, r, out.Outputs)
	if e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM product_visual_method_invocations WHERE invocation_id=$1`, r.InvocationID).Scan(&out.CreatedAt); e != nil {
		return out, e
	}
	return out, nil
}

func (s *ProductVisualLocal) PrepareProductVisualMethodPackage(ctx context.Context, p data.Principal, project string, in domain.ProductVisualPackageRequestV1) (PreparedProductVisualPackageV1, error) {
	var out PreparedProductVisualPackageV1
	if s == nil || s.SourceArchiveBuilder == nil {
		return out, domain.E("capability_unavailable", "固定源工程导出暂不可用")
	}
	if !data.CanEdit(p) {
		return out, domain.E("forbidden", "当前身份不能准备商品包")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = productVisualMethodLock(ctx, tx, in.Action.InvocationID); e != nil {
		return out, e
	}
	if e = data.ProductVisualMethodAuthorityTx(ctx, tx, p, project, in.Action.BranchID, true); e != nil {
		return out, e
	}
	material, e := s.packageMaterialTx(ctx, tx, p, project, in)
	if e != nil {
		return out, e
	}
	// All domain reads are frozen before file generation. Publish rechecks this
	// exact material under the original command transaction before registering.
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return s.buildProductVisualPackageMaterial(ctx, p, in, material)
}
func (s *ProductVisualLocal) buildProductVisualPackageMaterial(ctx context.Context, p data.Principal, in domain.ProductVisualPackageRequestV1, material productVisualPackageMaterial) (PreparedProductVisualPackageV1, error) {
	var out PreparedProductVisualPackageV1
	source, e := s.SourceArchiveBuilder(ctx, p, material.Snapshot, material.Audit, material.CreatedAt)
	if e != nil {
		return out, e
	}
	defer os.Remove(source.Name())
	defer source.Close()
	hash, bytes, e := objectstore.HashFileContext(ctx, source.Name())
	if e != nil {
		return out, e
	}
	archive := domain.ProductVisualArchivePinV1{SHA256: hash, Bytes: bytes, SnapshotSHA256: material.Summary.SnapshotSHA256}
	m, e := domain.BuildProductVisualPackageManifestV1(domain.ProductVisualDerivedID(in.Action.MessageID, "package", "fixed"), in.Name, in.Version, in.Action.InvocationID, material.Record.Source, material.Record.Plan, *material.Record.SelectedBackground, material.Outputs, archive)
	if e != nil {
		return out, e
	}
	asset, e := s.Assets.PrepareProductVisualPackage(ctx, p, m, source)
	if e != nil {
		return out, e
	}
	preview := domain.ProductVisualPackagePreviewV1{SchemaVersion: 1, Kind: "product-visual-package-preview", Request: in, Manifest: m, ArchiveSHA256: domain.String(asset, "sha256"), ArchiveBytes: int64(domain.Number(asset, "size"))}
	preview.Digest = domain.ProductVisualPackagePreviewDigest(preview)
	out = PreparedProductVisualPackageV1{Preview: preview, Snapshot: material.Snapshot, Audit: material.Audit, Asset: asset}
	if e = s.Store.CheckProject(ctx, p, material.Record.Source.Scope.ProjectID); e != nil {
		return PreparedProductVisualPackageV1{}, e
	}
	return out, nil
}
