package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

const ProductVisualCompilerV1 = "orafo-product-visual-plan-v1"

type ProductVisualEntityV1 struct {
	EntityID string `json:"entityId"`
	Revision int64  `json:"revision"`
}
type ProductVisualDetailV1 struct {
	DocumentID  string `json:"documentId"`
	VersionID   string `json:"versionId"`
	ContentHash string `json:"contentHash"`
}
type ProductVisualOriginalV1 struct {
	TakeID       string `json:"takeId"`
	TakeRevision int64  `json:"takeRevision"`
	AssetID      string `json:"assetId"`
	SHA256       string `json:"sha256"`
}
type ProductVisualBriefV1 struct {
	DocumentID string   `json:"documentId"`
	Revision   int64    `json:"revision"`
	FactIDs    []string `json:"factIds"`
}
type ProductVisualBrandV1 struct {
	PinID        string `json:"pinId"`
	PinRevision  int64  `json:"pinRevision"`
	KitID        string `json:"kitId"`
	RevisionID   string `json:"revisionId"`
	RevisionHash string `json:"revisionHash"`
}
type ProductVisualSourceSelectionV1 struct {
	SchemaVersion int                     `json:"schemaVersion"`
	BranchID      string                  `json:"branchId"`
	Product       ProductVisualEntityV1   `json:"product"`
	Identity      ProductVisualDetailV1   `json:"identity"`
	Variant       *ProductVisualDetailV1  `json:"variant,omitempty"`
	Original      ProductVisualOriginalV1 `json:"original"`
	Brief         *ProductVisualBriefV1   `json:"brief,omitempty"`
	Brand         *ProductVisualBrandV1   `json:"brand,omitempty"`
}
type ProductVisualScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type ProductVisualAssetV1 struct {
	AssetID  string `json:"assetId"`
	SHA256   string `json:"sha256"`
	Bytes    int64  `json:"bytes"`
	MIMEType string `json:"mimeType"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}
type ProductVisualAssetProofV1 struct {
	Asset ProductVisualAssetV1  `json:"asset"`
	Image *ProductVisualImageV1 `json:"image,omitempty"`
}
type ProductVisualImageV1 struct {
	AssetID         string `json:"assetId"`
	SHA256          string `json:"sha256"`
	Bytes           int64  `json:"bytes"`
	MIMEType        string `json:"mimeType"`
	Width           int    `json:"width"`
	Height          int    `json:"height"`
	Orientation     int    `json:"orientation"`
	DisplayWidth    int    `json:"displayWidth"`
	DisplayHeight   int    `json:"displayHeight"`
	HasTransparency bool   `json:"hasTransparency"`
}
type ProductVisualFactV1 struct {
	Key            string                `json:"key"`
	DocumentID     string                `json:"documentId"`
	VersionID      string                `json:"versionId"`
	ContentHash    string                `json:"contentHash"`
	Field          string                `json:"field"`
	Knowledge      string                `json:"knowledge"`
	Value          string                `json:"value"`
	SourceNature   string                `json:"sourceNature"`
	SourceNote     string                `json:"sourceNote"`
	SourceTakeID   string                `json:"sourceTakeId,omitempty"`
	SourceImage    *ProductVisualImageV1 `json:"sourceImage,omitempty"`
	ConfirmationID string                `json:"confirmationId"`
}
type ProductVisualBriefFactV1 struct {
	Fact       BriefFact `json:"fact"`
	SourceHash string    `json:"sourceHash"`
}
type ProductVisualFrozenBrandV1 struct {
	PinID          string                      `json:"pinId"`
	KitID          string                      `json:"kitId"`
	RevisionID     string                      `json:"revisionId"`
	RevisionHash   string                      `json:"revisionHash"`
	Body           BrandDocument               `json:"body"`
	Assets         []BrandLocalAsset           `json:"assets"`
	VerifiedAssets []ProductVisualAssetProofV1 `json:"verifiedAssets"`
	SourceAudit    bool                        `json:"sourceAudit"`
}
type FrozenProductVisualSourceV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Scope         ProductVisualScopeV1           `json:"scope"`
	Selection     ProductVisualSourceSelectionV1 `json:"selection"`
	ProductTitle  string                         `json:"productTitle"`
	Original      ProductVisualImageV1           `json:"original"`
	Facts         []ProductVisualFactV1          `json:"facts"`
	BriefFacts    []ProductVisualBriefFactV1     `json:"briefFacts"`
	Brand         *ProductVisualFrozenBrandV1    `json:"brand,omitempty"`
	Digest        string                         `json:"digest"`
}

func ProductVisualHash(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func ProductVisualSourceDigest(v FrozenProductVisualSourceV1) string {
	v.Digest = ""
	return ProductVisualHash(v)
}
func productVisualInvalid(s string) error { return E("product_visual_invalid", s) }
func ValidateProductVisualSelection(v ProductVisualSourceSelectionV1) error {
	if v.SchemaVersion != 1 || v.Product.Revision < 1 || v.Original.TakeRevision < 1 {
		return productVisualInvalid("商品来源版本无效")
	}
	for _, id := range []string{v.BranchID, v.Product.EntityID, v.Original.TakeID, v.Original.AssetID} {
		if !ValidProjectRecipeID(id) {
			return productVisualInvalid("商品来源必须使用规范UUID")
		}
	}
	if !ValidSHA256(v.Original.SHA256) {
		return productVisualInvalid("原件SHA256无效")
	}
	details := []ProductVisualDetailV1{v.Identity}
	if v.Variant != nil {
		details = append(details, *v.Variant)
	}
	seen := map[string]bool{}
	for _, d := range details {
		if !ValidProjectRecipeID(d.DocumentID) || !ValidProjectRecipeID(d.VersionID) || !ValidSHA256(d.ContentHash) || seen[d.DocumentID] || seen[d.VersionID] {
			return productVisualInvalid("固定资料身份无效或重复")
		}
		seen[d.DocumentID] = true
		seen[d.VersionID] = true
	}
	if b := v.Brief; b != nil {
		if !ValidProjectRecipeID(b.DocumentID) || b.Revision < 1 || len(b.FactIDs) < 1 || len(b.FactIDs) > 20 {
			return productVisualInvalid("简报事实选择无效")
		}
		seen = map[string]bool{}
		for _, id := range b.FactIDs {
			if !ValidProjectRecipeID(id) || seen[id] {
				return productVisualInvalid("简报事实身份无效或重复")
			}
			seen[id] = true
		}
	}
	if b := v.Brand; b != nil {
		for _, id := range []string{b.PinID, b.KitID, b.RevisionID} {
			if !ValidProjectRecipeID(id) {
				return productVisualInvalid("品牌来源身份无效")
			}
		}
		if b.PinRevision < 1 || !ValidSHA256(b.RevisionHash) {
			return productVisualInvalid("品牌版本无效")
		}
	}
	return nil
}
func ValidateProductVisualImage(v ProductVisualImageV1) error {
	if !ValidProjectRecipeID(v.AssetID) || !ValidSHA256(v.SHA256) || v.Bytes < 1 || v.Bytes > 100*1024*1024 || v.Width < 1 || v.Height < 1 || v.Width > 30000 || v.Height > 30000 || int64(v.Width)*int64(v.Height) > 32000000 || (v.MIMEType != "image/png" && v.MIMEType != "image/jpeg") || v.Orientation < 1 || v.Orientation > 8 {
		return productVisualInvalid("商品原件需为经过校验的PNG/JPEG")
	}
	w, h := v.Width, v.Height
	if v.Orientation >= 5 {
		w, h = h, w
	}
	if w != v.DisplayWidth || h != v.DisplayHeight || (v.MIMEType == "image/jpeg" && v.HasTransparency) {
		return productVisualInvalid("原件方向或透明度证明不一致")
	}
	return nil
}
func ValidateFrozenProductVisualSource(v FrozenProductVisualSourceV1) error {
	if v.SchemaVersion != 1 || v.Digest == "" || v.Digest != ProductVisualSourceDigest(v) {
		return productVisualInvalid("冻结来源摘要不一致")
	}
	if e := ValidateProductVisualSelection(v.Selection); e != nil {
		return e
	}
	for _, id := range []string{v.Scope.WorkspaceID, v.Scope.ProjectID, v.Scope.BranchID, v.Scope.ActorID} {
		if !ValidProjectRecipeID(id) {
			return productVisualInvalid("来源作用域无效")
		}
	}
	if v.Scope.BranchID != v.Selection.BranchID || v.Original.AssetID != v.Selection.Original.AssetID || v.Original.SHA256 != v.Selection.Original.SHA256 {
		return productVisualInvalid("来源与所选原件不一致")
	}
	if e := ValidateProductVisualImage(v.Original); e != nil {
		return e
	}
	expected := map[string]ProductVisualDetailV1{}
	for _, f := range DetailFields("product", "identity") {
		expected["identity."+f.Key] = v.Selection.Identity
	}
	if v.Selection.Variant != nil {
		for _, f := range DetailFields("product", "productVariant") {
			expected["productVariant."+f.Key] = *v.Selection.Variant
		}
	}
	if len(v.Facts) != len(expected) {
		return productVisualInvalid("商品事实列表不完整")
	}
	for _, f := range v.Facts {
		d, ok := expected[f.Key]
		if !ok || f.DocumentID != d.DocumentID || f.VersionID != d.VersionID || f.ContentHash != d.ContentHash || f.Field != strings.Split(f.Key, ".")[1] || !ValidProjectRecipeID(f.ConfirmationID) || strings.TrimSpace(f.SourceNote) == "" || (f.SourceNature != "recorded" && f.SourceNature != "creative") {
			return productVisualInvalid("商品事实来源不一致")
		}
		delete(expected, f.Key)
		if e := ValidateDetailValue(DetailValue{Value: f.Value, Knowledge: f.Knowledge}); e != nil {
			return e
		}
		if f.SourceImage != nil {
			if !ValidProjectRecipeID(f.SourceTakeID) {
				return productVisualInvalid("资料原件Take无效")
			}
			if e := ValidateProductVisualImage(*f.SourceImage); e != nil {
				return e
			}
		} else if f.SourceTakeID != "" {
			return productVisualInvalid("资料原件未验证")
		}
	}
	if (v.Selection.Brand == nil) != (v.Brand == nil) {
		return productVisualInvalid("品牌选择不一致")
	}
	if b := v.Brand; b != nil {
		s := v.Selection.Brand
		if b.PinID != s.PinID || b.KitID != s.KitID || b.RevisionID != s.RevisionID || b.RevisionHash != s.RevisionHash || BrandHash(b.Body) != b.RevisionHash {
			return productVisualInvalid("固定品牌摘要不一致")
		}
		if e := ValidateBrand(b.Body); e != nil {
			return e
		}
	}
	if v.Selection.Brief == nil && len(v.BriefFacts) != 0 {
		return productVisualInvalid("未声明简报事实")
	}
	if v.Selection.Brief != nil {
		if len(v.BriefFacts) != len(v.Selection.Brief.FactIDs) {
			return productVisualInvalid("简报事实不完整")
		}
		for i, f := range v.BriefFacts {
			if f.Fact.ID != v.Selection.Brief.FactIDs[i] || f.Fact.SubjectEntityID != v.Selection.Product.EntityID || f.Fact.Status != "confirmed" || !ValidSHA256(f.SourceHash) {
				return productVisualInvalid("简报事实固定关系无效")
			}
		}
	}
	return nil
}
