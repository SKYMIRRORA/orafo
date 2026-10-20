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
	"strings"
	"sync/atomic"
	"testing"
)

func testEditPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if e := png.Encode(&b, img); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func testEditImages(t *testing.T) ([]byte, []byte, []byte) {
	source := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	mask := image.NewNRGBA(source.Bounds())
	generated := image.NewNRGBA(source.Bounds())
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: uint8(17 + x), G: uint8(47 + y), B: 151, A: uint8(13 + 37*x)})
			generated.SetNRGBA(x, y, color.NRGBA{R: 250, G: 4, B: 7, A: 255})
		}
	}
	mask.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	mask.SetNRGBA(2, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 128})
	return testEditPNG(t, source), testEditPNG(t, mask), testEditPNG(t, generated)
}
func TestProtectedPixelsAndProviderMaskInversion(t *testing.T) {
	source, mask, generated := testEditImages(t)
	prepared, e := PrepareImageEdit(source, mask)
	if e != nil {
		t.Fatal(e)
	}
	inverse, _, _ := image.Decode(bytes.NewReader(prepared.ProviderMaskPNG))
	if rgba16(inverse.At(0, 0)).A != 65535 || rgba16(inverse.At(1, 1)).A != 0 {
		t.Fatal("provider mask did not invert painted-alpha semantics")
	}
	output, report, e := CompositeProtected(source, mask, generated)
	if e != nil {
		t.Fatal(e)
	}
	if !report.Verified || !report.EncodedOutputVerified || report.ProtectedPixels != 10 || report.EditablePixels != 2 {
		t.Fatalf("invalid protection evidence: %+v", report)
	}
	decoded, _, _ := image.Decode(bytes.NewReader(output))
	original, _, _ := image.Decode(bytes.NewReader(source))
	replacement, _, _ := image.Decode(bytes.NewReader(generated))
	if rgba16(decoded.At(0, 0)) != rgba16(original.At(0, 0)) || rgba16(decoded.At(1, 1)) != rgba16(replacement.At(1, 1)) {
		t.Fatal("protected or editable pixels violated")
	}
	wrong := testEditPNG(t, image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	if _, _, e = CompositeProtected(source, mask, wrong); e == nil {
		t.Fatal("resized provider output silently accepted")
	}
	empty := testEditPNG(t, image.NewNRGBA(image.Rect(0, 0, 4, 3)))
	if _, e = PrepareImageEdit(source, empty); e == nil {
		t.Fatal("empty mask allowed paid dispatch")
	}
}
func TestProtectionPreserves16BitTransparentSource(t *testing.T) {
	source := image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	source.SetNRGBA64(0, 0, color.NRGBA64{R: 1211, G: 41307, B: 57211, A: 2023})
	source.SetNRGBA64(1, 0, color.NRGBA64{R: 65535, A: 65535})
	mask := image.NewNRGBA(source.Bounds())
	mask.SetNRGBA(1, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	generated := image.NewNRGBA(source.Bounds())
	generated.SetNRGBA(1, 0, color.NRGBA{B: 255, A: 255})
	_, report, e := CompositeProtected(testEditPNG(t, source), testEditPNG(t, mask), testEditPNG(t, generated))
	if e != nil {
		t.Fatal(e)
	}
	if report.ChannelDepth != 16 || !report.Verified {
		t.Fatal("16-bit source protection not verified")
	}
}
func TestImageEditMultipartProtocolAndUnknownOutcome(t *testing.T) {
	source, mask, generated := testEditImages(t)
	prepared, e := PrepareImageEdit(source, mask)
	if e != nil {
		t.Fatal(e)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/images/edits" || !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data;") || r.Header.Get("Authorization") != "Bearer mock-key" {
			t.Error("incorrect multipart endpoint or headers")
		}
		if e := r.ParseMultipartForm(1 << 20); e != nil {
			t.Error(e)
			return
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("model") != "mock-image" || r.FormValue("size") != "4x3" || r.FormValue("n") != "1" || r.FormValue("output_format") != "png" {
			t.Error("incorrect edit controls")
		}
		for _, field := range []string{"image[]", "mask"} {
			f, h, e := r.FormFile(field)
			if e != nil {
				t.Error(e)
				continue
			}
			if h.Header.Get("Content-Type") != "image/png" {
				t.Error("input was not normalized PNG")
			}
			if _, _, e = image.Decode(f); e != nil {
				t.Error(e)
			}
			f.Close()
		}
		w.Header().Set("x-request-id", "mock-edit-receipt")
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(generated)}}})
	}))
	defer server.Close()
	g := &Gateway{Image: Channel{Endpoint: server.URL + "/v1/images/generations", Model: "mock-image", APIKey: "mock-key", AllowHTTP: true}, Client: server.Client()}
	req := Request{OperationID: "mock-op", Modality: "image", Messages: []Message{{Role: "user", Content: "edit painted area"}}, Count: 1, MaxOutputTokens: 100, ImageEdit: prepared}
	result, e := g.Generate(context.Background(), req)
	if e != nil || len(result.Artifacts) != 1 || result.ProviderRequestID != "mock-edit-receipt" || calls.Load() != 1 {
		t.Fatal("multipart edit did not settle once", e)
	}
	serialized, _ := json.Marshal(req)
	if bytes.Contains(serialized, []byte(base64.StdEncoding.EncodeToString(prepared.SourcePNG))) {
		t.Fatal("binary inputs leaked into stored request JSON")
	}
	var dropped atomic.Int32
	drop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dropped.Add(1)
		c, _, _ := w.(http.Hijacker).Hijack()
		c.Close()
	}))
	defer drop.Close()
	g.ImageEditEndpoint = drop.URL + "/images/edits"
	g.Client = drop.Client()
	_, e = g.Generate(context.Background(), req)
	var failure *Error
	if !errors.As(e, &failure) || failure.Certainty != "unknown_outcome" || failure.Retryable || dropped.Load() != 1 {
		t.Fatal("unknown image edit outcome was retried or misclassified", e)
	}
	// A supplied provider receipt must survive an ambiguous HTTP error so a
	// human can reconcile the original request without submitting it again.
	uncertain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-request-id", "mock-ambiguous-receipt")
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer uncertain.Close()
	g.ImageEditEndpoint = uncertain.URL + "/images/edits"
	g.Client = uncertain.Client()
	result, e = g.Generate(context.Background(), req)
	if !errors.As(e, &failure) || failure.Certainty != "unknown_outcome" || result.ProviderRequestID != "mock-ambiguous-receipt" || result.Outcome != "unknown_outcome" {
		t.Fatal("ambiguous provider receipt was lost", e)
	}
}
