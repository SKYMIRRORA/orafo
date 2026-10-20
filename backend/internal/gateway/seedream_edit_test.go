package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func seedreamTestPNG(t *testing.T, w, h int, mask bool) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := color.NRGBA{R: 13, G: 47, B: 93, A: 255}
			if mask {
				v = color.NRGBA{A: 255}
				if x >= w/4 && x < w/2 && y >= h/4 && y < h/2 {
					v = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
				}
			}
			im.SetNRGBA(x, y, v)
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, im); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func seedreamTestGateway(url string) *Gateway {
	return &Gateway{ImageEditProtocol: SeedreamEditProtocol, ImageEditModel: SeedreamEditModel, ImageEditAPIKey: "synthetic-edit-key", ImageEditEndpoint: url, ImageEditAllowHTTP: true, Image: Channel{Endpoint: "http://127.0.0.1:1/generations", Model: "image-01", APIKey: "different-synthetic-key", AllowHTTP: true}, ImageProtocol: "minimax"}
}
func seedreamTestRequest(t *testing.T, g *Gateway, w, h int) Request {
	t.Helper()
	p, e := PrepareImageEdit(seedreamTestPNG(t, w, h, false), seedreamTestPNG(t, w, h, true))
	if e != nil {
		t.Fatal(e)
	}
	if e = g.BindImageEditProvider(p); e != nil {
		t.Fatal(e)
	}
	return Request{OperationID: "fixed-edit-op", Modality: "image", Count: 1, Size: "1024x1024", MaxOutputTokens: 4096, Messages: []Message{{Role: "user", Content: "只把涂抹的角落换成一朵小花。保留原图<>&"}}, ImageEdit: p}
}
func TestSeedreamDedicatedConfigurationPreservesOrdinaryPinsAndLegacyWire(t *testing.T) {
	g := seedreamTestGateway("http://127.0.0.1:1/images/generations")
	_, before, e := g.MethodConfiguration("image.generate")
	if e != nil {
		t.Fatal(e)
	}
	_, refBefore, e := g.ReferenceConfiguration("image")
	if e != nil {
		t.Fatal(e)
	}
	p, e := g.ImageEditConfiguration()
	if e != nil || !p.Valid() {
		t.Fatal(p, e)
	}
	g.ImageEditAPIKey = "rotated-synthetic-key"
	again, e := g.ImageEditConfiguration()
	if e != nil || !reflect.DeepEqual(p, again) {
		t.Fatal("credential rotation altered plan", e)
	}
	g.ImageEditEndpoint = "http://127.0.0.1:2/images/generations"
	changed, e := g.ImageEditConfiguration()
	if e != nil || changed.ConfigurationDigest == p.ConfigurationDigest {
		t.Fatal("route not pinned")
	}
	_, after, e := g.MethodConfiguration("image.generate")
	_, refAfter, re := g.ReferenceConfiguration("image")
	if e != nil || re != nil || before != after || refBefore != refAfter {
		t.Fatal("ordinary MiniMax dependency changed")
	}
	for _, mutate := range []func(*Gateway){func(x *Gateway) { x.ImageEditProtocol = "unknown" }, func(x *Gateway) { x.ImageEditModel = "doubao-seedream-5-0-pro" }, func(x *Gateway) { x.ImageEditAPIKey = "" }, func(x *Gateway) { x.ImageEditProtocol = "" }} {
		v := *g
		mutate(&v)
		if _, e = v.ImageEditConfiguration(); e == nil {
			t.Fatal("invalid partial config accepted")
		}
	}
	old := &Gateway{Image: Channel{Endpoint: "http://127.0.0.1:1/generations", Model: "legacy", APIKey: "synthetic", AllowHTTP: true}}
	plan, e := old.ImageEditConfiguration()
	if plan != nil || e != nil || old.imageEditChannel().Endpoint != "http://127.0.0.1:1/edits" {
		t.Fatal("legacy changed")
	}
	input := ImageEditInput{SourceSHA256: "source", MaskSHA256: "mask", Width: 3, Height: 2, Recipe: ImageEditRecipe}
	raw, _ := json.Marshal(input)
	if string(raw) != `{"sourceSha256":"source","maskSha256":"mask","width":3,"height":2,"recipe":"orafo.masked-source-pixel-preservation.v1"}` {
		t.Fatal(string(raw))
	}
}
func TestSeedreamSingleJSONActualPNGAndReportedUsage(t *testing.T) {
	calls := 0
	rawPNG := seedreamTestPNG(t, 1024, 1024, false)
	var g *Gateway
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		calls++
		if q.Method != "POST" || q.Header.Get("Content-Type") != "application/json" || q.Header.Get("Authorization") != "Bearer synthetic-edit-key" {
			t.Error("wrong independent channel")
		}
		var body map[string]any
		if e := json.NewDecoder(q.Body).Decode(&body); e != nil {
			t.Fatal(e)
		}
		expected := []string{"model", "prompt", "image", "size", "output_format", "response_format", "watermark"}
		if len(body) != len(expected) {
			t.Error(body)
		}
		for _, k := range expected {
			if _, ok := body[k]; !ok {
				t.Error("missing", k)
			}
		}
		if body["model"] != SeedreamEditModel || body["size"] != "1024x1024" || body["response_format"] != "b64_json" || body["output_format"] != "png" {
			t.Error(body)
		}
		value, _ := body["image"].(string)
		b, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, "data:image/png;base64,"))
		if e != nil || !bytes.Equal(b, rawPNG) {
			t.Error("source bytes replaced")
		}
		if !strings.Contains(body["prompt"].(string), "只把涂抹的角落") || !strings.Contains(body["prompt"].(string), "左256、上256、右512、下512") {
			t.Error("exact author/bounds missing")
		}
		w.Header().Set("x-request-id", "original-request-id")
		json.NewEncoder(w).Encode(map[string]any{"model": SeedreamEditModel, "data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(rawPNG)}}, "usage": map[string]int{"generated_images": 1, "input_images": 1, "output_tokens": 4096, "total_tokens": 4096}})
	}))
	defer server.Close()
	g = seedreamTestGateway(server.URL)
	r := seedreamTestRequest(t, g, 1024, 1024)
	result, e := g.Generate(context.Background(), r)
	if e != nil || calls != 1 || result.Outcome != "confirmed_succeeded" || result.OutputTokens != 4096 || result.ProviderRequestID != "original-request-id" || len(result.Artifacts) != 1 {
		t.Fatal(result, e, calls)
	}
	f := result.Artifacts[0]
	if result.Execution != nil || f.Provenance["providerModel"] != SeedreamEditModel || f.Provenance["providerAdapter"] != SeedreamEditAdapter {
		t.Fatal("dedicated edit provenance was attributed to the ordinary channel")
	}
	if !bytes.Equal(f.Data, rawPNG) || f.Provenance["providerRawSHA256"] != editBytesHash(rawPNG) || f.Provenance["providerMaskSupported"] != false {
		t.Fatal("raw/provenance mismatch")
	}
}
func TestSeedreamBoundariesRefuseBeforePost(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) }))
	defer server.Close()
	g := seedreamTestGateway(server.URL)
	small := seedreamTestRequest(t, g, 64, 64)
	if _, e := g.Generate(context.Background(), small); e == nil {
		t.Fatal("64x64 accepted")
	}
	r := seedreamTestRequest(t, g, 1024, 1024)
	for _, mutate := range []func(*Request){func(x *Request) { x.Size = "64x64" }, func(x *Request) { x.Count = 2 }, func(x *Request) { x.ImageEdit.ProviderPlan = nil }, func(x *Request) { x.ImageEdit.SubmittedSourceSHA256 = "corrupt" }, func(x *Request) { x.ImageEdit.EditableBounds.Left++ }, func(x *Request) { x.ImageEdit.Width = 2000 }, func(x *Request) { x.Reference = &ReferenceImage{} }} {
		v := r
		edit := *r.ImageEdit
		bounds := *edit.EditableBounds
		edit.EditableBounds = &bounds
		v.ImageEdit = &edit
		mutate(&v)
		if _, e := g.Generate(context.Background(), v); e == nil {
			t.Fatal("tampered request accepted")
		}
	}
	if calls != 0 {
		t.Fatal("invalid preflight dispatched", calls)
	}
}
func TestSeedreamRedirectAndURLAndUnknownNeverRetry(t *testing.T) {
	secondCalls := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { secondCalls++ }))
	defer other.Close()
	for _, kind := range []string{"redirect", "url", "two", "disconnect"} {
		t.Run(kind, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				switch kind {
				case "redirect":
					http.Redirect(w, r, other.URL, 307)
				case "url":
					json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"url": other.URL}}})
				case "two":
					json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{}, {}}})
				case "disconnect":
					c, _, _ := w.(http.Hijacker).Hijack()
					c.Close()
				}
			}))
			defer server.Close()
			g := seedreamTestGateway(server.URL)
			g.Client = server.Client()
			_, e := g.Generate(context.Background(), seedreamTestRequest(t, g, 1024, 1024))
			var ge *Error
			if !errors.As(e, &ge) || ge.Retryable || calls != 1 {
				t.Fatal(e, calls)
			}
			if (kind == "redirect" || kind == "disconnect") && ge.Certainty != "unknown_outcome" {
				t.Fatal("uncertain transport mislabeled", e)
			}
		})
	}
	if secondCalls != 0 {
		t.Fatal("redirect or output URL followed")
	}
}
