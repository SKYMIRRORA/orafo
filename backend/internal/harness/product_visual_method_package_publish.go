package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"reflect"
)

func (s *ProductVisualLocal) verifyProductVisualPackageTx(ctx context.Context, tx pgx.Tx, p data.Principal, project string, v data.PreparedProductVisualPackageV1) error {
	if s.SourceArchiveBuilder == nil {
		return domain.E("capability_unavailable", "实际源工程核验暂不可用")
	}
	if v.Preview.Digest != domain.ProductVisualPackagePreviewDigest(v.Preview) || v.Preview.Manifest.Digest != domain.ProductVisualPackageDigest(v.Preview.Manifest) || v.Preview.ArchiveSHA256 != domain.String(v.Asset, "sha256") || v.Preview.ArchiveBytes != int64(domain.Number(v.Asset, "size")) || domain.String(v.Asset, "mime_type") != "application/zip" {
		return domain.E("product_visual_package_changed", "原包完整预览与资产证明不一致")
	}
	file, e := s.Assets.Path(domain.String(v.Asset, "storage_key"))
	if e != nil {
		return e
	}
	hash, size, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return e
	}
	if hash != v.Preview.ArchiveSHA256 || size != v.Preview.ArchiveBytes {
		return domain.E("product_visual_package_changed", "暂存包字节已改变")
	}
	material, e := s.packageMaterialTx(ctx, tx, p, project, v.Preview.Request)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(domain.DecodeRow(material.Snapshot), domain.DecodeRow(v.Snapshot)) || !reflect.DeepEqual(domain.DecodeRow(material.Audit), domain.DecodeRow(v.Audit)) {
		return domain.E("product_visual_package_changed", "已核对源工程图、素材政策或原检查发生变化")
	}
	// Rebuild with the same standard archive writer and actual current originals.
	// A valid hash supplied by a caller alone can never authorize arbitrary ZIP.
	actual, e := s.buildProductVisualPackageMaterial(ctx, p, v.Preview.Request, material)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(actual.Preview, v.Preview) {
		return domain.E("product_visual_package_changed", "实际包字节与原完整预览不一致")
	}
	return nil
}
func (s *ProductVisualLocal) PublishProductVisualMethodPackage(ctx context.Context, p data.Principal, project string, in domain.PublishProductVisualPackageV1, leases []domain.EditLeaseProof) (data.ProductVisualPackageReceiptV1, error) {
	var out data.ProductVisualPackageReceiptV1
	if e := in.Request.Validate(); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPreviewDigest) {
		return out, domain.E("product_visual_package_invalid", "需要原完整成包预览摘要")
	}
	if !data.CanEdit(p) {
		return out, domain.E("forbidden", "当前身份不能登记商品包，请通过原GET核对历史回执")
	}
	a := in.Request.Action
	prior, e := s.Store.ProductVisualPackageReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
	if e != nil {
		return out, e
	}
	if prior.State != "not_found" {
		if prior.Request == nil || !reflect.DeepEqual(*prior.Request, in) {
			return out, domain.E("idempotency_conflict", "原包操作必须保留同一完整请求")
		}
		if prior.State != "received" {
			return prior, nil
		}
		// Explicit same-ID retry uses the server's frozen received material. GET
		// itself never invokes this path, re-renders images or registers assets.
		return s.Store.ExecuteProductVisualPackage(ctx, p, project, in, data.PreparedProductVisualPackageV1{}, leases, s.verifyProductVisualPackageTx)
	}
	prepared, e := s.PrepareProductVisualMethodPackage(ctx, p, project, in.Request)
	if e != nil {
		return out, e
	}
	if prepared.Preview.Digest != in.ExpectedPreviewDigest {
		return out, domain.E("product_visual_package_changed", "原成包预览已变化，请核对新的固定清单")
	}
	return s.Store.ExecuteProductVisualPackage(ctx, p, project, in, prepared, leases, s.verifyProductVisualPackageTx)
}
