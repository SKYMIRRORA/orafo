package harness

import (
	"testing"

	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

func TestQuotePreviewMatchesProviderHold(t *testing.T) {
	g := &gateway.Gateway{}
	g.Image.Model = "image-01"
	g.ImageEditModel = "doubao-seedream-5-0-pro-250415"
	g.Video.Model = "MiniMax-H3"
	g.Speech.Model = "qwen3-tts-flash"

	plain, err := QuotePreview(g, []QuoteItem{{Modality: "image", Calls: 4}})
	if err != nil || plain.Version != pricelist.Version || plain.Credits != 100 || plain.Estimate || len(plain.Lines) != 1 || plain.Lines[0].PerCall != 25 || plain.Lines[0].SKU != "image.01" {
		t.Fatalf("plain image quote = %+v %v", plain, err)
	}
	refs, err := QuotePreview(g, []QuoteItem{{Modality: "image", Calls: 2, Size: "1536x864", ReferenceImages: 2}})
	if err != nil || refs.Credits != 640 || refs.Lines[0].SKU != "edit.seedream5.pro.le1.5k" {
		t.Fatalf("reference quote = %+v %v", refs, err)
	}
	edit, err := QuotePreview(g, []QuoteItem{{Modality: "image", Calls: 1, Size: "1536x864", Edit: true}})
	if err != nil || edit.Credits != 300 {
		t.Fatalf("edit quote = %+v %v", edit, err)
	}
	video, err := QuotePreview(g, []QuoteItem{
		{Modality: "video", Calls: 1, DurationSeconds: 5, Resolution: "768P", FirstFrame: true},
		{Modality: "video", Calls: 1, DurationSeconds: 6, Resolution: "768P", FirstFrame: true},
	})
	if err != nil || video.Credits != 5500 || len(video.Lines) != 2 {
		t.Fatalf("video quote = %+v %v", video, err)
	}
	speech, err := QuotePreview(g, []QuoteItem{{Modality: "speech", Calls: 1, Characters: 40}})
	if err != nil || !speech.Estimate || speech.Credits != 3 {
		t.Fatalf("speech quote = %+v %v", speech, err)
	}
	_, err = QuotePreview(g, []QuoteItem{{Modality: "speech", Calls: 1, Characters: 40, Model: "seed-audio-1.0"}})
	var priced *domain.Error
	if err == nil || !errorAs(err, &priced) || priced.Code != "price_unavailable" {
		t.Fatalf("unpriced audio quote = %v", err)
	}
	_, err = QuotePreview(g, []QuoteItem{{Modality: "speech", Calls: 1, Characters: 601, Model: "seed-audio-1.0"}})
	if err == nil || !errorAs(err, &priced) || priced.Code != "price_unavailable" {
		t.Fatalf("catalog audio over 600 characters = %v", err)
	}
	_, err = QuotePreview(g, []QuoteItem{{Modality: "speech", Calls: 1, Characters: 601}})
	if err == nil || !errorAs(err, &priced) || priced.Code != "invalid_argument" {
		t.Fatalf("plain speech over 600 = %v", err)
	}
	g.Image.Model = "not-priced"
	_, err = QuotePreview(g, []QuoteItem{{Modality: "image", Calls: 1}})
	var de *domain.Error
	if err == nil || !errorAs(err, &de) || de.Code != "price_unavailable" {
		t.Fatalf("unpriced = %v", err)
	}
}

func TestQuotePreviewCarriesActualCatalogVersions(t *testing.T) {
	g := &gateway.Gateway{Video: gateway.Channel{Endpoint: "https://example.invalid", Model: "MiniMax-Hailuo-2.3", APIKey: "fixture"}, VideoProtocol: "minimax-hailuo", Image: gateway.Channel{Model: "image-01"}}
	video := QuoteItem{Modality: "video", Model: "MiniMax-Hailuo-2.3", Calls: 1, DurationSeconds: 6, Resolution: "768P"}
	one, err := QuotePreview(g, []QuoteItem{video})
	if err != nil || one.Version != "hailuo-video-list-2026-10-29" || one.Credits != 2000 { t.Fatalf("actual version lost: %+v %v", one, err) }
	mixed, err := QuotePreview(g, []QuoteItem{video, {Modality: "image", Calls: 1}})
	if err != nil || mixed.Version != pricelist.Version+"+hailuo-video-list-2026-10-29" || mixed.Credits != 2025 { t.Fatalf("mixed version lost: %+v %v", mixed, err) }
}

func errorAs(err error, target **domain.Error) bool {
	if err == nil {
		return false
	}
	de, ok := err.(*domain.Error)
	if !ok {
		return false
	}
	*target = de
	return true
}
