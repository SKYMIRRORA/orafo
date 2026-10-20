package domain

import (
	"encoding/json"
	"math"
	"strings"
	"unicode/utf8"
)

// DesignDocumentV1 is an immutable snapshot of the original editor's layer
// document. The live design entity remains editable; a clip explicitly pins a
// revision and digest instead of silently following another document version.
type DesignDocumentV1 struct {
	Width      int             `json:"width"`
	Height     int             `json:"height"`
	Background string          `json:"background"`
	Elements   []DesignLayerV1 `json:"elements"`
}
type DesignLayerV1 struct {
	ID            string         `json:"id"`
	Type          string         `json:"type"`
	X             float64        `json:"x"`
	Y             float64        `json:"y"`
	Width         float64        `json:"width"`
	Height        float64        `json:"height"`
	Opacity       float64        `json:"opacity"`
	Rotation      float64        `json:"rotation"`
	Text          *string        `json:"text,omitempty"`
	FontSize      *float64       `json:"fontSize,omitempty"`
	FontFamily    *string        `json:"fontFamily,omitempty"`
	FontWeight    *int           `json:"fontWeight,omitempty"`
	LetterSpacing *float64       `json:"letterSpacing,omitempty"`
	LineHeight    *float64       `json:"lineHeight,omitempty"`
	Color         *string        `json:"color,omitempty"`
	TextAlign     *string        `json:"textAlign,omitempty"`
	AssetID       *string        `json:"assetId,omitempty"`
	URL           *string        `json:"url,omitempty"`
	Hidden        *bool          `json:"hidden,omitempty"`
	BrandRef      *BrandLayerRef `json:"brandRef,omitempty"`
}

func designNumber(v float64, min, max float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= min && v <= max
}
func designText(v string, max int) bool { return utf8.ValidString(v) && len(v) <= max }
func (v DesignDocumentV1) Validate() error {
	if v.Width < 16 || v.Height < 16 || v.Width > 8192 || v.Height > 8192 || int64(v.Width)*int64(v.Height) > 33554432 || v.Background == "" || !designText(v.Background, 1000) || v.Elements == nil || len(v.Elements) > 10000 {
		return graphicInvalid()
	}
	seen := map[string]bool{}
	for _, l := range v.Elements {
		if l.ID == "" || !designText(l.ID, 1000) || seen[l.ID] || !designNumber(l.X, -1e7, 1e7) || !designNumber(l.Y, -1e7, 1e7) || !designNumber(l.Width, .001, 1e6) || !designNumber(l.Height, .001, 1e6) || !designNumber(l.Opacity, 0, 1) || !designNumber(l.Rotation, -360000, 360000) {
			return graphicInvalid()
		}
		seen[l.ID] = true
		for _, n := range []struct {
			value    *float64
			min, max float64
		}{{l.FontSize, 1, 30000}, {l.LetterSpacing, -20, 200}, {l.LineHeight, .5, 4}} {
			if n.value != nil && !designNumber(*n.value, n.min, n.max) {
				return graphicInvalid()
			}
		}
		if l.FontWeight != nil && (*l.FontWeight < 100 || *l.FontWeight > 900) {
			return graphicInvalid()
		}
		for _, s := range []*string{l.FontFamily, l.Color, l.URL, l.AssetID} {
			if s != nil && !designText(*s, 1000) {
				return graphicInvalid()
			}
		}
		if l.Text != nil && !designText(*l.Text, 1024*1024) {
			return graphicInvalid()
		}
		if l.TextAlign != nil && *l.TextAlign != "left" && *l.TextAlign != "center" && *l.TextAlign != "right" {
			return graphicInvalid()
		}
		switch l.Type {
		case "text", "rect":
			if l.AssetID != nil || l.URL != nil || l.BrandRef != nil {
				return graphicInvalid()
			}
		case "image":
			if l.AssetID == nil || !ValidProjectRecipeID(*l.AssetID) || l.URL == nil || *l.URL != "/api/v1/assets/"+*l.AssetID+"/file" {
				return graphicInvalid()
			}
			if l.BrandRef != nil && (l.Opacity != 1 || l.Rotation != 0) {
				return graphicInvalid()
			}
		default:
			return graphicInvalid()
		}
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) > 1024*1024 {
		return graphicInvalid()
	}
	return nil
}
func (v *DesignDocumentV1) UnmarshalJSON(raw []byte) error {
	type plain DesignDocumentV1
	var next plain
	if StrictFilmJSON(raw, &next, []string{"width", "height", "background", "elements"}) != nil {
		return graphicInvalid()
	}
	value := DesignDocumentV1(next)
	if err := value.Validate(); err != nil {
		return err
	}
	*v = value
	return nil
}
func (v *DesignLayerV1) UnmarshalJSON(raw []byte) error {
	type plain DesignLayerV1
	var next plain
	if StrictFilmJSON(raw, &next, []string{"id", "type", "x", "y", "width", "height", "opacity", "rotation"}) != nil {
		return graphicInvalid()
	}
	// Explicit null cannot be confused with an omitted optional editor property.
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	for _, b := range fields {
		if strings.TrimSpace(string(b)) == "null" {
			return graphicInvalid()
		}
	}
	*v = DesignLayerV1(next)
	return nil
}

type GraphicDesignReferenceV1 struct {
	EntityID       string           `json:"entityId"`
	Revision       int64            `json:"revision"`
	DocumentDigest string           `json:"documentDigest"`
	Document       DesignDocumentV1 `json:"document"`
}
type GraphicClipV1 struct {
	Version         int                       `json:"version"`
	MotionModel     string                    `json:"motionModel"`
	Design          GraphicDesignReferenceV1  `json:"design"`
	TitleLayerID    string                    `json:"titleLayerId"`
	SubtitleLayerID string                    `json:"subtitleLayerId"`
	Timing          GraphicTimingV1           `json:"timing"`
	Anchor          GraphicAnchorV1           `json:"anchor"`
	Resolution      GraphicAnchorResolutionV1 `json:"resolution"`
}

// Each original appears once per graphic usage, even when several layers reuse
// it. Layer order remains inside the complete frozen document digest.
func GraphicImageAssetIDsV1(g GraphicClipV1) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, layer := range g.Design.Document.Elements {
		if layer.AssetID != nil && !seen[*layer.AssetID] {
			seen[*layer.AssetID] = true
			out = append(out, *layer.AssetID)
		}
	}
	return out
}

func (v GraphicClipV1) Validate() error {
	if v.Version != 1 || v.MotionModel != GraphicMotionModelV1 || !ValidProjectRecipeID(v.Design.EntityID) || !graphicTick(v.Design.Revision, 1) || v.Design.Document.Validate() != nil || v.Design.DocumentDigest != RenderDigest(v.Design.Document) || v.TitleLayerID == "" || v.SubtitleLayerID == "" || v.TitleLayerID == v.SubtitleLayerID {
		return graphicInvalid()
	}
	title, subtitle := false, false
	for _, l := range v.Design.Document.Elements {
		if l.ID == v.TitleLayerID && l.Type == "text" && l.Text != nil && strings.TrimSpace(*l.Text) != "" {
			title = true
		}
		if l.ID == v.SubtitleLayerID && l.Type == "text" {
			subtitle = true
		}
	}
	if !title || !subtitle {
		return E("graphic_text_slots_changed", "包装文字层已变化，请重新选择完整图层")
	}
	if _, err := v.Timing.Phases(); err != nil {
		return err
	}
	if err := v.Anchor.Validate(); err != nil {
		return err
	}
	if v.Timing.MinimumHoldTick < 1000 {
		return E("graphic_duration_too_short", "此包装至少保留一秒完整保持段")
	}
	if !graphicTick(v.Resolution.StartTick, 0) || v.Resolution.StartTick > graphicMaxSafeTick-v.Timing.DurationTick || !designText(v.Resolution.Reason, 4096) {
		return graphicInvalid()
	}
	switch v.Resolution.State {
	case "resolved":
		if v.Resolution.Reason != "" {
			return graphicInvalid()
		}
	case "orphaned", "needs-review", "invalid":
		if v.Resolution.Reason == "" || v.Anchor.Source == nil || v.Resolution.StartTick != v.Anchor.Source.LastResolvedStartTick {
			return graphicInvalid()
		}
	default:
		return graphicInvalid()
	}
	if v.Anchor.Absolute != nil && v.Resolution.StartTick != v.Anchor.Absolute.StartTick {
		return graphicInvalid()
	}
	if v.Anchor.Source != nil && v.Resolution.StartTick != v.Anchor.Source.LastResolvedStartTick {
		return graphicInvalid()
	}
	return nil
}
func GraphicClipFrom(value any) (*GraphicClipV1, error) {
	if value == nil {
		return nil, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, graphicInvalid()
	}
	if string(raw) == "null" {
		return nil, nil
	}
	var v GraphicClipV1
	if StrictFilmJSON(raw, &v, []string{"version", "motionModel", "design", "titleLayerId", "subtitleLayerId", "timing", "anchor", "resolution"}) != nil {
		return nil, graphicInvalid()
	}
	var parts map[string]json.RawMessage
	_ = json.Unmarshal(raw, &parts)
	if graphicExact(parts["design"], []string{"entityId", "revision", "documentDigest", "document"}) != nil || graphicExact(parts["timing"], []string{"version", "timebase", "durationTick", "entryTick", "exitTick", "minimumHoldTick"}) != nil || graphicExact(parts["resolution"], []string{"state", "startTick", "sourceRevisionChanged", "usageRevisionChanged"}, "reason") != nil {
		return nil, graphicInvalid()
	}
	if err = v.Validate(); err != nil {
		return nil, err
	}
	return &v, nil
}

const GraphicClipApplyCommandV1 = "graphic.clip.apply"

type GraphicClipApplyV1 struct {
	Version         int              `json:"version"`
	ClipID          string           `json:"clipId"`
	DesignEntityID  string           `json:"designEntityId"`
	Title           string           `json:"title"`
	TrackID         string           `json:"trackId"`
	CreateTrack     bool             `json:"createTrack,omitempty"`
	TitleLayerID    string           `json:"titleLayerId"`
	SubtitleLayerID string           `json:"subtitleLayerId"`
	Document        DesignDocumentV1 `json:"document"`
	Timing          GraphicTimingV1  `json:"timing"`
	Anchor          GraphicAnchorV1  `json:"anchor"`
}

func DecodeGraphicClipApplyV1(raw []byte) (GraphicClipApplyV1, error) {
	var v GraphicClipApplyV1
	if StrictFilmJSON(raw, &v, []string{"version", "clipId", "designEntityId", "title", "trackId", "titleLayerId", "subtitleLayerId", "document", "timing", "anchor"}) != nil {
		return v, graphicInvalid()
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	if flag, present := fields["createTrack"]; present && strings.TrimSpace(string(flag)) != "true" {
		return v, graphicInvalid()
	}
	if v.CreateTrack && (v.TrackID == v.ClipID || v.TrackID == v.DesignEntityID) {
		return v, graphicInvalid()
	}
	if graphicExact(fields["timing"], []string{"version", "timebase", "durationTick", "entryTick", "exitTick", "minimumHoldTick"}) != nil {
		return v, graphicInvalid()
	}
	if v.Version != 1 || !ValidProjectRecipeID(v.ClipID) || !ValidProjectRecipeID(v.DesignEntityID) || !ValidProjectRecipeID(v.TrackID) || v.ClipID == v.DesignEntityID || strings.TrimSpace(v.Title) == "" || !designText(v.Title, 1000) || v.Document.Validate() != nil {
		return v, graphicInvalid()
	}
	if _, e := v.Timing.Phases(); e != nil {
		return v, e
	}
	if v.Timing.MinimumHoldTick < 1000 {
		return v, E("graphic_duration_too_short", "此包装至少保留一秒完整保持段")
	}
	if e := v.Anchor.Validate(); e != nil {
		return v, e
	}
	return v, nil
}
