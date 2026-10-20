package domain

import (
	"encoding/json"
	"math"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Comic documents remain properties of the original sequence/design/panel Entity.
// Part revisions are assigned only by the command transaction, including generic edits.
type ComicPropertiesV1 struct {
	Width      int             `json:"width,omitempty"`
	Height     int             `json:"height,omitempty"`
	Background string          `json:"background,omitempty"`
	Elements   []ComicLayerV1  `json:"elements,omitempty"`
	Comic      ComicDocumentV1 `json:"comic"`
}
type ComicDocumentV1 struct {
	SchemaVersion int              `json:"schemaVersion"`
	Role          string           `json:"role"`
	Book          *ComicBookV1     `json:"book,omitempty"`
	Page          *ComicPageV1     `json:"page,omitempty"`
	Panel         *ComicPanelV1    `json:"panel,omitempty"`
	PartRevisions map[string]int64 `json:"partRevisions"`
}
type ComicBookV1 struct {
	Format           string   `json:"format"`
	PageOrder        []string `json:"pageOrder"`
	ReadingDirection string   `json:"readingDirection"`
	MinimumFontPx    float64  `json:"minimumFontPx"`
	BleedPx          float64  `json:"bleedPx"`
	SafeInsetPx      float64  `json:"safeInsetPx"`
}
type ComicPageV1 struct {
	BookEntityID string   `json:"bookEntityId"`
	ReadingOrder []string `json:"readingOrder"`
}
type ComicPanelV1 struct {
	VisualAction string          `json:"visualAction"`
	ShotEntityID string          `json:"shotEntityId,omitempty"`
	Anchors      []ComicAnchorV1 `json:"anchors"`
}
type ComicPointV1 struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type ComicRectV1 struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}
type ComicImagePinV1 struct {
	TakeID  string `json:"takeId"`
	AssetID string `json:"assetId"`
	SHA256  string `json:"sha256"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}
type ComicAnchorV1 struct {
	ID              string          `json:"id"`
	SpeakerEntityID string          `json:"speakerEntityId"`
	SpeakerRevision int64           `json:"speakerRevision"`
	ImageLayerID    string          `json:"imageLayerId"`
	Source          ComicImagePinV1 `json:"source"`
	SourcePixel     ComicPointV1    `json:"sourcePixel"`
}
type ComicBalloonV1 struct {
	Shape        string         `json:"shape"`
	Points       []ComicPointV1 `json:"points,omitempty"`
	Radius       float64        `json:"radius"`
	Fill         string         `json:"fill"`
	Stroke       string         `json:"stroke"`
	StrokeWidth  float64        `json:"strokeWidth"`
	TextLayerIDs []string       `json:"textLayerIds"`
	Tail         *ComicTailV1   `json:"tail,omitempty"`
}
type ComicTailV1 struct {
	Kind     string         `json:"kind"`
	Points   []ComicPointV1 `json:"points"`
	AnchorID string         `json:"anchorId,omitempty"`
}
type ComicPlacementV1 struct {
	SourceEntityID string       `json:"sourceEntityId,omitempty"`
	SourceCrop     *ComicRectV1 `json:"sourceCrop,omitempty"`
	Empty          bool         `json:"empty"`
	ClipToFrame    bool         `json:"clipToFrame"`
	Fit            string       `json:"fit"`
	BorderColor    string       `json:"borderColor"`
	BorderWidth    float64      `json:"borderWidth"`
}
type ComicLayerV1 struct {
	ID            string            `json:"id"`
	Type          string            `json:"type"`
	X             float64           `json:"x"`
	Y             float64           `json:"y"`
	Width         float64           `json:"width"`
	Height        float64           `json:"height"`
	Opacity       float64           `json:"opacity"`
	Rotation      float64           `json:"rotation"`
	Hidden        bool              `json:"hidden,omitempty"`
	AssetID       string            `json:"assetId,omitempty"`
	ImageSource   *ComicImagePinV1  `json:"imageSource,omitempty"`
	Text          string            `json:"text,omitempty"`
	FontFamily    string            `json:"fontFamily,omitempty"`
	FontSize      float64           `json:"fontSize,omitempty"`
	FontWeight    int               `json:"fontWeight,omitempty"`
	LetterSpacing float64           `json:"letterSpacing,omitempty"`
	LineHeight    float64           `json:"lineHeight,omitempty"`
	Color         string            `json:"color,omitempty"`
	ComicRole     string            `json:"comicRole,omitempty"`
	Balloon       *ComicBalloonV1   `json:"balloon,omitempty"`
	Placement     *ComicPlacementV1 `json:"placement,omitempty"`
}

var comicColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var comicSHA = regexp.MustCompile(`^[0-9a-f]{64}$`)

func comicFont(v string) bool {
	switch v {
	case "sans-serif", "serif", "monospace", "Noto Sans CJK SC", "Noto Serif CJK SC":
		return true
	}
	return false
}
func comicBad() error {
	return E("invalid_argument", "漫画文档字段、身份、几何或局部引用无效")
}
func comicNum(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}
func comicText(v string, n int) bool {
	return utf8.ValidString(v) && utf8.RuneCountInString(v) <= n && !strings.ContainsRune(v, 0)
}
func ComicPropertiesFrom(raw any) (ComicPropertiesV1, bool, error) {
	var out ComicPropertiesV1
	row := DecodeRow(raw)
	if _, ok := row["comic"]; !ok {
		return out, false, nil
	}
	b, e := json.Marshal(raw)
	if e != nil {
		return out, true, comicBad()
	}
	if len(b) > 1024*1024 {
		return out, true, comicBad()
	}
	e = json.Unmarshal(b, &out)
	return out, true, e
}
func (p ComicPropertiesV1) Row() Row { return DecodeRow(p) }
func (p ComicPropertiesV1) Validate(kind string) error {
	d := p.Comic
	if d.SchemaVersion != 1 || d.PartRevisions == nil || len(d.PartRevisions) > 4096 {
		return comicBad()
	}
	for k, v := range d.PartRevisions {
		if !comicPartKey(k) || v < 1 || v > 9007199254740991 {
			return comicBad()
		}
	}
	switch d.Role {
	case "book":
		if kind != "sequence" || d.Book == nil || d.Page != nil || d.Panel != nil || p.Width != 0 || p.Height != 0 || p.Background != "" || len(p.Elements) != 0 {
			return comicBad()
		}
		b := d.Book
		if (b.Format != "page" && b.Format != "scroll") || (b.ReadingDirection != "ltr" && b.ReadingDirection != "rtl" && b.ReadingDirection != "vertical") || !comicNum(b.MinimumFontPx, 1, 300) || !comicNum(b.BleedPx, 0, 1000) || !comicNum(b.SafeInsetPx, 0, 1000) || len(b.PageOrder) > 72 || b.PageOrder == nil || !comicIDs(b.PageOrder) {
			return comicBad()
		}
		return nil
	case "page":
		if kind != "design" || d.Page == nil || d.Book != nil || d.Panel != nil || !ValidProjectRecipeID(d.Page.BookEntityID) || d.Page.ReadingOrder == nil || !comicIDs(d.Page.ReadingOrder) {
			return comicBad()
		}
	case "panel":
		if kind != "panel" || d.Panel == nil || d.Book != nil || d.Page != nil || !comicText(d.Panel.VisualAction, 2000) || d.Panel.Anchors == nil || len(d.Panel.Anchors) > 64 || (d.Panel.ShotEntityID != "" && !ValidProjectRecipeID(d.Panel.ShotEntityID)) {
			return comicBad()
		}
	default:
		return comicBad()
	}
	if p.Width < 1 || p.Height < 1 || p.Width > 8192 || p.Height > 8192 || int64(p.Width)*int64(p.Height) > 33554432 || (!comicColor.MatchString(p.Background) && p.Background != "transparent") || len(p.Elements) > 256 {
		return comicBad()
	}
	layers := map[string]ComicLayerV1{}
	placements := map[string]bool{}
	for _, l := range p.Elements {
		if !ValidProjectRecipeID(l.ID) || layers[l.ID].ID != "" || l.Validate() != nil {
			return comicBad()
		}
		layers[l.ID] = l
		if l.Type == "panel" {
			if d.Role != "page" {
				return comicBad()
			}
			placements[l.ID] = true
		}
	}
	if d.Role == "page" {
		if len(placements) != len(d.Page.ReadingOrder) {
			return comicBad()
		}
		for _, id := range d.Page.ReadingOrder {
			if !placements[id] {
				return comicBad()
			}
		}
	}
	anchors := map[string]bool{}
	if d.Panel != nil {
		for _, a := range d.Panel.Anchors {
			l, ok := layers[a.ImageLayerID]
			if !ValidProjectRecipeID(a.ID) || anchors[a.ID] || !ValidProjectRecipeID(a.SpeakerEntityID) || a.SpeakerRevision < 1 || !ok || l.Type != "image" || a.Source.Validate() != nil || !comicNum(a.SourcePixel.X, 0, float64(a.Source.Width)) || !comicNum(a.SourcePixel.Y, 0, float64(a.Source.Height)) {
				return comicBad()
			}
			anchors[a.ID] = true
		}
	}
	for _, l := range p.Elements {
		if l.Balloon != nil {
			for _, id := range l.Balloon.TextLayerIDs {
				if layers[id].Type != "text" {
					return comicBad()
				}
			}
			if l.Balloon.Tail != nil && l.Balloon.Tail.AnchorID != "" && !anchors[l.Balloon.Tail.AnchorID] {
				return comicBad()
			}
		}
	}
	return nil
}
func comicIDs(ids []string) bool {
	seen := map[string]bool{}
	for _, id := range ids {
		if !ValidProjectRecipeID(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}
func (p ComicImagePinV1) Validate() error {
	if !ValidProjectRecipeID(p.TakeID) || !ValidProjectRecipeID(p.AssetID) || !comicSHA.MatchString(p.SHA256) || p.Width < 1 || p.Height < 1 || int64(p.Width)*int64(p.Height) > 32000000 {
		return comicBad()
	}
	return nil
}
func (l ComicLayerV1) Validate() error {
	if !comicNum(l.X, -32768, 32768) || !comicNum(l.Y, -32768, 32768) || !comicNum(l.Width, 1, 32768) || !comicNum(l.Height, 1, 32768) || !comicNum(l.Opacity, 0, 1) || !comicNum(l.Rotation, -360, 360) {
		return comicBad()
	}
	if l.Type != "text" && (l.Text != "" || l.FontFamily != "" || l.FontSize != 0 || l.FontWeight != 0 || l.LetterSpacing != 0 || l.LineHeight != 0 || l.ComicRole != "") {
		return comicBad()
	}
	if l.Type != "image" && (l.AssetID != "" || l.ImageSource != nil) {
		return comicBad()
	}
	if l.Type != "balloon" && l.Balloon != nil || l.Type != "panel" && l.Placement != nil {
		return comicBad()
	}
	switch l.Type {
	case "image":
		if !ValidProjectRecipeID(l.AssetID) || l.Color != "" || l.ImageSource != nil && (l.ImageSource.Validate() != nil || l.ImageSource.AssetID != l.AssetID) {
			return comicBad()
		}
	case "rect":
		if !comicColor.MatchString(l.Color) {
			return comicBad()
		}
	case "text":
		if !comicText(l.Text, 4000) || !comicFont(l.FontFamily) || !comicNum(l.FontSize, 1, 300) || l.FontWeight < 100 || l.FontWeight > 900 || !comicNum(l.LetterSpacing, -20, 200) || !comicNum(l.LineHeight, .5, 4) || !comicColor.MatchString(l.Color) || (l.ComicRole != "dialogue" && l.ComicRole != "narration" && l.ComicRole != "sound-effect") {
			return comicBad()
		}
	case "panel":
		v := l.Placement
		if v == nil || l.Rotation != 0 || l.Color != "" || !comicColor.MatchString(v.BorderColor) || !comicNum(v.BorderWidth, 0, 100) || (v.Fit != "contain" && v.Fit != "crop") {
			return comicBad()
		}
		if v.Empty {
			if v.SourceEntityID != "" || v.SourceCrop != nil {
				return comicBad()
			}
		} else {
			if !ValidProjectRecipeID(v.SourceEntityID) {
				return comicBad()
			}
			if v.Fit == "crop" {
				if v.SourceCrop == nil {
					return comicBad()
				}
			} else if v.SourceCrop != nil {
				return comicBad()
			}
		}
		if v.SourceCrop != nil {
			r := v.SourceCrop
			if !comicNum(r.X, 0, 8192) || !comicNum(r.Y, 0, 8192) || !comicNum(r.Width, 1, 8192) || !comicNum(r.Height, 1, 8192) {
				return comicBad()
			}
		}
	case "balloon":
		b := l.Balloon
		if b == nil || l.Color != "" || !comicColor.MatchString(b.Fill) || !comicColor.MatchString(b.Stroke) || !comicNum(b.StrokeWidth, 0, 100) || !comicNum(b.Radius, 0, 1000) || len(b.TextLayerIDs) < 1 || len(b.TextLayerIDs) > 8 || !comicIDs(b.TextLayerIDs) {
			return comicBad()
		}
		if b.Shape == "polygon" {
			if len(b.Points) < 3 || len(b.Points) > 16 {
				return comicBad()
			}
		} else if (b.Shape != "ellipse" && b.Shape != "rounded-rect") || len(b.Points) > 0 {
			return comicBad()
		}
		for _, p := range b.Points {
			if !comicNum(p.X, 0, l.Width) || !comicNum(p.Y, 0, l.Height) {
				return comicBad()
			}
		}
		if b.Tail != nil {
			t := b.Tail
			n := map[string]int{"line": 2, "quadratic": 3, "cubic": 4}[t.Kind]
			if n == 0 || len(t.Points) != n || t.AnchorID != "" && !ValidProjectRecipeID(t.AnchorID) {
				return comicBad()
			}
			for _, p := range t.Points {
				if !comicNum(p.X, -32768, 32768) || !comicNum(p.Y, -32768, 32768) {
					return comicBad()
				}
			}
		}
	default:
		return comicBad()
	}
	return nil
}

// ComicParts separates local component identity from Entity identity. Deleted IDs
// stay in PartRevisions as tombstones, so reusing an ID cannot reset its ABA fence.
type comicMetadata struct {
	Width, Height int
	Background    string
	Comic         ComicDocumentV1
}

func comicPartKey(k string) bool {
	if k == "metadata" || k == "layerOrder" || k == "anchorOrder" || k == "readingOrder" || k == "pageOrder" {
		return true
	}
	for _, prefix := range []string{"layer:", "anchor:"} {
		if strings.HasPrefix(k, prefix) && ValidProjectRecipeID(strings.TrimPrefix(k, prefix)) {
			return true
		}
	}
	return false
}
func ComicParts(p ComicPropertiesV1) map[string]any {
	out := map[string]any{}
	d := p.Comic
	d.PartRevisions = nil
	if d.Panel != nil {
		q := *d.Panel
		q.Anchors = nil
		d.Panel = &q
		order := []string{}
		for _, a := range p.Comic.Panel.Anchors {
			out["anchor:"+a.ID] = a
			order = append(order, a.ID)
		}
		out["anchorOrder"] = order
	}
	if d.Page != nil {
		q := *d.Page
		q.ReadingOrder = nil
		d.Page = &q
		out["readingOrder"] = p.Comic.Page.ReadingOrder
	}
	if d.Book != nil {
		q := *d.Book
		q.PageOrder = nil
		d.Book = &q
		out["pageOrder"] = p.Comic.Book.PageOrder
	}
	out["metadata"] = comicMetadata{p.Width, p.Height, p.Background, d}
	order := []string{}
	for _, l := range p.Elements {
		out["layer:"+l.ID] = l
		order = append(order, l.ID)
	}
	if d.Role != "book" {
		out["layerOrder"] = order
	}
	return out
}
func NormalizeComicProperties(kind string, before any, after any) (Row, error) {
	old, had, e := ComicPropertiesFrom(before)
	if e != nil {
		return nil, e
	}
	next, has, e := ComicPropertiesFrom(after)
	if e != nil {
		return nil, e
	}
	if !has {
		if had {
			return nil, E("invalid_argument", "不能移除漫画格式而丢失可编辑组件")
		}
		return DecodeRow(after), nil
	}
	if e = next.Validate(kind); e != nil {
		return nil, e
	}
	if had {
		if old.Comic.Role != next.Comic.Role || !reflect.DeepEqual(old.Comic.PartRevisions, next.Comic.PartRevisions) {
			return nil, E("revision_conflict", "漫画部件修订只能由服务器从原版本递增")
		}
	} else if len(next.Comic.PartRevisions) != 0 {
		return nil, E("invalid_argument", "新漫画对象不能自签部件修订")
	}
	parts := ComicParts(next)
	previous := map[string]any{}
	revs := map[string]int64{}
	if had {
		previous = ComicParts(old)
		for k, v := range old.Comic.PartRevisions {
			revs[k] = v
		}
	}
	keys := map[string]bool{}
	for k := range parts {
		keys[k] = true
	}
	for k := range previous {
		keys[k] = true
	}
	for k := range keys {
		if !reflect.DeepEqual(parts[k], previous[k]) || revs[k] == 0 {
			revs[k]++
			if revs[k] > 9007199254740991 {
				return nil, comicBad()
			}
		}
	}
	next.Comic.PartRevisions = revs
	return next.Row(), nil
}

func (v *ComicPropertiesV1) UnmarshalJSON(raw []byte) error {
	type plain ComicPropertiesV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"comic"}); e != nil {
		return e
	}
	*v = ComicPropertiesV1(x)
	return nil
}

func (v *ComicDocumentV1) UnmarshalJSON(raw []byte) error {
	type plain ComicDocumentV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"schemaVersion", "role", "partRevisions"}); e != nil {
		return e
	}
	*v = ComicDocumentV1(x)
	return nil
}

func (v *ComicBookV1) UnmarshalJSON(raw []byte) error {
	type plain ComicBookV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"format", "pageOrder", "readingDirection", "minimumFontPx", "bleedPx", "safeInsetPx"}); e != nil {
		return e
	}
	*v = ComicBookV1(x)
	return nil
}

func (v *ComicPageV1) UnmarshalJSON(raw []byte) error {
	type plain ComicPageV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"bookEntityId", "readingOrder"}); e != nil {
		return e
	}
	*v = ComicPageV1(x)
	return nil
}

func (v *ComicPanelV1) UnmarshalJSON(raw []byte) error {
	type plain ComicPanelV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"visualAction", "anchors"}); e != nil {
		return e
	}
	*v = ComicPanelV1(x)
	return nil
}

func (v *ComicPointV1) UnmarshalJSON(raw []byte) error {
	type plain ComicPointV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"x", "y"}); e != nil {
		return e
	}
	*v = ComicPointV1(x)
	return nil
}

func (v *ComicRectV1) UnmarshalJSON(raw []byte) error {
	type plain ComicRectV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"x", "y", "width", "height"}); e != nil {
		return e
	}
	*v = ComicRectV1(x)
	return nil
}

func (v *ComicImagePinV1) UnmarshalJSON(raw []byte) error {
	type plain ComicImagePinV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"takeId", "assetId", "sha256", "width", "height"}); e != nil {
		return e
	}
	*v = ComicImagePinV1(x)
	return nil
}

func (v *ComicAnchorV1) UnmarshalJSON(raw []byte) error {
	type plain ComicAnchorV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"id", "speakerEntityId", "speakerRevision", "imageLayerId", "source", "sourcePixel"}); e != nil {
		return e
	}
	*v = ComicAnchorV1(x)
	return nil
}

func (v *ComicBalloonV1) UnmarshalJSON(raw []byte) error {
	type plain ComicBalloonV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"shape", "radius", "fill", "stroke", "strokeWidth", "textLayerIds"}); e != nil {
		return e
	}
	*v = ComicBalloonV1(x)
	return nil
}

func (v *ComicTailV1) UnmarshalJSON(raw []byte) error {
	type plain ComicTailV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"kind", "points"}); e != nil {
		return e
	}
	*v = ComicTailV1(x)
	return nil
}

func (v *ComicPlacementV1) UnmarshalJSON(raw []byte) error {
	type plain ComicPlacementV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"empty", "clipToFrame", "fit", "borderColor", "borderWidth"}); e != nil {
		return e
	}
	*v = ComicPlacementV1(x)
	return nil
}

func (v *ComicLayerV1) UnmarshalJSON(raw []byte) error {
	type plain ComicLayerV1
	var x plain
	if e := StrictFilmJSON(raw, &x, []string{"id", "type", "x", "y", "width", "height", "opacity", "rotation"}); e != nil {
		return e
	}
	*v = ComicLayerV1(x)
	return nil
}
