package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func comicTestPanel() ComicPropertiesV1 {
	return ComicPropertiesV1{Width: 600, Height: 400, Background: "#ffffff", Comic: ComicDocumentV1{SchemaVersion: 1, Role: "panel", Panel: &ComicPanelV1{VisualAction: "小舟靠岸", Anchors: []ComicAnchorV1{}}, PartRevisions: map[string]int64{}}, Elements: []ComicLayerV1{{ID: ID(), Type: "text", X: 10, Y: 10, Width: 100, Height: 40, Opacity: 1, Text: "归来", FontFamily: "sans-serif", FontSize: 20, FontWeight: 400, LineHeight: 1.2, Color: "#000000", ComicRole: "dialogue"}, {ID: ID(), Type: "rect", X: 200, Y: 20, Width: 80, Height: 80, Opacity: 1, Color: "#ffffff"}}}
}
func comicNormalized(t *testing.T, before any, p ComicPropertiesV1) ComicPropertiesV1 {
	t.Helper()
	r, e := NormalizeComicProperties("panel", before, p.Row())
	if e != nil {
		t.Fatal(e)
	}
	out, _, e := ComicPropertiesFrom(r)
	if e != nil {
		t.Fatal(e)
	}
	return out
}
func TestComicPartsUnrelatedPreservedAndABA(t *testing.T) {
	a := comicNormalized(t, nil, comicTestPanel())
	beforeJSON, _ := json.Marshal(a)
	b := a
	b.Elements = append([]ComicLayerV1{}, a.Elements...)
	b.Elements[0].Text = "回家"
	b = comicNormalized(t, a.Row(), b)
	c := b
	c.Elements = append([]ComicLayerV1{}, b.Elements...)
	c.Elements[1].Color = "#00ff00"
	c = comicNormalized(t, b.Row(), c)
	undo, e := RevertComicParts(a, b, c)
	if e != nil {
		t.Fatal(e)
	}
	if undo.Elements[0].Text != "归来" || undo.Elements[1].Color != "#00ff00" {
		t.Fatal("unrelated component overwritten")
	}
	unchanged, _ := json.Marshal(a)
	if !reflect.DeepEqual(beforeJSON, unchanged) {
		t.Fatal("undo mutated original")
	}
	d := b
	d.Elements = append([]ComicLayerV1{}, b.Elements...)
	d.Elements[0].Text = "再改"
	d = comicNormalized(t, b.Row(), d)
	back := d
	back.Elements = append([]ComicLayerV1{}, d.Elements...)
	back.Elements[0].Text = b.Elements[0].Text
	back = comicNormalized(t, d.Row(), back)
	if _, e = RevertComicParts(a, b, back); e == nil {
		t.Fatal("ABA accepted")
	}
}
func TestComicStrictSchemaRejectsInjectionNullAndFalseRevisions(t *testing.T) {
	p := comicTestPanel()
	b, _ := json.Marshal(p)
	for name, raw := range map[string]string{"unknown": strings.Replace(string(b), `"comic":`, `"url":"https://external.invalid/a","comic":`, 1), "null": strings.Replace(string(b), `"anchors":[]`, `"anchors":null`, 1), "duplicate": strings.Replace(string(b), `"width":600`, `"width":600,"width":600`, 1)} {
		t.Run(name, func(t *testing.T) {
			var out ComicPropertiesV1
			if json.Unmarshal([]byte(raw), &out) == nil {
				t.Fatal("invalid accepted")
			}
		})
	}
	p.Comic.PartRevisions["layer:x"] = 1
	if p.Validate("panel") == nil {
		t.Fatal("fake key")
	}
	p = comicTestPanel()
	p.Comic.PartRevisions["metadata"] = 3
	if _, e := NormalizeComicProperties("panel", nil, p.Row()); e == nil {
		t.Fatal("client signed revisions")
	}
}
func TestComicMultipleUsesReadingOrderAndAnchorAlignment(t *testing.T) {
	panel := comicTestPanel()
	book, page, pid := ID(), ID(), ID()
	placements := []ComicLayerV1{}
	order := []string{}
	for i := 0; i < 6; i++ {
		id := ID()
		order = append(order, id)
		placements = append(placements, ComicLayerV1{ID: id, Type: "panel", Width: 200, Height: 200, Opacity: 1, Placement: &ComicPlacementV1{SourceEntityID: pid, Fit: "contain", ClipToFrame: true, BorderColor: "#000000", BorderWidth: 1}})
	}
	pp := ComicPropertiesV1{Width: 800, Height: 1200, Background: "#ffffff", Elements: placements, Comic: ComicDocumentV1{SchemaVersion: 1, Role: "page", Page: &ComicPageV1{BookEntityID: book, ReadingOrder: order}, PartRevisions: map[string]int64{}}}
	bp := ComicPropertiesV1{Comic: ComicDocumentV1{SchemaVersion: 1, Role: "book", Book: &ComicBookV1{Format: "page", PageOrder: []string{page}, ReadingDirection: "ltr", MinimumFontPx: 15}, PartRevisions: map[string]int64{}}}
	entities := []Row{{"id": pid, "type": "panel", "properties": panel.Row()}, {"id": book, "type": "sequence", "properties": bp.Row()}, {"id": page, "type": "design", "properties": pp.Row()}}
	if e := ValidateComicGraph(entities, nil, nil); e != nil {
		t.Fatal(e)
	}
	uses := ComicUses(pid, entities)
	if len(uses) != 6 || uses[5].ReadingIndex != 5 {
		t.Fatal(uses)
	}
	pp.Comic.Page.ReadingOrder = pp.Comic.Page.ReadingOrder[:5]
	if pp.Validate("design") == nil {
		t.Fatal("missing placement accepted")
	}
}
