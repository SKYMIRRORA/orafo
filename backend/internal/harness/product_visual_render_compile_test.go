package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/artboard"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestProductRenderSavedLayerAllowlistAndBrandPins(t *testing.T) {
	product, logoID, variant, copyID, productLayer, logoLayer := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	hash, fontHash := strings.Repeat("a", 64), strings.Repeat("b", 64)
	original := domain.ProductVisualImageV1{AssetID: product, SHA256: hash, Bytes: 100, MIMEType: "image/png", Width: 20, Height: 20, DisplayWidth: 20, DisplayHeight: 20, Orientation: 1}
	logoImage := original
	logoImage.AssetID = logoID
	brand := domain.BrandLogo{ID: variant, Original: domain.BrandAssetRef{AssetID: logoID, SHA256: hash, MIME: "image/png", Width: 20, Height: 20}, MinimumWidth: 20, ClearSpace: domain.BrandClearSpace{Top: 1000, Right: 1000, Bottom: 1000, Left: 1000}}
	source := domain.FrozenProductVisualSourceV1{Original: original, Brand: &domain.ProductVisualFrozenBrandV1{KitID: domain.ID(), RevisionID: domain.ID(), RevisionHash: hash, Body: domain.BrandDocument{Logos: []domain.BrandLogo{brand}, Fonts: []domain.BrandFont{{FontID: "noto-sans-sc-v1", SHA256: fontHash}}}, VerifiedAssets: []domain.ProductVisualAssetProofV1{{Asset: domain.ProductVisualAssetV1{AssetID: logoID, SHA256: hash}, Image: &logoImage}}}}
	plan := domain.ProductVisualPlanV1{Input: domain.ProductVisualInputV1{BrandUse: &domain.ProductVisualBrandUseV1{LogoVariantID: variant, FontID: "noto-sans-sc-v1"}, Copy: []domain.ProductVisualCopyV1{{ID: copyID, Text: "作者原文"}}, Placement: domain.ProductVisualPlacementV1{Mode: "intact-rectangle", Scale: "one-to-one"}}, Outputs: []domain.ProductVisualOutputPlanV1{{Size: "square", Width: 1080, Height: 1080}}}
	profile := artboard.Profile{Digest: hash, Fonts: []artboard.Font{{ID: "noto-sans-sc-v1", SHA256: fontHash}}}
	in := ProductVisualRenderAdmissionV1{PlanID: domain.ID(), Design: domain.ProductVisualEntityV1{EntityID: domain.ID(), Revision: 1}, OutputSize: "square", ProductLayerID: productLayer, ProfileDigest: hash}
	base := domain.Row{"width": 1080, "height": 1080, "background": "#fff", "elements": []any{domain.Row{"id": productLayer, "type": "image", "assetId": product, "x": 10, "y": 10, "width": 20, "height": 20, "opacity": 1, "rotation": 0}, domain.Row{"id": logoLayer, "type": "image", "assetId": logoID, "x": 300, "y": 300, "width": 40, "height": 40, "opacity": 1, "rotation": 0}, domain.Row{"id": copyID, "type": "text", "text": "作者原文", "fontFamily": "noto-sans-sc-v1", "fontSize": 30, "fontWeight": 400, "lineHeight": 1.4, "letterSpacing": 0, "color": "#fff", "x": 400, "y": 400, "width": 400, "height": 70, "opacity": 1, "rotation": 0}}}
	// The fixed Brand reference is required in every saved logo layer.
	base["elements"].([]any)[1].(domain.Row)["brandRef"] = domain.BrandLayerRef{KitID: source.Brand.KitID, RevisionID: source.Brand.RevisionID, RevisionHash: hash, VariantID: variant, SourceAssetID: logoID, AssetID: logoID, SHA256: hash}
	for _, kind := range []string{"valid", "foreign-image", "changed-copy", "external-url", "hidden-product", "duplicate-product", "missing-logo", "logo-too-small", "logo-clearspace", "missing-brand-ref", "wrong-brand-ref", "wrong-font-sha"} {
		t.Run(kind, func(t *testing.T) {
			var props domain.Row
			json.Unmarshal(marshal(base), &props)
			layers := props["elements"].([]any)
			product := layers[0].(map[string]any)
			logo := layers[1].(map[string]any)
			text := layers[2].(map[string]any)
			actualProfile := profile
			actualProfile.Fonts = append([]artboard.Font{}, profile.Fonts...)
			switch kind {
			case "foreign-image":
				product["assetId"] = domain.ID()
			case "changed-copy":
				text["text"] = "生成的新事实"
			case "external-url":
				product["url"] = "https://example.invalid/image.png"
			case "hidden-product":
				product["hidden"] = true
			case "duplicate-product":
				extra := domain.Row{}
				for k, v := range product {
					extra[k] = v
				}
				extra["id"] = domain.ID()
				props["elements"] = append(layers, extra)
			case "missing-logo":
				props["elements"] = []any{product, text}
			case "logo-too-small":
				logo["width"] = 10
				logo["height"] = 10
			case "logo-clearspace":
				logo["x"] = 0
			case "missing-brand-ref":
				delete(logo, "brandRef")
			case "wrong-brand-ref":
				logo["brandRef"] = domain.Row{"kitId": domain.ID()}
			case "wrong-font-sha":
				actualProfile.Fonts[0].SHA256 = strings.Repeat("c", 64)
			}
			saved := ProductionFrozen{ObjectID: in.Design.EntityID, ObjectRevision: 1, Type: "design", Properties: props}
			_, _, e := (&ProductVisualLocal{}).compileSavedDesign(context.Background(), in, source, plan, saved, actualProfile)
			if (e == nil) != (kind == "valid") {
				t.Fatal("fixed layer/source boundary", kind, e)
			}
		})
	}
}

func TestProductRenderWorkerOptInEmptyOrIncomplete(t *testing.T) {
	a := &Activities{}
	if e := a.ConfigureProductVisualRuntime(context.Background(), nil, nil, "", ""); e != nil || a.ProductVisualLocal != nil {
		t.Fatal("empty config changed old worker", e)
	}
	for _, settings := range [][2]string{{"relative/path", strings.Repeat("a", 64)}, {"/fixed/renderer", ""}, {"", strings.Repeat("a", 64)}} {
		if e := a.ConfigureProductVisualRuntime(context.Background(), nil, nil, settings[0], settings[1]); e == nil || a.ProductVisualLocal != nil {
			t.Fatal("partial config enabled renderer")
		}
	}
}
