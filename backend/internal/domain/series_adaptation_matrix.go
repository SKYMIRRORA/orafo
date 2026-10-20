package domain

import (
	"net/url"
	"time"
)

// A matrix contains only explicitly included outputs. The UI's edited row and
// local excluded rows are not delivery membership, and cannot inflate counts.
type SeriesVariantSpecV1 struct {
	Key             string                `json:"key"`
	Title           string                `json:"title"`
	Kind            string                `json:"kind"`
	Width           int                   `json:"width"`
	Height          int                   `json:"height"`
	DurationMS      int64                 `json:"durationMS"`
	TextLanguage    string                `json:"textLanguage"`
	CaptionLanguage string                `json:"captionLanguage"`
	AudioPolicy     string                `json:"audioPolicy"`
	Format          string                `json:"format"`
	SafeArea        SeriesSafeAreaV1      `json:"safeArea"`
	Specification   SeriesSpecificationV1 `json:"specification"`
}
type SeriesSafeAreaV1 struct {
	TopBP         int `json:"topBP"`
	RightBP       int `json:"rightBP"`
	BottomBP      int `json:"bottomBP"`
	LeftBP        int `json:"leftBP"`
	MinFontPixels int `json:"minFontPixels"`
}
type SeriesSpecificationV1 struct {
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	Revision   string `json:"revision"`
	SourceURL  string `json:"sourceURL"`
	VerifiedAt string `json:"verifiedAt"`
}

func (v SeriesSpecificationV1) Validate() error {
	if !seriesText(v.Label, 1, 200) || !seriesText(v.Revision, 1, 100) {
		return seriesInvalid("请明确规格名称与版本")
	}
	switch v.Kind {
	case "project-custom":
		if v.SourceURL != "" || v.VerifiedAt != "" {
			return seriesInvalid("本项目自定规格不能声称外部核验")
		}
	case "author-verified-reference":
		u, e := url.Parse(v.SourceURL)
		at, dateError := time.Parse(time.RFC3339Nano, v.VerifiedAt)
		if e != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil || dateError != nil || at.IsZero() {
			return seriesInvalid("请记录作者实际核对的规格来源和日期")
		}
	default:
		return seriesInvalid("未知规格来源，不能自动声称平台要求")
	}
	return nil
}
func (v SeriesVariantSpecV1) Validate() error {
	if !ValidProjectRecipeID(v.Key) || !seriesText(v.Title, 1, 200) || v.Width < 16 || v.Height < 16 || v.Width > 4320 || v.Height > 4320 || int64(v.Width)*int64(v.Height) > 16777216 || !seriesText(v.TextLanguage, 1, 32) {
		return seriesInvalid("版本名称、身份、尺寸或文字语言无效")
	}
	switch v.Kind {
	case "video":
		if v.DurationMS < 1 || v.DurationMS > SeriesAdaptationMaxMillisecondsV1 || v.Format != "mp4" || v.Width%2 != 0 || v.Height%2 != 0 || (v.AudioPolicy != "preserve" && v.AudioPolicy != "dub" && v.AudioPolicy != "mute") {
			return seriesInvalid("视频版本需明确时长、声音选择与可用输出尺寸")
		}
		if v.CaptionLanguage != "" && !seriesText(v.CaptionLanguage, 1, 32) {
			return seriesInvalid("字幕语言无效")
		}
	case "cover", "graphic":
		if v.DurationMS != 0 || v.AudioPolicy != "none" || v.CaptionLanguage != "" || (v.Format != "png" && v.Format != "jpeg") {
			return seriesInvalid("静态版本不能混入视频时长、字幕或声音承诺")
		}
	default:
		return seriesInvalid("请选择视频、封面或图文版本")
	}
	a := v.SafeArea
	for _, n := range []int{a.TopBP, a.RightBP, a.BottomBP, a.LeftBP} {
		if n < 0 || n > 4900 {
			return seriesInvalid("安全区边距无效")
		}
	}
	if a.LeftBP+a.RightBP >= 10000 || a.TopBP+a.BottomBP >= 10000 || a.MinFontPixels < 8 || a.MinFontPixels > 300 || a.MinFontPixels > v.Height {
		return seriesInvalid("安全区与最小字号不完整")
	}
	return v.Specification.Validate()
}
func ValidateSeriesMatrixV1(v []SeriesVariantSpecV1) error {
	if len(v) < 1 || len(v) > SeriesAdaptationMaxVariantsV1 {
		return seriesInvalid("本次请明确选择1至24个交付版本")
	}
	seen := map[string]bool{}
	for _, s := range v {
		if e := s.Validate(); e != nil {
			return e
		}
		if seen[s.Key] {
			return seriesInvalid("同一版本身份不能重复")
		}
		seen[s.Key] = true
	}
	return nil
}
func (v *SeriesVariantSpecV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesVariantSpecV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"key", "title", "kind", "width", "height", "durationMS", "textLanguage", "captionLanguage", "audioPolicy", "format", "safeArea", "specification"}, nil); e != nil {
		return e
	}
	*v = SeriesVariantSpecV1(p)
	return v.Validate()
}
func (v *SeriesSafeAreaV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesSafeAreaV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"topBP", "rightBP", "bottomBP", "leftBP", "minFontPixels"}, nil); e != nil {
		return e
	}
	*v = SeriesSafeAreaV1(p)
	return nil
}
func (v *SeriesSpecificationV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesSpecificationV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"kind", "label", "revision", "sourceURL", "verifiedAt"}, nil); e != nil {
		return e
	}
	*v = SeriesSpecificationV1(p)
	return v.Validate()
}
