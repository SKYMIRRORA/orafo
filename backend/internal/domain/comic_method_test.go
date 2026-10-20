package domain

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func comicMethodTestInput() ComicMethodInputV1 {
	id := ID()
	return ComicMethodInputV1{Source: ComicMethodSourceSelectionV1{Kind: "entity-content", EntityID: id, ResourceID: id, Revision: 1, ContentSHA256: ScriptHash("小猫帮纸船继续向前。")}, Goal: "保持小猫、纸船与雨后庭院，一页六格。", PageWidth: 1200, PageHeight: 1800, ReadingDirection: "ltr", FontSize: 28, MaxOutputTokens: 4096, MaxDurationSeconds: 3600}
}
func comicMethodTestProposal() ComicMethodProposalV1 {
	p := ComicMethodProposalV1{SchemaVersion: 1, Title: "雨后的纸船", Panels: []ComicMethodPanelV1{}}
	for i := 0; i < 6; i++ {
		p.Panels = append(p.Panels, ComicMethodPanelV1{Key: fmt.Sprintf("p%d", i+1), Title: fmt.Sprintf("画格%d", i+1), Narrative: "原故事一步推进。", VisualAction: "小猫在庭院里看着纸船。", Texts: []ComicMethodTextV1{{Role: "narration", Text: fmt.Sprintf("第%d句😀。", i+1)}}})
	}
	return p
}
func TestComicMethodStrictProposalRejectsAuthorityAndMalformedSix(t *testing.T) {
	p := comicMethodTestProposal()
	raw, _ := json.Marshal(p)
	var got ComicMethodProposalV1
	if json.Unmarshal(raw, &got) != nil || !reflect.DeepEqual(got, p) || got.Validate() != nil {
		t.Fatal("proposal failed strict round trip")
	}
	for name, body := range map[string]string{"approval": strings.Replace(string(raw), `"schemaVersion":1`, `"schemaVersion":1,"humanReviewed":true`, 1), "duplicate": strings.Replace(string(raw), `"schemaVersion":1`, `"schemaVersion":1,"schemaVersion":1`, 1), "image": strings.Replace(string(raw), `"visualAction":`, `"assetId":"fake","visualAction":`, 1), "null": strings.Replace(string(raw), `"texts":[{`, `"texts":null,"textsIgnored":[{`, 1)} {
		t.Run(name, func(t *testing.T) {
			var v ComicMethodProposalV1
			if json.Unmarshal([]byte(body), &v) == nil && v.Validate() == nil {
				t.Fatal("forbidden authority or malformed structure accepted")
			}
		})
	}
	for name, mutate := range map[string]func(*ComicMethodProposalV1){"five": func(p *ComicMethodProposalV1) { p.Panels = p.Panels[:5] }, "order": func(p *ComicMethodProposalV1) { p.Panels[0].Key = "p2" }, "wrong-role": func(p *ComicMethodProposalV1) { p.Panels[0].Texts[0].Role = "approved" }, "unicode-bound": func(p *ComicMethodProposalV1) { p.Panels[0].Texts[0].Text = strings.Repeat("😀", 401) }} {
		t.Run(name, func(t *testing.T) {
			p := comicMethodTestProposal()
			mutate(&p)
			if p.Validate() == nil {
				t.Fatal("invalid proposal accepted")
			}
		})
	}
}
func TestComicMethodDocumentDeterministicOrderAndNoFakeImages(t *testing.T) {
	id := ID()
	in := comicMethodTestInput()
	p := comicMethodTestProposal()
	a, e := CompileComicMethodDocumentV1(id, in, p, 2088)
	if e != nil {
		t.Fatal(e)
	}
	b, e := CompileComicMethodDocumentV1(id, in, p, 2088)
	if e != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("compile changed IDs")
	}
	if len(a.Edits) != 8 {
		t.Fatal("wrong entity count")
	}
	for _, dir := range []string{"ltr", "rtl", "vertical"} {
		t.Run(dir, func(t *testing.T) {
			in.ReadingDirection = dir
			q, e := CompileComicMethodDocumentV1(id, in, p, 2088)
			if e != nil {
				t.Fatal(e)
			}
			page := q.Edits[7].Properties
			for i, l := range page.Elements {
				if l.ID != ComicMethodID(id, "placement:"+p.Panels[i].Key) || page.Comic.Page.ReadingOrder[i] != l.ID || l.Placement.SourceEntityID != ComicMethodID(id, "panel:"+p.Panels[i].Key) {
					t.Fatal("reading order changed")
				}
			}
			for _, edit := range q.Edits {
				for _, l := range edit.Properties.Elements {
					if l.Type == "image" || l.AssetID != "" || l.ImageSource != nil {
						t.Fatal("fake drawing layer")
					}
				}
			}
		})
	}
}
func TestComicMethodReviewActionCannotEmbedDraftOrModelApproval(t *testing.T) {
	a := ComicMethodActionV1{SchemaVersion: 1, InvocationID: ID(), BranchID: ID(), MessageID: ID(), Kind: "review", ExpectedRevision: 2, DraftRevision: 1, DraftDigest: strings.Repeat("a", 64)}
	if a.Validate() != nil {
		t.Fatal("valid separate review rejected")
	}
	p := comicMethodTestProposal()
	a.Draft = &p
	if a.Validate() == nil {
		t.Fatal("review overwrote draft")
	}
	a.Draft = nil
	a.Kind = "save"
	a.Origin = "model-candidate"
	if a.Validate() == nil {
		t.Fatal("save omitted whole six-panel draft")
	}
}
