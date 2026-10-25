package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"orafo/internal/artboard"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestProductVisualAuthoringRendererObservationIsBoundedAndPrivate(t *testing.T) {
	profile := artboard.Profile{SchemaVersion: 1, Digest: strings.Repeat("a", 64), Fonts: []artboard.Font{{ID: "trusted-font", SHA256: strings.Repeat("b", 64)}}}
	for _, test := range []struct {
		name       string
		configured bool
		profile    artboard.Profile
		err        error
		ready      bool
	}{
		{"not-configured", false, profile, nil, false},
		{"configured-broken", true, artboard.Profile{}, errors.New("private C:/runtime/secret-profile.json"), false},
		{"invalid-profile", true, artboard.Profile{SchemaVersion: 1, Digest: "bad"}, nil, false},
		{"fixed-ready", true, profile, nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := productVisualRendererObservation(test.configured, test.profile, test.err)
			raw, _ := json.Marshal(got)
			if got.Ready != test.ready || got.Configured != test.configured || strings.Contains(string(raw), "secret-profile") || strings.Contains(string(raw), "C:/runtime") {
				t.Fatal(got, string(raw))
			}
			if !got.Ready && (got.ProfileDigest != "" || len(got.Fonts) > 0) {
				t.Fatal("unverified profile exposed", got)
			}
		})
	}
	var local *ProductVisualLocal
	if got := local.rendererReadiness(context.Background()); got.Ready || got.Configured || got.Fonts == nil {
		t.Fatal("absent service became a renderer capability", got)
	}
	if _, err := local.ProductVisualReadiness(context.Background(), data.Principal{}, "", ""); err == nil {
		t.Fatal("invalid scope accepted")
	}
	if _, err := local.ProductVisualReadiness(context.Background(), data.Principal{}, domain.ID(), domain.ID()); err == nil {
		t.Fatal("missing repository accepted")
	}
}

func productAuthoringFixture() (data.ProductVisualMethodRecordV1, ProductVisualRendererReadinessV1) {
	record := data.ProductVisualMethodRecordV1{InvocationID: domain.ID(), RendererProfileDigest: strings.Repeat("a", 64)}
	record.Source.Original.AssetID = domain.ID()
	record.SelectedBackground = &domain.ProductVisualCandidateV1{AssetID: domain.ID(), Width: 1024, Height: 1024}
	record.Plan.Outputs = []domain.ProductVisualOutputPlanV1{{Size: "portrait", Width: 1080, Height: 1440, ProductRect: domain.ProductVisualRectV1{X: 300, Y: 200, Width: 480, Height: 600}, CopyRect: domain.ProductVisualRectV1{X: 80, Y: 1120, Width: 920, Height: 200}}}
	record.Plan.Input.Copy = []domain.ProductVisualCopyV1{{ID: domain.ID(), Text: "原作者文案，不增商品事实"}}
	renderer := ProductVisualRendererReadinessV1{Ready: true, Configured: true, ProfileDigest: record.RendererProfileDigest, Fonts: []artboard.Font{{ID: "trusted-font", SHA256: strings.Repeat("b", 64)}}}
	return record, renderer
}

func TestProductVisualAuthoringTemplatesUseFrozenPlanAndStableServerIDs(t *testing.T) {
	record, renderer := productAuthoringFixture()
	before, _ := json.Marshal(record)
	got := productVisualDesignTemplates(record, renderer, nil)
	if len(got) != 1 || got[0].InitialProperties == nil || got[0].DesignID != domain.ProductVisualDerivedID(record.InvocationID, "design", "portrait") {
		t.Fatal(got)
	}
	p := got[0].InitialProperties
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	bg, product, copy := p.Elements[0], p.Elements[1], p.Elements[2]
	if bg.ID != got[0].BackgroundLayerID || bg.AssetID != record.SelectedBackground.AssetID || bg.X > 0 || bg.Y > 0 || bg.X+bg.Width < float64(p.Width) || bg.Y+bg.Height < float64(p.Height) {
		t.Fatal("background does not cover the actual output", bg)
	}
	if product.ID != got[0].ProductLayerID || product.AssetID != record.Source.Original.AssetID || product.X != 300 || product.Width != 480 || product.Height != 600 {
		t.Fatal("original placement changed", product)
	}
	if copy.ID != record.Plan.Input.Copy[0].ID || copy.Text != record.Plan.Input.Copy[0].Text || copy.FontFamily != renderer.Fonts[0].ID {
		t.Fatal("copy or trusted font changed", copy)
	}
	after, _ := json.Marshal(record)
	if string(after) != string(before) {
		t.Fatal("projection changed frozen authority")
	}
}

func TestProductVisualAuthoringNeverSeedsOverSavedOrUnverifiableDesign(t *testing.T) {
	record, renderer := productAuthoringFixture()
	t.Run("saved", func(t *testing.T) {
		id := domain.ID()
		got := productVisualDesignTemplates(record, renderer, []ProductVisualDesignViewV1{{OutputSize: "portrait", EntityID: id, Revision: 7}})[0]
		if got.InitialProperties != nil || got.ExistingDesign == nil || got.ExistingDesign.EntityID != id || got.ExistingDesign.Revision != 7 {
			t.Fatal(got)
		}
	})
	t.Run("no-background", func(t *testing.T) {
		cp := record
		cp.SelectedBackground = nil
		if got := productVisualDesignTemplates(cp, renderer, nil)[0]; got.InitialProperties != nil || got.Code != "PRODUCT_VISUAL_BACKGROUND_REQUIRED" {
			t.Fatal(got)
		}
	})
	t.Run("font-not-verified", func(t *testing.T) {
		cp := renderer
		cp.ProfileDigest = strings.Repeat("c", 64)
		if got := productVisualDesignTemplates(record, cp, nil)[0]; got.InitialProperties != nil || got.Code != "PRODUCT_VISUAL_FONT_UNAVAILABLE" {
			t.Fatal(got)
		}
	})
	t.Run("explicit-logo-no-guessed-layout", func(t *testing.T) {
		cp := record
		cp.Plan.Input.BrandUse = &domain.ProductVisualBrandUseV1{LogoVariantID: domain.ID()}
		if got := productVisualDesignTemplates(cp, renderer, nil)[0]; got.InitialProperties != nil || got.Code != "PRODUCT_VISUAL_BRAND_LAYOUT_REQUIRED" {
			t.Fatal(got)
		}
	})
}
