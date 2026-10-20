package harness

import (
	"context"
	"testing"

	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

type quoteCaptureMeter struct{ reserved pricelist.Quote }

func (*quoteCaptureMeter) AdmitProvider(context.Context, string, string, string) error { return nil }
func (*quoteCaptureMeter) EndProvider(context.Context, string, string, string) error   { return nil }
func (m *quoteCaptureMeter) ReserveProvider(_ context.Context, _, _ string, q pricelist.Quote) error {
	m.reserved = q
	return nil
}
func (*quoteCaptureMeter) FinishProvider(context.Context, string, string, string, int64) error {
	return nil
}

func TestSeedreamZeroReferenceBillingMatchesFrozenCapability(t *testing.T) {
	g := &gateway.Gateway{
		Image:             gateway.Channel{Endpoint: "https://ordinary.invalid/generate", Model: "image-01", APIKey: "test-only"},
		ImageProtocol:     "minimax",
		ImageEditEndpoint: "https://seedream.invalid/generate", ImageEditAPIKey: "test-only",
		ImageEditProtocol: gateway.SeedreamEditProtocol, ImageEditModel: gateway.SeedreamEditModel,
	}
	plan, err := g.ImageReferenceConfiguration()
	if err != nil {
		t.Fatal(err)
	}
	run := Run{ID: "zero-reference-test", ImageCapabilityID: gateway.SeedreamReferenceCapability,
		ImageReferencePlan: plan, ImageCapabilityModel: plan.Model, ImageCapabilityConfigurationID: plan.ConfigurationDigest,
		Scope: Scope{WorkspaceID: "d0000000-0000-4000-8000-000000000001"},
	}
	req := gateway.Request{Modality: "image", Count: 1, Size: "1536x864", MaxOutputTokens: 4096,
		Messages: []gateway.Message{{Role: "user", Content: "办公室里的女主参考设计"}},
	}
	meter := &quoteCaptureMeter{}
	a := &Activities{Gateway: g, Meter: meter}
	if err := a.prepareImageCapability(context.Background(), run, &req); err != nil {
		t.Fatal(err)
	}
	if req.ImageProvider != "" || req.ImageReferences == nil || req.ImageReferences.Images == nil || len(req.ImageReferences.Images) != 0 || req.ImageReferencePlan.Model != gateway.SeedreamEditModel {
		t.Fatal("zero-reference request lost its frozen Seedream route")
	}
	if err := g.Validate(req); err != nil {
		t.Fatal("prepared zero-reference request cannot use Seedream", err)
	}
	for _, count := range []int{0, 1, 3} {
		req.ImageReferences.Images = make([]gateway.ImageReferenceBytesV1, count)
		if err := a.gateProvider(context.Background(), run, "quote-only", req); err != nil {
			t.Fatal(err)
		}
		want, err := pricelist.QuoteCall(pricelist.Call{Modality: "image", Model: plan.Model, Images: 1, Width: 1536, Height: 864, InputImages: count})
		if err != nil || meter.reserved != want {
			t.Fatalf("%d reference billing = %+v want %+v error %v", count, meter.reserved, want, err)
		}
	}
	plain, err := QuoteProvider(g, gateway.Request{Modality: "image", Count: 1, Size: "1536x864"})
	if err != nil || plain.Model != "image-01" || plain.Credits != 25 {
		t.Fatal("legacy ordinary route changed", plain, err)
	}
	preview, err := QuotePreview(g, []QuoteItem{{Modality: "image", Calls: 3, Size: "1536x864", Model: plan.Model}})
	if err != nil || preview.Credits != 900 || len(preview.Lines) != 1 || preview.Lines[0].Model != plan.Model || preview.Lines[0].PerCall != 300 {
		t.Fatal("explicit Seedream zero-reference preview disagrees with dispatch billing", preview, err)
	}
	for _, count := range []int{0, 1, 3} {
		preview, err = QuotePreview(g, []QuoteItem{{Modality: "image", Calls: 3, Size: "1536x864", Model: plan.Model, ReferenceImages: count}})
		want, _ := pricelist.QuoteCall(pricelist.Call{Modality: "image", Model: plan.Model, Images: 1, Width: 1536, Height: 864, InputImages: count})
		if err != nil || preview.Credits != 3*want.Credits || preview.Lines[0].Model != plan.Model {
			t.Fatal("preview and worker reference billing diverged", count, preview, want, err)
		}
	}
	ordinary, err := QuotePreview(g, []QuoteItem{{Modality: "image", Calls: 3, Size: "1536x864", Model: "image-01"}})
	if err != nil || ordinary.Credits != 75 || ordinary.Lines[0].Model != "image-01" {
		t.Fatal("explicit ordinary model changed route", ordinary, err)
	}
	for _, item := range []QuoteItem{
		{Modality: "image", Calls: 1, Size: "1536x864", Model: plan.Model, ReferenceImages: -1},
		{Modality: "image", Calls: 1, Size: "1536x864", Model: plan.Model, ReferenceImages: 4},
		{Modality: "image", Calls: 1, Size: "17x19", Model: plan.Model},
		{Modality: "image", Calls: 1, Size: "1536x864", Model: "image-01", ReferenceImages: 1},
		{Modality: "image", Calls: 1, Size: "1536x864", Model: "unknown-model"},
	} {
		if _, err := QuotePreview(g, []QuoteItem{item}); err == nil {
			t.Fatal("invalid explicit model quote accepted", item)
		}
	}
	g.ImageEditModel = "unreviewed-other-model"
	if _, err := QuotePreview(g, []QuoteItem{{Modality: "image", Calls: 3, Size: "1536x864", Model: plan.Model}}); err == nil {
		t.Fatal("unconfigured explicit Seedream silently used another model")
	}
}
