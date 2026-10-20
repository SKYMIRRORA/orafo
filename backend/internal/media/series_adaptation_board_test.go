package media

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"orafo/internal/artboard"
	"orafo/internal/domain"
)

func seriesBoardFixture(t *testing.T, profile artboard.Profile) (domain.SeriesAdaptationInitialPlanV1, domain.SeriesVariantDraftV1, []byte) {
	t.Helper()
	scope := domain.SeriesScopeV1{WorkspaceID: domain.ID(), ProjectID: domain.ID(), BranchID: domain.ID(), ActorID: domain.ID()}
	img := image.NewNRGBA(image.Rect(0, 0, 32, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(20 + x*5), uint8(30 + y*5), 80, 255})
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, img); e != nil {
		t.Fatal(e)
	}
	pin := domain.SeriesAssetPinV1{AssetID: domain.ID(), ProjectID: scope.ProjectID, SHA256: domain.ScriptHash(b.String()), Size: int64(b.Len()), MIMEType: "image/png", Name: "locally generated test original"}
	asset := domain.SeriesFrozenAssetV1{Pin: pin, Proof: domain.SeriesAssetProofV1{AssetSHA256: pin.SHA256, Size: pin.Size, Streams: []domain.RenderStream{}, Image: &domain.RenderImage{Format: "png", Static: true, Width: 32, Height: 24, Orientation: 1}}}
	text := domain.SeriesDesignLayerV1{ID: domain.ID(), Type: "text", X: 10, Y: 8, Width: 140, Height: 45, Opacity: 1, Text: "原作者的文字", FontFamily: profile.Fonts[0].ID, FontSize: 16, FontWeight: 400, LineHeight: 1.3, Color: "#112233"}
	design := domain.SeriesDesignDocumentV1{Width: 160, Height: 120, Background: "#ffffff", Elements: []domain.SeriesDesignLayerV1{text, {ID: domain.ID(), Type: "image", X: 10, Y: 60, Width: 32, Height: 24, Opacity: 1, AssetID: pin.AssetID}}}
	digest, e := domain.SeriesDesignDocumentDigestV1(design)
	if e != nil {
		t.Fatal(e)
	}
	selection := domain.SeriesMasterSelectionV1{Kind: "design", Design: &domain.SeriesDesignSelectionV1{EntityID: domain.ID(), Revision: 1, DocumentSHA256: digest}}
	master := domain.SeriesFrozenMasterV1{SchemaVersion: 1, Kind: "series-adaptation-master", Scope: scope, Selection: selection, Assets: []domain.SeriesFrozenAssetV1{asset}, Fonts: []domain.SeriesFontProofV1{{FontID: profile.Fonts[0].ID, SHA256: profile.Fonts[0].SHA256}}, Design: &domain.SeriesDesignSnapshotV1{EntityID: selection.Design.EntityID, Revision: 1, Title: "作者原件", Properties: design, DocumentSHA256: digest}}
	spec := domain.SeriesVariantSpecV1{Key: domain.ID(), Title: "已明确的同语图文版", Kind: "graphic", Width: 160, Height: 120, TextLanguage: "zh", AudioPolicy: "none", Format: "png", SafeArea: domain.SeriesSafeAreaV1{LeftBP: 500, RightBP: 500, TopBP: 500, BottomBP: 500, MinFontPixels: 14}, Specification: domain.SeriesSpecificationV1{Kind: "project-custom", Label: "作者确认", Revision: "1"}}
	in := domain.SeriesAdaptationInputV1{SchemaVersion: 1, Goal: "保留原文字，明确排版", SourceLanguage: "zh", Source: selection, Variants: []domain.SeriesVariantSpecV1{spec}, Budget: domain.SeriesAdaptationBudgetV1{MaxBoardRenders: 2, MaxCommands: 20, WallTimeSeconds: 600}}
	plan, e := domain.CompileSeriesAdaptationInitialPlanV1(domain.ID(), in, master, 1)
	if e != nil {
		t.Fatal(e)
	}
	u := plan.TextUnits[0].Unit
	ref := domain.SeriesUnitRefV1{ID: u.ID, Revision: u.Revision, TextSHA256: u.TextSHA256}
	draft := domain.SeriesVariantDraftV1{SchemaVersion: 1, VariantKey: spec.Key, MasterDigest: plan.MasterDigest, TargetText: []domain.SeriesTextUnitV1{u}, Alignment: []domain.SeriesAlignmentLinkV1{{ID: domain.ID(), Source: []domain.SeriesUnitRefV1{ref}, Target: []domain.SeriesUnitRefV1{ref}, MeaningConfirmed: true}}, Omitted: []domain.SeriesOmittedUnitV1{}, Pieces: []domain.SeriesTimePieceV1{}, Visuals: []domain.SeriesPieceVisualV1{}, Captions: []domain.SeriesCaptionPlacementV1{}, Board: &design, EmbeddedText: "editable-only", EmbeddedTextConfirmed: true}
	return plan, draft, b.Bytes()
}
func TestSeriesAdaptationBoardActualBytesAndFontHashCannotBeReplacedByMetadata(t *testing.T) {
	profile := artboard.Profile{SchemaVersion: 1, RendererVersion: "orafo-artboard-canvas-v1", Digest: strings.Repeat("a", 64), ModuleSHA256: strings.Repeat("b", 64), Fonts: []artboard.Font{{ID: "noto-sans-sc-v1", SHA256: strings.Repeat("c", 64)}}}
	p, d, raw := seriesBoardFixture(t, profile)
	id := domain.ID()
	calls := 0
	load := func(_ context.Context, a domain.SeriesAssetPinV1) ([]byte, error) {
		calls++
		if a != p.Master.Assets[0].Pin {
			t.Fatal("unexpected source read")
		}
		return raw, nil
	}
	out, e := CompileSeriesBoardV1(context.Background(), p, []domain.SeriesProtectionV1{}, d, id, profile, nil, load)
	if e != nil || calls != 1 || len(out.Request.Images) != 1 || !bytes.Equal(out.Request.Images[0].Bytes, raw) || out.Request.Board.Elements[0].Text != d.TargetText[0].Text {
		t.Fatal(out, e)
	}
	jpegInput := p.Input
	jpegInput.Variants = append([]domain.SeriesVariantSpecV1{}, p.Input.Variants...)
	jpegInput.Variants[0].Format = "jpeg"
	jpegPlan, e := domain.CompileSeriesAdaptationInitialPlanV1(p.InvocationID, jpegInput, p.Master, p.MaxConcurrent)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = CompileSeriesBoardV1(context.Background(), jpegPlan, []domain.SeriesProtectionV1{}, d, id, profile, nil, load); e == nil {
		t.Fatal("PNG renderer falsely satisfied JPEG output")
	}
	corrupt := append([]byte{}, raw...)
	corrupt[len(corrupt)-1] ^= 1
	if _, e = CompileSeriesBoardV1(context.Background(), p, []domain.SeriesProtectionV1{}, d, id, profile, nil, func(context.Context, domain.SeriesAssetPinV1) ([]byte, error) { return corrupt, nil }); e == nil {
		t.Fatal("changed source bytes accepted")
	}
	profile.Fonts[0].SHA256 = strings.Repeat("d", 64)
	if _, e = CompileSeriesBoardV1(context.Background(), p, []domain.SeriesProtectionV1{}, d, id, profile, nil, load); e == nil {
		t.Fatal("changed actual font accepted")
	}
	d.Board.Elements[0].X = 0
	if _, e = domain.CheckSeriesVariantPlanV1(p, []domain.SeriesProtectionV1{}, d); e == nil {
		t.Fatal("unsafe text approved")
	}
}
func TestSeriesAdaptationBoardProtectedLayerCannotBeCoveredByNewLayer(t *testing.T) {
	profile := artboard.Profile{SchemaVersion: 1, RendererVersion: "orafo-artboard-canvas-v1", Digest: strings.Repeat("a", 64), ModuleSHA256: strings.Repeat("b", 64), Fonts: []artboard.Font{{ID: "noto-sans-sc-v1", SHA256: strings.Repeat("c", 64)}}}
	p, d, raw := seriesBoardFixture(t, profile)
	rules := []domain.SeriesProtectionV1{{ID: domain.ID(), Kind: "editable-layer", VariantKeys: []string{d.VariantKey}, Reason: "完整保留原作者图像", Layer: &domain.SeriesLayerProtectionV1{LayerID: d.Board.Elements[1].ID, Bounds: domain.ClipVisualRect{X: 0, Y: 0, Width: 160, Height: 120}}}}
	load := func(context.Context, domain.SeriesAssetPinV1) ([]byte, error) { return raw, nil }
	got, e := CompileSeriesBoardV1(context.Background(), p, rules, d, domain.ID(), profile, nil, load)
	if e != nil || len(got.Request.ProtectedImages) != 1 || got.Request.ProtectedImages[0].SHA256 != p.Master.Assets[0].Pin.SHA256 {
		t.Fatal(got, e)
	}
	d.Board.Elements = append(d.Board.Elements, domain.SeriesDesignLayerV1{ID: domain.ID(), Type: "rect", X: 8, Y: 58, Width: 40, Height: 30, Opacity: 1, Color: "#ffffff"})
	if _, e = CompileSeriesBoardV1(context.Background(), p, rules, d, domain.ID(), profile, nil, load); e == nil {
		t.Fatal("protected original was covered")
	}
	d.Board.Elements[2].Hidden = true
	if _, e = CompileSeriesBoardV1(context.Background(), p, rules, d, domain.ID(), profile, nil, load); e != nil {
		t.Fatal(e)
	}
	rules[0].Layer.LayerID = d.Board.Elements[0].ID
	d.Board.Elements[2] = domain.SeriesDesignLayerV1{ID: domain.ID(), Type: "rect", X: 10, Y: 8, Width: 140, Height: 45, Opacity: 1, Color: "#ffffff"}
	if _, e = CompileSeriesBoardV1(context.Background(), p, rules, d, domain.ID(), profile, nil, load); e == nil {
		t.Fatal("protected text was covered")
	}
}
func TestSeriesAdaptationBoardActualCanvasAndEditableDraftRoundtrip(t *testing.T) {
	dir := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed Linux Canvas runtime required")
	}
	r := artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	ctx := context.Background()
	profile, e := r.Profile(ctx)
	if e != nil {
		t.Fatal(e)
	}
	p, d, raw := seriesBoardFixture(t, profile)
	load := func(context.Context, domain.SeriesAssetPinV1) ([]byte, error) { return raw, nil }
	compiled, e := CompileSeriesBoardV1(ctx, p, []domain.SeriesProtectionV1{}, d, domain.ID(), profile, nil, load)
	if e != nil {
		t.Fatal(e)
	}
	first, e := r.Render(ctx, compiled.Request)
	if e != nil {
		t.Fatal(e)
	}
	encoded, e := json.Marshal(d)
	if e != nil {
		t.Fatal(e)
	}
	var restored domain.SeriesVariantDraftV1
	if e = json.Unmarshal(encoded, &restored); e != nil {
		t.Fatal(e)
	}
	again, e := CompileSeriesBoardV1(ctx, p, []domain.SeriesProtectionV1{}, restored, compiled.Request.RenderID, profile, nil, load)
	if e != nil || again.Digest != compiled.Digest {
		t.Fatal("editable source changed on decode", e)
	}
	same, e := r.Render(ctx, again.Request)
	if e != nil || !bytes.Equal(first.PNG, same.PNG) {
		t.Fatal("restored source cannot render same actual PNG", e)
	}
	restored.TargetText[0].Text = "原作者明确改稿"
	restored.TargetText[0].Revision++
	restored.TargetText[0].TextSHA256 = domain.ScriptHash(restored.TargetText[0].Text)
	restored.Board.Elements[0].Text = restored.TargetText[0].Text
	restored.Alignment[0].Target[0] = domain.SeriesUnitRefV1{ID: restored.TargetText[0].ID, Revision: restored.TargetText[0].Revision, TextSHA256: restored.TargetText[0].TextSHA256}
	edited, e := CompileSeriesBoardV1(ctx, p, []domain.SeriesProtectionV1{}, restored, domain.ID(), profile, nil, load)
	if e != nil {
		t.Fatal(e)
	}
	changed, e := r.Render(ctx, edited.Request)
	if e != nil || bytes.Equal(first.PNG, changed.PNG) {
		t.Fatal("editable text did not affect actual rendered image", e)
	}
	// Geometry fits, but actual glyph wrapping does not: only the real renderer
	// can reject this. No width/character heuristic can claim it was checked.
	restored.Board.Elements[0].Width = 12
	restored.Board.Elements[0].Height = 14
	overflow, e := CompileSeriesBoardV1(ctx, p, []domain.SeriesProtectionV1{}, restored, domain.ID(), profile, nil, load)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.Render(ctx, overflow.Request); e == nil {
		t.Fatal("actual overflowing text was silently clipped")
	}
	if out := os.Getenv("ORAFO_SERIES_TEST_EVIDENCE_DIR"); out != "" {
		if e = os.MkdirAll(out, 0700); e != nil {
			t.Fatal(e)
		}
		for name, b := range map[string][]byte{"original.png": first.PNG, "edited.png": changed.PNG, "editable-draft.json": encoded} {
			if e = os.WriteFile(filepath.Join(out, name), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}
