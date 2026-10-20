package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

type BrandAssetRef struct {
	AssetID   string `json:"assetId"`
	ProjectID string `json:"projectId"`
	SHA256    string `json:"sha256"`
	MIME      string `json:"mimeType"`
	Bytes     int64  `json:"bytes"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}
type BrandClearSpace struct {
	Top    int `json:"top"`
	Right  int `json:"right"`
	Bottom int `json:"bottom"`
	Left   int `json:"left"`
}
type BrandLogo struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Purpose        string          `json:"purpose"`
	Original       BrandAssetRef   `json:"original"`
	Composition    *BrandAssetRef  `json:"composition,omitempty"`
	MinimumWidth   int             `json:"minimumWidthPx"`
	MinimumPrintMM float64         `json:"minimumPrintMm"`
	ClearSpace     BrandClearSpace `json:"clearSpace"`
	Notes          string          `json:"notes"`
}
type BrandColor struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Hex   string `json:"hex"`
	Notes string `json:"notes"`
}
type BrandFont struct {
	ID          string `json:"id"`
	Role        string `json:"role"`
	Family      string `json:"family"`
	SourceURL   string `json:"sourceUrl"`
	LicenseNote string `json:"licenseNote"`
	FontID      string `json:"fontId,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
}
type BrandRule struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Reason string `json:"reason"`
}
type BrandDocument struct {
	Version     int          `json:"version"`
	Logos       []BrandLogo  `json:"logos"`
	Colors      []BrandColor `json:"colors"`
	Fonts       []BrandFont  `json:"fonts"`
	Tone        string       `json:"tone"`
	Recommended string       `json:"recommended"`
	Avoid       string       `json:"avoid"`
	Prohibited  []BrandRule  `json:"prohibited"`
	RightsNotes string       `json:"rightsNotes"`
}
type BrandLocalAsset struct {
	SourceAssetID string `json:"sourceAssetId"`
	AssetID       string `json:"assetId"`
	SHA256        string `json:"sha256"`
}
type BrandPinnedVersion struct {
	RevisionID      string            `json:"revisionId"`
	Number          int64             `json:"number"`
	Name            string            `json:"name"`
	Hash            string            `json:"hash"`
	SourceProjectID string            `json:"sourceProjectId"`
	Body            BrandDocument     `json:"body"`
	Assets          []BrandLocalAsset `json:"assets"`
}
type BrandPin struct {
	Version           int                  `json:"version"`
	KitID             string               `json:"kitId"`
	CurrentRevisionID string               `json:"currentRevisionId"`
	Versions          []BrandPinnedVersion `json:"versions"`
	SourceAudit       bool                 `json:"sourceAudit"`
	SourceWorkspaceID string               `json:"sourceWorkspaceId"`
}
type BrandLayerRef struct {
	KitID         string `json:"kitId"`
	RevisionID    string `json:"revisionId"`
	RevisionHash  string `json:"revisionHash"`
	VariantID     string `json:"variantId"`
	SourceAssetID string `json:"sourceAssetId"`
	AssetID       string `json:"assetId"`
	SHA256        string `json:"sha256"`
}

var brandHex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func BrandHash(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func ValidSHA256(v string) bool {
	b, e := hex.DecodeString(v)
	return e == nil && len(b) == 32 && v == strings.ToLower(v)
}
func brandText(v string, n int) bool {
	return utf8.ValidString(v) && utf8.RuneCountInString(v) <= n && !strings.ContainsRune(v, 0)
}
func ValidateBrandAsset(a BrandAssetRef) error {
	if !ValidID(a.AssetID) || !ValidID(a.ProjectID) || !ValidSHA256(a.SHA256) || a.Bytes <= 0 || a.Bytes > 50<<20 {
		return E("invalid_argument", "品牌原件身份、大小或校验值无效")
	}
	if a.MIME != "image/png" && a.MIME != "image/jpeg" && a.MIME != "image/svg+xml" {
		return E("unsupported_format", "品牌原件仅支持PNG、JPEG及SVG附件")
	}
	if a.MIME != "image/svg+xml" && (a.Width < 1 || a.Height < 1 || int64(a.Width)*int64(a.Height) > 32000000) {
		return E("invalid_argument", "标识原件尺寸无效")
	}
	return nil
}
func ValidateBrand(d BrandDocument) error {
	if d.Version != 1 || len(d.Logos) > 40 || len(d.Colors) > 40 || len(d.Fonts) > 20 || len(d.Prohibited) > 100 {
		return E("invalid_argument", "品牌包版本或条目数量超出范围")
	}
	ids := map[string]bool{}
	id := func(v string) bool {
		if !ValidID(v) || ids[v] {
			return false
		}
		ids[v] = true
		return true
	}
	for _, s := range []string{d.Tone, d.Recommended, d.Avoid, d.RightsNotes} {
		if !brandText(s, 4000) {
			return E("invalid_argument", "品牌说明最多4000字符")
		}
	}
	for _, l := range d.Logos {
		if !id(l.ID) || strings.TrimSpace(l.Name) == "" || !brandText(l.Name, 120) || !brandText(l.Notes, 2000) || l.MinimumWidth < 1 || l.MinimumWidth > 8192 || math.IsNaN(l.MinimumPrintMM) || l.MinimumPrintMM < 0 || l.MinimumPrintMM > 1000 {
			return E("invalid_argument", "标识名称、尺寸或身份无效")
		}
		switch l.Purpose {
		case "primary", "mono", "light", "dark", "custom":
		default:
			return E("invalid_argument", "标识用途无效")
		}
		if e := ValidateBrandAsset(l.Original); e != nil {
			return e
		}
		if l.Composition != nil {
			if e := ValidateBrandAsset(*l.Composition); e != nil {
				return e
			}
			if l.Composition.MIME != "image/png" {
				return E("unsupported_format", "合成变体须是受检PNG")
			}
		}
		for _, n := range []int{l.ClearSpace.Top, l.ClearSpace.Right, l.ClearSpace.Bottom, l.ClearSpace.Left} {
			if n < 0 || n > 20000 {
				return E("invalid_argument", "留白需为原件画框高度0–200%的整数万分比")
			}
		}
	}
	for _, c := range d.Colors {
		if !id(c.ID) || strings.TrimSpace(c.Name) == "" || !brandText(c.Name, 120) || !brandHex.MatchString(c.Hex) || !brandText(c.Notes, 2000) {
			return E("invalid_argument", "品牌色名称或HEX无效")
		}
	}
	for _, f := range d.Fonts {
		if !id(f.ID) || strings.TrimSpace(f.Family) == "" || !brandText(f.Family, 120) || !brandText(f.Role, 120) || !brandText(f.LicenseNote, 2000) || !brandText(f.SourceURL, 2000) {
			return E("invalid_argument", "字体引用无效")
		}
		if f.SourceURL != "" {
			u, e := url.Parse(f.SourceURL)
			if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
				return E("invalid_argument", "字体来源只能是无凭据HTTPS链接")
			}
		}
		if f.FontID != "" && (f.FontID != "noto-sans-sc-v1" && f.FontID != "noto-serif-sc-v1" || !ValidSHA256(f.SHA256)) {
			return E("invalid_argument", "部署字体引用无效")
		}
		if f.FontID == "" && f.SHA256 != "" {
			return E("invalid_argument", "仅引用字体不能伪造可用文件校验值")
		}
	}
	for _, r := range d.Prohibited {
		if !id(r.ID) || (r.Kind != "literal" && r.Kind != "policy") || strings.TrimSpace(r.Text) == "" || !brandText(r.Text, 1000) || !brandText(r.Reason, 2000) {
			return E("invalid_argument", "禁用项类型或正文无效")
		}
	}
	return nil
}
func BrandComposition(l BrandLogo) (BrandAssetRef, error) {
	if l.Composition != nil {
		return *l.Composition, nil
	}
	if l.Original.MIME == "image/png" {
		return l.Original, nil
	}
	return BrandAssetRef{}, E("missing_composition", "缺可合成PNG变体；原件仍可保存和下载")
}
func BrandGeometry(l BrandLogo, a BrandAssetRef, layer Row, board Row) error {
	for _, k := range []string{"x", "y", "width", "height", "rotation", "opacity"} {
		switch layer[k].(type) {
		case float64, float32, int, int64, json.Number:
		default:
			return E("invalid_argument", "品牌图层坐标与外观参数必须是数字")
		}
	}
	x, y, w, h := Number(layer, "x"), Number(layer, "y"), Number(layer, "width"), Number(layer, "height")
	for _, n := range []float64{x, y, w, h} {
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return E("invalid_argument", "标识坐标无效")
		}
	}
	if w < float64(l.MinimumWidth) || math.Abs(w*float64(a.Height)-h*float64(a.Width)) > 0.01 {
		return E("brand_geometry", "标识须保持原件比例且满足最小输出宽度")
	}
	if Number(layer, "rotation") != 0 || Number(layer, "opacity") != 1 || String(layer, "type") != "image" {
		return E("brand_geometry", "品牌图层必须保留原色、比例、100%不透明度且不旋转")
	}
	for _, k := range []string{"color", "filter", "crop", "mask", "flipX", "flipY"} {
		if _, ok := layer[k]; ok {
			return E("brand_geometry", "品牌图层不支持裁切、调色或滤镜")
		}
	}
	top, right, bottom, left := h*float64(l.ClearSpace.Top)/10000, h*float64(l.ClearSpace.Right)/10000, h*float64(l.ClearSpace.Bottom)/10000, h*float64(l.ClearSpace.Left)/10000
	if x-left < 0 || y-top < 0 || x+w+right > Number(board, "width") || y+h+bottom > Number(board, "height") {
		return E("brand_clear_space", fmt.Sprintf("标识超出画布留白范围（上%.2f/右%.2f/下%.2f/左%.2f输出像素）", top, right, bottom, left))
	}
	elements, _ := board["elements"].([]any)
	logoIndex := len(elements)
	for i, v := range elements {
		if DecodeRow(v)["id"] == layer["id"] {
			logoIndex = i
			break
		}
	}
	for index, v := range elements {
		e := DecodeRow(v)
		if e["id"] == layer["id"] || e["hidden"] == true {
			continue
		}
		// A full-frame layer beneath the logo is an explicit background. This
		// says nothing about objects inside its pixels or automatic contrast.
		if index < logoIndex && (e["type"] == "image" || e["type"] == "rect") && math.Mod(Number(e, "rotation"), 360) == 0 && Number(e, "x") <= 0 && Number(e, "y") <= 0 && Number(e, "x")+Number(e, "width") >= Number(board, "width") && Number(e, "y")+Number(e, "height") >= Number(board, "height") {
			continue
		}
		angle := Number(e, "rotation") * math.Pi / 180
		ew, eh := Number(e, "width"), Number(e, "height")
		rw, rh := math.Abs(math.Cos(angle))*ew+math.Abs(math.Sin(angle))*eh, math.Abs(math.Sin(angle))*ew+math.Abs(math.Cos(angle))*eh
		ex, ey := Number(e, "x")+(ew-rw)/2, Number(e, "y")+(eh-rh)/2
		if ex < x+w+right && ex+rw > x-left && ey < y+h+bottom && ey+rh > y-top {
			return E("brand_clear_space", "标识留白与另一个可见图层边框相交；未检查照片内部内容")
		}
	}
	return nil
}
