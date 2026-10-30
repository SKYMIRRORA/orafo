// Package pricelist is the published API cost catalog api-cost-2026-10-19.
// One credit is one li of catalog cost. Empty prices cannot be quoted.
package pricelist

import (
	"strings"

	"orafo/internal/domain"
)

const Version = "api-cost-2026-10-19"
const seedreamPixelTier = 2_610_000

type Call struct {
	Modality        string
	Model           string
	Images          int
	Width           int
	Height          int
	InputImages     int
	DurationSeconds int
	Resolution      string
	Characters      int
	InputTokens     int
	OutputTokens    int
}

type Quote struct {
	Version string
	SKU     string
	Model   string
	Credits int64
}

func QuoteCall(c Call) (Quote, error) {
	unavailable := domain.E("price_unavailable", "这个模型还没有公开单价，这次不会发给供应商")
	switch c.Modality {
	case "text":
		if quote, matched, err := qwenTextQuote(c); matched {
			return quote, err
		}
		if c.Model != "MiniMax-M3" {
			return Quote{}, unavailable
		}
		in := rounded(int64(c.InputTokens), 2100, 1_000_000)
		out := rounded(int64(c.OutputTokens), 8400, 1_000_000)
		return item("text.m3", c.Model, in+out, c.InputTokens+c.OutputTokens > 0)
	case "image":
		if c.Model == "image-01" || c.Model == "image-01-live" {
			if c.Images < 1 {
				return Quote{}, domain.E("price_unavailable", "出图数量还不能报价")
			}
			return item("image.01", c.Model, int64(c.Images)*25, true)
		}
		if quoted, ok, err := qwenImageQuote(c); ok {
			return quoted, err
		}
		if len(c.Model) >= len("doubao-seedream-5-0-pro") && c.Model[:len("doubao-seedream-5-0-pro")] == "doubao-seedream-5-0-pro" {
			if c.Width < 1 || c.Height < 1 || c.Images < 1 {
				return Quote{}, domain.E("price_unavailable", "编辑尺寸还不能报价")
			}
			sku := "edit.seedream5.pro.le1.5k"
			each := int64(300)
			if int64(c.Width)*int64(c.Height) > seedreamPixelTier {
				sku = "edit.seedream5.pro.gt1.5k"
				each = 600
			}
			extra := int64(0)
			if c.InputImages > 1 {
				extra = int64(c.InputImages-1) * 20
			}
			return item(sku, c.Model, each*int64(c.Images)+extra, true)
		}
		return Quote{}, unavailable
	case "speech":
		if strings.HasPrefix(c.Model, "gptsovits-v2") {
			if c.Characters < 1 {
				return Quote{}, domain.E("price_unavailable", "配音还没有可计费的文字")
			}
			q, err := item("speech.sovits.local", c.Model, rounded(int64(c.Characters), 1, 1_000), true)
			q.Version = "sovits-local-2026-10-30"
			return q, err
		}
		if c.Model != "qwen3-tts-flash" && (len(c.Model) < len("qwen3-tts-flash") || c.Model[:len("qwen3-tts-flash")] != "qwen3-tts-flash") {
			return Quote{}, unavailable
		}
		if c.Characters < 1 {
			return Quote{}, domain.E("price_unavailable", "配音还没有可计费的文字")
		}
		return item("speech.qwen3.flash", c.Model, rounded(int64(c.Characters), 800, 10_000), true)
	case "asr":
		// MiniMax public CNY list, 2026-10-29: 2.50 yuan/hour.
		// Quote a verified source duration rounded up to whole seconds.
		if c.Model != "asr-1.0" || c.DurationSeconds < 1 || c.DurationSeconds > 500 {
			return Quote{}, unavailable
		}
		q, err := item("asr.minimax.1", c.Model, (int64(c.DurationSeconds)*2500+3599)/3600, true)
		q.Version = "minimax-asr-list-2026-10-29"
		return q, err
	case "video":
		if c.DurationSeconds < 1 {
			return Quote{}, domain.E("price_unavailable", "视频时长还不能报价")
		}
		if strings.HasPrefix(c.Model, "MiniMax-Hailuo-") {
			return hailuoQuote(c)
		}
		sku, each, imagesFrom, imageLi, ok := videoRate(c.Model, c.Resolution)
		if !ok {
			return Quote{}, unavailable
		}
		extra := int64(0)
		if imagesFrom > 0 && int64(c.InputImages) > imagesFrom {
			extra = (int64(c.InputImages) - imagesFrom) * imageLi
		}
		return item(sku, c.Model, each*int64(c.DurationSeconds)+extra, true)
	default:
		return Quote{}, unavailable
	}
}

// Beijing list prices, 2026-10-20, in li. qwen-image-3.0-pro is 0.25/0.50 yuan
// per output image at 1K/2K and 0.02 yuan per input image. qwen-image-3.0 is
// 0.18 yuan per output image at either tier. The local model has no supplier
// invoice; one li keeps an unpriced model from being sent for free.
func qwenImageQuote(c Call) (Quote, bool, error) {
	if c.Images < 1 {
		return Quote{}, false, domain.E("price_unavailable", "出图数量还不能报价")
	}
	inputs := int64(c.InputImages)
	if inputs < 0 {
		return Quote{}, false, domain.E("price_unavailable", "参考图还不能报价")
	}
	tier2K := int64(c.Width)*int64(c.Height) > 2_250_000
	switch c.Model {
	case "qwen-image-3.0-pro":
		sku, each := "image.qwen30.pro.1k", int64(250)
		if tier2K {
			sku, each = "image.qwen30.pro.2k", 500
		}
		quoted, err := item(sku, c.Model, each*int64(c.Images)+20*inputs, true)
		return quoted, true, err
	case "qwen-image-3.0":
		quoted, err := item("image.qwen30", c.Model, 180*int64(c.Images)+20*inputs, true)
		return quoted, true, err
	case "qwen-image-2.1":
		quoted, err := item("image.local.qwen21", c.Model, int64(c.Images), true)
		return quoted, true, err
	default:
		return Quote{}, false, nil
	}
}

func item(sku, model string, credits int64, used bool) (Quote, error) {
	if used && credits < 1 {
		credits = 1
	}
	if credits < 1 {
		return Quote{}, domain.E("price_unavailable", "这次用量还不能报价")
	}
	return Quote{Version: Version, SKU: sku, Model: model, Credits: credits}, nil
}

func videoResolution(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "480p":
		return "480p"
	case "540p":
		return "540p"
	case "720p":
		return "720p"
	case "768p":
		return "768p"
	case "1080p":
		return "1080p"
	case "2k":
		return "2k"
	case "4k":
		return "4k"
	default:
		return ""
	}
}

// videoRate returns li per output second. imagesFrom is the free image count;
// zero means images are not billed on this row. Unlisted models stay empty.
func videoRate(model, resolution string) (sku string, each, imagesFrom, imageLi int64, ok bool) {
	switch model {
	case "MiniMax-H3":
		switch videoResolution(resolution) {
		case "768p":
			return "video.h3.768", 500, 5, 200, true
		case "2k":
			return "video.h3.2k", 800, 5, 200, true
		}
	case "MiniMax-H3-Max":
		switch videoResolution(resolution) {
		case "480p":
			return "video.h3max.480", 330, 2, 500, true
		case "768p":
			return "video.h3max.768", 500, 2, 500, true
		}
	case "wan3.0-video":
		switch videoResolution(resolution) {
		case "480p":
			return "video.wan30.480", 300, 0, 0, true
		case "720p":
			return "video.wan30.720", 600, 0, 0, true
		case "1080p":
			return "video.wan30.1080", 1200, 0, 0, true
		}
	case "doubao-seedance-2-5-260628":
		switch videoResolution(resolution) {
		case "480p":
			return "video.seedance25.480", 672, 0, 0, true
		case "720p":
			return "video.seedance25.720", 1512, 0, 0, true
		case "1080p":
			return "video.seedance25.1080", 3742, 0, 0, true
		}
	case "doubao-seedance-2-0-260128":
		switch videoResolution(resolution) {
		case "480p":
			return "video.seedance20.480", 462, 0, 0, true
		case "720p":
			return "video.seedance20.720", 994, 0, 0, true
		case "1080p":
			return "video.seedance20.1080", 2478, 0, 0, true
		}
	}
	return "", 0, 0, 0, false
}

func rounded(amount, cost, unit int64) int64 {
	if amount <= 0 || cost <= 0 || unit <= 0 {
		return 0
	}
	return (amount*cost + unit/2) / unit
}
