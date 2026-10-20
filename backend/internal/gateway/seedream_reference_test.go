package gateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func referenceSeedreamRequest(t *testing.T, g *Gateway, n int) Request {
	t.Helper()
	p, e := g.ImageReferenceConfiguration()
	if e != nil {
		t.Fatal(e)
	}
	r := Request{OperationID: "immutable-reference-op", Modality: "image", Count: 1, Size: "1024x1024", MaxOutputTokens: 4096, Messages: []Message{{Role: "user", Content: "同一人物站在圆窗旁。作者 <>& 😀\n完整原文"}}, ImageReferencePlan: p, ImageReferences: &ImageReferenceInputV1{Images: []ImageReferenceBytesV1{}}}
	for i := 0; i < n; i++ {
		raw := seedreamTestPNG(t, 32+i, 40+i, false)
		r.ImageReferences.Images = append(r.ImageReferences.Images, ImageReferenceBytesV1{Index: i + 1, Role: []string{"identity", "scene", "object"}[i], SHA256: editBytesHash(raw), MIME: "image/png", Width: 32 + i, Height: 40 + i, Orientation: 1, Data: raw})
	}
	return r
}

func TestSeedreamReferenceExactOrderedJSONZeroAndThree(t *testing.T) {
	for _, n := range []int{0, 3} {
		t.Run(string(rune('0'+n)), func(t *testing.T) {
			var calls atomic.Int32
			var request Request
			raw := seedreamTestPNG(t, 1024, 1024, false)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				calls.Add(1)
				var v map[string]json.RawMessage
				if e := json.NewDecoder(q.Body).Decode(&v); e != nil {
					t.Error(e)
				}
				want := 7
				if n == 0 {
					want = 6
				}
				if len(v) != want {
					t.Errorf("unexpected provider keys: %v", v)
				}
				if q.Header.Get("Authorization") != "Bearer synthetic-edit-key" || q.Header.Get("X-Client-Request-Id") != request.OperationID {
					t.Error("wrong independent channel/operation")
				}
				var model, prompt, size, format, response string
				_ = json.Unmarshal(v["model"], &model)
				_ = json.Unmarshal(v["prompt"], &prompt)
				_ = json.Unmarshal(v["size"], &size)
				_ = json.Unmarshal(v["output_format"], &format)
				_ = json.Unmarshal(v["response_format"], &response)
				if model != SeedreamEditModel || prompt != request.Messages[0].Content || size != "1024x1024" || format != "png" || response != "b64_json" || string(v["watermark"]) != "false" {
					t.Error("provider contract drift")
				}
				var refs []string
				if n == 0 {
					if _, ok := v["image"]; ok {
						t.Error("empty references emitted")
					}
				} else {
					if json.Unmarshal(v["image"], &refs) != nil || len(refs) != n {
						t.Error("references missing")
					}
					for i, x := range refs {
						want := "data:image/png;base64," + base64.StdEncoding.EncodeToString(request.ImageReferences.Images[i].Data)
						if x != want {
							t.Error("original bytes/order altered")
						}
					}
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"model": SeedreamEditModel, "data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(raw)}}, "usage": map[string]int{"generated_images": 1, "input_images": n, "output_tokens": 137, "total_tokens": 155}})
			}))
			defer server.Close()
			g := seedreamTestGateway(server.URL)
			request = referenceSeedreamRequest(t, g, n)
			got, e := g.Generate(context.Background(), request)
			if e != nil || calls.Load() != 1 || got.Outcome != "confirmed_succeeded" || got.OutputTokens != 137 || len(got.Artifacts) != 1 {
				t.Fatal(got, e)
			}
			p := got.Artifacts[0].Provenance
			if got.Execution != nil || p["providerModel"] != SeedreamEditModel || p["providerAdapter"] != SeedreamReferenceAdapter {
				t.Fatal("dedicated reference provenance was attributed to the ordinary channel")
			}
			if p["localComposite"] != false || p["quality"] != "requires_human_review" || p["providerRawSHA256"] != editBytesHash(raw) {
				t.Fatal("false protection or raw provenance")
			}
			stored, _ := json.Marshal(request)
			if strings.Contains(string(stored), "base64") || strings.Contains(string(stored), "synthetic-edit-key") || !strings.Contains(string(stored), SeedreamReferenceAdapter) {
				t.Fatal("public request leaked original bytes/credentials or lost plan")
			}
		})
	}
}

func TestSeedreamReferenceConfigurationAndPreflightNeverFallback(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer s.Close()
	g := seedreamTestGateway(s.URL)
	_, ordinary, e := g.MethodConfiguration("image.generate")
	if e != nil {
		t.Fatal(e)
	}
	editPlan, e := g.ImageEditConfiguration()
	if e != nil {
		t.Fatal(e)
	}
	p, e := g.ImageReferenceConfiguration()
	if e != nil || p.ConfigurationDigest == editPlan.ConfigurationDigest {
		t.Fatal("edit semantic conflation", e)
	}
	g.ImageEditAPIKey = "rotated-synthetic"
	again, e := g.ImageReferenceConfiguration()
	if e != nil || !reflect.DeepEqual(p, again) {
		t.Fatal("credential entered public digest", e)
	}
	_, ordinary2, e := g.MethodConfiguration("image.generate")
	if e != nil || ordinary != ordinary2 {
		t.Fatal("ordinary adapter changed")
	}
	tests := []struct {
		name   string
		change func(*Request)
	}{
		{"order", func(r *Request) { r.ImageReferences.Images[0].Index = 2 }},
		{"role", func(r *Request) { r.ImageReferences.Images[0].Role = "firstFrame" }},
		{"hash", func(r *Request) { r.ImageReferences.Images[0].Data[0] ^= 1 }},
		{"size", func(r *Request) { r.Size = "64x64" }},
		{"orientation", func(r *Request) { r.ImageReferences.Images[0].Orientation = 6 }},
		{"legacy-reference", func(r *Request) { r.Reference = &ReferenceImage{} }},
		{"mask", func(r *Request) { r.ImageEdit = &ImageEditInput{} }},
		{"system", func(r *Request) { r.Messages[0].Role = "system" }},
		{"extra-output", func(r *Request) { r.Count = 2 }},
		{"plan", func(r *Request) { r.ImageReferencePlan.ConfigurationDigest = strings.Repeat("0", 64) }},
	}
	for _, v := range tests {
		t.Run(v.name, func(t *testing.T) {
			r := referenceSeedreamRequest(t, g, 3)
			v.change(&r)
			if _, e := g.Generate(context.Background(), r); e == nil {
				t.Fatal("invalid request dispatched")
			}
		})
	}
	r := referenceSeedreamRequest(t, g, 0)
	g.ImageEditAPIKey = ""
	if _, e = g.Generate(context.Background(), r); e == nil {
		t.Fatal("missing channel fell back")
	}
	if calls.Load() != 0 {
		t.Fatal("preflight made external call")
	}
}

func TestSeedreamReferenceUnknownRedirectAndMalformedOutput(t *testing.T) {
	for _, kind := range []string{"server", "redirect", "url", "dimensions", "multiple", "model"} {
		t.Run(kind, func(t *testing.T) {
			var calls atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if kind == "server" {
					http.Error(w, "fixture", 500)
					return
				}
				if kind == "redirect" {
					http.Redirect(w, r, "/elsewhere", 307)
					return
				}
				raw := seedreamTestPNG(t, 1024, 1024, false)
				if kind == "dimensions" {
					raw = seedreamTestPNG(t, 64, 64, false)
				}
				data := []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(raw)}}
				if kind == "url" {
					data[0] = map[string]string{"url": "https://invalid.example/original.png"}
				}
				if kind == "multiple" {
					data = append(data, data[0])
				}
				model := SeedreamEditModel
				if kind == "model" {
					model = "different-snapshot"
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"model": model, "data": data})
			}))
			defer s.Close()
			g := seedreamTestGateway(s.URL)
			_, e := g.Generate(context.Background(), referenceSeedreamRequest(t, g, 0))
			var ge *Error
			if !errors.As(e, &ge) || calls.Load() != 1 {
				t.Fatal("response/one POST", e, calls.Load())
			}
			if (kind == "server" || kind == "redirect") && ge.Certainty != "unknown_outcome" {
				t.Fatal("lost ambiguity", ge)
			}
		})
	}
}
