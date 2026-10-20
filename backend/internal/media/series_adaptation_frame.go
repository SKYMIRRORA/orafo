package media

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"time"

	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// ExtractSeriesFrameV1 reads the original immutable video. The returned image is
// a private derived file, not a registered Asset, Take, or accepted result.
// Both the board compilation and imported source archive consume these bytes.
func ExtractSeriesFrameV1(ctx context.Context, plan domain.SeriesAdaptationInitialPlanV1, draft domain.SeriesVariantDraftV1, spec domain.SeriesVariantSpecV1, compiler *PlanCompiler, resolve PlanResolver) (out domain.SeriesFrozenAssetV1, raw []byte, err error) {
	bad := func(message string) (domain.SeriesFrozenAssetV1, []byte, error) {
		return out, nil, domain.E("series_frame_unavailable", message)
	}
	if compiler == nil || resolve == nil || plan.Master.Design != nil || spec.Kind == "video" || draft.FrameTick == nil || draft.FrameVisual == nil {
		return bad("固定取帧输入或原片读取服务不完整")
	}
	masterDigest, e := domain.SeriesMasterDigestV1(plan.Master)
	if e != nil || masterDigest != plan.MasterDigest {
		return bad("固定主作品摘要无法核验")
	}
	assetID, e := domain.SeriesFrameAssetIdentityV1(plan, draft, spec)
	if e != nil {
		return out, nil, e
	}
	var sourceID string
	var sourceRange domain.SeriesTimeRangeV1
	switch plan.Master.Selection.Kind {
	case "media":
		if plan.Master.Selection.Media != nil {
			sourceID = plan.Master.Selection.Media.AssetID
			sourceRange = plan.Master.Selection.Media.Range
		}
	case "program":
		if plan.Master.Program != nil && plan.Master.Selection.Program != nil {
			sourceID = plan.Master.Program.AssetID
			sourceRange = plan.Master.Selection.Program.Range
		}
	}
	if sourceID == "" || *draft.FrameTick < sourceRange.StartTick || *draft.FrameTick >= sourceRange.EndTick {
		return bad("取帧时点不在本次固定原片范围内")
	}
	var original *domain.SeriesFrozenAssetV1
	for i := range plan.Master.Assets {
		if plan.Master.Assets[i].Pin.AssetID == sourceID {
			original = &plan.Master.Assets[i]
		}
	}
	if original == nil || original.Validate(plan.Master.Scope.ProjectID) != nil || original.Pin.MIMEType != "video/mp4" {
		return bad("原片完整字节证明不存在")
	}
	file, e := resolve(ctx, domain.RenderSource{AssetID: sourceID, ProjectID: original.Pin.ProjectID, SHA256: original.Pin.SHA256, Size: original.Pin.Size, MIMEType: original.Pin.MIMEType})
	if e != nil {
		return out, nil, e
	}
	proof, e := compiler.VerifySeriesAssetFileV1(ctx, original.Pin, file)
	if e != nil {
		return out, nil, e
	}
	if !reflect.DeepEqual(proof, original.Proof) {
		return bad("原片实际媒体证明与固定记录不同")
	}
	var stream *domain.RenderStream
	for i := range proof.Streams {
		if proof.Streams[i].Type == "video" {
			if stream != nil {
				return bad("此取帧原片须有唯一画面轨道")
			}
			stream = &proof.Streams[i]
		}
	}
	if stream == nil || stream.StartPTS != 0 {
		return bad("原片画面起点或轨道无法核验")
	}
	g, e := domain.ResolveClipVisualGeometry(*draft.FrameVisual, stream.Width, stream.Height, spec.Width, spec.Height)
	if e != nil {
		return out, nil, e
	}
	if int64(g.ScaledPixels.Width)*int64(g.ScaledPixels.Height) > 16<<20 || int64(spec.Width)*int64(spec.Height) > 16<<20 {
		return bad("取帧画面超出本地像素预算")
	}
	dir, e := os.MkdirTemp("", "orafo-series-frame-")
	if e != nil {
		return out, nil, e
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// Seeking to a non-frame boundary can leave the first decoded frame with a
	// positive relative PTS. The one-frame letterbox must begin on that actual
	// frame, rather than emit its own empty frame at timestamp zero first.
	graph := fmt.Sprintf("[%d:v:0]setpts=PTS-STARTPTS,format=rgba,crop=w=%d:h=%d:x=%d:y=%d:exact=1,scale=%d:%d:flags=lanczos,setsar=1,colorchannelmixer=aa=%s[frame];color=c=0x11151b:s=%dx%d:r=25:d=0.04,format=rgba[base];[base][frame]overlay=x=%d:y=%d:format=rgb:alpha=straight:shortest=1,format=rgba[out]", 0, g.CropPixels.Width, g.CropPixels.Height, g.CropPixels.X, g.CropPixels.Y, g.ScaledPixels.Width, g.ScaledPixels.Height, renderFloat(float64(draft.FrameVisual.OpacityBP)/10000), spec.Width, spec.Height, g.OverlayPixels.X, g.OverlayPixels.Y)
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-hide_banner", "-loglevel", "error", "-nostdin", "-threads", "1", "-filter_complex_threads", "1", "-noautorotate", "-ss", renderFloat(float64(*draft.FrameTick)/1000), "-i", file, "-filter_complex", graph, "-map", "[out]", "-an", "-frames:v", "1", "-threads", "1", "-c:v", "png", "-pix_fmt", "rgba", "-fs", "67108864", filepath.Join(dir, "frame.png"))
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	if e = cmd.Run(); e != nil {
		return bad("固定原片取帧未完成；原制作与原片保持，未创建候选")
	}
	raw, e = os.ReadFile(filepath.Join(dir, "frame.png"))
	if e != nil {
		return out, nil, e
	}
	if len(raw) == 0 || len(raw) > 64<<20 {
		return bad("实际取帧 PNG 超过允许大小")
	}
	img, e := png.Decode(bytes.NewReader(raw))
	if e != nil || img.Bounds().Dx() != spec.Width || img.Bounds().Dy() != spec.Height {
		return bad("实际取帧 PNG 尺寸或完整解码不符")
	}
	hash, size, e := objectstore.HashFileContext(ctx, file)
	if e != nil {
		return out, nil, e
	}
	if hash != original.Pin.SHA256 || size != original.Pin.Size {
		return bad("取帧期间原片字节已变化")
	}
	framePin := domain.SeriesAssetPinV1{AssetID: assetID, ProjectID: original.Pin.ProjectID, SHA256: domain.ScriptHash(string(raw)), Size: int64(len(raw)), MIMEType: "image/png", Name: "固定原片取帧.png"}
	frameProof, e := compiler.VerifySeriesAssetFileV1(ctx, framePin, filepath.Join(dir, "frame.png"))
	if e != nil {
		return out, nil, e
	}
	out = domain.SeriesFrozenAssetV1{Pin: framePin, Proof: frameProof}
	return out, raw, out.Validate(original.Pin.ProjectID)
}
