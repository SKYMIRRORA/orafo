package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func productVisualBackgroundFixture(t *testing.T) ProductVisualBackgroundSelectionV1 {
	t.Helper()
	sel := domain.ProductVisualSourceSelectionV1{SchemaVersion: 1, BranchID: domain.ID(), Product: domain.ProductVisualEntityV1{EntityID: domain.ID(), Revision: 1}, Identity: domain.ProductVisualDetailV1{DocumentID: domain.ID(), VersionID: domain.ID(), ContentHash: strings.Repeat("a", 64)}, Original: domain.ProductVisualOriginalV1{TakeID: domain.ID(), TakeRevision: 1, AssetID: domain.ID(), SHA256: strings.Repeat("b", 64)}}
	s := domain.FrozenProductVisualSourceV1{SchemaVersion: 1, Scope: domain.ProductVisualScopeV1{WorkspaceID: domain.ID(), ProjectID: domain.ID(), BranchID: sel.BranchID, ActorID: domain.ID()}, Selection: sel, ProductTitle: "PRIVATE_PRODUCT_TITLE", Original: domain.ProductVisualImageV1{AssetID: sel.Original.AssetID, SHA256: sel.Original.SHA256, Bytes: 100, MIMEType: "image/png", Width: 32, Height: 32, DisplayWidth: 32, DisplayHeight: 32, Orientation: 1}, Facts: []domain.ProductVisualFactV1{}, BriefFacts: []domain.ProductVisualBriefFactV1{}}
	for _, field := range domain.DetailFields("product", "identity") {
		s.Facts = append(s.Facts, domain.ProductVisualFactV1{Key: "identity." + field.Key, DocumentID: sel.Identity.DocumentID, VersionID: sel.Identity.VersionID, ContentHash: sel.Identity.ContentHash, Field: field.Key, Knowledge: "known", Value: "PRIVATE_PRODUCT_FACT", SourceNature: "recorded", SourceNote: "PRIVATE_SOURCE_RECORD", ConfirmationID: domain.ID()})
	}
	s.Digest = domain.ProductVisualSourceDigest(s)
	in := domain.ProductVisualInputV1{SchemaVersion: 1, Source: sel, Purpose: "PRIVATE_METHOD_PURPOSE", Directions: []domain.ProductVisualDirectionV1{{ID: domain.ID(), Title: "PRIVATE_DIRECTION_LABEL", Background: "浅米色无纹理空白背景", BackgroundLighting: "柔和均匀侧光"}}, Outputs: []string{"square"}, Placement: domain.ProductVisualPlacementV1{Mode: "intact-rectangle", Scale: "contain", Protection: []string{"shape"}}, Copy: []domain.ProductVisualCopyV1{{ID: domain.ID(), Text: "PRIVATE_OUTER_COPY", Nature: "marketing", FactKeys: []string{}}}, Budget: domain.ProductVisualBudgetV1{MaxRedoImages: 2, MaxDurationSeconds: 900}}
	plan, e := domain.CompileProductVisualPlanV1(s, in)
	if e != nil {
		t.Fatal(e)
	}
	v := ProductVisualBackgroundSelectionV1{SchemaVersion: 1, InvocationID: domain.ID(), OperationID: domain.ID(), RunID: domain.ID(), SessionID: domain.ID(), DirectionID: plan.Directions[0].ID, Generation: 1, Source: s, Plan: plan, ConfigurationID: strings.Repeat("c", 64)}
	v.Digest = productVisualBackgroundDigest(v)
	return v
}
func TestProductVisualBackgroundActualMockHTTPOnlyVisualPrompt(t *testing.T) {
	v := productVisualBackgroundFixture(t)
	render, request, e := compileProductVisualBackground(v)
	if e != nil {
		t.Fatal(e)
	}
	var pngBytes bytes.Buffer
	if e = png.Encode(&pngBytes, image.NewNRGBA(image.Rect(0, 0, 16, 16))); e != nil {
		t.Fatal(e)
	}
	var calls atomic.Int32
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(pngBytes.Bytes())}}})
	}))
	defer server.Close()
	g := &gateway.Gateway{Image: gateway.Channel{Endpoint: server.URL, Model: "local-image-fixture", APIKey: "synthetic-only", AllowHTTP: true}, Client: server.Client()}
	result, e := g.Generate(context.Background(), request)
	if e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 1 || len(result.Artifacts) != 1 || body["prompt"] != v.Plan.Directions[0].Prompt || body["size"] != "1024x1024" || body["n"] != float64(1) {
		t.Fatal("unexpected image wire", body)
	}
	wire := string(marshal(body))
	for _, forbidden := range []string{"PRIVATE_", v.Source.Selection.Original.AssetID, v.Source.Digest, v.Plan.Digest, v.InvocationID, "SourcePlan", "Command", "run.goal", "sources", "instructions"} {
		if strings.Contains(wire, forbidden) {
			t.Fatalf("private/operational material in final provider body: %s", forbidden)
		}
	}
	if len(request.Messages) != 1 || request.Messages[0].Role != "user" || request.Reference != nil || request.ImageEdit != nil || len(request.Tools) != 0 || len(render.Sources) < 2 || render.Hash == "" {
		t.Fatal("separation of visual prompt and original provenance")
	}
	v.Generation = 2
	v.RedoNote = "背景整体更明亮，保持没有文字与商品"
	v.Digest = productVisualBackgroundDigest(v)
	r2, q2, e := compileProductVisualBackground(v)
	if e != nil || !strings.HasSuffix(q2.Messages[0].Content, v.RedoNote) || r2.Hash == render.Hash {
		t.Fatal("explicit redo source", e)
	}
}
func TestProductVisualBackgroundRejectsChangedFrozenPlanAndNoImplicitRetry(t *testing.T) {
	for _, name := range []string{"corrupt-source", "corrupt-plan", "unknown-direction", "initial-redo", "missing-redo", "budget", "missing-configuration"} {
		t.Run(name, func(t *testing.T) {
			v := productVisualBackgroundFixture(t)
			switch name {
			case "corrupt-source":
				v.Source.ProductTitle += "changed"
			case "corrupt-plan":
				v.Plan.Directions[0].Prompt = "unexpected injected text"
			case "unknown-direction":
				v.DirectionID = domain.ID()
			case "initial-redo":
				v.RedoNote = "implicit retry"
			case "missing-redo":
				v.Generation = 2
			case "budget":
				v.Generation = 4
				v.RedoNote = "new version"
			case "missing-configuration":
				v.ConfigurationID = ""
			}
			v.Digest = productVisualBackgroundDigest(v)
			if _, _, e := compileProductVisualBackground(v); e == nil {
				t.Fatal("invalid frozen image source accepted")
			}
		})
	}
	v := productVisualBackgroundFixture(t)
	a, q, e := compileProductVisualBackground(v)
	if e != nil {
		t.Fatal(e)
	}
	b, r, e := compileProductVisualBackground(v)
	if e != nil || !reflect.DeepEqual(a, b) || !reflect.DeepEqual(q, r) {
		t.Fatal("original compile changed", e)
	}
}
