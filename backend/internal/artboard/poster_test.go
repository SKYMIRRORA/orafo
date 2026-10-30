package artboard

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestPosterExportRendersSquareText(t *testing.T) {
	dir := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	configured := dir != ""
	if !configured {
		var err error
		dir, err = filepath.Abs(filepath.Join("..", "..", "renderer"))
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "renderer-profile.json")); os.IsNotExist(err) && !configured {
		t.Skip("pinned renderer profile is not on this machine")
	} else if err != nil {
		t.Fatal(err)
	}
	renderer, err := LocalNodeRenderer(dir)
	if err != nil {
		if !configured && posterRuntimeAbsent(err) {
			t.Skip("pinned renderer profile is not on this machine")
		}
		t.Fatalf("renderer: %v", err)
	}
	layout := PosterLayout{
		Width: 1080, Height: 1080, Background: "#141414",
		Elements: []PosterElement{{
			ID: domain.ID(), Type: "text",
			X: 80, Y: 420, Width: 920, Height: 220,
			Text: "图文", FontSize: 72, FontWeight: 400, Color: "#f5f5f5",
			TextAlign: "center",
		}},
	}
	raw, err := RenderPosterPage(context.Background(), renderer, PosterSource{Layout: layout})
	if err != nil {
		if !configured && posterRuntimeAbsent(err) {
			t.Skip("pinned renderer profile is not on this machine")
		}
		t.Fatalf("renderer: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 1080 || img.Bounds().Dy() != 1080 {
		t.Fatalf("png size %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	if !pngHasText(img) {
		t.Fatal("rendered PNG does not contain the text layer")
	}
	if !bytes.Contains(raw, []byte("AI 生成")) {
		t.Fatal("png missing AI mark")
	}
}

func posterRuntimeAbsent(err error) bool {
	var de *domain.Error
	if errors.As(err, &de) {
		if de.Code == "artboard_runtime_unavailable" {
			return true
		}
		if de.Code == "invalid_argument" && (strings.Contains(de.Message, "renderer-profile") || strings.Contains(de.Message, "画板导出未配置")) {
			return true
		}
		if de.Code == "artboard_render_failed" {
			msg := de.Message
			return strings.Contains(msg, "ARTBOARD_RENDER_FAILED") || strings.Contains(msg, "ENOENT") || strings.Contains(msg, "renderer-profile.json") || strings.Contains(msg, "runtime-dependency-manifest.json")
		}
	}
	return false
}

func TestLocalNodeRendererMissingProfile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cli.mjs"), []byte("// test stub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LocalNodeRenderer(dir)
	if err == nil {
		t.Fatal("expected missing renderer-profile.json to fail")
	}
	var de *domain.Error
	if !errors.As(err, &de) || de.Code != "invalid_argument" || !strings.Contains(de.Message, "画板导出未配置") {
		t.Fatalf("got %v", err)
	}
}

func pngHasText(img image.Image) bool {
	bounds := img.Bounds()
	var light, dark int
	for y := bounds.Min.Y; y < bounds.Max.Y; y += 4 {
		for x := bounds.Min.X; x < bounds.Max.X; x += 4 {
			r, g, b, _ := img.At(x, y).RGBA()
			if r > 40000 && g > 40000 && b > 40000 {
				light++
			} else {
				dark++
			}
		}
	}
	return light > 8 && dark > 8
}

func TestPosterAIMarkKeepsPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	src.SetNRGBA(1, 1, color.NRGBA{R: 40, G: 50, B: 60, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	marked, err := StampAIGenerated(buf.Bytes(), "Seedream")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(marked, []byte("AI 生成")) || !bytes.Contains(marked, []byte("Seedream")) {
		t.Fatal("mark missing")
	}
	img, err := png.Decode(bytes.NewReader(marked))
	if err != nil {
		t.Fatal(err)
	}
	if !samePixel(img.At(0, 0), src.At(0, 0)) || !samePixel(img.At(1, 1), src.At(1, 1)) {
		t.Fatal("visible pixels changed")
	}
	plain, err := StampAIGenerated(buf.Bytes(), "")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(plain, []byte("AI 生成")) || bytes.Contains(plain, []byte("Seedream")) {
		t.Fatal("provider leaked into an unmarked page")
	}
}

func samePixel(a, b color.Color) bool {
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func TestPosterDownloadNames(t *testing.T) {
	tiny := mustPNG(t)
	name, mimeType, body, err := PosterDownload([][]byte{tiny})
	if err != nil || name != "01.png" || mimeType != "image/png" || !bytes.Equal(body, tiny) {
		t.Fatalf("single %s %s %v", name, mimeType, err)
	}
	name, mimeType, body, err = PosterDownload([][]byte{tiny, tiny})
	if err != nil || name != "图文.zip" || mimeType != "application/zip" {
		t.Fatalf("zip %s %s %v", name, mimeType, err)
	}
	entries := zipNames(t, body)
	if len(entries) != 2 || entries[0] != "01.png" || entries[1] != "02.png" {
		t.Fatalf("entries %v", entries)
	}
	if _, _, _, err = PosterDownload(nil); err == nil || err.Error() != "没有可导出的页面" {
		t.Fatal(err)
	}
}

func TestPosterBaseImageIsALayer(t *testing.T) {
	base := domain.ID()
	textID := domain.ID()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	profile := Profile{Fonts: []Font{
		{ID: "noto-sans-sc-v1", SHA256: strings.Repeat("ab", 32)},
		{ID: "noto-serif-sc-v1", SHA256: strings.Repeat("cd", 32)},
	}, Digest: strings.Repeat("ef", 32)}
	layout := PosterLayout{
		Width: 1080, Height: 1080, Background: "#141414",
		Elements: []PosterElement{{
			ID: textID, Type: "text", X: 10, Y: 10, Width: 400, Height: 120,
			Text: "图文", FontSize: 48, Color: "#f5f5f5", TextAlign: "center", FontFamily: "sans-serif",
		}},
	}
	textOnly, err := BuildPosterRequest(profile, PosterSource{Layout: layout})
	if err != nil {
		t.Fatal(err)
	}
	if len(textOnly.Images) != 0 || len(textOnly.Board.Elements) != 1 || textOnly.Board.Elements[0].Text != "图文" {
		t.Fatalf("text-only %#v", textOnly.Board.Elements)
	}
	request, err := BuildPosterRequest(profile, PosterSource{
		Layout: layout, BaseAssetID: base, Images: []PosterImage{{AssetID: base, Bytes: buf.Bytes()}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(request.Board.Elements) != 2 || request.Board.Elements[0].Type != "image" || request.Board.Elements[0].AssetID != base {
		t.Fatalf("base %#v", request.Board.Elements)
	}
	baseLayer := request.Board.Elements[0]
	if baseLayer.X != -540 || baseLayer.Y != 0 || baseLayer.Width != 2160 || baseLayer.Height != 1080 {
		t.Fatalf("cover %v %v %v %v", baseLayer.X, baseLayer.Y, baseLayer.Width, baseLayer.Height)
	}
	if request.Board.Elements[1].Text != "图文" || request.Board.Elements[1].FontID != "noto-sans-sc-v1" {
		t.Fatalf("text %#v", request.Board.Elements[1])
	}
	raw, err := request.Board.Elements[1].MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("textAlign")) || bytes.Contains(raw, []byte("url")) {
		t.Fatalf("forwarded %s", raw)
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte("textAlign")) || bytes.Contains(body, []byte(`"url"`)) {
		t.Fatal("request contains alignment or a url")
	}
}

func mustPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipNames(t *testing.T, body []byte) []string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(reader.File))
	for i, file := range reader.File {
		names[i] = file.Name
	}
	return names
}
