package gateway

import (
	"testing"

	"orafo/internal/pricelist"
)

// TestBuyableCatalogSubsetOfPricelist enforces catalog ∩ pricelist:
// non-fixture, non-placeholder official models that are Purchasable (or would be
// when Ready) must have a non-empty price for at least one upstream pattern.
func TestBuyableCatalogSubsetOfPricelist(t *testing.T) {
	g := &Gateway{}
	rows := catalogFrom(g, g.modelMetas())
	unpricedBuyable := []string{}
	for _, row := range rows {
		if row.FixtureOnly || row.Placeholder {
			if row.Purchasable {
				t.Fatalf("%s fixture/placeholder must not be purchasable", row.ID)
			}
			continue
		}
		meta := findOfficialMeta(row.ID)
		if meta.id == "" || len(meta.patterns) == 0 {
			if row.Purchasable {
				t.Fatalf("%s purchasable without official patterns", row.ID)
			}
			continue
		}
		priced := false
		for _, pattern := range meta.patterns {
			if pricelist.HasNonEmptyPrice(probeModality(meta.modality), pattern) {
				priced = true
				break
			}
		}
		// Buyable surface requires a price; Ready alone is insufficient.
		if row.Purchasable && !priced {
			unpricedBuyable = append(unpricedBuyable, row.ID)
		}
		if row.Ready && !row.Purchasable && priced {
			// Allowed: Ready can wait on channel; purchasable still false without Ready.
		}
		if !priced && row.Purchasable {
			t.Fatalf("purchasable %s lacks pricelist coverage", row.ID)
		}
	}
	if len(unpricedBuyable) > 0 {
		t.Fatalf("buyable without price: %v", unpricedBuyable)
	}
}

func findOfficialMeta(id string) modelMeta {
	for _, m := range officialModels() {
		if m.id == id {
			return m
		}
	}
	return modelMeta{}
}

func probeModality(m string) string {
	switch m {
	case "transcription":
		return "asr"
	case "audio":
		return "speech"
	default:
		return m
	}
}

func TestPurchasableRequiresPriceWhenReady(t *testing.T) {
	// With no live channels, Ready/Purchasable stay false; still assert invariant.
	for _, row := range (&Gateway{}).ModelCatalog() {
		if row.Purchasable && (row.FixtureOnly || row.Placeholder || !row.Ready) {
			t.Fatalf("purchasable invariant broken for %s", row.ID)
		}
		if row.Purchasable {
			meta := findOfficialMeta(row.ID)
			ok := false
			for _, pattern := range meta.patterns {
				if pricelist.HasNonEmptyPrice(probeModality(meta.modality), pattern) {
					ok = true
					break
				}
			}
			if meta.id != "" && !ok {
				t.Fatalf("purchasable %s not in pricelist", row.ID)
			}
		}
	}
}

func TestEmptyPatternOfficialModelsAreNotPurchasable(t *testing.T) {
	for _, meta := range officialModels() {
		if meta.status != 1 || len(meta.patterns) > 0 || len(meta.endpoints) == 0 {
			continue
		}
		// Documentation-only / empty-pattern rows must never become purchasable via catalogFrom.
		for _, row := range catalogFrom(&Gateway{}, []modelMeta{meta}) {
			if row.ID == meta.id && row.Purchasable {
				t.Fatalf("empty-pattern model %s became purchasable", meta.id)
			}
		}
	}
}
