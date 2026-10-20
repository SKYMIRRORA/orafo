package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/draw"
	"image/png"

	"orafo/internal/domain"
)

// Retains a crop at native source pixel resolution. Original frame bytes stay
// immutable and the Canvas layer uses the original clip's resolved geometry.
type LongVideoCoverCropV1 struct {
	SchemaVersion     int                       `json:"schemaVersion"`
	SourceFrameSHA256 string                    `json:"sourceFrameSHA256"`
	Visual            domain.ClipVisual         `json:"visual"`
	Geometry          domain.ClipVisualGeometry `json:"geometry"`
	OutputWidth       int                       `json:"outputWidth"`
	OutputHeight      int                       `json:"outputHeight"`
	SHA256            string                    `json:"sha256"`
	Size              int                       `json:"size"`
	PNG               []byte                    `json:"-"`
}

func CropLongVideoCoverFrame(frame LongVideoCoverFrameV1, visual domain.ClipVisual, width, height int) (out LongVideoCoverCropV1, err error) {
	if frame.SchemaVersion != 1 || len(frame.PNG) < 1 || len(frame.PNG) > 32<<20 || frame.Size != len(frame.PNG) || width < 160 || height < 160 || width > 3840 || height > 3840 {
		return out, domain.E("long_video_cover_invalid", "封面原帧或画布尺寸无效")
	}
	sum := sha256.Sum256(frame.PNG)
	if hex.EncodeToString(sum[:]) != frame.SHA256 {
		return out, domain.E("long_video_source_changed", "封面原帧完整字节已变化")
	}
	config, e := png.DecodeConfig(bytes.NewReader(frame.PNG))
	if e != nil || config.Width != frame.Width || config.Height != frame.Height || int64(config.Width)*int64(config.Height) > 32000000 {
		return out, domain.E("long_video_cover_invalid", "封面原帧像素预算无效")
	}
	geometry, e := domain.ResolveClipVisualGeometry(visual, frame.Width, frame.Height, width, height)
	if e != nil {
		return out, e
	}
	source, e := png.Decode(bytes.NewReader(frame.PNG))
	if e != nil {
		return out, e
	}
	rect := geometry.CropPixels
	cropped := image.NewNRGBA(image.Rect(0, 0, rect.Width, rect.Height))
	draw.Draw(cropped, cropped.Bounds(), source, image.Pt(rect.X, rect.Y), draw.Src)
	var raw boundedOutput
	raw.limit = 32 << 20
	if e = png.Encode(&raw, cropped); e != nil {
		return out, e
	}
	digest := sha256.Sum256(raw.Bytes())
	out = LongVideoCoverCropV1{SchemaVersion: 1, SourceFrameSHA256: frame.SHA256, Visual: visual, Geometry: geometry, OutputWidth: width, OutputHeight: height, SHA256: hex.EncodeToString(digest[:]), Size: raw.Len(), PNG: append([]byte(nil), raw.Bytes()...)}
	return out, nil
}
