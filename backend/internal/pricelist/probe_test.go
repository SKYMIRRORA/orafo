package pricelist

import "testing"

func TestProbeQuoteKnownAndUnknown(t *testing.T) {
	if !HasNonEmptyPrice("text", "MiniMax-M3") {
		t.Fatal("MiniMax-M3 should be priced")
	}
	if !HasNonEmptyPrice("image", "image-01") {
		t.Fatal("image-01 should be priced")
	}
	if HasNonEmptyPrice("text", "not-a-real-model") {
		t.Fatal("unknown model must not look priced")
	}
	if HasNonEmptyPrice("decision", "decision-model-preview") {
		t.Fatal("decision must not claim a production price via probe")
	}
}

func TestHasNonEmptyPriceRejectsEmptyModelAndDictation(t *testing.T) {
	if HasNonEmptyPrice("text", "") {
		t.Fatal("empty model must not be priced")
	}
	if HasNonEmptyPrice("dictation", "qwen3-asr-flash") {
		t.Fatal("dictation modality has no production probe quote")
	}
	if HasNonEmptyPrice("", "MiniMax-M3") {
		t.Fatal("empty modality must not be priced")
	}
}
