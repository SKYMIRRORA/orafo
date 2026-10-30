package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"testing"
	"time"
)

type seriesPGFixture struct {
	s        *Store
	p        Principal
	root     domain.Project
	projects []domain.Project
	series   domain.StorySeries
	sources  []domain.StorySeriesSource
	id       string
	command  domain.Command
}

func newSeriesPGFixture(t *testing.T) seriesPGFixture {
	t.Helper()
	s, p, first := fixture(t)
	ctx := context.Background()
	projects := []domain.Project{first}
	for _, name := range []string{"第二集", "第三集"} {
		pr, e := s.CreateProject(ctx, p, name, "narrative", "")
		if e != nil {
			t.Fatal(e)
		}
		projects = append(projects, pr)
	}
	series := domain.StorySeries{SchemaVersion: 1, Title: "三集联合核对", Members: []domain.StorySeriesMember{}, Subjects: []domain.StorySeriesSubject{}, Knowledge: []domain.StorySeriesKnowledge{}, Debts: []domain.StorySeriesDebt{}}
	sources := []domain.StorySeriesSource{}
	for i, pr := range projects {
		entity, script := domain.ID(), domain.ID()
		run := func(kind string, body domain.Row, revs map[string]int64) {
			t.Helper()
			if _, e := s.Execute(ctx, p, envelope(p, pr, kind, body, []string{entity}, revs)); e != nil {
				t.Fatal(kind, e)
			}
		}
		run("entity.create", domain.Row{"id": entity, "type": "script", "title": "独立原稿", "content": "", "properties": domain.Row{}}, nil)
		doc := domain.ParseScript("独占源正文第一段。\n\n独占源正文第二段。", false)
		run("script.initialize", domain.Row{"id": script, "entityId": entity, "blocks": doc.Blocks, "scenes": doc.Scenes}, map[string]int64{entity: 1})
		if i == 0 {
			current, e := s.StoryState(ctx, p, pr.ID, pr.BranchID, script)
			if e != nil {
				t.Fatal(e)
			}
			anchor := func(n int) domain.ScriptAnchor {
				b := current.Document.Blocks[n]
				return domain.ScriptAnchor{SourceScriptID: script, SourceBranchID: pr.BranchID, BlockID: b.ID, BlockContentRevision: b.ContentRevision, BlockSHA256: domain.ScriptHash(b.Text), ScriptRevision: current.Revision, Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", Quote: b.Text, SHA256: domain.ScriptHash(b.Text)}
			}
			state := domain.StoryState{SchemaVersion: 1, Facts: []domain.StoryFact{{ID: domain.ID(), Claim: "母亲来过", Evidence: []domain.ScriptAnchor{anchor(0)}}}, Knowledge: []domain.StoryKnowledge{}, Obligations: []domain.StoryObligation{{ID: domain.ID(), Promise: "解释纸包", Setup: []domain.ScriptAnchor{anchor(1)}, PayoffPlan: "第三集", Payoff: []domain.ScriptAnchor{}, Disposition: "tracking", Reason: ""}}}
			run("script.story-state.save", domain.Row{"id": script, "state": state}, map[string]int64{script: 1})
		}
		member := domain.StorySeriesMember{ID: domain.ID(), ProjectID: pr.ID, BranchID: pr.BranchID, EntityID: entity, ScriptID: script, EpisodeOrder: i + 1}
		source, e := s.StorySeriesSource(ctx, p, projects[2].ID, projects[2].BranchID, member)
		if e != nil {
			t.Fatal(e)
		}
		series.Members = append(series.Members, source.Pin)
		sources = append(sources, source)
	}
	anchor := func(n, block int) domain.StorySeriesAnchor {
		src := sources[n]
		b := src.Document.Blocks[block]
		return domain.StorySeriesAnchor{MemberID: src.MemberID, Anchor: domain.StorySeriesAnchorPin{SourceScriptID: src.Pin.ScriptID, SourceBranchID: src.Pin.BranchID, BlockID: b.ID, BlockContentRevision: b.ContentRevision, BlockSHA256: domain.ScriptHash(b.Text), ScriptRevision: src.Pin.Revision, Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", SHA256: domain.ScriptHash(b.Text)}}
	}
	learned, used := 20, 30
	series.Knowledge = append(series.Knowledge, domain.StorySeriesKnowledge{ID: domain.ID(), Fact: domain.StorySeriesRecordRef{MemberID: sources[0].MemberID, RecordID: sources[0].Document.StoryState.Facts[0].ID}, SubjectKind: "audience", State: "known", Acquired: anchor(1, 0), AcquiredOrder: &learned, Uses: []domain.StorySeriesUse{{MemberID: sources[2].MemberID, Anchor: anchor(2, 0).Anchor, Order: &used}}})
	series.Debts = append(series.Debts, domain.StorySeriesDebt{ID: domain.ID(), Obligation: domain.StorySeriesRecordRef{MemberID: sources[0].MemberID, RecordID: sources[0].Document.StoryState.Obligations[0].ID}, PayoffPlan: "第三集说明", Payoff: []domain.StorySeriesAnchor{anchor(2, 1)}, Disposition: "completed", Reason: "已读当前回收正文"})
	id := domain.ID()
	command := envelope(p, projects[2], domain.StorySeriesSaveCommand, domain.Row{"id": id, "document": series}, []string{}, map[string]int64{id: 0})
	return seriesPGFixture{s, p, projects[2], projects, series, sources, id, command}
}

func TestStorySeriesPGAuthorPrivateCASFixedSourceAndOriginalReceipt(t *testing.T) {
	f := newSeriesPGFixture(t)
	ctx := context.Background()
	s, p, pr := f.s, f.p, f.root
	result, e := s.Execute(ctx, p, f.command)
	if e != nil {
		t.Fatal(e)
	}
	if result.Revisions[f.id] != 1 {
		t.Fatal(result)
	}
	if r, e := s.Execute(ctx, p, f.command); e != nil || !r.Replayed {
		t.Fatal("same original ID", e)
	}
	receipt, e := s.StorySeriesCommandReceipt(ctx, p, pr.ID, pr.BranchID, f.command.CommandID)
	if e != nil || receipt.Request.CommandID != f.command.CommandID || receipt.RequestHash == "" {
		t.Fatal("private complete receipt", e)
	}
	raw, _ := json.Marshal(receipt.Request.Payload)
	if strings.Contains(string(raw), "独占源正文") {
		t.Fatal("series stored a hidden body copy")
	}
	view, e := s.StorySeries(ctx, p, pr.ID, pr.BranchID, f.id)
	if e != nil || !view.Projection.Ready {
		t.Fatal(e, view.Projection)
	}
	bob := collabMember(t, s, p, "editor")
	if _, e := s.StorySeries(ctx, bob, pr.ID, pr.BranchID, f.id); errorCode(e) != "not_found" {
		t.Fatal("Bob read Alice private group", e)
	}
	if list, e := s.StorySeriesList(ctx, bob, pr.ID, pr.BranchID, ""); e != nil || len(list.Items) != 0 {
		t.Fatal("Bob listed Alice private group", e, list)
	}
	if _, e := s.StorySeriesCommandReceipt(ctx, bob, pr.ID, pr.BranchID, f.command.CommandID); errorCode(e) != "not_found" {
		t.Fatal("Bob read Alice receipt", e)
	}
	other := f.command
	other.CommandID = domain.ID()
	other.Actor.ID = bob.UserID
	other.ExpectedRevisions = map[string]int64{f.id: 1}
	if _, e := s.Execute(ctx, bob, other); errorCode(e) != "not_found" {
		t.Fatal("Bob overwrote Alice metadata", e)
	}
	for _, actor := range []Principal{p, bob} {
		snapshot, err := s.SnapshotBranch(ctx, actor, pr.ID, pr.BranchID)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(snapshot.History)
		for _, private := range []string{f.series.Title, f.sources[0].Pin.ScriptID, f.series.Knowledge[0].Fact.RecordID} {
			if strings.Contains(string(body), private) {
				t.Fatal("private series escaped public history", private)
			}
		}
	}
	events, err := s.Events(ctx, pr.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	foundNotice := false
	for _, event := range events {
		body := string(event.Payload)
		if strings.Contains(body, `metadata.changed`) {
			foundNotice = true
		}
		for _, private := range []string{f.series.Title, f.sources[0].Pin.ScriptID, f.series.Knowledge[0].Fact.RecordID} {
			if strings.Contains(body, private) {
				t.Fatal("private series escaped public event", private)
			}
		}
	}
	if !foundNotice {
		t.Fatal("series event cursor lost its public metadata notification")
	}
	if _, e := s.Execute(ctx, p, envelope(p, pr, "command.undo", domain.Row{"commandId": f.command.CommandID}, []string{}, map[string]int64{f.id: 1})); errorCode(e) != "not_undoable" {
		t.Fatal("private series raw undo allowed", e)
	}
	// A changed second episode only invalidates knowledge depending on it. It
	// cannot rewrite the group's old pin or either other original document.
	second := f.sources[1]
	doc := *second.Document
	doc.Blocks = append([]domain.ScriptBlock{}, doc.Blocks...)
	doc.Blocks[0].Text = "第二集揭示已删除。"
	if _, e := s.Execute(ctx, p, envelope(p, f.projects[1], "script.save", domain.Row{"id": second.Pin.ScriptID, "blocks": doc.Blocks, "scenes": doc.Scenes}, []string{second.Pin.EntityID}, map[string]int64{second.Pin.ScriptID: second.Pin.Revision, second.Pin.EntityID: second.Pin.EntityRevision})); e != nil {
		t.Fatal(e)
	}
	view, e = s.StorySeries(ctx, p, pr.ID, pr.BranchID, f.id)
	if e != nil || view.Projection.Knowledge[0].State != "needs_review" || view.Projection.Debts[0].State != "completed" || view.Document.Members[1].Revision != second.Pin.Revision {
		t.Fatal("stale propagation", e, view)
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = LoadStorySeriesTx(ctx, tx, p, pr.ID, pr.BranchID, f.id, 1, domain.StorySeriesDigest(f.series), true); errorCode(e) != "story_series_source_changed" {
		t.Fatal("stale runtime source admitted", e)
	}
	tx.Rollback(ctx)
	if _, e := s.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, f.projects[1].ID); e != nil {
		t.Fatal(e)
	}
	view, e = s.StorySeries(ctx, p, pr.ID, pr.BranchID, f.id)
	if e != nil || view.Sources[1].Document != nil || view.Sources[1].Available {
		t.Fatal("archived source body exposed", e)
	}
}

func TestStorySeriesPGFuturePinConflictNowaitAndReceiptTampering(t *testing.T) {
	f := newSeriesPGFixture(t)
	ctx := context.Background()
	s, p, pr := f.s, f.p, f.root
	bad := f.series
	bad.Knowledge = append([]domain.StorySeriesKnowledge{}, bad.Knowledge...)
	bad.Knowledge[0].Acquired.Anchor.ScriptRevision = 999
	command := f.command
	command.CommandID = domain.ID()
	command.Payload = marshalJSON(domain.Row{"id": f.id, "document": bad})
	if _, e := s.Execute(ctx, p, command); errorCode(e) != "story_series_anchor_stale" {
		t.Fatal("future source revision accepted", e)
	}
	if _, e := s.Execute(ctx, p, f.command); e != nil {
		t.Fatal(e)
	}
	lock, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer lock.Rollback(ctx)
	if _, e = lock.Exec(ctx, `SELECT id FROM projects WHERE id=$1 FOR UPDATE`, f.projects[0].ID); e != nil {
		t.Fatal(e)
	}
	read, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	began := time.Now()
	_, e = LoadStorySeriesTx(ctx, read, p, pr.ID, pr.BranchID, f.id, 1, domain.StorySeriesDigest(f.series), true)
	read.Rollback(ctx)
	if errorCode(e) != "story_series_source_busy" || time.Since(began) > time.Second {
		t.Fatal("did not refuse locked source without fallback", e)
	}
	lock.Rollback(ctx)
	if _, e = s.Pool.Exec(ctx, `UPDATE commands SET request_hash=$2 WHERE id=$1`, f.command.CommandID, strings.Repeat("a", 64)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.StorySeriesCommandReceipt(ctx, p, pr.ID, pr.BranchID, f.command.CommandID); errorCode(e) != "command_receipt_unavailable" {
		t.Fatal("tampered private request hash accepted", e)
	}
}
