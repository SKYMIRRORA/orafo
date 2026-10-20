package domain

import (
	"bytes"
	"encoding/json"
	"strings"
)

// ClipVisual is per-usage, non-destructive intent. A nil visual means the legacy
// opaque contain/pad path; a neutral object is an explicitly transparent layer.
type ClipVisual struct {
	Version   int                `json:"version"`
	Crop      ClipVisualCrop     `json:"crop"`
	Position  ClipVisualPosition `json:"position"`
	ScaleBP   int                `json:"scaleBP"`
	OpacityBP int                `json:"opacityBP"`
}
type ClipVisualCrop struct {
	LeftBP   int `json:"leftBP"`
	TopBP    int `json:"topBP"`
	RightBP  int `json:"rightBP"`
	BottomBP int `json:"bottomBP"`
}
type ClipVisualPosition struct {
	XBP int `json:"xBP"`
	YBP int `json:"yBP"`
}
type ClipVisualRect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}
type ClipVisualSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}
type ClipVisualPoint struct {
	X int `json:"x"`
	Y int `json:"y"`
}
type ClipVisualGeometry struct {
	SourceWidth   int             `json:"sourceWidth"`
	SourceHeight  int             `json:"sourceHeight"`
	CropPixels    ClipVisualRect  `json:"cropPixels"`
	ScaledPixels  ClipVisualSize  `json:"scaledPixels"`
	OverlayPixels ClipVisualPoint `json:"overlayPixels"`
}

func DefaultClipVisual() ClipVisual {
	return ClipVisual{Version: 1, ScaleBP: 10000, OpacityBP: 10000}
}

func invalidClipVisual(message string) error { return E("invalid_clip_visual", message) }

func ClipVisualFrom(value any) (*ClipVisual, error) {
	if value == nil {
		return nil, nil
	}
	b, e := json.Marshal(value)
	if e != nil {
		return nil, invalidClipVisual("画面设置必须是完整的版本化对象或 null")
	}
	if bytes.Equal(b, []byte("null")) {
		return nil, nil
	}
	required := func(raw []byte, names ...string) error {
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || fields == nil || len(fields) != len(names) {
			return invalidClipVisual("画面设置必须明确提供全部字段，不能包含未知字段")
		}
		for _, name := range names {
			if v, ok := fields[name]; !ok || bytes.Equal(v, []byte("null")) {
				return invalidClipVisual("画面设置缺少有效字段：" + name)
			}
		}
		return nil
	}
	if e = required(b, "version", "crop", "position", "scaleBP", "opacityBP"); e != nil {
		return nil, e
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(b, &fields)
	if e = required(fields["crop"], "leftBP", "topBP", "rightBP", "bottomBP"); e != nil {
		return nil, e
	}
	if e = required(fields["position"], "xBP", "yBP"); e != nil {
		return nil, e
	}
	var v ClipVisual
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&v); e != nil {
		return nil, invalidClipVisual("画面参数必须为整数基点，不能包含不支持的字段")
	}
	if e = v.Validate(); e != nil {
		return nil, e
	}
	return &v, nil
}

func (v ClipVisual) Validate() error {
	if v.Version != 1 {
		return invalidClipVisual("画面设置仅支持版本 1")
	}
	for _, n := range []int{v.Crop.LeftBP, v.Crop.TopBP, v.Crop.RightBP, v.Crop.BottomBP} {
		if n < 0 || n > 9900 {
			return invalidClipVisual("每边裁切须在 0–99%")
		}
	}
	if v.Crop.LeftBP+v.Crop.RightBP >= 10000 || v.Crop.TopBP+v.Crop.BottomBP >= 10000 {
		return invalidClipVisual("左右及上下裁切之和必须分别小于 100%")
	}
	if v.Position.XBP < -10000 || v.Position.XBP > 10000 || v.Position.YBP < -10000 || v.Position.YBP > 10000 {
		return invalidClipVisual("水平和垂直偏移须在 -100–100%")
	}
	if v.ScaleBP < 2500 || v.ScaleBP > 40000 || v.OpacityBP < 0 || v.OpacityBP > 10000 {
		return invalidClipVisual("缩放须在 25–400%，不透明度须在 0–100%")
	}
	return nil
}

// ValidateClipVisualUse does not claim actual media probing. The compiler still
// verifies bytes, identity orientation, stream support, and allocation budgets.
func ValidateClipVisualUse(v *ClipVisual, kind, trackKind, mime string) error {
	if v == nil {
		return nil
	}
	if e := v.Validate(); e != nil {
		return e
	}
	if kind != "media" || (trackKind != "video" && trackKind != "image") || (!strings.HasPrefix(mime, "video/") && !strings.HasPrefix(mime, "image/")) {
		return invalidClipVisual("画面设置只能用于画面轨道上的图片或视频；请先明确还原原始画面")
	}
	return nil
}

// ResolveClipVisualGeometry uses a supported identity-oriented source space.
// Crop edges expand outwards to integral source pixels. Exact rational contain
// precedes scale; final dimensions round half-up. Position rounds floor(x+.5),
// including negative offsets. No chroma rounding or raster allocation occurs.
func ResolveClipVisualGeometry(v ClipVisual, sourceWidth, sourceHeight, outputWidth, outputHeight int) (ClipVisualGeometry, error) {
	var g ClipVisualGeometry
	if e := v.Validate(); e != nil {
		return g, e
	}
	for _, n := range []int{sourceWidth, sourceHeight, outputWidth, outputHeight} {
		if n < 1 || n > 16384 {
			return g, invalidClipVisual("画面几何尺寸须在 1–16384 像素")
		}
	}
	w, h, ow, oh := int64(sourceWidth), int64(sourceHeight), int64(outputWidth), int64(outputHeight)
	x0, y0 := w*int64(v.Crop.LeftBP)/10000, h*int64(v.Crop.TopBP)/10000
	x1, y1 := (w*int64(10000-v.Crop.RightBP)+9999)/10000, (h*int64(10000-v.Crop.BottomBP)+9999)/10000
	cw, ch := x1-x0, y1-y0
	if cw < 1 || ch < 1 {
		return g, invalidClipVisual("裁切后至少需要一个源像素")
	}
	fitN, fitD := ow, cw
	if oh*cw < ow*ch {
		fitN, fitD = oh, ch
	}
	roundSize := func(n int64) int64 {
		d := fitD * 10000
		return max(int64(1), (n*fitN*int64(v.ScaleBP)+d/2)/d)
	}
	sw, sh := roundSize(cw), roundSize(ch)
	floorDiv := func(n, d int64) int64 {
		q := n / d
		if n%d < 0 {
			q--
		}
		return q
	}
	x := floorDiv((ow-sw)*10000+2*int64(v.Position.XBP)*ow+10000, 20000)
	y := floorDiv((oh-sh)*10000+2*int64(v.Position.YBP)*oh+10000, 20000)
	g = ClipVisualGeometry{SourceWidth: sourceWidth, SourceHeight: sourceHeight, CropPixels: ClipVisualRect{int(x0), int(y0), int(cw), int(ch)}, ScaledPixels: ClipVisualSize{int(sw), int(sh)}, OverlayPixels: ClipVisualPoint{int(x), int(y)}}
	return g, nil
}
