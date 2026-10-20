package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/artboard"
	"orafo/internal/domain"
	"regexp"
	"strings"
)

var productVisualHex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func productVisualColor(v any) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", productVisualLocalError("画板颜色缺少明确值")
	}
	if len(s) == 4 && s[0] == '#' {
		s = fmt.Sprintf("#%c%c%c%c%c%c", s[1], s[1], s[2], s[2], s[3], s[3])
	}
	if !productVisualHex.MatchString(s) {
		return "", productVisualLocalError("画板仅支持明确RGB颜色")
	}
	return strings.ToLower(s), nil
}
func (s *ProductVisualLocal) compileSavedDesign(ctx context.Context, in ProductVisualRenderAdmissionV1, source domain.FrozenProductVisualSourceV1, plan domain.ProductVisualPlanV1, saved ProductionFrozen, profile artboard.Profile) (artboard.Request, []productVisualRenderImage, error) {
	return s.compileSavedDesignWithBackground(ctx, in, source, plan, saved, profile, nil, "")
}

// The extra image is supplied only by the method's actual durable selected
// background resolver. Public callers cannot provide an arbitrary asset proof.
func (s *ProductVisualLocal) compileSavedDesignWithBackground(ctx context.Context, in ProductVisualRenderAdmissionV1, source domain.FrozenProductVisualSourceV1, plan domain.ProductVisualPlanV1, saved ProductionFrozen, profile artboard.Profile, backgroundImage *domain.ProductVisualImageV1, backgroundLayer string) (artboard.Request, []productVisualRenderImage, error) {
	var out artboard.Request
	images := []productVisualRenderImage{}
	bad := func() (artboard.Request, []productVisualRenderImage, error) {
		return out, images, productVisualLocalError("保存的图层与固定尺寸、原件、文案或品牌不一致")
	}
	if saved.Type != "design" || saved.ObjectID != in.Design.EntityID || saved.ObjectRevision != in.Design.Revision || profile.Digest != in.ProfileDigest {
		return bad()
	}
	var output *domain.ProductVisualOutputPlanV1
	for i := range plan.Outputs {
		if plan.Outputs[i].Size == in.OutputSize {
			output = &plan.Outputs[i]
		}
	}
	if output == nil || domain.Number(saved.Properties, "width") != float64(output.Width) || domain.Number(saved.Properties, "height") != float64(output.Height) {
		return bad()
	}
	background, e := productVisualColor(saved.Properties["background"])
	if e != nil {
		return out, images, e
	}
	var rawLayers []map[string]any
	if json.Unmarshal(marshal(saved.Properties["elements"]), &rawLayers) != nil || len(rawLayers) < 1 || len(rawLayers) > 64 {
		return bad()
	}
	out = artboard.Request{SchemaVersion: 1, RenderID: in.PlanID, ProfileDigest: profile.Digest, Board: artboard.Board{Width: output.Width, Height: output.Height, Background: background, Elements: []artboard.Layer{}}, Images: []artboard.Image{}, Fonts: []artboard.FontSelection{}, ProtectedImages: []artboard.ProtectedImage{}}
	allowed := map[string]domain.ProductVisualImageV1{source.Original.AssetID: source.Original}
	if backgroundImage != nil {
		if backgroundImage.AssetID == source.Original.AssetID || !domain.ValidID(backgroundLayer) {
			return bad()
		}
		allowed[backgroundImage.AssetID] = *backgroundImage
	}
	var fixedLogo *domain.BrandLogo
	var logoAsset domain.BrandAssetRef
	var logoAssetID string
	// Only the explicitly selected fixed logo can accompany the original product.
	if source.Brand != nil && plan.Input.BrandUse != nil && plan.Input.BrandUse.LogoVariantID != "" {
		var contentHash string
		for _, logo := range source.Brand.Body.Logos {
			if logo.ID == plan.Input.BrandUse.LogoVariantID {
				composition, err := domain.BrandComposition(logo)
				if err != nil {
					return bad()
				}
				contentHash = composition.SHA256
				v := logo
				fixedLogo, logoAsset = &v, composition
			}
		}
		for _, proof := range source.Brand.VerifiedAssets {
			if proof.Asset.SHA256 == contentHash && proof.Image != nil {
				allowed[proof.Asset.AssetID] = *proof.Image
				logoAssetID = proof.Asset.AssetID
			}
		}
		if fixedLogo == nil || logoAssetID == "" || logoAssetID == source.Original.AssetID {
			return bad()
		}
	}
	copyIDs := map[string]string{}
	for _, copy := range plan.Input.Copy {
		copyIDs[copy.ID] = copy.Text
	}
	usedCopy := map[string]bool{}
	usedImage := map[string]bool{}
	usedFont := map[string]bool{}
	foundProduct := false
	for index, raw := range rawLayers {
		var layer struct {
			ID                                     string `json:"id"`
			Type                                   string `json:"type"`
			X, Y, Width, Height, Opacity, Rotation float64
			Hidden                                 bool           `json:"hidden"`
			AssetID                                string         `json:"assetId"`
			URL                                    string         `json:"url"`
			Text                                   string         `json:"text"`
			FontSize                               float64        `json:"fontSize"`
			FontFamily                             string         `json:"fontFamily"`
			FontWeight                             int            `json:"fontWeight"`
			LetterSpacing                          float64        `json:"letterSpacing"`
			LineHeight                             float64        `json:"lineHeight"`
			Color                                  string         `json:"color"`
			BrandRef                               map[string]any `json:"brandRef"`
		}
		if json.Unmarshal(marshal(raw), &layer) != nil || !domain.ValidID(layer.ID) {
			return bad()
		}
		// Existing design may retain URL cache fields; only its exact local asset route is tolerated.
		if layer.URL != "" && layer.URL != "/api/v1/assets/"+layer.AssetID+"/file" {
			return bad()
		}
		known := map[string]bool{}
		for _, k := range []string{"id", "type", "x", "y", "width", "height", "opacity", "rotation", "hidden", "assetId", "url", "text", "fontSize", "fontFamily", "fontWeight", "letterSpacing", "lineHeight", "color", "brandRef"} {
			known[k] = true
		}
		for k := range raw {
			if !known[k] {
				return bad()
			}
		}
		if backgroundImage != nil {
			if index == 0 {
				if layer.ID != backgroundLayer || layer.Type != "image" || layer.AssetID != backgroundImage.AssetID || layer.Opacity != 1 || layer.Rotation != 0 || layer.X > 0 || layer.Y > 0 || layer.X+layer.Width < float64(output.Width) || layer.Y+layer.Height < float64(output.Height) {
					return bad()
				}
			}
			if layer.AssetID == backgroundImage.AssetID && (index != 0 || layer.ID != backgroundLayer) {
				return bad()
			}
		}
		element := artboard.Layer{ID: layer.ID, Type: layer.Type, X: layer.X, Y: layer.Y, Width: layer.Width, Height: layer.Height, Opacity: layer.Opacity, Rotation: layer.Rotation, Hidden: layer.Hidden, AssetID: layer.AssetID, Text: layer.Text, FontSize: layer.FontSize, FontWeight: layer.FontWeight, LetterSpacing: layer.LetterSpacing, LineHeight: layer.LineHeight}
		switch layer.Type {
		case "image":
			actual, ok := allowed[layer.AssetID]
			if !ok || usedImage[actual.AssetID] || layer.Hidden {
				return bad()
			}
			if layer.AssetID == logoAssetID {
				if len(layer.BrandRef) == 0 {
					return bad()
				}
				if e := domain.BrandGeometry(*fixedLogo, logoAsset, domain.Row(raw), saved.Properties); e != nil {
					return out, images, e
				}
				if len(layer.BrandRef) != 0 {
					var ref domain.BrandLayerRef
					if json.Unmarshal(marshal(layer.BrandRef), &ref) != nil || ref.KitID != source.Brand.KitID || ref.RevisionID != source.Brand.RevisionID || ref.RevisionHash != source.Brand.RevisionHash || ref.VariantID != fixedLogo.ID || ref.SourceAssetID != logoAsset.AssetID || ref.AssetID != layer.AssetID || ref.SHA256 != logoAsset.SHA256 {
						return bad()
					}
				}
			} else if len(layer.BrandRef) != 0 {
				return bad()
			}
			if !usedImage[actual.AssetID] {
				images = append(images, productVisualRenderImage{actual})
				usedImage[actual.AssetID] = true
			}
			if layer.ID == in.ProductLayerID {
				if actual.AssetID != source.Original.AssetID || foundProduct {
					return bad()
				}
				foundProduct = true
				out.ProtectedImages = append(out.ProtectedImages, artboard.ProtectedImage{LayerID: layer.ID, AssetID: actual.AssetID, SHA256: actual.SHA256, Mode: plan.Input.Placement.Mode, Scale: plan.Input.Placement.Scale, SourceBoundaryConfirmed: plan.Input.Placement.SourceBoundaryConfirmed})
			}
		case "text":
			if len(layer.BrandRef) != 0 {
				return bad()
			}
			if text, ok := copyIDs[layer.ID]; !ok || text != layer.Text || usedCopy[layer.ID] || layer.Hidden {
				return bad()
			}
			usedCopy[layer.ID] = true
			fontID := layer.FontFamily
			if plan.Input.BrandUse != nil && plan.Input.BrandUse.FontID != "" && fontID != plan.Input.BrandUse.FontID {
				return bad()
			}
			found := false
			for _, font := range profile.Fonts {
				if font.ID == fontID {
					if plan.Input.BrandUse != nil && plan.Input.BrandUse.FontID != "" {
						matching := false
						for _, declared := range source.Brand.Body.Fonts {
							matching = matching || (declared.FontID == font.ID && declared.SHA256 == font.SHA256)
						}
						if !matching {
							return bad()
						}
					}
					element.FontID = fontID
					found = true
					if !usedFont[fontID] {
						out.Fonts = append(out.Fonts, artboard.FontSelection{FontID: font.ID, SHA256: font.SHA256})
						usedFont[fontID] = true
					}
				}
			}
			if !found {
				return bad()
			}
			element.Color, e = productVisualColor(layer.Color)
			if e != nil {
				return out, images, e
			}
		case "rect":
			if len(layer.BrandRef) != 0 {
				return bad()
			}
			element.Color, e = productVisualColor(layer.Color)
			if e != nil {
				return out, images, e
			}
		default:
			return bad()
		}
		out.Board.Elements = append(out.Board.Elements, element)
	}
	if !foundProduct || len(usedCopy) != len(copyIDs) || (fixedLogo != nil && !usedImage[logoAssetID]) || (backgroundImage != nil && !usedImage[backgroundImage.AssetID]) {
		return bad()
	}
	return out, images, ctx.Err()
}
