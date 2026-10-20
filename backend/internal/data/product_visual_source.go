package data

import (
	"context"
	"errors"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/captionfonts"
	"orafo/internal/domain"
)

type ProductVisualAssetVerifier func(context.Context, Principal, domain.ProductVisualAssetV1) (domain.ProductVisualAssetProofV1, error)

func productVisualChanged(message string) error {
	return domain.E("product_visual_source_changed", message)
}
func productVisualAsset(row domain.Row) domain.ProductVisualAssetV1 {
	return domain.ProductVisualAssetV1{AssetID: domain.String(row, "id"), SHA256: domain.String(row, "sha256"), Bytes: int64(domain.Number(row, "size")), MIMEType: domain.String(row, "mime_type"), Width: int(domain.Number(row, "width")), Height: int(domain.Number(row, "height"))}
}

// Read-only initial preview. The verifier is a server capability, never request
// data. Dispatch/write gates must re-resolve the frozen source under their own
// established authority/aggregate locks; this function grants no execution.
func (s *Store) PreviewProductVisualSource(ctx context.Context, p Principal, project string, selection domain.ProductVisualSourceSelectionV1, verify ProductVisualAssetVerifier) (domain.FrozenProductVisualSourceV1, error) {
	return s.productVisualSourceRead(ctx, p, project, selection, verify, false)
}
func (s *Store) productVisualSourceRead(ctx context.Context, p Principal, project string, selection domain.ProductVisualSourceSelectionV1, verify ProductVisualAssetVerifier, recheck bool) (domain.FrozenProductVisualSourceV1, error) {
	var out domain.FrozenProductVisualSourceV1
	if !domain.ValidProjectRecipeID(project) {
		return out, domain.E("product_visual_invalid", "项目ID无效")
	}
	if e := domain.ValidateProductVisualSelection(selection); e != nil {
		return out, e
	}
	if verify == nil {
		return out, domain.E("capability_unavailable", "商品原件校验服务不可用")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out, e = resolveProductVisualSourceTx(ctx, tx, p, project, selection, verify, recheck)
	if e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return domain.FrozenProductVisualSourceV1{}, e
	}
	return out, tx.Commit(ctx)
}
func (s *Store) ValidateProductVisualSource(ctx context.Context, p Principal, frozen domain.FrozenProductVisualSourceV1, verify ProductVisualAssetVerifier) error {
	if e := domain.ValidateFrozenProductVisualSource(frozen); e != nil {
		return e
	}
	if frozen.Scope.ActorID != p.UserID || frozen.Scope.WorkspaceID != p.WorkspaceID {
		return domain.E("forbidden", "冻结来源不是当前身份的记录")
	}
	actual, e := s.productVisualSourceRead(ctx, p, frozen.Scope.ProjectID, frozen.Selection, verify, true)
	if e != nil {
		return e
	}
	if actual.Digest != frozen.Digest {
		return productVisualChanged("已消费的商品事实、原件或引用依赖发生变化，请保留旧记录重新预览")
	}
	return nil
}
func (s *Store) PreviewProductVisualPlan(ctx context.Context, p Principal, project string, input domain.ProductVisualInputV1, verify ProductVisualAssetVerifier) (domain.ProductVisualPlanV1, error) {
	var out domain.ProductVisualPlanV1
	if e := domain.ValidateProductVisualInput(input); e != nil {
		return out, e
	}
	source, e := s.PreviewProductVisualSource(ctx, p, project, input.Source, verify)
	if e != nil {
		return out, e
	}
	if use := input.BrandUse; use != nil && use.FontID != "" {
		font, _, err := captionfonts.Resolve(use.FontID)
		if err != nil {
			return out, err
		}
		found := false
		if source.Brand != nil {
			for _, declared := range source.Brand.Body.Fonts {
				if declared.FontID == use.FontID && declared.SHA256 == font.SHA256 {
					found = true
				}
			}
		}
		if !found {
			return out, productVisualChanged("所选品牌字体文件与固定品牌声明不一致")
		}
		for _, copy := range input.Copy {
			if err = captionfonts.CheckText(use.FontID, copy.Text); err != nil {
				return out, err
			}
		}
	}
	return domain.CompileProductVisualPlanV1(source, input)
}

func resolveProductVisualSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project string, sel domain.ProductVisualSourceSelectionV1, verify ProductVisualAssetVerifier, recheck bool) (domain.FrozenProductVisualSourceV1, error) {
	out := domain.FrozenProductVisualSourceV1{SchemaVersion: 1, Scope: domain.ProductVisualScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: sel.BranchID, ActorID: p.UserID}, Selection: sel, Facts: []domain.ProductVisualFactV1{}, BriefFacts: []domain.ProductVisualBriefFactV1{}}
	var access bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id JOIN branches b ON b.project_id=p.id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL AND b.id=$4 AND p.status<>'archived')`, project, p.WorkspaceID, p.UserID, sel.BranchID).Scan(&access)
	if e != nil {
		return out, e
	}
	if !access {
		return out, domain.E("forbidden", "当前身份不能读取活动项目的商品来源")
	}
	entity, e := filmRow(ctx, tx, "creative_entities", sel.Product.EntityID, project, sel.BranchID)
	if e != nil {
		return out, e
	}
	if entity["type"] != "product" || int64(domain.Number(entity, "revision")) != sel.Product.Revision {
		return out, productVisualChanged("所选商品身份、类型或版本已变化")
	}
	out.ProductTitle = domain.String(entity, "title")
	cache := map[string]domain.ProductVisualAssetProofV1{}
	assetProof := func(id string) (domain.ProductVisualAssetProofV1, error) {
		if v, ok := cache[id]; ok {
			return v, nil
		}
		row, e := one(ctx, tx, "assets", id, project, false)
		if e != nil {
			return domain.ProductVisualAssetProofV1{}, e
		}
		if row["workspace_id"] != p.WorkspaceID {
			return domain.ProductVisualAssetProofV1{}, domain.E("forbidden", "素材不属于当前工作区")
		}
		want := productVisualAsset(row)
		got, e := verify(ctx, p, want)
		if e != nil {
			return got, e
		}
		if !reflect.DeepEqual(got.Asset, want) {
			return got, productVisualChanged("验证器原件身份不一致")
		}
		if got.Image != nil {
			im := got.Image
			if im.AssetID != want.AssetID || im.SHA256 != want.SHA256 || im.Bytes != want.Bytes || im.MIMEType != want.MIMEType || im.Width != want.Width || im.Height != want.Height {
				return got, productVisualChanged("实际图像与素材记录不一致")
			}
			if e = domain.ValidateProductVisualImage(*im); e != nil {
				return got, e
			}
		}
		cache[id] = got
		return got, nil
	}
	take, e := filmRow(ctx, tx, "takes", sel.Original.TakeID, project, sel.BranchID)
	if e != nil {
		return out, e
	}
	if take["entity_id"] != sel.Product.EntityID || take["asset_id"] != sel.Original.AssetID || int64(domain.Number(take, "revision")) != sel.Original.TakeRevision {
		return out, productVisualChanged("固定Take不属于所选商品或已变化")
	}
	original, e := assetProof(sel.Original.AssetID)
	if e != nil {
		return out, e
	}
	if original.Image == nil || original.Asset.SHA256 != sel.Original.SHA256 {
		return out, productVisualChanged("固定商品原图未通过实际图像验证")
	}
	out.Original = *original.Image
	detail := func(selection domain.ProductVisualDetailV1, kind string) error {
		doc, e := filmRow(ctx, tx, "entity_detail_documents", selection.DocumentID, project, sel.BranchID)
		if e != nil {
			return e
		}
		v, e := detailVersion(ctx, tx, project, sel.BranchID, selection.VersionID)
		if e != nil {
			return e
		}
		if doc["entity_id"] != sel.Product.EntityID || doc["kind"] != kind || v["document_id"] != selection.DocumentID || v["entity_id"] != sel.Product.EntityID || v["kind"] != kind || v["content_hash"] != selection.ContentHash {
			return productVisualChanged("资料版本不是所选商品的固定资料")
		}
		var decision, action string
		if e = tx.QueryRow(ctx, `SELECT id::text,action FROM entity_detail_decisions WHERE project_id=$1 AND branch_id=$2 AND document_id=$3 AND version_id=$4 ORDER BY decision_number DESC LIMIT 1`, project, sel.BranchID, selection.DocumentID, selection.VersionID).Scan(&decision, &action); errors.Is(e, pgx.ErrNoRows) {
			return productVisualChanged("资料只保存了草稿，尚未明确确认")
		} else if e != nil {
			return e
		}
		if action != "confirmed" {
			return productVisualChanged("固定资料确认已撤回")
		}
		body, e := detailBody(v)
		if e != nil {
			return e
		}
		if e = domain.ValidateDetailBody("product", kind, body); e != nil {
			return e
		}
		if body.SourceNature == "unspecified" || strings.TrimSpace(body.SourceNote) == "" {
			return productVisualChanged("确认资料缺少来源性质与说明")
		}
		source, e := detailSource(ctx, tx, project, sel.BranchID, sel.Product.EntityID, body.SourceTakeID)
		if e != nil {
			return e
		}
		if domain.DetailContentHash(kind, body, source) != selection.ContentHash {
			return productVisualChanged("资料内容或原件与固定hash不一致")
		}
		var image *domain.ProductVisualImageV1
		if body.SourceTakeID != "" {
			proof, e := assetProof(domain.String(source, "assetId"))
			if e != nil {
				return e
			}
			if proof.Image == nil {
				return productVisualChanged("资料引用的实际图片不可核验")
			}
			image = proof.Image
		}
		for _, f := range domain.DetailFields("product", kind) {
			value := body.Fields[f.Key]
			out.Facts = append(out.Facts, domain.ProductVisualFactV1{Key: kind + "." + f.Key, DocumentID: selection.DocumentID, VersionID: selection.VersionID, ContentHash: selection.ContentHash, Field: f.Key, Knowledge: value.Knowledge, Value: value.Value, SourceNature: body.SourceNature, SourceNote: body.SourceNote, SourceTakeID: body.SourceTakeID, SourceImage: image, ConfirmationID: decision})
		}
		return nil
	}
	if e = detail(sel.Identity, "identity"); e != nil {
		return out, e
	}
	if sel.Variant != nil {
		if e = detail(*sel.Variant, "productVariant"); e != nil {
			return out, e
		}
	}
	if b := sel.Brief; b != nil {
		row, e := filmRow(ctx, tx, "briefs", b.DocumentID, project, sel.BranchID)
		if e != nil {
			return out, e
		}
		rev := int64(domain.Number(row, "revision"))
		if rev < b.Revision || (!recheck && rev != b.Revision) {
			return out, productVisualChanged("请先读取当前简报事实")
		}
		doc := briefDocument(row)
		if e = validateBrief(&doc); e != nil {
			return out, e
		}
		facts := map[string]domain.BriefFact{}
		for _, f := range doc.Facts {
			facts[f.ID] = f
		}
		for _, id := range b.FactIDs {
			f, ok := facts[id]
			if !ok || f.SubjectEntityID != sel.Product.EntityID || f.Status != "confirmed" || !domain.ValidProjectRecipeID(f.ConfirmedBy) {
				return out, productVisualChanged("简报事实尚未确认或不属于当前商品")
			}
			sourceHash, e := productVisualBriefSource(ctx, tx, project, sel.BranchID, f.Source)
			if e != nil {
				return out, e
			}
			for _, fixed := range out.Facts {
				if (f.Field == fixed.Field || f.Field == fixed.Key) && fixed.Knowledge == "known" && f.Value != fixed.Value {
					return out, productVisualChanged("简报事实与已固定商品资料相互矛盾，不能用提示词覆盖")
				}
			}
			out.BriefFacts = append(out.BriefFacts, domain.ProductVisualBriefFactV1{Fact: f, SourceHash: sourceHash})
		}
	}
	if b := sel.Brand; b != nil {
		row, e := filmRow(ctx, tx, "project_brand_kit_pins", b.PinID, project, sel.BranchID)
		if e != nil {
			return out, e
		}
		pin, e := brandPin(row)
		if e != nil {
			return out, e
		}
		if pin.KitID != b.KitID || row["kit_id"] != b.KitID || int64(domain.Number(row, "revision")) < b.PinRevision {
			return out, productVisualChanged("固定品牌引用身份不一致")
		}
		var selected *domain.BrandPinnedVersion
		for _, v := range pin.Versions {
			if v.RevisionID == b.RevisionID {
				if selected != nil {
					return out, productVisualChanged("固定品牌版本重复")
				}
				copy := v
				selected = &copy
			}
		}
		if selected == nil || selected.Hash != b.RevisionHash || domain.BrandHash(selected.Body) != b.RevisionHash {
			return out, productVisualChanged("原指定品牌版本缺失或被更改")
		}
		if e = domain.ValidateBrand(selected.Body); e != nil {
			return out, e
		}
		out.Brand = &domain.ProductVisualFrozenBrandV1{PinID: b.PinID, KitID: b.KitID, RevisionID: b.RevisionID, RevisionHash: b.RevisionHash, Body: selected.Body, Assets: []domain.BrandLocalAsset{}, VerifiedAssets: []domain.ProductVisualAssetProofV1{}, SourceAudit: pin.SourceAudit}
		wanted := brandAssets(selected.Body)
		if len(wanted) != len(selected.Assets) {
			return out, productVisualChanged("固定品牌素材映射不完整")
		}
		maps := map[string]domain.BrandLocalAsset{}
		for _, m := range selected.Assets {
			if _, ok := maps[m.SourceAssetID]; ok {
				return out, productVisualChanged("品牌素材映射重复")
			}
			maps[m.SourceAssetID] = m
		}
		for _, a := range wanted {
			m, ok := maps[a.AssetID]
			if !ok || m.SHA256 != a.SHA256 || a.ProjectID != selected.SourceProjectID {
				return out, productVisualChanged("品牌原件来源不一致")
			}
			proof, e := assetProof(m.AssetID)
			if e != nil {
				return out, e
			}
			if proof.Asset.SHA256 != a.SHA256 || proof.Asset.Bytes != a.Bytes || proof.Asset.MIMEType != a.MIME || proof.Asset.Width != a.Width || proof.Asset.Height != a.Height {
				return out, productVisualChanged("品牌真实资产不匹配")
			}
			out.Brand.Assets = append(out.Brand.Assets, m)
			out.Brand.VerifiedAssets = append(out.Brand.VerifiedAssets, proof)
		}
	}
	out.Digest = domain.ProductVisualSourceDigest(out)
	return out, domain.ValidateFrozenProductVisualSource(out)
}
func productVisualBriefSource(ctx context.Context, tx pgx.Tx, project, branch string, s domain.BriefSource) (string, error) {
	switch s.Kind {
	case "user":
		return domain.ProductVisualHash(s), nil
	case "entity":
		r, e := filmRow(ctx, tx, "creative_entities", s.EntityID, project, branch)
		if e != nil {
			return "", e
		}
		if int64(domain.Number(r, "revision")) != s.Revision || (s.Quote != "" && !strings.Contains(domain.String(r, "content"), s.Quote)) {
			return "", productVisualChanged("事实来源原文已变化")
		}
		return domain.ProductVisualHash(domain.Row{"source": s, "entityRevision": r["revision"], "content": r["content"]}), nil
	case "binding":
		r, e := filmRow(ctx, tx, "reference_bindings", s.BindingID, project, branch)
		if e != nil {
			return "", e
		}
		var spec domain.ReferenceSpec
		if e = strictValue(r["spec"], &spec); e != nil {
			return "", e
		}
		if spec.Status != "confirmed" || spec.Polarity != "include" || spec.Role != "text" || spec.DetailPin != nil || (spec.Range.Kind != "whole" && spec.Range.Kind != "text") {
			return "", domain.E("product_visual_source_unsupported", "首批事实绑定只支持已确认的文本原文范围；其他来源须先明确转为商品资料")
		}
		source, e := referenceSource(ctx, tx, project, branch, spec)
		if e != nil {
			return "", e
		}
		if int64(domain.Number(source, "entityRevision")) != spec.SourceRevision || (s.Quote != "" && !strings.Contains(domain.String(source, "content"), s.Quote)) {
			return "", productVisualChanged("绑定原文已变化")
		}
		return domain.ProductVisualHash(domain.Row{"spec": spec, "revision": r["revision"], "content": source["content"], "entityRevision": source["entityRevision"]}), nil
	}
	return "", domain.E("product_visual_invalid", "事实来源类型不受支持")
}
