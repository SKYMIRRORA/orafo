package data

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func TestSpeechSentenceCASAdoptionIsolationAndPortability(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, pr := f.store, f.actor, f.project
	ctx := context.Background()
	before := f.snapshot(t)
	entity, id := domain.ID(), domain.ID()
	run := func(kind string, body domain.Row, revs map[string]int64) domain.Result {
		t.Helper()
		r, e := s.Execute(ctx, p, envelope(p, pr, kind, body, []string{entity}, revs))
		if e != nil {
			t.Fatalf("%s: %v", kind, e)
		}
		return r
	}
	run("entity.create", domain.Row{"id": entity, "type": "audio", "title": "逐句领域样本"}, nil)
	run("speech.initialize", domain.Row{"id": id, "entityId": entity}, map[string]int64{entity: 1})
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: domain.ID(), Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	run("speech.voice.create", domain.Row{"id": id, "voice": voice}, map[string]int64{id: 1})
	lines := []speechSegmentEdit{{ID: domain.ID(), Text: "原句甲", VoiceVersionID: voice.ID}, {ID: domain.ID(), Text: "原句乙", VoiceVersionID: voice.ID}}
	run("speech.save", domain.Row{"id": id, "segments": lines}, map[string]int64{id: 2})
	read := func() (domain.Row, domain.SpeechDocument) {
		t.Helper()
		r, e := one(ctx, s.Pool, "speech_documents", id, pr.ID, false)
		if e != nil {
			t.Fatal(e)
		}
		d, e := decodeSpeech(r)
		if e != nil {
			t.Fatal(e)
		}
		return r, d
	}
	row, d := read()
	takes := []string{}
	assets := []string{}
	for _, line := range d.Segments {
		asset, take := domain.ID(), domain.ID()
		assets = append(assets, asset)
		takes = append(takes, take)
		prov := domain.Row{"kind": "speech_segment", "speechDocumentId": id, "speechSegmentId": line.ID, "speechDigest": domain.SpeechSegmentDigest(line, d.Voices[0])}
		run("asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "speech-domain.wav", "mime_type": "audio/wav", "size": 1, "sha256": strings.Repeat("0", 64), "storage_key": "speech-domain/" + asset, "duration_ms": 1000}, "take": domain.Row{"id": take, "entity_id": entity, "asset_id": asset, "label": "metadata fixture", "provenance": prov}}, nil)
		run("speech.adopt", domain.Row{"id": id, "segmentId": line.ID, "takeId": take}, map[string]int64{id: int64(domain.Number(row, "revision")), take: 1})
		row, d = read()
	}
	if !domain.SpeechSelectionCurrent(d.Segments[0], d.Voices[0]) || !domain.SpeechSelectionCurrent(d.Segments[1], d.Voices[0]) {
		t.Fatal("adoption not current")
	}
	var global string
	if e := s.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT id::text FROM takes WHERE entity_id=$1 AND selected),'')`, entity).Scan(&global); e != nil || global != "" {
		t.Fatalf("per-line adoption selected whole entity: %s %v", global, e)
	}
	oldRev := int64(domain.Number(row, "revision"))
	lines[0].Text = "只改甲"
	run("speech.save", domain.Row{"id": id, "segments": lines}, map[string]int64{id: oldRev})
	row, d = read()
	if d.Segments[0].ContentRevision != 2 || d.Segments[1].ContentRevision != 1 || d.Segments[1].SelectedTakeID != takes[1] || domain.SpeechSelectionCurrent(d.Segments[0], d.Voices[0]) || !domain.SpeechSelectionCurrent(d.Segments[1], d.Voices[0]) {
		t.Fatal("changed sentence corrupted sibling or old adoption")
	}
	_, e := s.Execute(ctx, p, envelope(p, pr, "speech.adopt", domain.Row{"id": id, "segmentId": lines[0].ID, "takeId": takes[0]}, []string{entity}, map[string]int64{id: int64(domain.Number(row, "revision")), takes[0]: 1}))
	if errorCode(e) != "speech_source_conflict" {
		t.Fatalf("stale adoption accepted %v", e)
	}
	_, e = s.Execute(ctx, p, envelope(p, pr, "speech.save", domain.Row{"id": id, "segments": lines}, []string{entity}, map[string]int64{id: oldRev}))
	if errorCode(e) != "revision_conflict" {
		t.Fatalf("stale CAS accepted %v", e)
	}
	rev := int64(domain.Number(row, "revision"))
	run("speech.lock", domain.Row{"id": id, "segmentId": lines[1].ID, "locked": true}, map[string]int64{id: rev})
	row, d = read()
	lines[1].PauseAfterMS = 200
	_, e = s.Execute(ctx, p, envelope(p, pr, "speech.save", domain.Row{"id": id, "segments": lines}, []string{entity}, map[string]int64{id: int64(domain.Number(row, "revision"))}))
	if errorCode(e) != "speech_segment_locked" {
		t.Fatalf("locked edit accepted %v", e)
	}
	reader := p
	reader.Role = "reviewer"
	_, e = s.Execute(ctx, reader, envelope(reader, pr, "speech.lock", domain.Row{"id": id, "segmentId": lines[1].ID, "locked": false}, []string{entity}, map[string]int64{id: int64(domain.Number(row, "revision"))}))
	if errorCode(e) != "forbidden" {
		t.Fatalf("reviewer authored %v", e)
	}
	fork, _ := forkFixture(t, s, p, pr)
	if len(fork.SpeechDocuments) != 1 {
		t.Fatalf("speech not forked: %d", len(fork.SpeechDocuments))
	}
	fd, e := decodeSpeech(fromAPI(fork.SpeechDocuments[0]))
	if e != nil || !fd.Segments[1].SelectionNeedsReview || fd.Segments[1].SelectedTakeID == takes[1] {
		t.Fatalf("fork did not remap/invalidate %v %+v", e, fd)
	}
	snap := f.snapshot(t)
	if !reflect.DeepEqual(before.Clips, snap.Clips) {
		t.Fatal("speech changed timeline")
	}
	for i, take := range takes {
		var asset string
		if e = s.Pool.QueryRow(ctx, `SELECT asset_id FROM takes WHERE id=$1`, take).Scan(&asset); e != nil || asset != assets[i] {
			t.Fatal("original audio ID changed")
		}
	}
	prepared := map[string]domain.Row{}
	for _, a := range snap.Assets {
		raw := fromAPI(a)
		raw["storage_key"] = "speech-domain-fixture"
		prepared[domain.String(raw, "id")] = raw
	}
	imp, e := s.ImportProject(ctx, p, domain.ID(), Hash("speech-portability"), "逐句移植", snap, prepared, nil)
	if e != nil {
		t.Fatal(e)
	}
	copy, e := s.Snapshot(ctx, p, imp.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	cd, e := decodeSpeech(fromAPI(copy.SpeechDocuments[0]))
	if e != nil || !cd.Segments[1].SelectionNeedsReview || cd.Segments[1].SelectedTakeID == takes[1] {
		t.Fatalf("import selection false approval: %v", e)
	}
}
