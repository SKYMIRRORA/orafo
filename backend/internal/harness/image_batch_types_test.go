package harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/google/uuid"
	"orafo/internal/gateway"
	"testing"
)

func TestImageBatchCanonicalGoldens(t *testing.T) {
	for i, c := range []struct{ raw, want string }{
		{`{"z":null,"text":"<>& 中英😀\u2028\u2029","n":1,"a":[null,0,"x"]}`, "{\"a\":[null,0,\"x\"],\"n\":1,\"text\":\"<>& 中英😀\u2028\u2029\",\"z\":null}"},
		{`{"\ue000":"BMP","\ud800\udc00":"astral","empty":"","present":null,"items":[{"b":2,"a":1}]}`, "{\"empty\":\"\",\"items\":[{\"a\":1,\"b\":2}],\"present\":null,\"𐀀\":\"astral\",\"\":\"BMP\"}"},
		{`{"literal":"\\u003c\\u2028\\n","actual":"<\u2028"}`, "{\"actual\":\"<\u2028\",\"literal\":\"\\\\u003c\\\\u2028\\\\n\"}"},
	} {
		got, err := canonicalImageBatchJSON([]byte(c.raw))
		if err != nil || string(got) != c.want {
			t.Fatalf("%d canonical=%s err=%v want=%s", i, got, err, c.want)
		}
		digest, err := ImageBatchRequestDigest([]byte(c.raw))
		want := fmt.Sprintf("%x", sha256.Sum256([]byte(c.want)))
		if err != nil || digest != want {
			t.Fatal(i, digest, err, want)
		}
		t.Logf("golden%d canonical=%s sha256=%s", i, got, digest)
	}
	for _, raw := range []string{`{"a":1,"a":2}`, `{"n":1.0}`, `{"n":1e0}`, `{"n":9007199254740992}`, `{"s":"\ud800"}`, `{"s":"\udc00"}`, `{} {}`} {
		if _, err := ImageBatchRequestDigest([]byte(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
}

func TestImageBatchZeroReferenceCapabilityKeepsEmptyArrayCompatibility(t *testing.T) {
	run := Run{ID: uuid.NewString(), ImageCapabilityID: gateway.SeedreamReferenceCapability, ReferenceAssetIDs: []string{}, ImageBatch: &ImageBatchBinding{RouteModel: "frozen-model", RouteConfigurationID: "frozen-config"}}
	req := gateway.Request{RunID: run.ID, ImageReferencePlan: &gateway.ImageReferenceProviderPlanV1{Model: "frozen-model", ConfigurationDigest: "frozen-config"}, ImageReferences: &gateway.ImageReferenceInputV1{Images: []gateway.ImageReferenceBytesV1{}}}
	if err := checkImageBatchReferenceBytesTx(context.Background(), nil, run, req); err != nil {
		t.Fatal("empty array became unavailable after native append normalized it to nil", err)
	}
	req.ReferenceAssetIDs = []string{uuid.NewString()}
	if err := checkImageBatchReferenceBytesTx(context.Background(), nil, run, req); err == nil {
		t.Fatal("empty request accepted extra hidden reference")
	}
}

func TestImageBatchWireRejectsCaseAliasesAndMissingQuoteFields(t *testing.T) {
	project, branch, target := uuid.NewString(), uuid.NewString(), uuid.NewString()
	in := ImageBatchCreateRequest{SchemaVersion: 1, BatchID: uuid.NewString(), ProjectID: project, BranchID: branch, TargetObjectID: target, ExpectedQuote: QuotePreviewResult{Version: "api-cost-2026-10-19", Credits: 50, Lines: []QuoteLine{{SKU: "image.01", Model: "image-01", Calls: 2, PerCall: 25, Credits: 50}}}}
	for i := 0; i < 2; i++ {
		in.Items = append(in.Items, CreateRunRequest{ID: uuid.NewString(), ProjectID: project, BranchID: branch, TargetObjectID: target, Goal: "普通原文", Modality: "image", Mode: "delegate", Size: "1536x864", Budget: Budget{MaxSteps: 1, MaxImages: 1}})
	}
	raw := imageBatchTestWire(in)
	if err := validateImageBatchWire(raw); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{`"schemaVersion":1`, `"schemaVersion":1,"SchemaVersion":1`}, {`"estimate":false`, `"estimate":false,"Estimate":false`}, {`"maxSteps":1`, `"maxSteps":1,"MaxSteps":1`}, {`"estimate":false,`, ``}, {`"budget":{`, `"prompt":{"variables":{"arbitrary":"control"}},"budget":{`}} {
		changed := bytes.Replace(raw, []byte(pair[0]), []byte(pair[1]), 1)
		if bytes.Equal(changed, raw) {
			t.Fatal("bad counterexample", pair)
		}
		if err := validateImageBatchWire(changed); err == nil {
			t.Fatal("accepted non-exact protocol", string(changed))
		}
	}
}
