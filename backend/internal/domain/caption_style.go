package domain

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const CaptionStyleMaxCharacters = 2000
const CaptionReadingSpeedReminder = 20.0

// Integer basis points give style coordinates a stable output-space meaning.
// Font and outline use min(width,height); x/y and margins use their own axis.
type CaptionStyle struct {
	Version         int    `json:"version"`
	FontID          string `json:"fontId"`
	FontSizeBP      int    `json:"fontSizeBP"`
	Fill            string `json:"fill"`
	Outline         string `json:"outline"`
	OutlineBP       int    `json:"outlineBP"`
	Anchor          int    `json:"anchor"`
	XBP             int    `json:"xBP"`
	YBP             int    `json:"yBP"`
	SafeLeftBP      int    `json:"safeLeftBP"`
	SafeRightBP     int    `json:"safeRightBP"`
	SafeTopBP       int    `json:"safeTopBP"`
	SafeBottomBP    int    `json:"safeBottomBP"`
	EnforceSafeArea bool   `json:"enforceSafeArea"`
}

func DefaultCaptionStyle() CaptionStyle {
	return CaptionStyle{Version: 1, FontID: "noto-sans-sc-v1", FontSizeBP: 420, Fill: "#FFFFFF", Outline: "#111111", OutlineBP: 25, Anchor: 2, XBP: 5000, YBP: 9000, SafeLeftBP: 500, SafeRightBP: 500, SafeTopBP: 500, SafeBottomBP: 800, EnforceSafeArea: true}
}

var captionHex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func CaptionStyleFrom(value any) (*CaptionStyle, error) {
	if value == nil {
		return nil, nil
	}
	b, e := json.Marshal(value)
	if e != nil {
		return nil, E("invalid_caption_style", "字幕样式必须为版本化对象")
	}
	if bytes.Equal(b, []byte("null")) {
		return nil, nil
	}
	var required map[string]json.RawMessage
	if e = json.Unmarshal(b, &required); e != nil {
		return nil, E("invalid_caption_style", "字幕样式必须为对象")
	}
	for _, key := range []string{"version", "fontId", "fontSizeBP", "fill", "outline", "outlineBP", "anchor", "xBP", "yBP", "safeLeftBP", "safeRightBP", "safeTopBP", "safeBottomBP", "enforceSafeArea"} {
		if raw, ok := required[key]; !ok || bytes.Equal(raw, []byte("null")) {
			return nil, E("invalid_caption_style", "字幕样式需明确提供完整坐标、字体与安全区规则")
		}
	}
	var s CaptionStyle
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&s); e != nil {
		return nil, E("invalid_caption_style", "字幕样式包含不支持字段或非整数参数")
	}
	if e = s.Validate(); e != nil {
		return nil, e
	}
	return &s, nil
}
func (s CaptionStyle) Validate() error {
	if s.Version != 1 || (s.FontID != "noto-sans-sc-v1" && s.FontID != "noto-serif-sc-v1") {
		return E("invalid_caption_style", "请选择当前提供的固定字幕字体和样式版本")
	}
	if s.FontSizeBP < 100 || s.FontSizeBP > 1500 || s.OutlineBP < 0 || s.OutlineBP > 150 {
		return E("invalid_caption_style", "字号需为短边的1–15%，描边为0–1.5%")
	}
	if !captionHex.MatchString(s.Fill) || !captionHex.MatchString(s.Outline) {
		return E("invalid_caption_style", "字幕颜色需为六位十六进制颜色")
	}
	if s.Anchor < 1 || s.Anchor > 9 || s.XBP < 0 || s.XBP > 10000 || s.YBP < 0 || s.YBP > 10000 {
		return E("invalid_caption_style", "请选择九宫格锚点，位置需位于画幅0–100%")
	}
	for _, v := range []int{s.SafeLeftBP, s.SafeRightBP, s.SafeTopBP, s.SafeBottomBP} {
		if v < 0 || v > 4000 {
			return E("invalid_caption_style", "各安全边距需位于0–40%")
		}
	}
	return nil
}
func ValidateStyledCaption(text string, start, end int64) error {
	if !utf8.ValidString(text) || strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > CaptionStyleMaxCharacters {
		return E("invalid_caption_text", "排版字幕需为1至2000个Unicode字符")
	}
	for _, r := range text {
		if unicode.IsControl(r) && r != '\n' && r != '\r' {
			return E("invalid_caption_text", "字幕含不支持的控制字符，请保留普通文字与手工换行")
		}
	}
	if start < 0 || end <= start || end > 3600000 {
		return E("invalid_caption_time", "字幕时间需在一小时内，结束晚于开始")
	}
	return nil
}

type CaptionReading struct {
	DurationMS          int64   `json:"durationMs"`
	Characters          int     `json:"characters"`
	CharactersPerSecond float64 `json:"charactersPerSecond"`
	Lines               int     `json:"lines"`
	SpeedReminder       float64 `json:"speedReminder"`
	Fast                bool    `json:"fast"`
	Short               bool    `json:"short"`
}

func CaptionReadingStats(text string, start, end int64) CaptionReading {
	v := CaptionReading{DurationMS: end - start, Lines: len(strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")), SpeedReminder: CaptionReadingSpeedReminder}
	for _, r := range text {
		if !unicode.IsSpace(r) {
			v.Characters++
		}
	}
	if v.DurationMS > 0 {
		v.CharactersPerSecond = float64(v.Characters) * 1000 / float64(v.DurationMS)
	}
	v.Fast = v.CharactersPerSecond > v.SpeedReminder
	v.Short = v.DurationMS < 800
	return v
}
