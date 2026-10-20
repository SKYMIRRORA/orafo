package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func productVisualDomainFixture() (FrozenProductVisualSourceV1, ProductVisualInputV1) {
	s := ProductVisualSourceSelectionV1{SchemaVersion: 1, BranchID: ID(), Product: ProductVisualEntityV1{ID(), 1}, Identity: ProductVisualDetailV1{ID(), ID(), strings.Repeat("a", 64)}, Original: ProductVisualOriginalV1{ID(), 1, ID(), strings.Repeat("b", 64)}}
	f := FrozenProductVisualSourceV1{SchemaVersion: 1, Scope: ProductVisualScopeV1{ID(), ID(), s.BranchID, ID()}, Selection: s, ProductTitle: "商品原名不可作为背景模型内容", Original: ProductVisualImageV1{AssetID: s.Original.AssetID, SHA256: s.Original.SHA256, Bytes: 100, MIMEType: "image/png", Width: 32, Height: 32, DisplayWidth: 32, DisplayHeight: 32, Orientation: 1}, Facts: []ProductVisualFactV1{}, BriefFacts: []ProductVisualBriefFactV1{}}
	for _, field := range DetailFields("product", "identity") {
		f.Facts = append(f.Facts, ProductVisualFactV1{Key: "identity." + field.Key, DocumentID: s.Identity.DocumentID, VersionID: s.Identity.VersionID, ContentHash: s.Identity.ContentHash, Field: field.Key, Knowledge: "unknown", SourceNature: "recorded", SourceNote: "作者来源说明不是认证", ConfirmationID: ID()})
	}
	f.Digest = ProductVisualSourceDigest(f)
	v := ProductVisualInputV1{SchemaVersion: 1, Source: s, Purpose: "商品主图", Directions: []ProductVisualDirectionV1{}, Outputs: []string{"square", "portrait", "landscape"}, Placement: ProductVisualPlacementV1{Mode: "intact-rectangle", Scale: "contain", Protection: []string{"shape", "packaging-text"}}, Copy: []ProductVisualCopyV1{}, Budget: ProductVisualBudgetV1{2, 900}}
	for i := 0; i < 4; i++ {
		v.Directions = append(v.Directions, ProductVisualDirectionV1{ID(), "明确背景方向", "空白浅色墙与桌面", "柔和侧面背景光"})
	}
	return f, v
}
func TestProductVisualPlanExactCostAndNoFalseCompletion(t *testing.T) {
	f, v := productVisualDomainFixture()
	p, e := CompileProductVisualPlanV1(f, v)
	if e != nil {
		t.Fatal(e)
	}
	if p.Cost.MaxImages != 6 || p.Cost.MaxSteps != 6 || p.Cost.MaxExternalImageOperations != 6 || p.Cost.MaxOutputTokens != 6000 || p.Cost.FinalPNGCount != 3 || p.Cost.MaxDurationSeconds != 900 || p.ExecutionReady {
		t.Fatal(p.Cost)
	}
	if len(p.Directions) != 4 || len(p.Outputs) != 3 {
		t.Fatal("incomplete output")
	}
	for _, d := range p.Directions {
		if d.Size != "1024x1024" || d.Count != 1 || strings.Contains(d.Prompt, f.ProductTitle) || strings.Contains(d.Prompt, v.Purpose) {
			t.Fatal("background got unintended source")
		}
	}
	for _, o := range p.Outputs {
		if o.PixelExactVerified {
			t.Fatal("plan claimed pixels without PNG")
		}
	}
	again, e := CompileProductVisualPlanV1(f, v)
	if e != nil || again.Digest != p.Digest {
		t.Fatal("nondeterministic")
	}
}
func TestProductVisualPlanProtectionAndLiteralFactGuards(t *testing.T) {
	for _, name := range []string{"alpha-unconfirmed", "opaque-pretends-alpha", "one-to-one-too-large", "unknown-copy-fact", "redo-budget", "empty-deadline", "duplicate-direction", "source-corrupt", "missing-fact"} {
		t.Run(name, func(t *testing.T) {
			f, v := productVisualDomainFixture()
			switch name {
			case "alpha-unconfirmed":
				f.Original.HasTransparency = true
				v.Placement.Mode = "verified-alpha"
			case "opaque-pretends-alpha":
				v.Placement.Mode = "verified-alpha"
				v.Placement.SourceBoundaryConfirmed = true
			case "one-to-one-too-large":
				f.Original.Width = 1600
				f.Original.DisplayWidth = 1600
				v.Placement.Scale = "one-to-one"
			case "unknown-copy-fact":
				v.Copy = []ProductVisualCopyV1{{ID(), "未经来源证明的卖点", "fact", []string{"identity.capacity"}}}
			case "redo-budget":
				v.Budget.MaxRedoImages = 5
			case "empty-deadline":
				v.Budget.MaxDurationSeconds = 0
			case "duplicate-direction":
				v.Directions[1].ID = v.Directions[0].ID
			case "source-corrupt":
				f.Selection.Original.SHA256 = strings.Repeat("c", 64)
			case "missing-fact":
				f.Facts = f.Facts[:4]
			}
			f.Digest = ProductVisualSourceDigest(f)
			if _, e := CompileProductVisualPlanV1(f, v); e == nil {
				t.Fatal("negative accepted")
			}
		})
	}
	f, v := productVisualDomainFixture()
	f.Original.HasTransparency = true
	f.Digest = ProductVisualSourceDigest(f)
	v.Placement.Mode = "verified-alpha"
	v.Placement.SourceBoundaryConfirmed = true
	v.Placement.Scale = "one-to-one"
	p, e := CompileProductVisualPlanV1(f, v)
	if e != nil || p.Outputs[0].PixelExactVerified {
		t.Fatal("alpha manual confirmation should allow composition, never assert pixel equality", e)
	}
}
func TestProductVisualStrictJSONRejectsNestedUnknownDuplicateNullAndMissing(t *testing.T) {
	_, v := productVisualDomainFixture()
	raw, _ := json.Marshal(v)
	var decoded ProductVisualInputV1
	if e := json.Unmarshal(raw, &decoded); e != nil {
		t.Fatal(e)
	}
	base := string(raw)
	for _, bad := range []string{strings.Replace(base, `"schemaVersion":1`, `"schemaVersion":1,"schemaVersion":1`, 1), strings.Replace(base, `"source":{`, `"source":{"surprise":true,`, 1), strings.Replace(base, `"maxRedoImages":2`, `"maxRedoImages":null`, 1), strings.Replace(base, `"sourceBoundaryConfirmed":false,`, "", 1), strings.Replace(base, `"copy":[]`, `"copy":null`, 1), strings.Replace(base, `"mode":"intact-rectangle"`, `"mode":"intact-rectangle","overrides":{}`, 1)} {
		if e := json.Unmarshal([]byte(bad), &decoded); e == nil {
			t.Fatal("bad JSON accepted")
		}
	}
}
