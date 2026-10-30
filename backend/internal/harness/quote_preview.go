package harness

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

// Speech quote character bounds: the default channel accepts a short line,
// catalog audio channels accept a longer narrated segment. Both are preview
// estimates; the worker re-freezes the same bounds against the original quote.
const (
	quoteSpeechCharacterDefaultLimit = 600
	quoteSpeechCharacterCatalogLimit  = 2000
)

// QuoteItem is one group of identical provider calls the user is about to confirm.
// It uses the same fields QuoteProvider reads when the worker later freezes credits.
type QuoteItem struct {
	Modality        string `json:"modality"`
	Calls           int    `json:"calls"`
	Size            string `json:"size,omitempty"`
	ReferenceImages int    `json:"referenceImages,omitempty"`
	Edit            bool   `json:"edit,omitempty"`
	DurationSeconds int    `json:"durationSeconds,omitempty"`
	Resolution      string `json:"resolution,omitempty"`
	Characters      int    `json:"characters,omitempty"`
	FirstFrame      bool   `json:"firstFrame,omitempty"`
	Model           string `json:"model,omitempty"`
}

type QuoteLine struct {
	SKU     string `json:"sku"`
	Model   string `json:"model"`
	Calls   int    `json:"calls"`
	PerCall int64  `json:"perCall"`
	Credits int64  `json:"credits"`
}

type QuotePreviewResult struct {
	Version  string      `json:"version"`
	Credits  int64       `json:"credits"`
	Estimate bool        `json:"estimate"`
	Lines    []QuoteLine `json:"lines"`
}

func QuotePreview(g *gateway.Gateway, items []QuoteItem) (QuotePreviewResult, error) {
	if len(items) < 1 || len(items) > 200 {
		return QuotePreviewResult{}, domain.E("invalid_argument", "这次报价需要 1 到 200 组生成")
	}
	var out QuotePreviewResult
	out.Version = pricelist.Version
	versions := map[string]bool{}
	for _, item := range items {
		line, estimate, version, err := quoteItem(g, item)
		if err != nil {
			return QuotePreviewResult{}, err
		}
		versions[version] = true
		if estimate {
			out.Estimate = true
		}
		if out.Credits > math.MaxInt64-line.Credits {
			return QuotePreviewResult{}, domain.E("invalid_argument", "这次积分超出可显示的范围")
		}
		out.Credits += line.Credits
		out.Lines = append(out.Lines, line)
	}
	versionNames := make([]string, 0, len(versions))
	for version := range versions {
		versionNames = append(versionNames, version)
	}
	sort.Strings(versionNames)
	out.Version = strings.Join(versionNames, "+")
	out.Lines = mergeQuoteLines(out.Lines)
	return out, nil
}

func quoteItem(g *gateway.Gateway, item QuoteItem) (QuoteLine, bool, string, error) {
	if item.Calls < 1 || item.Calls > 8 {
		return QuoteLine{}, false, "", domain.E("invalid_argument", "每一组生成次数要在 1 到 8 之间")
	}
	req := gateway.Request{Modality: item.Modality, Count: 1, Size: item.Size}
	estimate := false
	switch item.Modality {
	case "image":
		if item.ReferenceImages < 0 || item.ReferenceImages > 3 {
			return QuoteLine{}, false, "", domain.E("invalid_argument", "参考图最多 3 张")
		}
		if item.Edit && item.ReferenceImages > 0 {
			return QuoteLine{}, false, "", domain.E("invalid_argument", "重绘和参考图要分开报价")
		}
		if item.Model != "" && item.Edit {
			return QuoteLine{}, false, "", domain.E("invalid_argument", "这个图像模型不按蒙版重绘报价")
		}
		if item.Model == gateway.SeedreamEditModel {
			if g == nil {
				return QuoteLine{}, false, "", domain.E("price_unavailable", "生成通道还没有配置，不会发给供应商")
			}
			plan, err := g.ImageReferenceConfiguration()
			if err != nil {
				return QuoteLine{}, false, "", domain.E("price_unavailable", "这个图像模型还没有配置，不会发给供应商")
			}
			if !gateway.SeedreamReferenceSizeAllowed(item.Size) {
				return QuoteLine{}, false, "", domain.E("invalid_argument", "这个图像模型不支持该报价尺寸")
			}
			req.ImageReferencePlan = plan
			req.ImageReferences = &gateway.ImageReferenceInputV1{Images: make([]gateway.ImageReferenceBytesV1, item.ReferenceImages)}
		} else if item.Model != "" && g != nil && item.Model == g.Image.Model {
			if item.ReferenceImages != 0 || !gateway.ImageSizeAllowed(g.ImageProtocol, item.Size) {
				return QuoteLine{}, false, "", domain.E("invalid_argument", "普通图像模型的报价不接受参考图或不支持的尺寸")
			}
		} else if item.Model != "" {
			req.ImageProvider = item.Model
			req.Size = item.Size
		}
		if item.DurationSeconds != 0 || item.Resolution != "" || item.Characters != 0 || item.FirstFrame {
			return QuoteLine{}, false, "", domain.E("invalid_argument", "出图报价只接受尺寸、张数和参考图")
		}
		if item.Edit || item.ReferenceImages > 0 {
			if !sizeShape(item.Size) {
				return QuoteLine{}, false, "", domain.E("invalid_argument", "出图尺寸还不能报价")
			}
		}
		if item.Edit {
			w, h := sizePair(item.Size)
			req.ImageEdit = &gateway.ImageEditInput{Width: w, Height: h}
		} else if item.ReferenceImages > 0 {
			req.ImageReferences = &gateway.ImageReferenceInputV1{Images: make([]gateway.ImageReferenceBytesV1, item.ReferenceImages)}
		}
	case "speech":
		estimate = true
		limit := quoteSpeechCharacterDefaultLimit
		if gateway.CatalogAudio(item.Model) != "" {
			limit = quoteSpeechCharacterCatalogLimit
		}
		if item.Characters < 1 || item.Characters > limit || item.Edit || item.ReferenceImages != 0 || item.Size != "" || item.DurationSeconds != 0 || item.Resolution != "" || item.FirstFrame {
			message := fmt.Sprintf("配音报价只接受 1 到 %d 个字符", quoteSpeechCharacterDefaultLimit)
			if limit == quoteSpeechCharacterCatalogLimit {
				message = fmt.Sprintf("这段音频报价只接受 1 到 %d 个字符", quoteSpeechCharacterCatalogLimit)
			}
			return QuoteLine{}, false, "", domain.E("invalid_argument", message)
		}
		req.Speech = &gateway.SpeechInput{Text: strings.Repeat("字", item.Characters), Model: item.Model}
	case "video":
		if item.DurationSeconds < 1 || item.DurationSeconds > 30 || item.Edit || item.ReferenceImages != 0 || item.Size != "" || item.Characters != 0 || !videoQuoteResolution(item.Resolution) {
			return QuoteLine{}, false, "", domain.E("invalid_argument", "视频报价需要 1 到 30 秒，以及这条通道认识的分辨率")
		}
		req.Video = &gateway.VideoInput{DurationSeconds: item.DurationSeconds, Resolution: item.Resolution, Ratio: "16:9", Model: item.Model}
		if item.FirstFrame {
			req.Reference = &gateway.ReferenceImage{}
		}
	default:
		return QuoteLine{}, false, "", domain.E("invalid_argument", "这次还不能报价")
	}
	quoted, err := QuoteProvider(g, req)
	if err != nil {
		return QuoteLine{}, false, "", err
	}
	if quoted.Credits < 1 || int64(item.Calls) > math.MaxInt64/quoted.Credits {
		return QuoteLine{}, false, "", domain.E("invalid_argument", "这次积分超出可显示的范围")
	}
	return QuoteLine{SKU: quoted.SKU, Model: quoted.Model, Calls: item.Calls, PerCall: quoted.Credits, Credits: quoted.Credits * int64(item.Calls)}, estimate, quoted.Version, nil
}

func sizeShape(size string) bool {
	w, h := sizePair(size)
	return w > 0 && h > 0 && w <= 8192 && h <= 8192
}

func mergeQuoteLines(lines []QuoteLine) []QuoteLine {
	if len(lines) < 2 {
		return lines
	}
	merged := make([]QuoteLine, 0, len(lines))
	for _, line := range lines {
		last := len(merged) - 1
		if last >= 0 && merged[last].SKU == line.SKU && merged[last].Model == line.Model && merged[last].PerCall == line.PerCall {
			if merged[last].Calls > math.MaxInt-line.Calls || merged[last].Credits > math.MaxInt64-line.Credits {
				merged = append(merged, line)
				continue
			}
			merged[last].Calls += line.Calls
			merged[last].Credits += line.Credits
			continue
		}
		merged = append(merged, line)
	}
	return merged
}

func videoQuoteResolution(resolution string) bool {
	switch strings.ToLower(resolution) {
	case "480p", "540p", "720p", "768p", "1080p", "2k", "4k":
		return true
	default:
		return false
	}
}
