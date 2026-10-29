package domain

import (
	"encoding/json"
	"math"
)

const LayerAnimationEngineV1 = "orafo-design-layer-linear-frames-v1"

type LayerAnimationKeyframeV1 struct {
	Tick     int64   `json:"tick"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Rotation float64 `json:"rotation"`
	Opacity  float64 `json:"opacity"`
}
type LayerAnimationTrackV1 struct {
	LayerID   string                     `json:"layerId"`
	Keyframes []LayerAnimationKeyframeV1 `json:"keyframes"`
}
type LayerAnimationRequestV1 struct {
	SchemaVersion  int                     `json:"schemaVersion"`
	OperationID    string                  `json:"operationId"`
	BranchID       string                  `json:"branchId"`
	DesignEntityID string                  `json:"designEntityId"`
	DesignRevision int64                   `json:"designRevision"`
	DesignDigest   string                  `json:"designDigest"`
	DurationTick   int64                   `json:"durationTick"`
	FPS            int                     `json:"fps"`
	Tracks         []LayerAnimationTrackV1 `json:"tracks"`
}
type LayerAnimationAssetPinV1 struct {
	AssetID  string `json:"assetId"`
	SHA256   string `json:"sha256"`
	MIMEType string `json:"mimeType"`
	Size     int64  `json:"size"`
}
type LayerAnimationSpecV1 struct {
	Request       LayerAnimationRequestV1    `json:"request"`
	Design        DesignDocumentV1           `json:"design"`
	Assets        []LayerAnimationAssetPinV1 `json:"assets"`
	ProfileDigest string                     `json:"profileDigest"`
}
type LayerAnimationOutputV1 struct {
	AssetID string `json:"assetId"`
	TakeID  string `json:"takeId"`
	SHA256  string `json:"sha256"`
	Bytes   int64  `json:"bytes"`
	URL     string `json:"url"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Frames  int    `json:"frames"`
	FPS     int    `json:"fps"`
}
type LayerAnimationRunV1 struct {
	SchemaVersion int                     `json:"schemaVersion"`
	ID            string                  `json:"id"`
	ProjectID     string                  `json:"projectId"`
	BranchID      string                  `json:"branchId"`
	WorkspaceID   string                  `json:"workspaceId"`
	ActorID       string                  `json:"actorId"`
	State         string                  `json:"state"`
	Digest        string                  `json:"digest"`
	Spec          LayerAnimationSpecV1    `json:"spec"`
	Output        *LayerAnimationOutputV1 `json:"output,omitempty"`
	Error         string                  `json:"error,omitempty"`
}
type LayerAnimationDesignV1 struct {
	EntityID  string            `json:"entityId"`
	Title     string            `json:"title"`
	Revision  int64             `json:"revision"`
	Digest    string            `json:"digest,omitempty"`
	Document  *DesignDocumentV1 `json:"document,omitempty"`
	Available bool              `json:"available"`
	Reason    string            `json:"reason"`
}

func (v *LayerAnimationKeyframeV1) UnmarshalJSON(raw []byte) error {
	type plain LayerAnimationKeyframeV1
	var next plain
	if StrictFilmJSON(raw, &next, []string{"tick", "x", "y", "rotation", "opacity"}) != nil {
		return E("animation_invalid", "关键帧必须明确包含时点、位置、旋转和透明度")
	}
	*v = LayerAnimationKeyframeV1(next)
	return nil
}
func (v *LayerAnimationTrackV1) UnmarshalJSON(raw []byte) error {
	type plain LayerAnimationTrackV1
	var next plain
	if StrictFilmJSON(raw, &next, []string{"layerId", "keyframes"}) != nil {
		return E("animation_invalid", "动画轨道字段无效")
	}
	*v = LayerAnimationTrackV1(next)
	return nil
}
func (v *LayerAnimationRequestV1) UnmarshalJSON(raw []byte) error {
	type plain LayerAnimationRequestV1
	var next plain
	if StrictFilmJSON(raw, &next, []string{"schemaVersion", "operationId", "branchId", "designEntityId", "designRevision", "designDigest", "durationTick", "fps", "tracks"}) != nil {
		return E("animation_invalid", "动画请求字段不完整或重复")
	}
	*v = LayerAnimationRequestV1(next)
	return nil
}

var _ json.Unmarshaler = (*LayerAnimationRequestV1)(nil)

func (r LayerAnimationRequestV1) Validate(doc DesignDocumentV1) error {
	bad := func() error { return E("animation_invalid", "画板动画的来源、时码或逐层关键帧无效") }
	if r.SchemaVersion != 1 || !ValidID(r.OperationID) || !ValidID(r.BranchID) || !ValidID(r.DesignEntityID) || r.DesignRevision < 1 || !ValidSHA256(r.DesignDigest) || r.DesignDigest != RenderDigest(doc) || doc.Validate() != nil {
		return bad()
	}
	// This bounded local method is a layer animation, not character rigging or lip sync.
	if doc.Width > 1920 || doc.Height > 1920 || doc.Width*doc.Height > 2073600 || doc.Width%2 != 0 || doc.Height%2 != 0 || len(doc.Elements) > 64 || r.DurationTick < 100 || r.DurationTick > 5000 || (r.FPS != 12 && r.FPS != 24) || r.DurationTick*int64(r.FPS)%1000 != 0 || len(r.Tracks) < 1 || len(r.Tracks) > 16 {
		return bad()
	}
	layers := map[string]DesignLayerV1{}
	for _, l := range doc.Elements {
		layers[l.ID] = l
	}
	seen := map[string]bool{}
	for _, track := range r.Tracks {
		layer, ok := layers[track.LayerID]
		if !ok || seen[track.LayerID] || layer.BrandRef != nil || len(track.Keyframes) < 2 || len(track.Keyframes) > 32 {
			return bad()
		}
		seen[track.LayerID] = true
		for i, k := range track.Keyframes {
			if k.Tick < 0 || k.Tick > r.DurationTick || (i == 0 && k.Tick != 0) || (i == len(track.Keyframes)-1 && k.Tick != r.DurationTick) || (i > 0 && k.Tick <= track.Keyframes[i-1].Tick) || !designNumber(k.X, -12800, 12800) || !designNumber(k.Y, -12800, 12800) || !designNumber(k.Rotation, -3600, 3600) || !designNumber(k.Opacity, 0, 1) {
				return bad()
			}
		}
	}
	return nil
}

// Frame samples exact frame indices. Playback and export use this same linear
// interpolation; no requestAnimationFrame clock or browser easing enters it.
func (r LayerAnimationRequestV1) Frame(doc DesignDocumentV1, frame int) (DesignDocumentV1, error) {
	if err := r.Validate(doc); err != nil {
		return DesignDocumentV1{}, err
	}
	if frame < 0 || frame >= int(r.DurationTick*int64(r.FPS)/1000) {
		return DesignDocumentV1{}, E("animation_invalid", "动画帧序号越界")
	}
	out := doc
	out.Elements = append([]DesignLayerV1{}, doc.Elements...)
	byID := map[string]int{}
	for i, l := range out.Elements {
		byID[l.ID] = i
	}
	tick := float64(frame) * 1000 / float64(r.FPS)
	for _, track := range r.Tracks {
		a, b := track.Keyframes[0], track.Keyframes[len(track.Keyframes)-1]
		for i := 1; i < len(track.Keyframes); i++ {
			if float64(track.Keyframes[i].Tick) >= tick {
				a, b = track.Keyframes[i-1], track.Keyframes[i]
				break
			}
		}
		t := math.Max(0, math.Min(1, (tick-float64(a.Tick))/float64(b.Tick-a.Tick)))
		layer := &out.Elements[byID[track.LayerID]]
		layer.X = a.X + (b.X-a.X)*t
		layer.Y = a.Y + (b.Y-a.Y)*t
		layer.Rotation = a.Rotation + (b.Rotation-a.Rotation)*t
		layer.Opacity = a.Opacity + (b.Opacity-a.Opacity)*t
	}
	return out, nil
}
