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
