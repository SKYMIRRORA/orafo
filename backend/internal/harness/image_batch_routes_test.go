package harness

import (
	"context"
	"orafo/internal/gateway"
	"testing"
)

func TestImageBatchDefaultAndNamedProviderKeepOriginalRoutes(t *testing.T) {
	for _, named := range []bool{false, true} {
		name := "omitted-default"
		if named {
			name = "named-route-change-after-meter"
		}
		t.Run(name, func(t *testing.T) {
			f := newImageBatchFixture(t)
			f.tier(t, "chenghuai")
			in := f.body(t, 2)
			for i := range in.Items {
				in.Items[i].ImageCapabilityID = ""
			}
			if named {
				f.a.Gateway.QwenImage = gateway.Channel{Endpoint: f.a.Gateway.Image.Endpoint, Model: "qwen-image-3.0-pro", APIKey: "synthetic-qwen-loopback", AllowHTTP: true}
				for i := range in.Items {
					in.Items[i].ImageProvider = "qwen-image-3.0-pro"
				}
				var err error
				in.ExpectedQuote, err = QuotePreview(f.a.Gateway, []QuoteItem{{Modality: "image", Calls: 2, Model: "qwen-image-3.0-pro", Size: in.Items[0].Size}})
				if err != nil {
					t.Fatal(err)
				}
			}
			if got := batchReceipt(t, f.post(t, in)); got.State != "accepted" {
				t.Fatal(got)
			}
			id := in.Items[0].ID
			run, err := f.a.Repo.Get(context.Background(), id)
			if err != nil || run.ImageCapabilityID != "" || run.ImageProvider != in.Items[0].ImageProvider {
				t.Fatal(run, err)
			}
			if _, err = f.a.Repo.Transition(context.Background(), id, Running, ""); err != nil {
				t.Fatal(err)
			}
			meter := &imageBatchMeter{ProviderMeter: f.store}
			f.a.Meter = meter
			if named {
				meter.after = func(context.Context) { f.a.Gateway.QwenImage.Endpoint += "/changed-route" }
			}
			out, err := f.a.ExecuteStep(context.Background(), StepInput{RunID: id, Step: 1})
			if err != nil {
				t.Fatal(out, err)
			}
			if named {
				if f.calls.Load() != 0 {
					t.Fatal("changed named route dispatched", out)
				}
				at, err := f.a.Repo.Attempt(context.Background(), id+"-step-0001")
				if err != nil || at.Error == nil || at.Error.Certainty != "not_dispatched" {
					t.Fatal(at, err)
				}
			} else if out.Outcome != "completed" || f.calls.Load() != 1 {
				t.Fatal(out, f.calls.Load())
			}
			if meter.admits != 0 || meter.reserves != 1 {
				t.Fatal(meter.admits, meter.reserves)
			}
			f.counts(t, 2, 1, 2, 1)
		})
	}
}
