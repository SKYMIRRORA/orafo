package data

import (
	"context"
	"encoding/json"
	"reflect"
	"sync"
	"testing"

	"orafo/internal/domain"
)

func emotionFixture(t *testing.T) (*Store, Principal, domain.Project, domain.EmotionDesignSaveInput) {
	t.Helper()
	s, p, pr := fixture(t)
	id := domain.ID()
	text := "她\r\n🙂交出钥匙。后来她回头。"
	if _, err := s.Execute(context.Background(), p, envelope(p, pr, "entity.create", domain.Row{"id": id, "type": "script", "title": "渡口", "content": text}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	quote := "🙂交出钥匙。"
	in := domain.EmotionDesignSaveInput{EntityID: id, RecordID: domain.ID(), Source: &domain.EmotionSource{Kind: "entity", ID: id, Revision: 1, SHA256: domain.ScriptHash(text)}, Intent: domain.EmotionIntent{Audience: "深夜独自阅读的人", Medium: "text", Primary: []string{"难过"}, Secondary: []string{}, Constraints: []string{}}, Beats: []domain.EmotionBeat{{ID: domain.ID(), Title: "交钥匙", Anchor: domain.EmotionAnchor{SourceKind: "entity", SourceID: id, SourceRevision: 1, Start: 3, End: 9, Quote: quote, SHA256: domain.ScriptHash(quote)}, Event: "交出钥匙"}}, Reveals: []domain.EmotionReveal{}}
	return s, p, pr, in
}
func emotionCommand(p Principal, pr domain.Project, kind string, in any, revs map[string]int64) domain.Command {
	raw, _ := json.Marshal(in)
	var r domain.Row
	_ = json.Unmarshal(raw, &r)
	return envelope(p, pr, kind, r, []string{domain.String(r, "entityId"), domain.String(r, "recordId")}, revs)
}
func emotionRecord(t *testing.T, s *Store, pr domain.Project, id string) (domain.Row, domain.EmotionDesignRecord) {
	t.Helper()
	row, err := one(context.Background(), s.Pool, "creative_entities", id, pr.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	r, err := domain.DecodeEmotionDesignRecord(domain.String(row, "content"))
	if err != nil {
		t.Fatal(err)
	}
	return row, r
}
func emotionExec(t *testing.T, s *Store, p Principal, c domain.Command) domain.Result {
	t.Helper()
	r, err := s.Execute(context.Background(), p, c)
	if err != nil {
		t.Fatalf("%s: %v", c.Type, err)
	}
	return r
}

func TestEmotionPGSaveReviewStaleAnchorsAndOriginals(t *testing.T) {
	s, p, pr, in := emotionFixture(t)
	ctx := context.Background()
	before, _ := s.Snapshot(ctx, p, pr.ID)
	cmd := emotionCommand(p, pr, domain.EmotionDesignSave, in, map[string]int64{in.EntityID: 1})
	result := emotionExec(t, s, p, cmd)
	if len(result.Changes) != 2 {
		t.Fatalf("attachment not atomic %+v", result.Changes)
	}
	if r := emotionExec(t, s, p, cmd); !r.Replayed {
		t.Fatal("save replay not original")
	}
	_, record := emotionRecord(t, s, pr, in.RecordID)
	if !reflect.DeepEqual(record.Beats, in.Beats) {
		t.Fatal("Unicode/CRLF anchors changed")
	}
	review := domain.EmotionDesignReviewInput{EntityID: in.EntityID, RecordID: in.RecordID, Source: in.Source, BeatIDs: []string{in.Beats[0].ID}}
	rc := emotionCommand(p, pr, domain.EmotionDesignReviewCommand, review, map[string]int64{in.EntityID: 1, in.RecordID: 1})
	emotionExec(t, s, p, rc)
	row, record := emotionRecord(t, s, pr, in.RecordID)
	if record.Review == nil || record.Review.NoteRevision != 2 || record.Review.Method != "deterministic" || len(record.Review.Findings) != 3 {
		t.Fatalf("review contract %+v", record.Review)
	}
	if record.Review.DesignDigest != domain.EmotionDesignDigest(record) {
		t.Fatal("review bound to different design")
	}
	if r := emotionExec(t, s, p, rc); !r.Replayed {
		t.Fatal("review replay created report")
	}
	changed := cmd
	changed.Payload = []byte(`{}`)
	if _, err := s.Execute(ctx, p, changed); err == nil {
		t.Fatal("same command accepted changed content")
	}
	if _, err := s.Execute(ctx, p, envelope(p, pr, "entity.update", domain.Row{"id": in.EntityID, "content": "她\r\n🙂收回钥匙。后来她回头。"}, []string{in.EntityID}, map[string]int64{in.EntityID: 1})); err != nil {
		t.Fatal(err)
	}
	in.Intent.Aftertaste = "留下未说完的告别"
	stale := emotionCommand(p, pr, domain.EmotionDesignSave, in, map[string]int64{in.EntityID: 2, in.RecordID: 2})
	if _, err := s.Execute(ctx, p, stale); errorCode(err) != "emotion_source_changed" {
		t.Fatalf("stale source wrote %v", err)
	}
	in.Source = &domain.EmotionSource{Kind: "entity", ID: in.EntityID, Revision: 2, SHA256: domain.ScriptHash("她\r\n🙂收回钥匙。后来她回头。")}
	emotionExec(t, s, p, emotionCommand(p, pr, domain.EmotionDesignSave, in, map[string]int64{in.EntityID: 2, in.RecordID: 2}))
	_, record = emotionRecord(t, s, pr, in.RecordID)
	if record.Review != nil {
		t.Fatal("save retained old review")
	}
	review.Source = in.Source
	emotionExec(t, s, p, emotionCommand(p, pr, domain.EmotionDesignReviewCommand, review, map[string]int64{in.EntityID: 2, in.RecordID: 3}))
	_, record = emotionRecord(t, s, pr, in.RecordID)
	found := false
	for _, f := range record.Review.Findings {
		found = found || f.Code == "anchor_stale"
	}
	if !found {
		t.Fatal("old unchanged anchor lost stale warning")
	}
	in.Beats[0].Anchor.Start = 4
	in.Beats[0].Anchor.End = 10
	if _, err := s.Execute(ctx, p, emotionCommand(p, pr, domain.EmotionDesignSave, in, map[string]int64{in.EntityID: 2, in.RecordID: 4})); errorCode(err) != "emotion_anchor_stale" {
		t.Fatalf("changed forged anchor %v", err)
	}
	after, _ := s.Snapshot(ctx, p, pr.ID)
	if len(after.BoardItems) != len(before.BoardItems) || len(after.Relations) != 1 {
		t.Fatal("note projected as board entity or relation lost")
	}
	for _, q := range []string{"runtime_runs", "runtime_outbox", "billing_holds", "production_outbox"} {
		var n int
		err := s.Pool.QueryRow(ctx, "SELECT count(*) FROM "+q).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("unexpected %s %d", q, n)
		}
	}
	var history int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM entity_revisions WHERE resource_id=$1`, row["id"]).Scan(&history); err != nil || history != 4 {
		t.Fatalf("immutable report history %d %v", history, err)
	}
}

func TestEmotionPGReservedGuardsDeletionUndoAndConcurrentUniqueness(t *testing.T) {
	s, p, pr, in := emotionFixture(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	codes := make(chan string, 2)
	for i := 0; i < 2; i++ {
		copy := in
		if i == 1 {
			copy.RecordID = domain.ID()
		}
		wg.Add(1)
		go func(v domain.EmotionDesignSaveInput) {
			defer wg.Done()
			_, err := s.Execute(ctx, p, emotionCommand(p, pr, domain.EmotionDesignSave, v, map[string]int64{v.EntityID: 1}))
			codes <- errorCode(err)
		}(copy)
	}
	wg.Wait()
	close(codes)
	success, conflict := 0, 0
	for code := range codes {
		if code == "" {
			success++
		} else if code == "emotion_attachment_conflict" {
			conflict++
		} else {
			t.Fatal(code)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("parallel first saves not unique", success, conflict)
	}
	snap, _ := s.Snapshot(ctx, p, pr.ID)
	var note, rel domain.Row
	for _, e := range snap.Entities {
		if domain.EmotionNoteReserved(fromAPI(e)) {
			note = e
		}
	}
	rel = snap.Relations[0]
	in.RecordID = domain.String(note, "id")
	for _, c := range []domain.Command{
		envelope(p, pr, "entity.update", domain.Row{"id": in.RecordID, "content": "伪造报告"}, []string{in.RecordID}, map[string]int64{in.RecordID: 1}),
		envelope(p, pr, "entity.create", domain.Row{"id": domain.ID(), "type": "note", "title": "伪造", "content": note["content"]}, nil, nil),
		envelope(p, pr, "entity.delete", domain.Row{"id": in.RecordID}, []string{in.RecordID}, map[string]int64{in.RecordID: 1}),
		envelope(p, pr, "relation.delete", domain.Row{"id": rel["id"]}, nil, map[string]int64{domain.String(rel, "id"): 1}),
		envelope(p, pr, "relation.create", domain.Row{"sourceId": in.RecordID, "targetId": in.EntityID, "type": "annotation", "role": emotionRelationRole}, []string{in.RecordID, in.EntityID}, nil),
		envelope(p, pr, "board.item.create", domain.Row{"entityId": in.RecordID}, nil, nil),
	} {
		if _, err := s.Execute(ctx, p, c); errorCode(err) != "emotion_reserved" {
			t.Fatalf("generic %s accepted %v", c.Type, err)
		}
	}
	del := envelope(p, pr, "entity.delete", domain.Row{"id": in.EntityID}, []string{in.EntityID}, map[string]int64{in.EntityID: 1})
	emotionExec(t, s, p, del)
	deleted, _ := s.Snapshot(ctx, p, pr.ID)
	if len(deleted.Entities) != 0 || len(deleted.Relations) != 0 {
		t.Fatal("hidden attachment blocked or outlived source delete")
	}
	emotionExec(t, s, p, envelope(p, pr, "command.undo", domain.Row{"commandId": del.CommandID}, []string{in.EntityID}, nil))
	restored, _ := s.Snapshot(ctx, p, pr.ID)
	if len(restored.Entities) != 2 || len(restored.Relations) != 1 {
		t.Fatal("original delete undo lost attachment")
	}
	_, _ = emotionRecord(t, s, pr, in.RecordID)
	if _, err := s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, p.UserID); err != nil {
		t.Fatal(err)
	}
	in.Intent.Context = "撤权后不得写"
	if _, err := s.Execute(ctx, p, emotionCommand(p, pr, domain.EmotionDesignSave, in, map[string]int64{in.EntityID: 2, in.RecordID: 2})); errorCode(err) != "forbidden" {
		t.Fatal("revoked principal wrote", err)
	}
}

func TestEmotionPGCanonicalIdentityBranchAndArchiveRebind(t *testing.T) {
	s, p, pr, in := emotionFixture(t)
	ctx := context.Background()
	docID, blockID := domain.ID(), domain.ID()
	text := "她🙂交出钥匙。"
	emotionExec(t, s, p, envelope(p, pr, "script.initialize", domain.Row{"id": docID, "entityId": in.EntityID, "blocks": []domain.ScriptBlock{{ID: blockID, Kind: "raw", Text: text}}, "scenes": []domain.ScriptScene{}}, []string{in.EntityID}, map[string]int64{in.EntityID: 1}))
	in.Source = &domain.EmotionSource{Kind: "script", ID: docID, Revision: 1, SHA256: domain.ScriptHash(text)}
	in.Beats[0].Anchor = domain.EmotionAnchor{SourceKind: "script", SourceID: docID, SourceRevision: 1, BlockID: blockID, BlockRevision: 1, BlockSHA256: domain.ScriptHash(text), Start: 1, End: 7, Quote: "🙂交出钥匙。", SHA256: domain.ScriptHash("🙂交出钥匙。")}
	if _, err := s.Execute(ctx, p, emotionCommand(p, pr, domain.EmotionDesignSave, in, map[string]int64{in.EntityID: 2})); errorCode(err) != "revision_required" {
		t.Fatal("canonical CAS missing", err)
	}
	emotionExec(t, s, p, emotionCommand(p, pr, domain.EmotionDesignSave, in, map[string]int64{in.EntityID: 2, docID: 1}))
	fork, _ := forkFixture(t, s, p, pr)
	check := func(snapshot domain.Snapshot) {
		t.Helper()
		var row domain.Row
		var link domain.Row
		for _, e := range snapshot.Entities {
			if domain.EmotionNoteReserved(fromAPI(e)) {
				row = e
			}
		}
		for _, r := range snapshot.Relations {
			if r["role"] == emotionRelationRole {
				link = r
			}
		}
		if row == nil || link == nil || link["sourceId"] != row["id"] {
			t.Fatal("copied attachment relation lost")
		}
		r, err := domain.DecodeEmotionDesignRecord(domain.String(row, "content"))
		if err != nil {
			t.Fatal(err)
		}
		if r.OwnerBranchID != pr.BranchID || r.OwnerEntityID != in.EntityID {
			t.Fatal("copy rewrote provenance")
		}
		var sourceRow domain.Row
		for _, e := range snapshot.Entities {
			if e["id"] == link["targetId"] {
				sourceRow = e
			}
		}
		var script domain.Row
		for _, d := range snapshot.Scripts {
			if d["entityId"] == sourceRow["id"] {
				script = d
			}
		}
		doc, err := decodeScript(fromAPI(script))
		if err != nil {
			t.Fatal(err)
		}
		copy := in
		copy.EntityID = domain.String(sourceRow, "id")
		copy.RecordID = domain.String(row, "id")
		copy.Source = &domain.EmotionSource{Kind: "script", ID: domain.String(script, "id"), Revision: int64(domain.Number(script, "revision")), SHA256: domain.ScriptHash(domain.ScriptText(doc))}
		revs := map[string]int64{copy.EntityID: int64(domain.Number(sourceRow, "revision")), copy.RecordID: int64(domain.Number(row, "revision")), copy.Source.ID: copy.Source.Revision}
		if _, err = s.Execute(ctx, p, emotionCommand(p, snapshot.Project, domain.EmotionDesignSave, copy, revs)); errorCode(err) != "emotion_rebind_required" {
			t.Fatal("copy appeared current", err)
		}
		copy.Rebind = true
		copy.Beats[0].Anchor.SourceID = copy.Source.ID
		copy.Beats[0].Anchor.SourceRevision = copy.Source.Revision
		copy.Beats[0].Anchor.BlockID = doc.Blocks[0].ID
		copy.Beats[0].Anchor.BlockRevision = doc.Blocks[0].ContentRevision
		emotionExec(t, s, p, emotionCommand(p, snapshot.Project, domain.EmotionDesignSave, copy, revs))
		_, bound := emotionRecord(t, s, snapshot.Project, copy.RecordID)
		if bound.OwnerBranchID != snapshot.Project.BranchID || bound.Review != nil {
			t.Fatal("explicit rebind not current clean design")
		}
	}
	check(fork)
	original, _ := s.Snapshot(ctx, p, pr.ID)
	out, err := s.ImportProject(ctx, p, domain.ID(), Hash("emotion-archive"), "情绪归档恢复", original, map[string]domain.Row{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := s.Snapshot(ctx, p, out.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	check(imported)
	if _, err = ValidateArchiveGraph(imported); err != nil {
		t.Fatal("cannot re-export", err)
	}
}
