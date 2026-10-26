package httpapi

import (
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/pricelist"
	"reflect"
	"strings"
	"testing"
)

func TestBillingQuoteSchemaDescribesImplementedDynamicSelectorsAndBounds(t *testing.T) {
	doc := OpenAPI()
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	props := schemas["BillingQuoteItem"].(domain.Row)["properties"].(domain.Row)
	model := props["model"].(domain.Row)
	if model["type"] != "string" || model["enum"] != nil || !strings.Contains(model["description"].(string), "published pricing") {
		t.Fatal("dynamic configured models must reach the existing business pricing gate", model)
	}
	if props["durationSeconds"].(domain.Row)["maximum"] != 30 || props["characters"].(domain.Row)["maximum"] != 2000 {
		t.Fatal("quote structure must match the existing handler bounds", props)
	}
	want := []string{"480p", "480P", "540p", "540P", "720p", "720P", "768p", "768P", "1080p", "1080P", "2k", "2K", "4k", "4K"}
	if !reflect.DeepEqual(props["resolution"].(domain.Row)["enum"], want) {
		t.Fatal("missing QuotePreview resolution case variants", props["resolution"])
	}
	if !strings.Contains(props["characters"].(domain.Row)["description"].(string), "600") {
		t.Fatal("a larger structural bound must not hide the default speech limit")
	}
	quote := schemas["BillingQuote"].(domain.Row)["properties"].(domain.Row)
	if quote["version"].(domain.Row)["const"] != pricelist.Version {
		t.Fatal("the published price version must remain unchanged", quote["version"])
	}
}

func TestBillingQuoteDynamicModelsReachExistingPurePricingWithoutProviders(t *testing.T) {
	g := &gateway.Gateway{Image: gateway.Channel{Model: "image-01"}, Speech: gateway.Channel{Model: "qwen3-tts-flash"}, Video: gateway.Channel{Endpoint: "https://fixture.invalid", Model: "MiniMax-H3", APIKey: "fixture-only"}, VideoProtocol: "minimax"}
	for _, item := range []harness.QuoteItem{
		{Modality: "image", Calls: 1, Model: "image-01", Size: "1024x1024"},
		{Modality: "speech", Calls: 1, Model: "qwen3-tts-flash", Characters: 600},
		{Modality: "video", Calls: 1, Model: "MiniMax-H3", DurationSeconds: 5, Resolution: "768P"},
	} {
		quote, err := harness.QuotePreview(g, []harness.QuoteItem{item})
		if err != nil || quote.Credits < 1 || len(quote.Lines) != 1 || quote.Lines[0].Model != item.Model {
			t.Fatal("an implemented configured model cannot be excluded by an image-only schema", item, quote, err)
		}
	}
	// The single pinned identity reference remains on ordinary image-01. It is
	// not the separate Seedream ImageReferences route with reference-image fees.
	actual, err := harness.QuoteProvider(g, gateway.Request{Modality: "image", Count: 1, Size: "1024x1024", Reference: &gateway.ReferenceImage{Role: "identity", MIME: "image/png"}})
	preview, previewErr := harness.QuotePreview(g, []harness.QuoteItem{{Modality: "image", Calls: 1, Model: "image-01", Size: "1024x1024"}})
	if err != nil || previewErr != nil || len(preview.Lines) != 1 || preview.Lines[0].Model != actual.Model || preview.Credits != actual.Credits {
		t.Fatal("pinned image quote differs from its real worker pricing route", actual, preview, err, previewErr)
	}
	if _, err = harness.QuotePreview(g, []harness.QuoteItem{{Modality: "image", Calls: 1, Model: "image-01", Size: "1024x1024", ReferenceImages: 1}}); err == nil {
		t.Fatal("single Reference must not be confused with another ImageReferences pricing route")
	}
}

func TestBillingQuoteStructuralAudioBoundDoesNotRelaxDefaultOrUnpricedBusinessGates(t *testing.T) {
	g := &gateway.Gateway{Speech: gateway.Channel{Model: "qwen3-tts-flash"}}
	for _, tc := range []struct {
		model string
		chars int
		code  string
	}{
		{"", 601, "invalid_argument"},
		{"seed-audio-1.0", 2000, "price_unavailable"},
		{"seed-audio-1.0", 2001, "invalid_argument"},
		{"unknown-unpriced-model", 600, "price_unavailable"},
	} {
		_, err := harness.QuotePreview(g, []harness.QuoteItem{{Modality: "speech", Calls: 1, Model: tc.model, Characters: tc.chars}})
		de, ok := err.(*domain.Error)
		if !ok || de.Code != tc.code {
			t.Fatal("schema support must preserve all existing pricing and length gates", tc, err)
		}
	}
}
