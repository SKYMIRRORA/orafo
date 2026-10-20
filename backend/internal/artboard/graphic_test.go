package artboard

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"orafo/internal/domain"
)

func TestGraphicCanvasActualAlphaPixelsAndLegacyIsolation(t *testing.T) {
	dir := os.Getenv("ORAFO_GRAPHIC_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed Graphic Canvas runtime required")
	}
	ctx := context.Background()
	r := GraphicRenderer{Renderer: Renderer{NodePath: "/usr/local/bin/node", Directory: dir}}
	p, err := r.Profile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	base := Renderer{NodePath: r.NodePath, Directory: filepath.Dir(dir)}
	old, err := base.Profile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.BaseProfileDigest != old.Digest || p.ModuleSHA256 != old.ModuleSHA256 {
		t.Fatal("graphic replaced the original Canvas module")
	}
	in := Request{SchemaVersion: 1, RenderID: domain.ID(), ProfileDigest: p.Digest, Board: Board{Width: 128, Height: 96, Background: "transparent", Elements: []Layer{{ID: domain.ID(), Type: "rect", X: 10, Y: 15, Width: 40, Height: 30, Opacity: .5, Color: "#4080c0"}}}, Images: []Image{}, Fonts: []FontSelection{}, ProtectedImages: []ProtectedImage{}}
	a, err := r.Render(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Render(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if a.SHA256 != b.SHA256 || !bytes.Equal(a.PNG, b.PNG) {
		t.Fatal("same fixed Canvas input changed PNG bytes")
	}
	decoded, _, err := image.Decode(bytes.NewReader(a.PNG))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 96; y++ {
		for x := 0; x < 128; x++ {
			pixel := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			if x >= 10 && x < 50 && y >= 15 && y < 45 {
				if pixel.A != 128 || absGraphicPixel(pixel.R, 64) > 1 || absGraphicPixel(pixel.G, 128) > 1 || absGraphicPixel(pixel.B, 192) > 1 {
					t.Fatalf("alpha interior pixel %d,%d %+v", x, y, pixel)
				}
			} else if pixel.A != 0 {
				t.Fatalf("negative-space pixel became opaque %d,%d %+v", x, y, pixel)
			}
		}
	}
	legacy := in
	legacy.ProfileDigest = old.Digest
	if _, err = base.Render(ctx, legacy); err == nil {
		t.Fatal("old Canvas protocol unexpectedly accepted transparency")
	}
	wrong := in
	wrong.ProfileDigest = old.Digest
	if _, err = r.Render(ctx, wrong); err == nil {
		t.Fatal("graphic accepted a mismatched profile")
	}
	saveWire(t, "graphic-alpha-proof", a)
	savePNG(t, "graphic-alpha", a.PNG)
}
func absGraphicPixel(a, b uint8) int {
	n := int(a) - int(b)
	if n < 0 {
		return -n
	}
	return n
}
