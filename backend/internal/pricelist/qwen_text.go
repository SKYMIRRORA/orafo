package pricelist

import "orafo/internal/domain"

// Fixed ORAFO catalog rates in li, recorded 2026-10-29 from Alibaba's public
// CNY Beijing/global list. This is a quote schedule, not a provider invoice or
// a Token Plan remaining-balance claim. No caching/free-quota discounts assumed.
// Source: https://help.aliyun.com/en/model-studio/model-pricing
const QwenTextVersion = "qwen-text-list-2026-10-29"

func qwenTextQuote(c Call) (Quote, bool, error) {
	var input, output int64
	switch c.Model {
	case "qwen3.8-max", "qwen3.7-max":
		input, output = 12000, 36000
	case "qwen3.8-flash":
		input, output = 800, 2700
	case "qwen3.7-plus":
		input, output = 2000, 8000
		if c.InputTokens > 256000 {
			input, output = 6000, 24000
		}
	case "qwen3.6-flash":
		input, output = 1200, 7200
		if c.InputTokens > 256000 {
			input, output = 4800, 28800
		}
	default:
		return Quote{}, false, nil
	}
	if c.InputTokens < 0 || c.OutputTokens < 0 || c.InputTokens > 1000000 || c.OutputTokens > 1000000 || c.InputTokens+c.OutputTokens <= 0 {
		return Quote{}, true, domain.E("price_unavailable", "千问文字用量超出已登记价目范围，未派发")
	}
	q, err := item("text."+c.Model, c.Model, rounded(int64(c.InputTokens), input, 1000000)+rounded(int64(c.OutputTokens), output, 1000000), true)
	q.Version = QwenTextVersion
	return q, true, err
}
