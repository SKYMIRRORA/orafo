package domain

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

type ProductVisualDirectionV1 struct {
	ID                 string `json:"id"`
	Title              string `json:"title"`
	Background         string `json:"background"`
	BackgroundLighting string `json:"backgroundLighting"`
}
type ProductVisualPlacementV1 struct {
	Mode                    string   `json:"mode"`
	SourceBoundaryConfirmed bool     `json:"sourceBoundaryConfirmed"`
	Scale                   string   `json:"scale"`
	Protection              []string `json:"protection"`
}
type ProductVisualCopyV1 struct {
	ID       string   `json:"id"`
	Text     string   `json:"text"`
	Nature   string   `json:"nature"`
	FactKeys []string `json:"factKeys"`
}
type ProductVisualBrandUseV1 struct {
	LogoVariantID string   `json:"logoVariantId,omitempty"`
	FontID        string   `json:"fontId,omitempty"`
	ColorIDs      []string `json:"colorIds"`
}
type ProductVisualBudgetV1 struct {
	MaxRedoImages      int `json:"maxRedoImages"`
	MaxDurationSeconds int `json:"maxDurationSeconds"`
}
type ProductVisualInputV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Source        ProductVisualSourceSelectionV1 `json:"source"`
	Purpose       string                         `json:"purpose"`
	Directions    []ProductVisualDirectionV1     `json:"directions"`
	Outputs       []string                       `json:"outputs"`
	Placement     ProductVisualPlacementV1       `json:"placement"`
	Copy          []ProductVisualCopyV1          `json:"copy"`
	BrandUse      *ProductVisualBrandUseV1       `json:"brandUse,omitempty"`
	Budget        ProductVisualBudgetV1          `json:"budget"`
}
type ProductVisualCostV1 struct {
	InitialImages              int `json:"initialImages"`
	RedoImages                 int `json:"redoImages"`
	MaxExternalImageOperations int `json:"maxExternalImageOperations"`
	MaxSteps                   int `json:"maxSteps"`
	MaxImages                  int `json:"maxImages"`
	MaxOutputTokens            int `json:"maxOutputTokens"`
	MaxAudio                   int `json:"maxAudio"`
	MaxVideos                  int `json:"maxVideos"`
	MaxDurationSeconds         int `json:"maxDurationSeconds"`
	FinalPNGCount              int `json:"finalPngCount"`
	FinalSourceZIPCount        int `json:"finalSourceZipCount"`
}
type ProductVisualPlannedDirectionV1 struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
	Size   string `json:"size"`
	Count  int    `json:"count"`
}
type ProductVisualRectV1 struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}
type ProductVisualOutputPlanV1 struct {
	Size               string              `json:"size"`
	Width              int                 `json:"width"`
	Height             int                 `json:"height"`
	ProductRect        ProductVisualRectV1 `json:"productRect"`
	CopyRect           ProductVisualRectV1 `json:"copyRect"`
	PlacementProof     string              `json:"placementProof"`
	PixelExactVerified bool                `json:"pixelExactVerified"`
	BackgroundFit      string              `json:"backgroundFit"`
}
type ProductVisualPlanV1 struct {
	Kind            string                            `json:"kind"`
	SchemaVersion   int                               `json:"schemaVersion"`
	CompilerVersion string                            `json:"compilerVersion"`
	SourceDigest    string                            `json:"sourceDigest"`
	Input           ProductVisualInputV1              `json:"input"`
	InputDigest     string                            `json:"inputDigest"`
	Directions      []ProductVisualPlannedDirectionV1 `json:"directions"`
	Outputs         []ProductVisualOutputPlanV1       `json:"outputs"`
	Cost            ProductVisualCostV1               `json:"cost"`
	ExecutionReady  bool                              `json:"executionReady"`
	Diagnostics     []string                          `json:"diagnostics"`
	Digest          string                            `json:"digest"`
}

func productVisualText(v string, min, max int) bool {
	n := utf8.RuneCountInString(v)
	return utf8.ValidString(v) && n >= min && n <= max && !strings.ContainsRune(v, 0) && (min == 0 || strings.TrimSpace(v) != "")
}
func ValidateProductVisualInput(v ProductVisualInputV1) error {
	if v.SchemaVersion != 1 || !productVisualText(v.Purpose, 1, 400) {
		return productVisualInvalid("请明确本次用途，最多400字符")
	}
	if e := ValidateProductVisualSelection(v.Source); e != nil {
		return e
	}
	if len(v.Directions) < 1 || len(v.Directions) > 4 || len(v.Outputs) < 1 || len(v.Outputs) > 3 || v.Copy == nil || len(v.Copy) > 3 {
		return productVisualInvalid("需要1至4方向、1至3尺寸和至多3条外置文案")
	}
	seen := map[string]bool{}
	for _, d := range v.Directions {
		if !ValidProjectRecipeID(d.ID) || seen[d.ID] || !productVisualText(d.Title, 1, 80) || !productVisualText(d.Background, 1, 800) || !productVisualText(d.BackgroundLighting, 1, 200) {
			return productVisualInvalid("背景方向身份或描述无效")
		}
		seen[d.ID] = true
	}
	seen = map[string]bool{}
	for _, o := range v.Outputs {
		if seen[o] || (o != "square" && o != "portrait" && o != "landscape") {
			return productVisualInvalid("输出尺寸无效或重复")
		}
		seen[o] = true
	}
	p := v.Placement
	if (p.Mode != "intact-rectangle" && p.Mode != "verified-alpha") || (p.Scale != "contain" && p.Scale != "one-to-one") || len(p.Protection) < 1 || len(p.Protection) > 5 {
		return productVisualInvalid("原图保护方式无效")
	}
	seen = map[string]bool{}
	for _, k := range p.Protection {
		if seen[k] || (k != "shape" && k != "colour" && k != "surface" && k != "packaging-text" && k != "logo") {
			return productVisualInvalid("保护项无效或重复")
		}
		seen[k] = true
	}
	seen = map[string]bool{}
	for _, c := range v.Copy {
		if !ValidProjectRecipeID(c.ID) || seen[c.ID] || !productVisualText(c.Text, 1, 120) || (c.Nature != "fact" && c.Nature != "marketing") || c.FactKeys == nil || len(c.FactKeys) > 20 || (c.Nature == "fact" && len(c.FactKeys) == 0) {
			return productVisualInvalid("外置文案须明确性质、来源和真实文字")
		}
		seen[c.ID] = true
		keys := map[string]bool{}
		for _, k := range c.FactKeys {
			if keys[k] || k == "" {
				return productVisualInvalid("文案来源重复或为空")
			}
			keys[k] = true
		}
	}
	if v.Budget.MaxRedoImages < 0 || v.Budget.MaxRedoImages > 4 || v.Budget.MaxDurationSeconds < 1 || v.Budget.MaxDurationSeconds > 86400 {
		return productVisualInvalid("预算需明确0至4次重做和1至86400秒时限")
	}
	if v.BrandUse != nil {
		if v.Source.Brand == nil || v.BrandUse.ColorIDs == nil || len(v.BrandUse.ColorIDs) > 12 {
			return productVisualInvalid("品牌使用必须绑定已声明版本")
		}
		seen = map[string]bool{}
		for _, id := range v.BrandUse.ColorIDs {
			if seen[id] || id == "" {
				return productVisualInvalid("品牌颜色选择重复或为空")
			}
			seen[id] = true
		}
	}
	return nil
}
func CompileProductVisualPlanV1(source FrozenProductVisualSourceV1, v ProductVisualInputV1) (ProductVisualPlanV1, error) {
	var out ProductVisualPlanV1
	if e := ValidateFrozenProductVisualSource(source); e != nil {
		return out, e
	}
	if e := ValidateProductVisualInput(v); e != nil {
		return out, e
	}
	if ProductVisualHash(source.Selection) != ProductVisualHash(v.Source) {
		return out, productVisualInvalid("输入与冻结来源不一致")
	}
	if v.Placement.Mode == "verified-alpha" && (!source.Original.HasTransparency || !v.Placement.SourceBoundaryConfirmed) {
		return out, productVisualInvalid("透明合成需真实透明像素及作者明确确认边界；不代表抠图质量通过")
	}
	known := map[string]bool{}
	for _, f := range source.Facts {
		if f.Knowledge == "known" {
			known[f.Key] = true
		}
	}
	for _, f := range source.BriefFacts {
		known["brief."+f.Fact.ID] = true
	}
	for _, c := range v.Copy {
		for _, k := range c.FactKeys {
			if !known[k] {
				return out, productVisualInvalid("文案不能引用未知、明确无或未固定的事实")
			}
		}
	}
	brandPrompt := ""
	if b := v.BrandUse; b != nil {
		doc := source.Brand.Body
		if b.LogoVariantID != "" {
			found := false
			for _, l := range doc.Logos {
				if l.ID == b.LogoVariantID {
					found = true
					if _, e := BrandComposition(l); e != nil {
						return out, e
					}
				}
			}
			if !found {
				return out, productVisualInvalid("品牌Logo不在固定版本")
			}
		}
		if b.FontID != "" {
			found := false
			for _, f := range doc.Fonts {
				found = found || (f.FontID == b.FontID && ValidSHA256(f.SHA256))
			}
			if !found {
				return out, productVisualInvalid("所选品牌字体没有固定文件身份")
			}
		}
		for _, id := range b.ColorIDs {
			found := false
			for _, c := range doc.Colors {
				if c.ID == id {
					found = true
					brandPrompt += "\n背景参考色：" + c.Hex
				}
			}
			if !found {
				return out, productVisualInvalid("颜色不在固定品牌版本")
			}
		}
	}
	n := len(v.Directions) + v.Budget.MaxRedoImages
	out = ProductVisualPlanV1{Kind: "product-visual-plan", SchemaVersion: 1, CompilerVersion: ProductVisualCompilerV1, SourceDigest: source.Digest, Input: v, InputDigest: ProductVisualHash(v), Directions: []ProductVisualPlannedDirectionV1{}, Outputs: []ProductVisualOutputPlanV1{}, Cost: ProductVisualCostV1{InitialImages: len(v.Directions), RedoImages: v.Budget.MaxRedoImages, MaxExternalImageOperations: n, MaxSteps: n, MaxImages: n, MaxOutputTokens: n * 1000, MaxDurationSeconds: v.Budget.MaxDurationSeconds, FinalPNGCount: len(v.Outputs), FinalSourceZIPCount: 1}, ExecutionReady: false, Diagnostics: []string{"SOURCE_PLAN_ONLY: 尚未准入制作任务、检查provider能力或登记成品", "HUMAN_REVIEW_REQUIRED: 资料确认不等于成品逐项检查", "RENDER_REQUIRED: 预览计划不是最终PNG像素证明"}}
	for _, d := range v.Directions {
		prompt := "只制作一张不含商品主体的背景候选。不要绘制商品、人物、Logo、文字或水印；不修改或重新打光商品原图。为独立商品图层保留中央构图空间。\n背景：" + d.Background + "\n背景光线：" + d.BackgroundLighting + brandPrompt
		out.Directions = append(out.Directions, ProductVisualPlannedDirectionV1{ID: d.ID, Title: d.Title, Prompt: prompt, Size: "1024x1024", Count: 1})
	}
	for _, size := range v.Outputs {
		w, h := 1080, 1080
		if size == "portrait" {
			h = 1350
		}
		if size == "landscape" {
			w = 1920
		}
		margin := math.Round(math.Min(float64(w), float64(h)) * .055)
		gap := math.Round(float64(h) * .025)
		copyH := 0.
		if len(v.Copy) > 0 {
			copyH = math.Round(float64(h) * .25)
		}
		spaceW, spaceH := float64(w)-margin*2, float64(h)-margin*2-copyH
		if copyH > 0 {
			spaceH -= gap
		}
		scale := math.Min(spaceW/float64(source.Original.DisplayWidth), spaceH/float64(source.Original.DisplayHeight))
		proof := "deterministic-scaled-original-layer"
		if v.Placement.Scale == "one-to-one" {
			if float64(source.Original.DisplayWidth) > spaceW || float64(source.Original.DisplayHeight) > spaceH {
				return ProductVisualPlanV1{}, productVisualInvalid(fmt.Sprintf("原图1:1无法放入%s画板；不会暗中缩小", size))
			}
			scale = 1
			proof = "one-to-one-pixel-check-pending"
		}
		iw, ih := float64(source.Original.DisplayWidth)*scale, float64(source.Original.DisplayHeight)*scale
		x, y := margin+(spaceW-iw)/2, margin+(spaceH-ih)/2
		if scale == 1 {
			x, y = math.Floor(x), math.Floor(y)
		}
		out.Outputs = append(out.Outputs, ProductVisualOutputPlanV1{Size: size, Width: w, Height: h, ProductRect: ProductVisualRectV1{x, y, iw, ih}, CopyRect: ProductVisualRectV1{margin, float64(h) - margin - copyH, float64(w) - margin*2, copyH}, PlacementProof: proof, PixelExactVerified: false, BackgroundFit: "cover-center"})
	}
	out.Digest = ProductVisualHash(out)
	return out, nil
}
