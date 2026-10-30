package pricelist

import "orafo/internal/domain"

// ProbeQuote returns a non-empty quote for a representative call, or an error.
// Used by catalog ∩ pricelist consistency checks (section 18 / G-04 follow-up).
func ProbeQuote(modality, model string) (Quote, error) {
	c := Call{Modality: modality, Model: model}
	switch modality {
	case "text":
		c.InputTokens, c.OutputTokens = 100, 100
	case "image":
		c.Images, c.Width, c.Height = 1, 1024, 1024
	case "speech":
		c.Characters = 800
	case "asr", "transcription":
		c.Modality = "asr"
		c.DurationSeconds = 10
	case "dictation":
		return Quote{}, domain.E("price_unavailable", "dictation has no production probe quote")
	case "video":
		c.DurationSeconds = 6
		c.Resolution = "768p"
	case "audio":
		c.Modality = "speech"
		c.Characters = 800
	default:
		return Quote{}, domain.E("price_unavailable", "modality has no production probe quote")
	}
	return QuoteCall(c)
}

// HasNonEmptyPrice is true when ProbeQuote succeeds with Credits > 0.
func HasNonEmptyPrice(modality, model string) bool {
	q, err := ProbeQuote(modality, model)
	return err == nil && q.Credits > 0 && q.SKU != ""
}
