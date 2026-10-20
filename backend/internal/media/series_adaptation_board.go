package media

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"

	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// The loader is server-owned and checks current authorization and original
// Asset identity. This function never follows image URLs in a saved document.
type SeriesImageLoaderV1 func(context.Context, domain.SeriesAssetPinV1) ([]byte, error)
type SeriesBoardCompilationV1 struct {
	SchemaVersion     int              `json:"schemaVersion"`
	SourcePlanDigest  string           `json:"sourcePlanDigest"`
	VariantPlanDigest string           `json:"variantPlanDigest"`
	ProtectionDigest  string           `json:"protectionDigest"`
	Request           artboard.Request `json:"request"`
	Digest            string           `json:"digest"`
}

func CompileSeriesBoardV1(ctx context.Context, plan domain.SeriesAdaptationInitialPlanV1, rules []domain.SeriesProtectionV1, draft domain.SeriesVariantDraftV1, renderID string, profile artboard.Profile, frame *domain.SeriesFrozenAssetV1, load SeriesImageLoaderV1) (SeriesBoardCompilationV1, error) {
	var out SeriesBoardCompilationV1
	bad := func(s string) (SeriesBoardCompilationV1, error) {
		return out, domain.E("series_render_input_invalid", s)
	}
	check, e := domain.CheckSeriesVariantPlanV1(plan, rules, draft)
	if e != nil {
		return out, e
	}
	if !check.ReadyForSample || draft.Board == nil || !domain.ValidProjectRecipeID(renderID) || profile.SchemaVersion != 1 || profile.RendererVersion != "orafo-artboard-canvas-v1" || !domain.ValidSHA256(profile.Digest) || !domain.ValidSHA256(profile.ModuleSHA256) {
		return bad("本版尚未完整确认或固定渲染器不可核验")
	}
	var spec domain.SeriesVariantSpecV1
	for _, v := range plan.Input.Variants {
		if v.Key == draft.VariantKey {
			spec = v
		}
	}
	if spec.Format != "png" {
		return bad("此固定画板执行器只输出 PNG；请明确选择 PNG，不能把它记作 JPEG 成品")
	}
	if e = domain.CheckSeriesBoardSafeAreaV1(*draft.Board, spec); e != nil {
		return out, e
	}
	allowed := map[string]domain.SeriesFrozenAssetV1{}
	for _, a := range plan.Master.Assets {
		if a.Proof.Image != nil {
			allowed[a.Pin.AssetID] = a
		}
	}
	if plan.Master.Design == nil {
		expected, e := domain.SeriesFrameAssetIdentityV1(plan, draft, spec)
		if e != nil {
			return out, e
		}
		if frame == nil || frame.Pin.AssetID != expected || frame.Pin.ProjectID != plan.Master.Scope.ProjectID || frame.Validate(plan.Master.Scope.ProjectID) != nil || frame.Proof.Image == nil || frame.Proof.Image.Width != spec.Width || frame.Proof.Image.Height != spec.Height {
			return bad("已固定的实际取帧原件不完整")
		}
		allowed[frame.Pin.AssetID] = *frame
	} else if frame != nil {
		return bad("原画板不能夹带无关取帧原件")
	}
	fonts := map[string]string{}
	planFonts, e := domain.SeriesPlanFontsV1(plan)
	if e != nil {
		return out, e
	}
	for _, f := range planFonts {
		fonts[f.FontID] = f.SHA256
	}
	profileFonts := map[string]string{}
	for _, f := range profile.Fonts {
		if profileFonts[f.ID] != "" || !domain.ValidSHA256(f.SHA256) {
			return bad("渲染器字体声明重复或无效")
		}
		profileFonts[f.ID] = f.SHA256
	}
	request := artboard.Request{SchemaVersion: 1, RenderID: renderID, ProfileDigest: profile.Digest, Board: artboard.Board{Width: draft.Board.Width, Height: draft.Board.Height, Background: draft.Board.Background, Elements: []artboard.Layer{}}, Images: []artboard.Image{}, Fonts: []artboard.FontSelection{}, ProtectedImages: []artboard.ProtectedImage{}}
	usedImages := map[string]bool{}
	usedFonts := map[string]bool{}
	var total int64
	for _, l := range draft.Board.Elements {
		if e = ctx.Err(); e != nil {
			return out, e
		}
		layer := artboard.Layer{ID: l.ID, Type: l.Type, X: l.X, Y: l.Y, Width: l.Width, Height: l.Height, Opacity: l.Opacity, Rotation: l.Rotation, Hidden: l.Hidden, AssetID: l.AssetID, Text: l.Text, FontID: l.FontFamily, Color: l.Color, FontSize: l.FontSize, FontWeight: l.FontWeight, LetterSpacing: l.LetterSpacing, LineHeight: l.LineHeight}
		if l.Type == "text" {
			if fonts[l.FontFamily] == "" || fonts[l.FontFamily] != profileFonts[l.FontFamily] {
				return bad("当前渲染器不是本片已固定的字体文件")
			}
			if !usedFonts[l.FontFamily] {
				request.Fonts = append(request.Fonts, artboard.FontSelection{FontID: l.FontFamily, SHA256: fonts[l.FontFamily]})
				usedFonts[l.FontFamily] = true
			}
		}
		if l.Type == "image" && !usedImages[l.AssetID] {
			a, ok := allowed[l.AssetID]
			if !ok || load == nil {
				return bad("原图像缺少固定证明或实际读取服务")
			}
			raw, e := load(ctx, a.Pin)
			if e != nil {
				return out, e
			}
			total += int64(len(raw))
			if len(request.Images) >= 16 || total > 100*1024*1024 || int64(len(raw)) != a.Pin.Size || domain.ScriptHash(string(raw)) != a.Pin.SHA256 {
				return bad("实际图像字节与已固定原件不同或超出范围")
			}
			config, format, e := image.DecodeConfig(bytes.NewReader(raw))
			if e != nil || config.Width != a.Proof.Image.Width || config.Height != a.Proof.Image.Height || "image/"+format != a.Pin.MIMEType {
				return bad("实际图像格式与像素尺寸不一致")
			}
			orientation, e := assets.ImageOrientation(bytes.NewReader(raw), format)
			if e != nil || orientation != a.Proof.Image.Orientation {
				return bad("原图像方向信息不同")
			}
			request.Images = append(request.Images, artboard.Image{AssetID: l.AssetID, SHA256: a.Pin.SHA256, MIMEType: a.Pin.MIMEType, Width: config.Width, Height: config.Height, Orientation: orientation, Bytes: raw})
			usedImages[l.AssetID] = true
		}
		request.Board.Elements = append(request.Board.Elements, layer)
	}
	// Add the renderer's independent actual-image protection when the fixed
	// layer has an intact, opaque, axis-aligned source rectangle. Other protected
	// layer forms still pass the exact appearance and no-occlusion graph checks.
	protected := map[string]bool{}
	for _, rule := range rules {
		if rule.Kind != "editable-layer" {
			continue
		}
		applies := false
		for _, key := range rule.VariantKeys {
			applies = applies || key == spec.Key
		}
		if !applies || protected[rule.Layer.LayerID] {
			continue
		}
		for _, l := range draft.Board.Elements {
			if l.ID != rule.Layer.LayerID || l.Type != "image" || l.Opacity != 1 || l.Rotation != 0 {
				continue
			}
			a := allowed[l.AssetID]
			w, h := a.Proof.Image.Width, a.Proof.Image.Height
			if a.Proof.Image.Orientation >= 5 {
				w, h = h, w
			}
			if math.Abs(l.Width*float64(h)-l.Height*float64(w)) > float64(max(w, h))*0.000001 {
				continue
			}
			request.ProtectedImages = append(request.ProtectedImages, artboard.ProtectedImage{LayerID: l.ID, AssetID: l.AssetID, SHA256: a.Pin.SHA256, Mode: "intact-rectangle", Scale: "contain"})
			protected[l.ID] = true
		}
	}
	out = SeriesBoardCompilationV1{SchemaVersion: 1, SourcePlanDigest: plan.Digest, VariantPlanDigest: check.PlanDigest, ProtectionDigest: check.ProtectionDigest, Request: request}
	b, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	out.Digest = domain.ScriptHash(string(b))
	return out, nil
}
func (s *PlanService) LoadSeriesImageV1(p data.Principal) SeriesImageLoaderV1 {
	return func(ctx context.Context, a domain.SeriesAssetPinV1) ([]byte, error) {
		if a.Size <= 0 || a.Size > 100*1024*1024 {
			return nil, domain.E("series_source_unavailable", "原图像大小超出完整处理范围")
		}
		file, e := s.Resolver(p)(ctx, domain.RenderSource{AssetID: a.AssetID, ProjectID: a.ProjectID, SHA256: a.SHA256, Size: a.Size, MIMEType: a.MIMEType})
		if e != nil {
			return nil, e
		}
		f, e := os.Open(file)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, a.Size+1))
		if e != nil {
			return nil, e
		}
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		if int64(len(b)) != a.Size || domain.ScriptHash(string(b)) != a.SHA256 {
			return nil, domain.E("series_source_unavailable", "原图像完整字节不同")
		}
		return b, nil
	}
}
