package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPipeCopyCannotBypassOutputLimits(t *testing.T) {
	data := strings.Repeat("x", 1<<20)
	log := &boundedLog{max: 32768}
	n, e := io.Copy(log, io.LimitReader(strings.NewReader(data), int64(len(data))))
	if e != nil || n != int64(len(data)) || log.Len() != 32768 || log.dropped != int64(len(data)-32768) {
		t.Fatal("pipe bypassed log bound", n, e, log.Len(), log.dropped)
	}
	output := &cappedBuffer{max: 32768}
	_, e = io.Copy(output, io.LimitReader(strings.NewReader(data), int64(len(data))))
	if e == nil || output.Len() > 32768 {
		t.Fatal("pipe bypassed structured output bound", e, output.Len())
	}
}

func sampleRequest(t *testing.T) Request {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 24, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 24; x++ {
			im.Set(x, y, color.RGBA{200, 50, 90, 255})
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, im); e != nil {
		t.Fatal(e)
	}
	return Request{OperationID: "operation-test-1", Manifest: Manifest{SchemaVersion: 1, Files: []InputFile{{AssetID: "asset-test-1", MediaType: "image/png", Data: b.Bytes(), SHA256: Sum(b.Bytes())}}}}
}
func TestManifestIdentityAndByteIntegrity(t *testing.T) {
	r := sampleRequest(t)
	first, e := Validate(r)
	if e != nil {
		t.Fatal(e)
	}
	second, _ := Validate(r)
	if first != second {
		t.Fatal("unstable digest")
	}
	r.Manifest.Files[0].Data[0] ^= 1
	if _, e = Validate(r); ErrorCode(e) != "input_invalid" {
		t.Fatal("corrupt original accepted")
	}
	r = sampleRequest(t)
	r.OperationID = "../escape"
	if _, e = Validate(r); e == nil {
		t.Fatal("path identity accepted")
	}
	r = sampleRequest(t)
	r.Manifest.Files = append(r.Manifest.Files, r.Manifest.Files[0])
	if _, e = Validate(r); e == nil {
		t.Fatal("ambiguous duplicate assets accepted")
	}
}
func TestHTTPClientDoesNotRedirectCredentialsOrReplay(t *testing.T) {
	count := 0
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { count++ }))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 307) }))
	defer source.Close()
	c := NewHTTPClient(source.URL, "synthetic-service-token")
	c.AllowLoopbackHTTP = true
	if _, e := c.Start(context.Background(), sampleRequest(t)); e == nil {
		t.Fatal("redirect accepted")
	}
	if count != 0 {
		t.Fatal("credentials or original write followed redirect")
	}
	c = NewHTTPClient("http://192.0.2.10:8810", "synthetic-service-token")
	if _, e := c.Get(context.Background(), "operation-test-1"); e == nil {
		t.Fatal("remote plaintext allowed")
	}
}
func TestIndependentOutputValidatorRejectsWrongSourceAndActiveContent(t *testing.T) {
	r := sampleRequest(t)
	im := image.NewRGBA(image.Rect(0, 0, 240, 136))
	var b bytes.Buffer
	if e := png.Encode(&b, im); e != nil {
		t.Fatal(e)
	}
	report := Report{SchemaVersion: 1, Profile: Profile, Files: []FileReport{{AssetID: r.Manifest.Files[0].AssetID, SHA256: r.Manifest.Files[0].SHA256, MediaType: "image/png", Bytes: len(r.Manifest.Files[0].Data), Width: 24, Height: 16, VideoStreams: 1}}, ContactSheet: SheetReport{Width: 240, Height: 136, Columns: 1, Rows: 1, Frames: 1}}
	raw, _ := json.Marshal(report)
	if _, e := ValidateOutputs(r, raw, b.Bytes()); e != nil {
		t.Fatal(e)
	}
	report.Files[0].SHA256 = Sum([]byte("different source"))
	raw, _ = json.Marshal(report)
	if _, e := ValidateOutputs(r, raw, b.Bytes()); e == nil {
		t.Fatal("foreign source receipt accepted")
	}
	report.Files[0].SHA256 = r.Manifest.Files[0].SHA256
	raw, _ = json.Marshal(report)
	if _, e := ValidateOutputs(r, raw, []byte("<svg onload=alert(1)>")); e == nil {
		t.Fatal("active content accepted as PNG")
	}
}

func TestFrameSizeUsesSharedPixelBudget(t *testing.T) {
	if !FrameSizeAllowed(20000, 1600) || !FrameSizeAllowed(16385, 1) || !FrameSizeAllowed(0, 0) {
		t.Fatal("wide frame inside the shared budget was rejected")
	}
	if FrameSizeAllowed(20000, 2000) || FrameSizeAllowed(-1, 1) || FrameSizeAllowed(MaxFramePixels+1, 0) {
		t.Fatal("frame outside the shared budget was accepted")
	}
}
