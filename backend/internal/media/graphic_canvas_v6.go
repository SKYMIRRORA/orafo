package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/google/uuid"
	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/domain"
)

func graphicRendererV6(ctx context.Context) (artboard.GraphicRenderer, domain.GraphicCanvasProfileV6, error) {
	version := os.Getenv("ORAFO_GRAPHIC_RENDERER_DEFAULT_VERSION")
	if version == "" {
		version = "v1"
	} // compatibility for existing fixed deployments
	switch version {
	case "v1":
		return graphicRendererVersionV6(ctx, "orafo-graphic-canvas-v1")
	case "v2":
		return graphicRendererVersionV6(ctx, "orafo-graphic-canvas-v2")
	default:
		return artboard.GraphicRenderer{}, domain.GraphicCanvasProfileV6{}, domain.E("render_plan_unavailable", "动态包装默认渲染版本未注册")
	}
}

func graphicRendererVersionV6(ctx context.Context, version string) (artboard.GraphicRenderer, domain.GraphicCanvasProfileV6, error) {
	directory, pin := "", ""
	switch version {
	case "orafo-graphic-canvas-v1":
		directory, pin = os.Getenv("ORAFO_GRAPHIC_RENDERER_DIR"), os.Getenv("ORAFO_GRAPHIC_RENDERER_PROFILE_DIGEST")
	case "orafo-graphic-canvas-v2":
		directory, pin = os.Getenv("ORAFO_GRAPHIC_RENDERER_V2_DIR"), os.Getenv("ORAFO_GRAPHIC_RENDERER_V2_PROFILE_DIGEST")
	default:
		return artboard.GraphicRenderer{}, domain.GraphicCanvasProfileV6{}, domain.E("render_plan_unavailable", "接受计划中的包装渲染版本未注册")
	}
	r := artboard.GraphicRenderer{Renderer: artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: directory}}
	var out domain.GraphicCanvasProfileV6
	if !filepath.IsAbs(r.Directory) || !domain.ValidSHA256(pin) {
		return r, out, domain.E("render_plan_unavailable", "动态包装渲染器尚未配置固定目录与摘要")
	}
	p, err := r.Profile(ctx)
	if err != nil {
		return r, out, err
	}
	if p.Digest != pin || p.RendererVersion != version {
		return r, out, domain.E("render_plan_unavailable", "动态包装Canvas环境与部署声明不同")
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return r, out, err
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return r, out, err
	}
	return r, out, nil
}

func graphicRendererForAcceptedV6(ctx context.Context, expected domain.GraphicCanvasProfileV6) (artboard.GraphicRenderer, domain.GraphicCanvasProfileV6, error) {
	r, actual, err := graphicRendererVersionV6(ctx, expected.RendererVersion)
	if err != nil {
		return r, actual, err
	}
	if domain.RenderDigest(actual) != domain.RenderDigest(expected) {
		return r, actual, domain.E("render_plan_unavailable", "实际包装Canvas与接受计划不同")
	}
	return r, actual, nil
}
func graphicFontV6(name string) (string, error) {
	switch name {
	case "Noto Sans CJK SC", "sans-serif", "noto-sans-sc-v1":
		return "noto-sans-sc-v1", nil
	case "Noto Serif CJK SC", "serif", "noto-serif-sc-v1":
		return "noto-serif-sc-v1", nil
	}
	return "", domain.E("graphic_font_unavailable", "包装图层字体无法固定；请选择 Noto Sans CJK SC 或 Noto Serif CJK SC")
}
func graphicDefault[T any](p *T, fallback T) T {
	if p != nil {
		return *p
	}
	return fallback
}

// The accepted document is never rewritten. Only the controlled render request
// maps the editor's font names and arbitrary layer IDs to deterministic runtime
// identities. All originals are reauthorized and hashed before and after Canvas.
func graphicCanvasRequestV6(ctx context.Context, g domain.RenderGraphicV6, profile domain.GraphicCanvasProfileV6, sources []domain.RenderSource, resolve PlanResolver) (artboard.Request, error) {
	board := g.Graphic.Design.Document
	out := artboard.Request{SchemaVersion: 1, RenderID: g.UsageID, ProfileDigest: profile.Digest, Board: artboard.Board{Width: board.Width, Height: board.Height, Background: board.Background, Elements: []artboard.Layer{}}, Images: []artboard.Image{}, Fonts: []artboard.FontSelection{}, ProtectedImages: []artboard.ProtectedImage{}}
	if err := g.Graphic.Validate(); err != nil {
		return out, err
	}
	fontHashes := map[string]string{}
	for _, f := range profile.Fonts {
		fontHashes[f.ID] = f.SHA256
	}
	usedFonts, usedImages := map[string]bool{}, map[string]bool{}
	fixed := map[string]domain.RenderSource{}
	for _, s := range sources {
		fixed[s.AssetID] = s
	}
	var total int64
	for _, l := range board.Elements {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		layerID := uuid.NewSHA1(uuid.MustParse(g.UsageID), []byte("graphic-layer:"+l.ID)).String()
		next := artboard.Layer{ID: layerID, Type: l.Type, X: l.X, Y: l.Y, Width: l.Width, Height: l.Height, Opacity: l.Opacity, Rotation: l.Rotation, Hidden: graphicDefault(l.Hidden, false), AssetID: graphicDefault(l.AssetID, ""), Text: graphicDefault(l.Text, ""), Color: graphicDefault(l.Color, "#19372f"), FontSize: graphicDefault(l.FontSize, 48), FontWeight: graphicDefault(l.FontWeight, 400), LetterSpacing: graphicDefault(l.LetterSpacing, 0), LineHeight: graphicDefault(l.LineHeight, 1.3)}
		if l.Type == "rect" {
			next.Color = graphicDefault(l.Color, "#e0dfd5")
		}
		if l.Type == "text" {
			font, err := graphicFontV6(graphicDefault(l.FontFamily, "sans-serif"))
			if err != nil {
				return out, err
			}
			if !domain.ValidSHA256(fontHashes[font]) {
				return out, domain.E("graphic_font_unavailable", "固定包装字体不存在")
			}
			next.FontID = font
			if !usedFonts[font] {
				usedFonts[font] = true
				out.Fonts = append(out.Fonts, artboard.FontSelection{FontID: font, SHA256: fontHashes[font]})
			}
		}
		if l.Type == "image" {
			s, ok := fixed[next.AssetID]
			if !ok || s.Image == nil || s.Size <= 0 || s.Size > 100<<20 {
				return out, planError(g.UsageID, "包装图片原件关系不完整")
			}
			if !usedImages[s.AssetID] {
				usedImages[s.AssetID] = true
				total += s.Size
				if total > 100<<20 {
					return out, domain.E("render_plan_limit", "包装原图片超过字节预算")
				}
				file, err := resolve(ctx, s)
				if err != nil {
					return out, err
				}
				if err = verifyPlanSourceV5(ctx, s, file); err != nil {
					return out, err
				}
				f, err := os.Open(file)
				if err != nil {
					return out, err
				}
				raw, err := io.ReadAll(io.LimitReader(f, s.Size+1))
				closeErr := f.Close()
				if err != nil {
					return out, err
				}
				if closeErr != nil {
					return out, closeErr
				}
				if int64(len(raw)) != s.Size || graphicBytesHashV6(raw) != s.SHA256 {
					return out, domain.E("source_changed", "包装原图片读取期间已变化")
				}
				config, format, err := image.DecodeConfig(bytes.NewReader(raw))
				if err != nil {
					return out, err
				}
				orientation, err := assets.ImageOrientation(bytes.NewReader(raw), format)
				if err != nil {
					return out, err
				}
				if orientation != 1 {
					return out, planError(g.UsageID, "包装需要方向已明确的图片原件")
				}
				out.Images = append(out.Images, artboard.Image{AssetID: s.AssetID, SHA256: s.SHA256, MIMEType: s.MIMEType, Width: config.Width, Height: config.Height, Orientation: orientation, Bytes: raw})
			}
			if l.BrandRef != nil {
				if l.BrandRef.AssetID != s.AssetID || l.BrandRef.SHA256 != s.SHA256 {
					return out, domain.E("source_changed", "包装品牌原件版本不同")
				}
				out.ProtectedImages = append(out.ProtectedImages, artboard.ProtectedImage{LayerID: layerID, AssetID: s.AssetID, SHA256: s.SHA256, Mode: "intact-rectangle", Scale: "contain"})
			}
		}
		out.Board.Elements = append(out.Board.Elements, next)
	}
	sort.Slice(out.Fonts, func(i, j int) bool { return out.Fonts[i].FontID < out.Fonts[j].FontID })
	sort.Slice(out.Images, func(i, j int) bool { return out.Images[i].AssetID < out.Images[j].AssetID })
	return out, nil
}
func renderGraphicCanvasV6(ctx context.Context, g domain.RenderGraphicV6, p domain.RenderExecutionProfileV6, sources []domain.RenderSource, resolve PlanResolver) (artboard.Result, error) {
	r, profile, err := graphicRendererForAcceptedV6(ctx, p.GraphicCanvas)
	if err != nil {
		return artboard.Result{}, err
	}
	if domain.RenderDigest(profile) != domain.RenderDigest(p.GraphicCanvas) {
		return artboard.Result{}, domain.E("render_plan_unavailable", "实际包装Canvas与接受计划不同")
	}
	in, err := graphicCanvasRequestV6(ctx, g, profile, sources, resolve)
	if err != nil {
		return artboard.Result{}, err
	}
	out, err := r.Render(ctx, in)
	if err != nil {
		return out, err
	}
	for _, a := range in.Images {
		for _, s := range sources {
			if s.AssetID == a.AssetID {
				file, e := resolve(ctx, s)
				if e != nil {
					return artboard.Result{}, e
				}
				if e = verifyPlanSourceV5(ctx, s, file); e != nil {
					return artboard.Result{}, e
				}
			}
		}
	}
	return out, ctx.Err()
}

func graphicBytesHashV6(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
