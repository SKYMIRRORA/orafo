package comicrender

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"orafo/internal/artboard"
	"orafo/internal/domain"
)

func fixture(t *testing.T) Request {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 120, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 120; x++ {
			c := color.NRGBA{0, 255, 0, 255}
			if x < 40 {
				c = color.NRGBA{255, 0, 0, 255}
			}
			if x >= 80 {
				c = color.NRGBA{0, 0, 255, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, img); e != nil {
		t.Fatal(e)
	}
	book, page, panel, aid, tid := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	pin := domain.ComicImagePinV1{TakeID: tid, AssetID: aid, SHA256: sum(b.Bytes()), Width: 120, Height: 90}
	il, tl := domain.ID(), domain.ID()
	pp := domain.ComicPropertiesV1{Width: 120, Height: 90, Background: "#ffffff", Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "panel", Panel: &domain.ComicPanelV1{VisualAction: "保留原画，文字独立", Anchors: []domain.ComicAnchorV1{}}, PartRevisions: map[string]int64{}}, Elements: []domain.ComicLayerV1{
		{ID: il, Type: "image", Width: 120, Height: 90, Opacity: 1, AssetID: aid, ImageSource: &pin},
		{ID: domain.ID(), Type: "balloon", X: 15, Y: 10, Width: 90, Height: 35, Opacity: 1, Balloon: &domain.ComicBalloonV1{Shape: "rounded-rect", Radius: 6, Fill: "#ffffff", Stroke: "#000000", StrokeWidth: 1, TextLayerIDs: []string{tl}, Tail: &domain.ComicTailV1{Kind: "line", Points: []domain.ComicPointV1{{X: 70, Y: 32}, {X: 100, Y: 60}}}}},
		{ID: tl, Type: "text", X: 22, Y: 15, Width: 80, Height: 25, Opacity: 1, Text: "归来", FontFamily: "sans-serif", FontSize: 16, FontWeight: 400, LineHeight: 1.2, Color: "#000000", ComicRole: "dialogue"},
	}}
	placements := []domain.ComicLayerV1{}
	order := []string{}
	for i := 0; i < 6; i++ {
		id := domain.ID()
		p := &domain.ComicPlacementV1{SourceEntityID: panel, Fit: "contain", ClipToFrame: true, BorderColor: "#000000"}
		if i%2 == 1 {
			p.Fit = "crop"
			p.SourceCrop = &domain.ComicRectV1{X: 30, Y: 0, Width: 60, Height: 90}
		}
		placements = append(placements, domain.ComicLayerV1{ID: id, Type: "panel", X: float64(i % 2 * 120), Y: float64(i / 2 * 120), Width: 120, Height: 120, Opacity: 1, Placement: p})
		order = append(order, id)
	}
	pageProps := domain.ComicPropertiesV1{Width: 240, Height: 360, Background: "#ffffff", Elements: placements, Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "page", Page: &domain.ComicPageV1{BookEntityID: book, ReadingOrder: order}, PartRevisions: map[string]int64{}}}
	bookProps := domain.ComicPropertiesV1{Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "book", Book: &domain.ComicBookV1{Format: "page", PageOrder: []string{page}, ReadingDirection: "ltr", MinimumFontPx: 15}, PartRevisions: map[string]int64{}}}
	s := domain.Snapshot{Project: domain.Project{ID: domain.ID(), WorkspaceID: domain.ID(), BranchID: domain.ID()}, Entities: []domain.Row{{"id": book, "type": "sequence", "revision": 1, "properties": bookProps}, {"id": page, "type": "design", "revision": 1, "properties": pageProps}, {"id": panel, "type": "panel", "revision": 1, "properties": pp}}, Assets: []domain.Row{{"id": aid, "sha256": pin.SHA256, "mimeType": "image/png", "size": b.Len(), "width": 120, "height": 90}}, Takes: []domain.Row{{"id": tid, "assetId": aid, "revision": 1}}}
	source, e := domain.CompileComicRenderSource(s, domain.ID(), page)
	if e != nil {
		t.Fatal(e)
	}
	return Request{RenderID: domain.ID(), Source: source, Images: []artboard.Image{{AssetID: aid, SHA256: pin.SHA256, MIMEType: "image/png", Width: 120, Height: 90, Orientation: 1, Bytes: b.Bytes()}}, Modes: []string{"composite", "artwork", "lettering"}, Profile: Profile{RendererVersion: "orafo-comic-canvas-v1", Digest: strings.Repeat("a", 64), Fonts: []artboard.Font{{ID: "noto-sans-sc-v1", SHA256: strings.Repeat("b", 64)}, {ID: "noto-serif-sc-v1", SHA256: strings.Repeat("c", 64)}}}}
}
func clone(t *testing.T, in Request) Request {
	t.Helper()
	b, _ := json.Marshal(in)
	var out Request
	if e := json.Unmarshal(b, &out); e != nil {
		t.Fatal(e)
	}
	return out
}
func repin(in *Request) { in.Source.Digest = domain.ComicRenderSourceDigest(in.Source) }
func actualRenderer(t *testing.T) (Renderer, Profile) {
	t.Helper()
	dir := os.Getenv("ORAFO_COMIC_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed Linux Comic runtime not configured")
	}
	r := Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	p, e := r.Profile(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	return r, p
}
func evidence(t *testing.T, name string, b []byte) {
	t.Helper()
	if dir := os.Getenv("ORAFO_COMIC_TEST_EVIDENCE_DIR"); dir != "" {
		if e := os.WriteFile(filepath.Join(dir, name), b, 0644); e != nil {
			t.Fatal(e)
		}
	}
}

func TestComicRenderOriginalPinsStrictAndBounded(t *testing.T) {
	in := fixture(t)
	if _, e := compile(in); e != nil {
		t.Fatal(e)
	}
	for name, mutate := range map[string]func(*Request){
		"raw-byte-change":        func(v *Request) { v.Images[0].Bytes[0] ^= 1 },
		"declared-hash-change":   func(v *Request) { v.Images[0].SHA256 = strings.Repeat("0", 64) },
		"orientation-change":     func(v *Request) { v.Images[0].Orientation = 6 },
		"extra-unconsumed-image": func(v *Request) { v.Images = append(v.Images, v.Images[0]) },
		"wrong-source-digest":    func(v *Request) { v.Source.Page.Revision++ },
		"crop-outside":           func(v *Request) { v.Source.Page.Properties.Elements[1].Placement.SourceCrop.X = 90; repin(v) },
		"unknown-font":           func(v *Request) { v.Source.Panels[0].Properties.Elements[2].FontFamily = "monospace"; repin(v) },
		"duplicate-mode":         func(v *Request) { v.Modes = []string{"composite", "composite"} },
		"pixel-budget": func(v *Request) {
			v.Source.Page.Properties.Width = 8192
			v.Source.Page.Properties.Height = 4096
			v.Source.Panels[0].Properties.Width = 8192
			v.Source.Panels[0].Properties.Height = 4096
			repin(v)
		},
	} {
		t.Run(name, func(t *testing.T) {
			v := clone(t, in)
			mutate(&v)
			if _, e := compile(v); e == nil {
				t.Fatal("invalid source accepted")
			}
		})
	}
}

func TestComicRenderSixPlacementsRealPNGPixelsAndTransparentLettering(t *testing.T) {
	r, p := actualRenderer(t)
	in := fixture(t)
	in.Profile = p
	out, e := r.Render(context.Background(), in)
	if e != nil {
		t.Fatal(e)
	}
	again, e := r.Render(context.Background(), in)
	if e != nil {
		t.Fatal(e)
	}
	if out.BlockedNetworkAttempts != 0 || len(out.Images) != 3 {
		t.Fatal("network/output")
	}
	decoded := map[string]image.Image{}
	for i, o := range out.Images {
		if !bytes.Equal(o.PNG, again.Images[i].PNG) {
			t.Fatal("same fixed inputs changed pixels/PNG")
		}
		im, e := png.Decode(bytes.NewReader(o.PNG))
		if e != nil {
			t.Fatal(e)
		}
		decoded[o.Mode] = im
		evidence(t, o.Mode+".png", o.PNG)
	}
	assertPixel := func(mode string, x, y int, want color.NRGBA) {
		t.Helper()
		got := color.NRGBAModel.Convert(decoded[mode].At(x, y)).(color.NRGBA)
		if got != want {
			t.Fatalf("%s (%d,%d) got%v want%v", mode, x, y, got, want)
		}
	}
	// Full Panel is 120x90, centered inside 120x120: y=0..14 is white.
	assertPixel("artwork", 10, 5, color.NRGBA{255, 255, 255, 255})
	assertPixel("artwork", 10, 90, color.NRGBA{255, 0, 0, 255})
	assertPixel("artwork", 60, 90, color.NRGBA{0, 255, 0, 255})
	assertPixel("artwork", 110, 90, color.NRGBA{0, 0, 255, 255})
	// crop [30,0,60,90] then cover 120x120: scale=2, y offset=-30.
	assertPixel("artwork", 125, 100, color.NRGBA{255, 0, 0, 255})
	assertPixel("artwork", 180, 100, color.NRGBA{0, 255, 0, 255})
	assertPixel("artwork", 235, 100, color.NRGBA{0, 0, 255, 255})
	assertPixel("lettering", 10, 90, color.NRGBA{0, 0, 0, 0})
	assertPixel("lettering", 18, 35, color.NRGBA{255, 255, 255, 255})
	assertPixel("composite", 18, 35, color.NRGBA{255, 255, 255, 255})
	if bytes.Equal(out.Images[0].PNG, in.Images[0].Bytes) || bytes.Equal(out.Images[0].PNG, out.Images[1].PNG) || bytes.Equal(out.Images[1].PNG, out.Images[2].PNG) {
		t.Fatal("a real layer output was substituted")
	}
	black := 0
	for y := 30; y < 55; y++ {
		for x := 22; x < 102; x++ {
			c := color.NRGBAModel.Convert(decoded["lettering"].At(x, y)).(color.NRGBA)
			if c.A == 255 && c.R < 30 && c.G < 30 && c.B < 30 {
				black++
			}
		}
	}
	if black < 10 {
		t.Fatal("real glyph pixels missing")
	}
	b, _ := json.MarshalIndent(out.ComicRenderResultV1, "", "  ")
	evidence(t, "result.json", b)
	b, _ = json.MarshalIndent(in.Source, "", "  ")
	evidence(t, "source.json", b)
}

func TestComicRenderTextOverflowGlyphAndRuntimePinsFailClosed(t *testing.T) {
	r, p := actualRenderer(t)
	base := fixture(t)
	base.Profile = p
	for name, mutate := range map[string]func(*Request){
		"overflow": func(v *Request) {
			v.Source.Panels[0].Properties.Elements[2].Width = 2
			v.Source.Panels[0].Properties.Elements[2].Height = 2
			repin(v)
		},
		"missing-glyph": func(v *Request) { v.Source.Panels[0].Properties.Elements[2].Text = "\U0010ffff"; repin(v) },
		"wrong-profile": func(v *Request) { v.Profile.Digest = strings.Repeat("0", 64) },
	} {
		t.Run(name, func(t *testing.T) {
			in := clone(t, base)
			mutate(&in)
			if _, e := r.Render(context.Background(), in); e == nil {
				t.Fatal("false successful render")
			}
		})
	}
}

func TestComicRenderCancellationStopsChild(t *testing.T) {
	r, p := actualRenderer(t)
	in := fixture(t)
	in.Profile = p
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if _, e := r.Render(ctx, in); e == nil {
		t.Fatal("cancel accepted")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("cancel did not stop child")
	}
	ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start = time.Now()
	if _, e := r.Render(ctx, in); e == nil {
		t.Fatal("deadline accepted")
	}
	if time.Since(start) > 6*time.Second {
		t.Fatal("deadline did not stop process group")
	}
}

func TestComicRenderEllipsePolygonAndSavedTailGeometry(t *testing.T) {
	r, p := actualRenderer(t)
	for _, kind := range []string{"ellipse", "polygon"} {
		t.Run(kind, func(t *testing.T) {
			in := fixture(t)
			in.Profile = p
			b := in.Source.Panels[0].Properties.Elements[1].Balloon
			b.Shape = kind
			if kind == "ellipse" {
				b.Tail = &domain.ComicTailV1{Kind: "cubic", Points: []domain.ComicPointV1{{X: 40, Y: 30}, {X: 70, Y: 35}, {X: 95, Y: 50}, {X: 100, Y: 65}}}
			} else {
				b.Points = []domain.ComicPointV1{{X: 0, Y: 10}, {X: 80, Y: 0}, {X: 90, Y: 30}, {X: 10, Y: 35}}
				b.Tail = &domain.ComicTailV1{Kind: "quadratic", Points: []domain.ComicPointV1{{X: 40, Y: 30}, {X: 65, Y: 50}, {X: 100, Y: 65}}}
			}
			repin(&in)
			out, e := r.Render(context.Background(), in)
			if e != nil {
				t.Fatal(e)
			}
			if bytes.Equal(out.Images[0].PNG, out.Images[1].PNG) {
				t.Fatal("balloon and type were not drawn")
			}
			evidence(t, kind+"-lettering.png", out.Images[2].PNG)
		})
	}
}

func TestComicRenderSubprocessDropsProviderEnvironment(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("production process environment is Linux")
	}
	dir := t.TempDir()
	t.Setenv("ORAFO_SYNTHETIC_PROVIDER_SENTINEL", "test-only-never-a-real-key")
	if e := os.WriteFile(filepath.Join(dir, "cli.mjs"), []byte("if [ -n \"$ORAFO_SYNTHETIC_PROVIDER_SENTINEL\" ]; then exit 8; fi\nprintf 'clean'\n"), 0600); e != nil {
		t.Fatal(e)
	}
	b, e := (Renderer{NodePath: "/bin/sh", Directory: dir}).command(context.Background(), nil)
	if e != nil || string(b) != "clean" {
		t.Fatal("provider environment crossed child boundary", e)
	}
}
