package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func storySeriesFixture() (StorySeries, []StorySeriesSource) {
	s := StorySeries{SchemaVersion: 1, Title: "三集知情与回收", Members: []StorySeriesMember{}, Subjects: []StorySeriesSubject{}, Knowledge: []StorySeriesKnowledge{}, Debts: []StorySeriesDebt{}}
	sources := []StorySeriesSource{}
	for i := 0; i < 3; i++ {
		d := ParseScript("原稿独有首段。\n\n原稿独有次段。", false)
		m := StorySeriesMember{ID: ID(), ProjectID: ID(), BranchID: ID(), EntityID: ID(), ScriptID: ID(), Revision: 1, EntityRevision: 1, EpisodeOrder: i + 1}
		sources = append(sources, StorySeriesSource{MemberID: m.ID, Pin: m, Document: &d, Available: true, Characters: []StorySeriesCharacter{}})
		s.Members = append(s.Members, m)
	}
	a := func(i, block int) ScriptAnchor {
		b := sources[i].Document.Blocks[block]
		m := s.Members[i]
		return ScriptAnchor{SourceScriptID: m.ScriptID, SourceBranchID: m.BranchID, BlockID: b.ID, BlockContentRevision: b.ContentRevision, BlockSHA256: ScriptHash(b.Text), ScriptRevision: 1, Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", Quote: b.Text, SHA256: ScriptHash(b.Text)}
	}
	fact, obligation := ID(), ID()
	sources[0].Document.StoryState = &StoryState{SchemaVersion: 1, Facts: []StoryFact{{ID: fact, Claim: "母亲来过", Evidence: []ScriptAnchor{a(0, 0)}}}, Knowledge: []StoryKnowledge{}, Obligations: []StoryObligation{{ID: obligation, Promise: "解释纸包", Setup: []ScriptAnchor{a(0, 1)}, PayoffPlan: "第三集", Payoff: []ScriptAnchor{}, Disposition: "tracking", Reason: ""}}}
	learned, used := 20, 30
	s.Knowledge = append(s.Knowledge, StorySeriesKnowledge{ID: ID(), Fact: StorySeriesRecordRef{s.Members[0].ID, fact}, SubjectKind: "audience", State: "known", Acquired: StorySeriesAnchor{s.Members[1].ID, StorySeriesPinAnchor(a(1, 0))}, AcquiredOrder: &learned, Uses: []StorySeriesUse{{s.Members[2].ID, StorySeriesPinAnchor(a(2, 0)), &used}}})
	s.Debts = append(s.Debts, StorySeriesDebt{ID: ID(), Obligation: StorySeriesRecordRef{s.Members[0].ID, obligation}, PayoffPlan: "最后一集交代", Payoff: []StorySeriesAnchor{{s.Members[2].ID, StorySeriesPinAnchor(a(2, 1))}}, Disposition: "completed", Reason: "已明确核对原文"})
	for i := range s.Members {
		s.Members[i].DocumentSHA256 = ScriptDocumentSHA256(*sources[i].Document)
		sources[i].Pin = s.Members[i]
	}
	return s, sources
}
func TestStorySeriesPinsCrossFactKnowledgeAndPayoffWithoutSecondProse(t *testing.T) {
	s, sources := storySeriesFixture()
	if e := ValidateStorySeries(s); e != nil {
		t.Fatal(e)
	}
	p := ProjectStorySeries(s, sources)
	if !p.Ready || len(p.Issues) != 0 || p.Debts[0].State != "completed" {
		t.Fatal(p)
	}
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), "原稿独有") || strings.Contains(string(raw), "母亲来过") || strings.Contains(string(raw), `"quote"`) {
		t.Fatal("series stored a prose copy")
	}
}
func TestStorySeriesChangedSecondEpisodeInvalidatesOnlyDependentKnowledge(t *testing.T) {
	s, sources := storySeriesFixture()
	sources[1].Document.Blocks[0].Text = "揭示已删去。"
	sources[1].Document.Blocks[0].ContentRevision++
	sources[1].Pin.Revision++
	sources[1].Pin.DocumentSHA256 = ScriptDocumentSHA256(*sources[1].Document)
	p := ProjectStorySeries(s, sources)
	if p.Ready || p.Knowledge[0].State != "needs_review" || p.Debts[0].State != "completed" || p.Members[0].State != "current" || p.Members[2].State != "current" {
		t.Fatal(p)
	}
}
func TestStorySeriesExplicitTimeIgnoresEpisodeOrderAndFlashbacks(t *testing.T) {
	s, sources := storySeriesFixture()
	s.Members[1].EpisodeOrder, s.Members[2].EpisodeOrder = 3, 2
	if p := ProjectStorySeries(s, sources); !p.Ready {
		t.Fatal("display order became story time", p)
	}
	before := 10
	s.Knowledge[0].Uses[0].Order = &before
	if p := ProjectStorySeries(s, sources); p.Ready || p.Knowledge[0].State != "needs_review" {
		t.Fatal("premature knowledge missed", p)
	}
	s.Knowledge[0].AcquiredOrder = nil
	found := false
	for _, i := range ProjectStorySeries(s, sources).Issues {
		found = found || i.Code == "story_series_time_unknown"
	}
	if !found {
		t.Fatal("missing time silently inferred")
	}
}
func TestStorySeriesCharacterIdentityNeedsExplicitMapping(t *testing.T) {
	s, sources := storySeriesFixture()
	a, b := ID(), ID()
	sources[1].Characters = []StorySeriesCharacter{{a, "同名人物"}}
	sources[2].Characters = []StorySeriesCharacter{{b, "同名人物"}}
	s.Knowledge[0].SubjectKind = "character"
	s.Knowledge[0].SubjectID = ID()
	if ValidateStorySeries(s) == nil {
		t.Fatal("same display name inferred identity")
	}
	s.Subjects = []StorySeriesSubject{{s.Knowledge[0].SubjectID, "明确同一人物", []StorySeriesSubjectBinding{{s.Members[1].ID, a}, {s.Members[2].ID, b}}}}
	if e := ValidateStorySeries(s); e != nil {
		t.Fatal(e)
	}
	if !ProjectStorySeries(s, sources).Ready {
		t.Fatal("explicit mapping not used")
	}
	sources[2].Characters = []StorySeriesCharacter{}
	if ProjectStorySeries(s, sources).Ready {
		t.Fatal("deleted mapped subject kept current")
	}
}
func TestStorySeriesContradictionAndMissingPayoffRemainReviewable(t *testing.T) {
	s, sources := storySeriesFixture()
	other := s.Knowledge[0]
	other.ID = ID()
	other.State = "unknown"
	s.Knowledge = append(s.Knowledge, other)
	p := ProjectStorySeries(s, sources)
	if p.Ready || p.Knowledge[0].State != "needs_review" || p.Knowledge[1].State != "needs_review" {
		t.Fatal("explicit conflict was green", p)
	}
	s, sources = storySeriesFixture()
	s.Debts[0].Payoff = []StorySeriesAnchor{}
	if ValidateStorySeries(s) == nil {
		t.Fatal("payoff plan became actual payoff")
	}
	s.Debts[0].Disposition = "tracking"
	if ProjectStorySeries(s, sources).Debts[0].State != "awaiting_payoff" {
		t.Fatal("planned payoff was completed")
	}
}
func TestStorySeriesRejectsAmbiguousMembersAndForeignEvidence(t *testing.T) {
	s, _ := storySeriesFixture()
	s.Members[1].EpisodeOrder = s.Members[0].EpisodeOrder
	if ValidateStorySeries(s) == nil {
		t.Fatal("duplicate episode order")
	}
	s, _ = storySeriesFixture()
	s.Knowledge[0].Acquired.Anchor.SourceBranchID = ID()
	if ValidateStorySeries(s) == nil {
		t.Fatal("foreign branch pin")
	}
	s, sources := storySeriesFixture()
	s.Knowledge[0].Acquired.Anchor.ScriptRevision = 999
	if ProjectStorySeries(s, sources).Ready {
		t.Fatal("future pin looked current")
	}
	s, _ = storySeriesFixture()
	s.Subjects = nil
	if ValidateStorySeries(s) == nil {
		t.Fatal("null array")
	}
}
