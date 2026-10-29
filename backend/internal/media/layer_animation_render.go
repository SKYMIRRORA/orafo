package media

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/google/uuid"
	"orafo/internal/artboard"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

type LayerAnimationRenderer struct {
	Canvas          artboard.Renderer
	FFmpeg, FFprobe string
}
type LayerAnimationProfile struct {
	Engine            string           `json:"engine"`
	Canvas            artboard.Profile `json:"canvas"`
	FFmpegSHA256      string           `json:"ffmpegSHA256"`
	FFprobeSHA256     string           `json:"ffprobeSHA256"`
	FrameScriptSHA256 string           `json:"frameScriptSHA256"`
}

//go:embed layer_animation_frames.mjs
var layerAnimationFrameScript []byte

func LayerAnimationRendererFromEnv() (LayerAnimationRenderer, error) {
	dir := env("ORAFO_LAYER_ANIMATION_RENDERER_DIR", env("ORAFO_ARTBOARD_RENDERER_DIR", "renderer"))
	canvas, err := artboard.LocalNodeRenderer(dir)
	if err != nil {
		return LayerAnimationRenderer{}, err
	}
	ff, err := exec.LookPath(env("ORAFO_FFMPEG", "ffmpeg"))
	if err != nil {
		return LayerAnimationRenderer{}, err
	}
	ff, err = filepath.Abs(ff)
	if err != nil {
		return LayerAnimationRenderer{}, err
	}
	probe, err := exec.LookPath(env("ORAFO_FFPROBE", "ffprobe"))
	if err != nil {
		return LayerAnimationRenderer{}, err
	}
	probe, err = filepath.Abs(probe)
	return LayerAnimationRenderer{Canvas: canvas, FFmpeg: ff, FFprobe: probe}, err
}
func (r LayerAnimationRenderer) Profile(ctx context.Context) (LayerAnimationProfile, error) {
	canvas, err := r.Canvas.Profile(ctx)
	if err != nil {
		return LayerAnimationProfile{}, domain.E("animation_unavailable", "画板动画需要实际固定的Canvas运行包")
	}
	ff, _, err := objectstore.HashFileContext(ctx, r.FFmpeg)
	if err != nil {
		return LayerAnimationProfile{}, err
	}
	probe, _, err := objectstore.HashFileContext(ctx, r.FFprobe)
	if err != nil {
		return LayerAnimationProfile{}, err
	}
	return LayerAnimationProfile{Engine: domain.LayerAnimationEngineV1, Canvas: canvas, FFmpegSHA256: ff, FFprobeSHA256: probe, FrameScriptSHA256: graphicBytesHashV6(layerAnimationFrameScript)}, nil
}

func animationCanvasRequest(spec domain.LayerAnimationSpecV1, doc domain.DesignDocumentV1, profile artboard.Profile, images []artboard.Image) (artboard.Request, error) {
	out := artboard.Request{SchemaVersion: 1, RenderID: spec.Request.OperationID, ProfileDigest: profile.Digest, Board: artboard.Board{Width: doc.Width, Height: doc.Height, Background: doc.Background, Elements: []artboard.Layer{}}, Images: images, Fonts: []artboard.FontSelection{}, ProtectedImages: []artboard.ProtectedImage{}}
	fontHashes := map[string]string{}
	for _, f := range profile.Fonts {
		fontHashes[f.ID] = f.SHA256
	}
	used := map[string]bool{}
	for _, l := range doc.Elements {
		if l.TextAlign != nil && *l.TextAlign != "left" {
			return out, domain.E("animation_invalid", "此版本动画只接受左对齐文本，请在原画板明确调整")
		}
		id := uuid.NewSHA1(uuid.MustParse(spec.Request.OperationID), []byte("animation-layer:"+l.ID)).String()
		next := artboard.Layer{ID: id, Type: l.Type, X: l.X, Y: l.Y, Width: l.Width, Height: l.Height, Opacity: l.Opacity, Rotation: l.Rotation, Hidden: graphicDefault(l.Hidden, false), AssetID: graphicDefault(l.AssetID, ""), Text: graphicDefault(l.Text, ""), Color: graphicDefault(l.Color, "#19372f"), FontSize: graphicDefault(l.FontSize, 48), FontWeight: graphicDefault(l.FontWeight, 400), LetterSpacing: graphicDefault(l.LetterSpacing, 0), LineHeight: graphicDefault(l.LineHeight, 1.3)}
		if l.Type == "rect" {
			next.Color = graphicDefault(l.Color, "#e0dfd5")
		}
		if l.Type == "text" {
			font, err := graphicFontV6(graphicDefault(l.FontFamily, "sans-serif"))
			if err != nil {
				return out, err
			}
			if !domain.ValidSHA256(fontHashes[font]) {
				return out, domain.E("animation_unavailable", "动画固定字体缺失")
			}
			next.FontID = font
			if !used[font] {
				used[font] = true
				out.Fonts = append(out.Fonts, artboard.FontSelection{FontID: font, SHA256: fontHashes[font]})
			}
		}
		if l.BrandRef != nil {
			out.ProtectedImages = append(out.ProtectedImages, artboard.ProtectedImage{LayerID: id, AssetID: l.BrandRef.AssetID, SHA256: l.BrandRef.SHA256, Mode: "intact-rectangle", Scale: "contain"})
		}
		out.Board.Elements = append(out.Board.Elements, next)
	}
	return out, nil
}

func (r LayerAnimationRenderer) Render(ctx context.Context, spec domain.LayerAnimationSpecV1, images []artboard.Image, work string) (string, error) {
	if err := spec.Request.Validate(spec.Design); err != nil {
		return "", err
	}
	profile, err := r.Profile(ctx)
	if err != nil {
		return "", err
	}
	if domain.RenderDigest(profile) != spec.ProfileDigest {
		return "", domain.E("animation_runtime_changed", "动画固定执行器已变化，请重新准备新任务")
	}
	frames := int(spec.Request.DurationTick * int64(spec.Request.FPS) / 1000)
	base, err := animationCanvasRequest(spec, spec.Design, profile.Canvas, images)
	if err != nil {
		return "", err
	}
	type transform struct {
		LayerID  string  `json:"layerId"`
		X        float64 `json:"x"`
		Y        float64 `json:"y"`
		Rotation float64 `json:"rotation"`
		Opacity  float64 `json:"opacity"`
	}
	frameTransforms := make([][]transform, frames)
	for i := 0; i < frames; i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		doc, err := spec.Request.Frame(spec.Design, i)
		if err != nil {
			return "", err
		}
		frameTransforms[i] = []transform{}
		for _, track := range spec.Request.Tracks {
			for _, layer := range doc.Elements {
				if layer.ID == track.LayerID {
					id := uuid.NewSHA1(uuid.MustParse(spec.Request.OperationID), []byte("animation-layer:"+layer.ID)).String()
					frameTransforms[i] = append(frameTransforms[i], transform{LayerID: id, X: layer.X, Y: layer.Y, Rotation: layer.Rotation, Opacity: layer.Opacity})
					break
				}
			}
		}
	}
	input, err := json.Marshal(struct {
		Base   artboard.Request `json:"base"`
		Frames [][]transform    `json:"frames"`
	}{base, frameTransforms})
	if err != nil {
		return "", err
	}
	if len(input) > 96<<20 {
		return "", domain.E("animation_limit", "动画固定输入超过本地渲染预算")
	}
	script := filepath.Join(work, "layer-animation-frames.mjs")
	if err = os.WriteFile(script, layerAnimationFrameScript, 0600); err != nil {
		return "", err
	}
	canvasCommand := exec.CommandContext(ctx, r.Canvas.NodePath, script, r.Canvas.Directory, work)
	canvasCommand.Dir = work
	canvasCommand.Env = r.Canvas.Env
	if len(canvasCommand.Env) == 0 {
		canvasCommand.Env = referenceEnvironment(work)
	}
	canvasCommand.Stdin = bytes.NewReader(input)
	report := &boundedOutput{limit: 64 << 10}
	canvasCommand.Stdout = report
	canvasCommand.Stderr = io.Discard
	if err = artboard.RunControlledProcess(canvasCommand); err != nil {
		return "", domain.E("animation_render_failed", "固定Canvas逐层帧渲染未完成，原画板保持")
	}
	var proof struct {
		InputDigest string   `json:"inputDigest"`
		Frames      []string `json:"frames"`
		Blocked     int      `json:"blockedNetworkAttempts"`
	}
	if json.Unmarshal(report.Bytes(), &proof) != nil || proof.InputDigest != graphicBytesHashV6(input) || len(proof.Frames) != frames || proof.Blocked != 0 {
		return "", domain.E("animation_result_invalid", "逐层帧渲染回执与固定输入不符")
	}
	var bytesWritten int64
	for i, want := range proof.Frames {
		raw, err := os.ReadFile(filepath.Join(work, fmt.Sprintf("frame-%04d.png", i)))
		if err != nil {
			return "", err
		}
		bytesWritten += int64(len(raw))
		if bytesWritten > 256<<20 || graphicBytesHashV6(raw) != want {
			return "", domain.E("animation_result_invalid", "动画帧实际字节无法核对")
		}
		config, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil || config.Width != spec.Design.Width || config.Height != spec.Design.Height {
			return "", domain.E("animation_result_invalid", "动画帧实际尺寸无法核对")
		}
		decoded, err := png.Decode(bytes.NewReader(raw))
		if err != nil || decoded.Bounds().Dx() != spec.Design.Width || decoded.Bounds().Dy() != spec.Design.Height {
			return "", domain.E("animation_result_invalid", "动画帧实际尺寸无法核对")
		}
	}
	output := filepath.Join(work, "animation.mp4")
	cmd := exec.CommandContext(ctx, r.FFmpeg, "-nostdin", "-v", "error", "-threads", "1", "-framerate", strconv.Itoa(spec.Request.FPS), "-i", filepath.Join(work, "frame-%04d.png"), "-frames:v", strconv.Itoa(frames), "-an", "-c:v", "libx264", "-preset", "medium", "-pix_fmt", "yuv420p", "-threads", "1", "-movflags", "+faststart", "-map_metadata", "-1", "-y", output)
	cmd.Env = referenceEnvironment(work)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err = cmd.Run(); err != nil {
		return "", domain.E("animation_render_failed", "本地动画编码未完成，原画板保持")
	}
	probe := exec.CommandContext(ctx, r.FFprobe, "-v", "error", "-count_frames", "-select_streams", "v:0", "-show_entries", "stream=width,height,nb_read_frames,r_frame_rate", "-of", "json", output)
	probe.Env = referenceEnvironment(work)
	var raw bytes.Buffer
	probe.Stdout = &raw
	probe.Stderr = io.Discard
	if err = probe.Run(); err != nil {
		return "", err
	}
	var facts struct {
		Streams []struct {
			Width  int    `json:"width"`
			Height int    `json:"height"`
			Frames string `json:"nb_read_frames"`
			Rate   string `json:"r_frame_rate"`
		} `json:"streams"`
	}
	if json.Unmarshal(raw.Bytes(), &facts) != nil || len(facts.Streams) != 1 || facts.Streams[0].Width != spec.Design.Width || facts.Streams[0].Height != spec.Design.Height || facts.Streams[0].Frames != strconv.Itoa(frames) || facts.Streams[0].Rate != strconv.Itoa(spec.Request.FPS)+"/1" {
		return "", domain.E("animation_result_invalid", "实际动画规格与原帧计划不符")
	}
	final, err := r.Profile(ctx)
	if err != nil || domain.RenderDigest(final) != spec.ProfileDigest {
		return "", domain.E("animation_runtime_changed", "动画执行器在运行期间变化，未登记结果")
	}
	return output, nil
}
