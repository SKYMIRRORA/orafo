package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"orafo/internal/artboard"
	"orafo/internal/domain"
	"orafo/internal/media"
)

// A complete local result is retained before any Asset publication. Original
// source and crop bytes are separate: changing the per-format crop never
// destroys the source frame needed by the editable project.
type longVideoCoverSpool struct {
	Digest     string                      `json:"digest"`
	PlanDigest string                      `json:"planDigest"`
	Frame      media.LongVideoCoverFrameV1 `json:"frame"`
	FramePNG   []byte                      `json:"framePNG"`
	Crop       media.LongVideoCoverCropV1  `json:"crop"`
	CropPNG    []byte                      `json:"cropPNG"`
	Render     artboard.Request            `json:"render"`
	Design     domain.Row                  `json:"design"`
	Result     artboard.Result             `json:"result"`
}

func longVideoCoverRender(plan LongVideoCoverPlanV1, frame media.LongVideoCoverFrameV1, crop media.LongVideoCoverCropV1) (request artboard.Request, design domain.Row, err error) {
	if err = plan.Validate(); err != nil {
		return
	}
	if frame.SourceSHA256 != plan.Media.SHA256 || frame.SourceBytes != plan.Proof.Size || frame.RequestedSourceTick != plan.Request.SourceTick || frame.AllowedStartTick != plan.SourceStartTick || frame.AllowedEndTick != plan.SourceEndTick || frame.Width != plan.Proof.Width || frame.Height != plan.Proof.Height {
		return request, nil, domain.E("long_video_cover_changed", "实际原帧与所选原片时点不同")
	}
	exact, e := media.CropLongVideoCoverFrame(frame, plan.Visual, plan.Width, plan.Height)
	if e != nil {
		return request, nil, e
	}
	if !reflect.DeepEqual(exact, crop) {
		return request, nil, domain.E("long_video_cover_changed", "实际裁片与本方案当前构图不同")
	}
	font := artboard.FontSelection{}
	for _, f := range plan.Profile.Fonts {
		if f.ID == "noto-sans-sc-v1" && domain.ValidSHA256(f.SHA256) {
			font = artboard.FontSelection{FontID: f.ID, SHA256: f.SHA256}
		}
	}
	if font.FontID == "" {
		return request, nil, domain.E("long_video_cover_unavailable", "封面中文字体必须来自固定渲染环境")
	}
	cropAsset, _, _ := longVideoArtifactIDs(plan.Scope.WorkspaceID, plan.Scope.ProjectID, domain.LongVideoMethodID(plan.Request.OperationID, "cover-crop"))
	geometry := crop.Geometry
	short := float64(min(plan.Width, plan.Height))
	margin := math.Round(short * .065)
	fontSize := math.Round(short * .058)
	// Deliberate newlines also remain editable. Bounded lines are measured by the
	// fixed Canvas renderer, which rejects any overflow instead of truncating.
	title := strings.TrimSpace(plan.Request.Title)
	bodyWidth := float64(plan.Width) - 2*margin
	for fontSize > 28 {
		columns := int(math.Floor(bodyWidth / fontSize))
		lines := int(math.Ceil(float64(len([]rune(title)))/float64(columns))) + strings.Count(title, "\n")
		if float64(lines)*fontSize*1.3 <= float64(plan.Height)*.36 {
			break
		}
		fontSize--
	}
	// Preserve all user text; the renderer handles wrapping without omission.
	panelHeight := math.Round(float64(plan.Height) * .42)
	titleY := float64(plan.Height) - panelHeight + margin
	layers := []artboard.Layer{
		{ID: domain.LongVideoMethodID(plan.Request.OperationID, "frame-layer"), Type: "image", X: float64(geometry.OverlayPixels.X), Y: float64(geometry.OverlayPixels.Y), Width: float64(geometry.ScaledPixels.Width), Height: float64(geometry.ScaledPixels.Height), Opacity: float64(plan.Visual.OpacityBP) / 10000, AssetID: cropAsset},
		{ID: domain.LongVideoMethodID(plan.Request.OperationID, "title-background"), Type: "rect", X: 0, Y: float64(plan.Height) - panelHeight, Width: float64(plan.Width), Height: panelHeight, Opacity: .78, Color: "#111617"},
		{ID: domain.LongVideoMethodID(plan.Request.OperationID, "title-layer"), Type: "text", X: margin, Y: titleY, Width: bodyWidth, Height: float64(plan.Height) - titleY - margin, Opacity: 1, Text: title, FontID: font.FontID, Color: "#FFFFFF", FontSize: fontSize, FontWeight: 700, LineHeight: 1.3},
	}
	request = artboard.Request{SchemaVersion: 1, RenderID: domain.LongVideoMethodID(plan.Request.OperationID, "cover-render"), ProfileDigest: plan.Profile.Digest, Board: artboard.Board{Width: plan.Width, Height: plan.Height, Background: "#101415", Elements: layers}, Images: []artboard.Image{{AssetID: cropAsset, SHA256: crop.SHA256, MIMEType: "image/png", Width: geometry.CropPixels.Width, Height: geometry.CropPixels.Height, Orientation: 1, Bytes: crop.PNG}}, Fonts: []artboard.FontSelection{font}, ProtectedImages: []artboard.ProtectedImage{}}
	raw, _ := json.Marshal(request.Board)
	if e = json.Unmarshal(raw, &design); e != nil {
		return request, nil, e
	}
	// Native Design uses the actual installed family, not the renderer-only ID.
	for _, item := range design["elements"].([]any) {
		layer := item.(map[string]any)
		if layer["type"] == "text" {
			delete(layer, "fontId")
			layer["fontFamily"] = "Noto Sans CJK SC"
		}
	}
	design["schemaVersion"] = float64(1)
	err = domain.ValidateEntityProperties("design", design)
	return
}

func validateLongVideoCoverSpool(plan LongVideoCoverPlanV1, s longVideoCoverSpool) error {
	if !domain.ValidSHA256(s.Digest) || s.Digest != longVideoCoverSpoolDigest(s) {
		return domain.E("long_video_cover_unverifiable", "封面原帧时点、输入或结果与保留摘要不同")
	}
	if s.PlanDigest != plan.Digest || len(s.FramePNG) > 32<<20 || len(s.CropPNG) > 32<<20 || len(s.Result.PNG) > 32<<20 {
		return domain.E("long_video_cover_unverifiable", "保留封面原件身份或大小不同")
	}
	frame := s.Frame
	frame.PNG = s.FramePNG
	crop := s.Crop
	crop.PNG = s.CropPNG
	request, design, e := longVideoCoverRender(plan, frame, crop)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(request, s.Render) || !reflect.DeepEqual(design, s.Design) || !productVisualOutputValid(s.Result, request) {
		return domain.E("long_video_cover_unverifiable", "封面原件、可编辑图层与实际Canvas输出不同")
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(s.Result.PNG))
	if e != nil || cfg.Width != plan.Width || cfg.Height != plan.Height {
		return domain.E("long_video_cover_unverifiable", "封面PNG完整尺寸不同")
	}
	return nil
}
func longVideoCoverSpoolDigest(s longVideoCoverSpool) string {
	s.Digest = ""
	return domain.LongVideoMethodHash(s)
}
func (a *Activities) longVideoCoverSpoolPath(run string) string {
	return filepath.Join(a.SpoolRoot, "long-video-cover-"+run+".json")
}
func (a *Activities) readLongVideoCoverSpool(run string, plan LongVideoCoverPlanV1) (out longVideoCoverSpool, found bool, e error) {
	path := a.longVideoCoverSpoolPath(run)
	info, e := os.Stat(path)
	if errors.Is(e, os.ErrNotExist) {
		return out, false, nil
	}
	if e != nil {
		return
	}
	if info.Size() > 240<<20 {
		return out, false, domain.E("long_video_cover_unverifiable", "封面保留原件超出预算")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		return
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return
	}
	e = validateLongVideoCoverSpool(plan, out)
	return out, e == nil, e
}
func (a *Activities) saveLongVideoCoverSpool(run string, plan LongVideoCoverPlanV1, s longVideoCoverSpool) error {
	if a.SpoolRoot == "" {
		return domain.E("long_video_cover_unavailable", "封面原件保存目录不可用")
	}
	if e := validateLongVideoCoverSpool(plan, s); e != nil {
		return e
	}
	if old, found, e := a.readLongVideoCoverSpool(run, plan); e != nil {
		return e
	} else if found {
		if !reflect.DeepEqual(old, s) {
			return domain.E("long_video_cover_unverifiable", "同一封面任务已有不同原件")
		}
		return nil
	}
	if e := os.MkdirAll(a.SpoolRoot, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(a.SpoolRoot, "long-video-cover-atomic-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	raw, e := json.Marshal(s)
	if e != nil {
		f.Close()
		return e
	}
	if len(raw) > 240<<20 {
		f.Close()
		return domain.E("long_video_cover_unverifiable", "封面完整原件超出预算")
	}
	if _, e = f.Write(raw); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), a.longVideoCoverSpoolPath(run))
}
