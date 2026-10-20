package harness

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"testing"

	"orafo/internal/artboard"
)

type actualCanvasTextEvidence struct {
	LayerID          string          `json:"layerId"`
	RequestedText    string          `json:"requestedText"`
	FontID           string          `json:"fontId"`
	Bounds           image.Rectangle `json:"bounds"`
	ForegroundPixels int             `json:"foregroundPixels"`
	Rows             int             `json:"rows"`
	Columns          int             `json:"columns"`
	MinimumRows      int             `json:"minimumRows"`
	MinimumColumns   int             `json:"minimumColumns"`
}

// Cover fixtures have plain, contrasting backgrounds. Count the requested
// foreground color inside each actual text layer, so source-image colors or
// another title cannot make an omitted layer pass the existing whole-PNG
// diversity check. This checks foreground pixels, not OCR or human review.
func actualCanvasTextPixels(t *testing.T, pixels image.Image, request artboard.Request) []actualCanvasTextEvidence {
	t.Helper()
	evidence, err := inspectActualCanvasTextPixels(pixels, request)
	if err != nil {
		t.Fatal(err)
	}
	return evidence
}

func inspectActualCanvasTextPixels(pixels image.Image, request artboard.Request) ([]actualCanvasTextEvidence, error) {
	evidence := []actualCanvasTextEvidence{}
	for _, layer := range request.Board.Elements {
		if layer.Type != "text" || layer.Hidden {
			continue
		}
		if strings.TrimSpace(layer.Text) == "" || layer.Opacity != 1 || layer.Rotation != 0 || len(layer.Color) != 7 || layer.Color[0] != '#' {
			return nil, fmt.Errorf("actual cover text fixture must keep nonblank, opaque, unrotated, explicit-color layers: %s", layer.ID)
		}
		color, err := strconv.ParseUint(layer.Color[1:], 16, 24)
		if err != nil {
			return nil, fmt.Errorf("actual cover text foreground color is not RGB: %s: %w", layer.ID, err)
		}
		want := [3]int{int(color >> 16), int(color >> 8 & 255), int(color & 255)}
		bounds := image.Rect(int(math.Floor(layer.X)), int(math.Floor(layer.Y)), int(math.Ceil(layer.X+layer.Width)), int(math.Ceil(layer.Y+layer.Height))).Intersect(pixels.Bounds())
		rows, columns := map[int]bool{}, map[int]bool{}
		count := 0
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				r, g, b, a := pixels.At(x, y).RGBA()
				if a != 65535 || math.Abs(float64(int(r>>8)-want[0])) > 6 || math.Abs(float64(int(g>>8)-want[1])) > 6 || math.Abs(float64(int(b>>8)-want[2])) > 6 {
					continue
				}
				count++
				rows[y], columns[x] = true, true
			}
		}
		// These fixtures use Chinese labels/titles, not arbitrary tiny symbols.
		// Scale the minimum footprint with the requested font and up to four
		// characters: one small white patch must not pass a large title layer.
		// This still does not establish that every character was rendered.
		minimumRows := max(4, int(math.Floor(math.Min(layer.Height, layer.FontSize*.35))))
		minimumColumns := max(4, int(math.Floor(math.Min(layer.Width, layer.FontSize*float64(min(4, len([]rune(strings.TrimSpace(layer.Text)))))*.4))))
		if count < 20 || len(rows) < minimumRows || len(columns) < minimumColumns {
			return nil, fmt.Errorf("actual Canvas text layer %s has insufficient foreground footprint inside its own bounds: pixels=%d rows=%d/%d columns=%d/%d", layer.ID, count, len(rows), minimumRows, len(columns), minimumColumns)
		}
		evidence = append(evidence, actualCanvasTextEvidence{LayerID: layer.ID, RequestedText: layer.Text, FontID: layer.FontID, Bounds: bounds, ForegroundPixels: count, Rows: len(rows), Columns: len(columns), MinimumRows: minimumRows, MinimumColumns: minimumColumns})
	}
	if len(evidence) == 0 {
		return nil, fmt.Errorf("actual Canvas cover fixture lost every text layer")
	}
	return evidence, nil
}

func TestActualCanvasTextOracleRejectsMissingTitleDespiteColorfulSource(t *testing.T) {
	request := artboard.Request{Board: artboard.Board{Width: 1080, Height: 1080, Elements: []artboard.Layer{{ID: "original-title", Type: "text", X: 100, Y: 400, Width: 800, Height: 200, Text: "必须实际绘制的完整标题", FontID: "noto-sans-sc-v1", FontSize: 64, Color: "#FFFFFF", Opacity: 1}}}}
	for _, fixture := range []string{"background", "colorful-source", "tiny-white-block", "one-glyph-sized-patch"} {
		// These are deliberately invalid negative fixtures, never replacements
		// for the PNGs produced by the integration tests' real Canvas renderer.
		pixels := image.NewRGBA(image.Rect(0, 0, 1080, 1080))
		draw.Draw(pixels, pixels.Bounds(), &image.Uniform{C: color.RGBA{R: 17, G: 22, B: 23, A: 255}}, image.Point{}, draw.Src)
		if fixture != "background" {
			for i := 0; i < 16; i++ {
				foreground := color.RGBA{R: uint8(i * 17), G: uint8(255 - i*17), B: uint8(i * 11), A: 255}
				draw.Draw(pixels, image.Rect(100+i*30, 100, 130+i*30, 200), &image.Uniform{C: foreground}, image.Point{}, draw.Src)
			}
			// Even correct foreground color elsewhere must not count as title.
			draw.Draw(pixels, image.Rect(100, 250, 300, 300), image.White, image.Point{}, draw.Src)
		}
		if fixture == "tiny-white-block" {
			draw.Draw(pixels, image.Rect(100, 400, 105, 405), image.White, image.Point{}, draw.Src)
		}
		if fixture == "one-glyph-sized-patch" {
			draw.Draw(pixels, image.Rect(100, 400, 164, 464), image.White, image.Point{}, draw.Src)
		}
		if _, err := inspectActualCanvasTextPixels(pixels, request); err == nil || !strings.Contains(err.Error(), "original-title") {
			t.Fatalf("absent or incomplete title fixture passed foreground-footprint oracle (%s): %v", fixture, err)
		}
	}
}
