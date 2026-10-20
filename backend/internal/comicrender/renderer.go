// Package comicrender draws the bounded original Comic Page/Panel graph using
// a separately pinned Canvas profile. It has no provider or authoring authority.
package comicrender

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/domain"
	"os/exec"
	"path/filepath"
	"time"
)

type Profile struct {
	SchemaVersion     int             `json:"schemaVersion"`
	RendererVersion   string          `json:"rendererVersion"`
	Digest            string          `json:"digest"`
	BaseProfileDigest string          `json:"baseProfileDigest"`
	NodeVersion       string          `json:"nodeVersion"`
	BrowserVersion    string          `json:"browserVersion"`
	ModuleSHA256      string          `json:"moduleSHA256"`
	Fonts             []artboard.Font `json:"fonts"`
}
type Request struct {
	RenderID string
	Profile  Profile
	Source   domain.ComicRenderSourceV1
	Images   []artboard.Image
	Modes    []string
}
type wireRequest struct {
	SchemaVersion int                            `json:"schemaVersion"`
	RenderID      string                         `json:"renderId"`
	ProfileDigest string                         `json:"profileDigest"`
	SourceDigest  string                         `json:"sourceDigest"`
	Page          domain.ComicRenderDocumentV1   `json:"page"`
	Panels        []domain.ComicRenderDocumentV1 `json:"panels"`
	Images        []artboard.Image               `json:"images"`
	Fonts         []artboard.FontSelection       `json:"fonts"`
	Modes         []string                       `json:"modes"`
}
type Output struct {
	domain.ComicRenderOutputV1
	PNG []byte `json:"pngBase64"`
}
type Result struct {
	domain.ComicRenderResultV1
	Images []Output `json:"-"`
}
type Renderer struct{ NodePath, Directory string }

func sum(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }

type boundedOutput struct {
	bytes.Buffer
	max int
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	if len(p) > b.max-b.Len() {
		return 0, errors.New("comic output exceeds limit")
	}
	return b.Buffer.Write(p)
}
func (r Renderer) command(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	if !filepath.IsAbs(r.NodePath) || !filepath.IsAbs(r.Directory) {
		return nil, domain.E("comic_runtime_unavailable", "漫画渲染器需固定绝对路径")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.NodePath, append([]string{filepath.Join(r.Directory, "cli.mjs")}, args...)...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/tmp", "TMPDIR=/tmp", "TMP=/tmp", "LANG=C.UTF-8", "LC_ALL=C.UTF-8"}
	cmd.Stdin = bytes.NewReader(input)
	out := &boundedOutput{max: 150 << 20}
	stderr := &boundedOutput{max: 8192}
	cmd.Stdout = out
	cmd.Stderr = stderr
	configureCancellation(cmd)
	if e := cmd.Run(); e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var v struct {
			Code string `json:"code"`
		}
		if json.Unmarshal(stderr.Bytes(), &v) == nil && len(v.Code) > 0 {
			return nil, domain.E("comic_render_failed", v.Code)
		}
		return nil, domain.E("comic_render_failed", "固定漫画渲染器执行失败")
	}
	return out.Bytes(), nil
}
func (r Renderer) Profile(ctx context.Context) (Profile, error) {
	var out Profile
	b, e := r.command(ctx, nil, "--profile")
	if e != nil {
		return out, e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&out); e != nil {
		return out, e
	}
	if d.Decode(new(any)) != io.EOF {
		return out, errors.New("profile trailing data")
	}
	if out.SchemaVersion != 1 || out.RendererVersion != "orafo-comic-canvas-v1" || !domain.ValidSHA256(out.Digest) || !domain.ValidSHA256(out.BaseProfileDigest) || !domain.ValidSHA256(out.ModuleSHA256) || len(out.Fonts) != 2 {
		return out, domain.E("comic_runtime_unavailable", "漫画渲染依赖不完整")
	}
	return out, nil
}
func fontID(s string) (string, error) {
	switch s {
	case "sans-serif", "Noto Sans CJK SC":
		return "noto-sans-sc-v1", nil
	case "serif", "Noto Serif CJK SC":
		return "noto-serif-sc-v1", nil
	}
	return "", domain.E("comic_font_unavailable", "本次固定渲染器没有该字体，不会降级字体后声称排版相同")
}
func compile(in Request) (wireRequest, error) {
	var out wireRequest
	if e := in.Source.Validate(); e != nil {
		return out, e
	}
	if !domain.ValidProjectRecipeID(in.RenderID) || !domain.ValidSHA256(in.Profile.Digest) || in.Profile.RendererVersion != "orafo-comic-canvas-v1" || len(in.Modes) < 1 || len(in.Modes) > 3 {
		return out, domain.E("comic_input_invalid", "漫画合成身份或模式无效")
	}
	seen := map[string]bool{}
	for _, m := range in.Modes {
		if seen[m] || (m != "composite" && m != "artwork" && m != "lettering") {
			return out, domain.E("comic_input_invalid", "漫画输出模式重复或无效")
		}
		seen[m] = true
	}
	out = wireRequest{1, in.RenderID, in.Profile.Digest, in.Source.Digest, in.Source.Page, in.Source.Panels, in.Images, []artboard.FontSelection{}, in.Modes}
	if out.Images == nil {
		out.Images = []artboard.Image{}
	}
	fonts := map[string]string{}
	for _, f := range in.Profile.Fonts {
		if !domain.ValidSHA256(f.SHA256) || fonts[f.ID] != "" {
			return out, domain.E("comic_font_unavailable", "固定字体清单无效")
		}
		fonts[f.ID] = f.SHA256
	}
	used := map[string]bool{}
	for _, d := range append([]domain.ComicRenderDocumentV1{in.Source.Page}, in.Source.Panels...) {
		for _, l := range d.Properties.Elements {
			if l.Type != "text" {
				continue
			}
			id, e := fontID(l.FontFamily)
			if e != nil {
				return out, e
			}
			if fonts[id] == "" {
				return out, domain.E("comic_font_unavailable", "原文字需要的固定字体缺失")
			}
			used[id] = true
		}
	}
	for _, id := range []string{"noto-sans-sc-v1", "noto-serif-sc-v1"} {
		if used[id] {
			out.Fonts = append(out.Fonts, artboard.FontSelection{FontID: id, SHA256: fonts[id]})
		}
	}
	if len(in.Images) != len(in.Source.Assets) {
		return out, domain.E("comic_source_changed", "漫画图源集合不完整")
	}
	assetsByID := map[string]domain.ComicRenderAssetV1{}
	for _, a := range in.Source.Assets {
		assetsByID[a.AssetID] = a
	}
	var total int64
	for _, a := range in.Images {
		p, ok := assetsByID[a.AssetID]
		delete(assetsByID, a.AssetID)
		total += int64(len(a.Bytes))
		if !ok || total > 100<<20 || p.SHA256 != a.SHA256 || p.MIMEType != a.MIMEType || p.Width != a.Width || p.Height != a.Height || int64(len(a.Bytes)) != p.Size || sum(a.Bytes) != p.SHA256 {
			return out, domain.E("comic_source_changed", "漫画原件字节或登记已变化")
		}
		c, format, e := image.DecodeConfig(bytes.NewReader(a.Bytes))
		if e != nil || c.Width != a.Width || c.Height != a.Height || "image/"+format != a.MIMEType || c.Width < 1 || c.Height < 1 || int64(c.Width)*int64(c.Height) > 32000000 {
			return out, domain.E("comic_source_changed", "漫画图源格式或解码尺寸不一致")
		}
		orientation, e := assets.ImageOrientation(bytes.NewReader(a.Bytes), format)
		if e != nil || orientation != a.Orientation {
			return out, domain.E("comic_source_changed", "漫画图源方向不一致")
		}
		if _, _, e = image.Decode(bytes.NewReader(a.Bytes)); e != nil {
			return out, domain.E("comic_source_changed", "漫画原图无法完整解码")
		}
	}
	return out, nil
}
func (r Renderer) Render(ctx context.Context, in Request) (Result, error) {
	var out Result
	wire, e := compile(in)
	if e != nil {
		return out, e
	}
	raw, e := json.Marshal(wire)
	if e != nil {
		return out, e
	}
	b, e := r.command(ctx, raw)
	if e != nil {
		return out, e
	}
	var actual struct {
		SchemaVersion          int      `json:"schemaVersion"`
		Kind                   string   `json:"kind"`
		RenderID               string   `json:"renderId"`
		SourceDigest           string   `json:"sourceDigest"`
		ProfileDigest          string   `json:"profileDigest"`
		InputDigest            string   `json:"inputDigest"`
		Outputs                []Output `json:"outputs"`
		BlockedNetworkAttempts int      `json:"blockedNetworkAttempts"`
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&actual); e != nil {
		return out, e
	}
	if d.Decode(new(any)) != io.EOF {
		return out, errors.New("comic response trailing data")
	}
	if actual.SchemaVersion != 1 || actual.Kind != "comic-render-result" || actual.RenderID != in.RenderID || actual.SourceDigest != in.Source.Digest || actual.ProfileDigest != in.Profile.Digest || actual.InputDigest != sum(raw) || len(actual.Outputs) != len(in.Modes) || actual.BlockedNetworkAttempts != 0 {
		return out, domain.E("comic_result_invalid", "漫画合成结果与固定输入不符")
	}
	out.ComicRenderResultV1 = domain.ComicRenderResultV1{SchemaVersion: 1, Kind: actual.Kind, RenderID: actual.RenderID, SourceDigest: actual.SourceDigest, ProfileDigest: actual.ProfileDigest, InputDigest: actual.InputDigest, Outputs: []domain.ComicRenderOutputV1{}, BlockedNetworkAttempts: 0}
	var total int64
	for i, v := range actual.Outputs {
		total += int64(len(v.PNG))
		if total > 100<<20 || v.Mode != in.Modes[i] || v.MIMEType != "image/png" || v.Width != in.Source.Page.Properties.Width || v.Height != in.Source.Page.Properties.Height || v.Bytes != int64(len(v.PNG)) || v.SHA256 != sum(v.PNG) || v.TransparentCanvas != (v.Mode == "lettering") {
			return Result{}, domain.E("comic_result_invalid", "实际PNG与模式或字节摘要不一致")
		}
		config, format, e := image.DecodeConfig(bytes.NewReader(v.PNG))
		if e != nil || format != "png" || config.Width != v.Width || config.Height != v.Height {
			return Result{}, domain.E("comic_result_invalid", "实际PNG头尺寸与固定页面不符")
		}
		img, format, e := image.Decode(bytes.NewReader(v.PNG))
		if e != nil || format != "png" || img.Bounds().Dx() != v.Width || img.Bounds().Dy() != v.Height {
			return Result{}, domain.E("comic_result_invalid", "实际PNG无法完整解码")
		}
		out.Outputs = append(out.Outputs, v.ComicRenderOutputV1)
		out.Images = append(out.Images, v)
	}
	return out, nil
}
