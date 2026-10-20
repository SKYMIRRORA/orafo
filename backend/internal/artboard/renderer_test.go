package artboard

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
)

func runtimeFixture(t *testing.T) (Renderer, Profile) {
	t.Helper()
	dir := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed Linux Canvas runtime required")
	}
	r := Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	p, e := r.Profile(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	return r, p
}
func requestFixture(t *testing.T, p Profile, transparent bool) Request {
	t.Helper()
	i := image.NewNRGBA(image.Rect(0, 0, 18, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 18; x++ {
			i.SetNRGBA(x, y, color.NRGBA{uint8(20 + x*7), uint8(15 + y*9), 80, 255})
		}
	}
	if transparent {
		i.SetNRGBA(0, 0, color.NRGBA{})
	}
	var b bytes.Buffer
	if e := png.Encode(&b, i); e != nil {
		t.Fatal(e)
	}
	a := Image{AssetID: domain.ID(), SHA256: sum(b.Bytes()), MIMEType: "image/png", Width: 18, Height: 12, Orientation: 1, Bytes: b.Bytes()}
	layer := Layer{ID: domain.ID(), Type: "image", X: 8, Y: 50, Width: 18, Height: 12, Opacity: 1, AssetID: a.AssetID}
	return Request{SchemaVersion: 1, RenderID: domain.ID(), ProfileDigest: p.Digest, Board: Board{Width: 128, Height: 96, Background: "#ffffff", Elements: []Layer{{ID: domain.ID(), Type: "text", X: 8, Y: 4, Width: 112, Height: 42, Opacity: 1, Text: "来源 <>&\n350 mL", FontID: p.Fonts[0].ID, FontSize: 12, FontWeight: 400, LineHeight: 1.3, Color: "#19372f"}, layer}}, Images: []Image{a}, Fonts: []FontSelection{{FontID: p.Fonts[0].ID, SHA256: p.Fonts[0].SHA256}}, ProtectedImages: []ProtectedImage{{LayerID: layer.ID, AssetID: a.AssetID, SHA256: a.SHA256, Mode: "intact-rectangle", Scale: "one-to-one"}}}
}
func saveWire(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("ORAFO_ARTBOARD_TEST_EVIDENCE_DIR")
	if dir == "" {
		return
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}
func savePNG(t *testing.T, name string, b []byte) {
	t.Helper()
	dir := os.Getenv("ORAFO_ARTBOARD_TEST_EVIDENCE_DIR")
	if dir != "" {
		if e := os.WriteFile(filepath.Join(dir, name+".png"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func TestArtboardActualPNGDeterminismAndProtectedPixels(t *testing.T) {
	r, p := runtimeFixture(t)
	ctx := context.Background()
	in := requestFixture(t, p, false)
	first, e := r.Render(ctx, in)
	if e != nil {
		t.Fatal(e)
	}
	again, e := r.Render(ctx, in)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(first.PNG, again.PNG) || first.SHA256 != again.SHA256 {
		t.Fatal("cold browser restart changed same PNG bytes")
	}
	original, e := png.Decode(bytes.NewReader(in.Images[0].Bytes))
	if e != nil {
		t.Fatal(e)
	}
	output, e := png.Decode(bytes.NewReader(first.PNG))
	if e != nil {
		t.Fatal(e)
	}
	for y := 0; y < 12; y++ {
		for x := 0; x < 18; x++ {
			a, b, c, d := original.At(x, y).RGBA()
			w, q, z, s := output.At(x+8, y+50).RGBA()
			if a != w || b != q || c != z || d != s {
				t.Fatalf("1:1 source pixels changed at %d,%d", x, y)
			}
		}
	}
	saveWire(t, "actual-profile", p)
	saveWire(t, "actual-request", in)
	saveWire(t, "actual-report", first)
	savePNG(t, "actual-original", in.Images[0].Bytes)
	savePNG(t, "actual-output", first.PNG)
}
func TestArtboardThreeActualOutputSizes(t *testing.T) {
	r, p := runtimeFixture(t)
	for _, s := range []struct {
		name string
		w, h int
	}{{"square", 1080, 1080}, {"portrait", 1080, 1350}, {"landscape", 1920, 1080}} {
		t.Run(s.name, func(t *testing.T) {
			in := requestFixture(t, p, false)
			in.Board.Width = s.w
			in.Board.Height = s.h
			out, e := r.Render(context.Background(), in)
			if e != nil {
				t.Fatal(e)
			}
			if out.Width != s.w || out.Height != s.h {
				t.Fatal("wrong actual size")
			}
			saveWire(t, "actual-"+s.name+"-report", out)
			savePNG(t, "actual-"+s.name, out.PNG)
		})
	}
}
func TestArtboardRejectsResourceAndProtectionChanges(t *testing.T) {
	r, p := runtimeFixture(t)
	cases := []struct {
		name   string
		mutate func(*Request)
	}{
		{"profile", func(v *Request) { v.ProfileDigest = strings.Repeat("f", 64) }},
		{"source-sha", func(v *Request) { v.Images[0].Bytes[20] ^= 1 }},
		{"source-dimensions", func(v *Request) { v.Images[0].Width++ }},
		{"source-orientation", func(v *Request) { v.Images[0].Orientation = 3 }},
		{"font-sha", func(v *Request) { v.Fonts[0].SHA256 = strings.Repeat("f", 64) }},
		{"missing-glyph", func(v *Request) { v.Board.Elements[0].Text = "\U0010ffff" }},
		{"actual-text-overflow", func(v *Request) { v.Board.Elements[0].Width = 8; v.Board.Elements[0].Height = 8 }},
		{"product-opacity", func(v *Request) { v.Board.Elements[1].Opacity = .5 }},
		{"product-rotation", func(v *Request) { v.Board.Elements[1].Rotation = 15 }},
		{"product-crop", func(v *Request) { v.Board.Elements[1].X = -1 }},
		{"product-stretch", func(v *Request) { v.Board.Elements[1].Width++ }},
		{"product-covered", func(v *Request) {
			v.Board.Elements = append(v.Board.Elements, Layer{ID: domain.ID(), Type: "rect", X: 8, Y: 50, Width: 10, Height: 10, Opacity: 1, Color: "#000000"})
		}},
		{"product-covered-by-rotated-layer", func(v *Request) {
			// The unrotated rectangle is above the product; its rotated bounds cover it.
			v.Board.Elements = append(v.Board.Elements, Layer{ID: domain.ID(), Type: "rect", X: 0, Y: 39, Width: 48, Height: 8, Rotation: 45, Opacity: 1, Color: "#000000"})
		}},
		{"false-alpha", func(v *Request) {
			v.ProtectedImages[0].Mode = "verified-alpha"
			v.ProtectedImages[0].SourceBoundaryConfirmed = true
		}},
		{"alpha-unconfirmed", func(v *Request) { v.ProtectedImages[0].Mode = "verified-alpha" }},
		{"oversize", func(v *Request) { v.Board.Width = 8192; v.Board.Height = 8192 }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			in := requestFixture(t, p, false)
			test.mutate(&in)
			if _, e := r.Render(context.Background(), in); e == nil {
				t.Fatal("invalid request rendered")
			}
		})
	}
	in := requestFixture(t, p, true)
	in.ProtectedImages[0].Mode = "verified-alpha"
	in.ProtectedImages[0].SourceBoundaryConfirmed = true
	if _, e := r.Render(context.Background(), in); e != nil {
		t.Fatal("actual alpha with explicit confirmation rejected", e)
	}
}

func TestArtboardActualJPEGOrientation(t *testing.T) {
	r, p := runtimeFixture(t)
	i := image.NewRGBA(image.Rect(0, 0, 30, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 30; x++ {
			if x < 15 {
				i.Set(x, y, color.RGBA{220, 20, 20, 255})
			} else {
				i.Set(x, y, color.RGBA{20, 20, 220, 255})
			}
		}
	}
	var encoded bytes.Buffer
	if e := jpeg.Encode(&encoded, i, &jpeg.Options{Quality: 95}); e != nil {
		t.Fatal(e)
	}
	tiff := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 0, 0}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	segment := []byte{0xff, 0xe1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:4], uint16(len(payload)+2))
	segment = append(segment, payload...)
	raw := append(append(append([]byte{}, encoded.Bytes()[:2]...), segment...), encoded.Bytes()[2:]...)
	in := requestFixture(t, p, false)
	in.Images[0].Bytes = raw
	in.Images[0].SHA256 = sum(raw)
	in.Images[0].MIMEType = "image/jpeg"
	in.Images[0].Width = 30
	in.Images[0].Height = 20
	in.Images[0].Orientation = 6
	in.ProtectedImages[0].SHA256 = sum(raw)
	in.Board.Elements[1].Width = 20
	in.Board.Elements[1].Height = 30
	out, e := r.Render(context.Background(), in)
	if e != nil {
		t.Fatal(e)
	}
	actual, e := png.Decode(bytes.NewReader(out.PNG))
	if e != nil {
		t.Fatal(e)
	}
	red, _, blue, _ := actual.At(18, 55).RGBA()
	if red <= blue {
		t.Fatal("rotated JPEG red half not at actual top")
	}
	red, _, blue, _ = actual.At(18, 75).RGBA()
	if blue <= red {
		t.Fatal("rotated JPEG blue half not at actual bottom")
	}
	savePNG(t, "actual-jpeg-oriented-output", out.PNG)
	in.Images[0].Orientation = 8
	if _, e = r.Render(context.Background(), in); e == nil {
		t.Fatal("same-size conflicting orientation accepted")
	}
}
func TestArtboardRejectsURLAndUnknownWire(t *testing.T) {
	r, p := runtimeFixture(t)
	raw, e := json.Marshal(requestFixture(t, p, false))
	if e != nil {
		t.Fatal(e)
	}
	for _, url := range []string{"https://example.com/image.png", "http://127.0.0.1:7/private", "http://169.254.169.254/latest/meta-data/", "file:///etc/passwd", "data:image/svg+xml,<svg onload=alert(1)>"} {
		t.Run(url, func(t *testing.T) {
			var v map[string]any
			json.Unmarshal(raw, &v)
			e := v["board"].(map[string]any)["elements"].([]any)[1].(map[string]any)
			e["url"] = url
			b, _ := json.Marshal(v)
			if _, err := r.command(context.Background(), b); err == nil {
				t.Fatal("URL accepted")
			}
		})
	}
}
func TestArtboardActualNetworkProbe(t *testing.T) {
	r, _ := runtimeFixture(t)
	cmd := exec.Command(r.NodePath, filepath.Join(r.Directory, "network-probe.mjs"))
	b, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatal(string(b), e)
	}
	var got struct {
		Requests int      `json:"serverRequests"`
		Blocked  []string `json:"blockedKinds"`
	}
	if e = json.Unmarshal(b, &got); e != nil || got.Requests != 0 || len(got.Blocked) < 2 {
		t.Fatal("network boundary not proven", string(b), e)
	}
	saveWire(t, "actual-network-probe", json.RawMessage(b))
}
func TestArtboardCancellation(t *testing.T) {
	r, p := runtimeFixture(t)
	in := requestFixture(t, p, false)
	in.Board.Width = 8192
	in.Board.Height = 4096
	in.Board.Elements = []Layer{}
	in.Fonts = []FontSelection{}
	in.ProtectedImages = []ProtectedImage{}
	for i := 0; i < 64; i++ {
		in.Board.Elements = append(in.Board.Elements, Layer{ID: domain.ID(), Type: "image", X: 0, Y: 0, Width: 8192, Height: 4096, Opacity: .7, AssetID: in.Images[0].AssetID})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	start := time.Now()
	baseline := rendererProcesses(t)
	if len(baseline) != 0 {
		t.Fatal("isolated test container already has renderer processes", baseline)
	}
	finished := make(chan error, 1)
	go func() { _, err := r.Render(ctx, in); finished <- err }()
	var observed []string
	for time.Since(start) < 10*time.Second {
		observed = rendererProcesses(t)
		browserFound := false
		for _, process := range observed {
			if strings.Contains(process, "chrome-headless-shell") {
				browserFound = true
			}
		}
		if browserFound {
			break
		}
		select {
		case err := <-finished:
			t.Fatal("renderer finished before browser cancellation was exercised", err)
		default:
		}
		time.Sleep(20 * time.Millisecond)
	}
	browserFound := false
	for _, process := range observed {
		if strings.Contains(process, "chrome-headless-shell") {
			browserFound = true
		}
	}
	if !browserFound {
		t.Fatal("actual browser was not observed before cancellation", observed)
	}
	cancelledAt := time.Now()
	cancel()
	if e := <-finished; e == nil || ctx.Err() == nil {
		t.Fatal("cancelled render returned result", e)
	}
	if time.Since(cancelledAt) > 8*time.Second {
		t.Fatal("cancelled renderer did not stop within bounded grace")
	}
	var remaining []string
	for time.Since(cancelledAt) < 8*time.Second {
		remaining = rendererProcesses(t)
		if len(remaining) == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(remaining) != 0 {
		t.Fatal("renderer left running descendants after cancellation", remaining)
	}
	saveWire(t, "actual-cancellation", map[string]any{"browserObservedBeforeCancel": true, "observedProcessCount": len(observed), "remainingProcessCount": len(remaining), "returnedWithinGrace": true})
}

// Only the isolated Linux test container is scanned; no host/service process is queried.
func rendererProcesses(t *testing.T) []string {
	t.Helper()
	entries, e := os.ReadDir("/proc")
	if e != nil {
		t.Fatal(e)
	}
	out := []string{}
	for _, entry := range entries {
		if _, e := strconv.Atoi(entry.Name()); e != nil {
			continue
		}
		b, e := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
		if e != nil || len(b) == 0 {
			continue
		}
		line := string(b)
		if strings.Contains(line, "/opt/orafo-renderer/cli.mjs") || strings.Contains(line, "/chrome-headless-shell-linux64/chrome-headless-shell") {
			out = append(out, entry.Name()+":"+strings.ReplaceAll(line, "\x00", " "))
		}
	}
	return out
}

func TestArtboardFixedRuntimeTamperRejected(t *testing.T) {
	r, _ := runtimeFixture(t)
	raw, e := os.ReadFile(filepath.Join(r.Directory, "renderer-profile.json"))
	if e != nil {
		t.Fatal(e)
	}
	var declared struct {
		Files []struct {
			Path string `json:"path"`
		} `json:"files"`
		Fonts []struct {
			Path string `json:"path"`
		} `json:"fonts"`
	}
	if e = json.Unmarshal(raw, &declared); e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	names := []string{"renderer-profile.json", "runtime-dependency-manifest.json"}
	for _, f := range declared.Files {
		names = append(names, f.Path)
	}
	for _, name := range names {
		b, e := os.ReadFile(filepath.Join(r.Directory, name))
		if e != nil {
			t.Fatal(e)
		}
		target := filepath.Join(dir, name)
		if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(target, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	copyRuntime := Renderer{NodePath: r.NodePath, Directory: dir}
	if _, e = copyRuntime.Profile(context.Background()); e != nil {
		t.Fatal("untampered copied runtime failed", e)
	}
	for _, name := range []string{"artboard.bundle.js", declared.Fonts[0].Path, "runtime-dependency-manifest.json"} {
		t.Run(name, func(t *testing.T) {
			target := filepath.Join(dir, name)
			original, e := os.ReadFile(target)
			if e != nil {
				t.Fatal(e)
			}
			defer os.WriteFile(target, original, 0600)
			if e = os.WriteFile(target, append(append([]byte{}, original...), '\n'), 0600); e != nil {
				t.Fatal(e)
			}
			if _, e = copyRuntime.Profile(context.Background()); e == nil {
				t.Fatal("tampered runtime accepted")
			}
		})
	}
}
