package domain

import (
	"reflect"
	"strings"
)

const ProductVisualMethodProfileV1 = "product-visual-v1"

// These identities describe actual registered files. A caller declaration alone
// is never proof: the method adapter resolves them from Run/Take/Asset records.
type ProductVisualCandidateV1 struct {
	ItemID      string `json:"itemId"`
	Generation  int    `json:"generation"`
	OperationID string `json:"operationId"`
	RunID       string `json:"runId"`
	TakeID      string `json:"takeId"`
	AssetID     string `json:"assetId"`
	SHA256      string `json:"sha256"`
	Bytes       int64  `json:"bytes"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

func (v ProductVisualCandidateV1) Validate() error {
	for _, id := range []string{v.ItemID, v.OperationID, v.RunID, v.TakeID, v.AssetID} {
		if !ValidProjectRecipeID(id) {
			return E("product_visual_candidate_invalid", "候选需绑定真实原槽、操作、Run与素材")
		}
	}
	if v.Generation < 1 || !ValidSHA256(v.SHA256) || v.Bytes < 1 || v.Bytes > 100<<20 || v.Width < 1 || v.Height < 1 || int64(v.Width)*int64(v.Height) > 32000000 {
		return E("product_visual_candidate_invalid", "候选文件身份或实际规格无效")
	}
	return nil
}

type ProductVisualOutputPinV1 struct {
	InvocationID        string                   `json:"invocationId"`
	Size                string                   `json:"size"`
	SourceDigest        string                   `json:"sourceDigest"`
	PlanDigest          string                   `json:"planDigest"`
	Background          ProductVisualCandidateV1 `json:"background"`
	Design              ProductVisualEntityV1    `json:"design"`
	RenderID            string                   `json:"renderId"`
	RenderInputDigest   string                   `json:"renderInputDigest"`
	RenderProfileDigest string                   `json:"renderProfileDigest"`
	PNG                 ProductVisualCandidateV1 `json:"png"`
}

func (v ProductVisualOutputPinV1) Validate(plan ProductVisualPlanV1) error {
	if !ValidProjectRecipeID(v.InvocationID) || !ValidProjectRecipeID(v.Design.EntityID) || v.Design.Revision < 1 || !ValidProjectRecipeID(v.RenderID) || !ValidSHA256(v.RenderInputDigest) || !ValidSHA256(v.RenderProfileDigest) || v.SourceDigest != plan.SourceDigest || v.PlanDigest != plan.Digest {
		return E("product_visual_output_changed", "实际成图不属于固定来源、计划或保存的画板")
	}
	if e := v.Background.Validate(); e != nil {
		return e
	}
	if e := v.PNG.Validate(); e != nil {
		return e
	}
	if v.Background.Width != 1024 || v.Background.Height != 1024 || v.Background.AssetID == v.PNG.AssetID {
		return E("product_visual_output_invalid", "背景与最终PNG必须是各自实际登记的图像")
	}
	for _, o := range plan.Outputs {
		if o.Size == v.Size {
			if o.Width != v.PNG.Width || o.Height != v.PNG.Height {
				return E("product_visual_output_invalid", "最终PNG真实尺寸与所选画幅不一致")
			}
			return nil
		}
	}
	return E("product_visual_output_invalid", "输出尺寸不在原计划中")
}

type ProductVisualRequiredCheckV1 struct {
	Key       string `json:"key"`
	Group     string `json:"group"`
	Label     string `json:"label"`
	Basis     string `json:"basis"`
	FactKey   string `json:"factKey,omitempty"`
	Knowledge string `json:"knowledge,omitempty"`
}
type ProductVisualHumanCheckV1 struct {
	Key        string `json:"key"`
	State      string `json:"state"`
	Visibility string `json:"visibility"`
	Reason     string `json:"reason"`
}
type ProductVisualReviewV1 struct {
	SchemaVersion    int                         `json:"schemaVersion"`
	ID               string                      `json:"id"`
	ReviewerID       string                      `json:"reviewerId"`
	Output           ProductVisualOutputPinV1    `json:"output"`
	Decision         string                      `json:"decision"`
	ComparedOriginal bool                        `json:"comparedOriginal"`
	Checks           []ProductVisualHumanCheckV1 `json:"checks"`
}

// Unknown source fields remain visible in FrozenSource. A comparison against
// original pixels is separate from claiming an undeclared product fact is true.
func ProductVisualRequiredChecksV1(source FrozenProductVisualSourceV1, plan ProductVisualPlanV1) []ProductVisualRequiredCheckV1 {
	out := []ProductVisualRequiredCheckV1{{Key: "product.original", Group: "product.original", Label: "指定原图完整保留", Basis: "actual-original-file-and-layer"}}
	labels := map[string]string{"shape": "形状与边界", "colour": "原图颜色", "surface": "原图表面", "logo": "原图中的标识"}
	for _, p := range plan.Input.Placement.Protection {
		if p == "packaging-text" {
			continue
		}
		out = append(out, ProductVisualRequiredCheckV1{Key: "product.features." + p, Group: "product.features", Label: labels[p], Basis: "compare-original-pixels"})
	}
	// Every declared known fact is either checked where visible or explicitly
	// recorded as not visually verifiable. Neither path authenticates its source.
	for _, f := range source.Facts {
		if f.Knowledge == "known" && f.Field != "packagingText" {
			out = append(out, ProductVisualRequiredCheckV1{Key: "product.fact." + f.Key, Group: "product.features", Label: f.Field, Basis: "confirmed-author-fact", FactKey: f.Key, Knowledge: f.Knowledge})
		}
	}
	packaging := ProductVisualRequiredCheckV1{Key: "product.packagingText", Group: "product.packagingText", Label: "包装上的原文字", Basis: "confirmed-packaging-fact", Knowledge: "unknown"}
	for _, f := range source.Facts {
		if f.Field == "packagingText" {
			packaging.FactKey = f.Key
			packaging.Knowledge = f.Knowledge
		}
	}
	out = append(out, packaging)
	if len(plan.Input.Copy) == 0 {
		out = append(out, ProductVisualRequiredCheckV1{Key: "copy.literal", Group: "copy.literal", Label: "未使用外置文案", Basis: "no-copy"})
	} else {
		for _, c := range plan.Input.Copy {
			out = append(out, ProductVisualRequiredCheckV1{Key: "copy.literal." + c.ID, Group: "copy.literal", Label: c.Text, Basis: "literal-author-copy"})
		}
	}
	brandBasis := "no-brand"
	if source.Brand != nil {
		brandBasis = "selected-fixed-brand"
	}
	out = append(out, ProductVisualRequiredCheckV1{Key: "brand.rules", Group: "brand.rules", Label: "所选品牌规则", Basis: brandBasis}, ProductVisualRequiredCheckV1{Key: "composition", Group: "composition", Label: "构图、可读性与无伪商品文字", Basis: "actual-rendered-png"})
	return out
}
func ValidateProductVisualReviewV1(source FrozenProductVisualSourceV1, plan ProductVisualPlanV1, current ProductVisualOutputPinV1, v ProductVisualReviewV1) error {
	if e := ValidateFrozenProductVisualSource(source); e != nil {
		return e
	}
	expected, e := CompileProductVisualPlanV1(source, plan.Input)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(expected, plan) {
		return E("product_visual_plan_changed", "原商品计划不可核验")
	}
	if e = current.Validate(plan); e != nil {
		return e
	}
	if v.SchemaVersion != 1 || !ValidProjectRecipeID(v.ID) || !ValidProjectRecipeID(v.ReviewerID) || v.Output != current || !v.ComparedOriginal || (v.Decision != "accepted" && v.Decision != "rejected") {
		return E("product_visual_review_invalid", "检查需明确原PNG、原图及作者决定")
	}
	required := ProductVisualRequiredChecksV1(source, plan)
	if len(v.Checks) != len(required) {
		return E("product_visual_review_incomplete", "每个所需检查项都需明确填写")
	}
	byKey := map[string]ProductVisualRequiredCheckV1{}
	for _, r := range required {
		byKey[r.Key] = r
	}
	seen := map[string]bool{}
	for _, c := range v.Checks {
		r, ok := byKey[c.Key]
		if !ok || seen[c.Key] || !productVisualText(c.Reason, 1, 1000) {
			return E("product_visual_review_incomplete", "检查项未知、重复或缺少具体说明")
		}
		seen[c.Key] = true
		if (c.State != "pass" && c.State != "fail" && c.State != "unknown" && c.State != "not_applicable") || (c.Visibility != "visible" && c.Visibility != "not_visible" && c.Visibility != "not_visual") {
			return E("product_visual_review_invalid", "人工状态或可见性无效")
		}
		na := false
		switch r.Basis {
		case "no-copy", "no-brand":
			na = true
			if c.Visibility != "not_visual" || c.State != "not_applicable" {
				return E("product_visual_review_invalid", "未选文案或品牌不能显示已核对通过")
			}
		case "confirmed-author-fact":
			na = c.Visibility == "not_visual" || c.Visibility == "not_visible"
			if na && c.State != "not_applicable" {
				return E("product_visual_review_invalid", "非视觉事实不得声称通过图像验证")
			}
		case "confirmed-packaging-fact":
			if r.Knowledge == "unknown" && c.State != "unknown" {
				return E("product_visual_unknown_inferred", "包装文字仍未明确，不能声称已核对或不适用")
			}
			na = r.Knowledge == "none" && c.Visibility == "not_visible"
			if r.Knowledge == "none" && !na {
				return E("product_visual_review_invalid", "明确无包装文字需作者核对原图确实没有")
			}
		}
		if c.State == "not_applicable" && (!na || len([]rune(strings.TrimSpace(c.Reason))) < 4) {
			return E("product_visual_review_invalid", "这项检查不能跳过或缺少具体不适用理由")
		}
		if c.State == "pass" && c.Visibility != "visible" {
			return E("product_visual_review_invalid", "通过图像检查需明确可见")
		}
		if v.Decision == "accepted" && c.State != "pass" && c.State != "not_applicable" {
			return E("product_visual_review_unresolved", "仍有失败或未知项，不能接受为已核对输出")
		}
	}
	return nil
}

func (v *ProductVisualCandidateV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualCandidateV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"itemId", "generation", "operationId", "runId", "takeId", "assetId", "sha256", "bytes", "width", "height"}); e != nil {
		return e
	}
	*v = ProductVisualCandidateV1(p)
	return nil
}
func (v *ProductVisualOutputPinV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualOutputPinV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"invocationId", "size", "sourceDigest", "planDigest", "background", "design", "renderId", "renderInputDigest", "renderProfileDigest", "png"}); e != nil {
		return e
	}
	*v = ProductVisualOutputPinV1(p)
	return nil
}
func (v *ProductVisualHumanCheckV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualHumanCheckV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"key", "state", "visibility", "reason"}); e != nil {
		return e
	}
	*v = ProductVisualHumanCheckV1(p)
	return nil
}
func (v *ProductVisualReviewV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualReviewV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"schemaVersion", "id", "reviewerId", "output", "decision", "comparedOriginal", "checks"}); e != nil {
		return e
	}
	*v = ProductVisualReviewV1(p)
	return nil
}
