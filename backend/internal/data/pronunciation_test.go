package data

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func TestPronunciationRealPGConfirmationCASAndUnaffectedAudio(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, pr := f.store, f.actor, f.project
	ctx := context.Background()
	entity, id, dictionary := domain.ID(), domain.ID(), domain.ID()
	run := func(kind string, body domain.Row, revs map[string]int64) domain.Result {
		t.Helper()
		r, e := s.Execute(ctx, p, envelope(p, pr, kind, body, []string{entity}, revs))
		if e != nil {
			t.Fatalf("%s: %v", kind, e)
		}
		return r
	}
	run("entity.create", domain.Row{"id": entity, "type": "audio", "title": "pronunciation metadata fixture"}, nil)
	run("speech.initialize", domain.Row{"id": id, "entityId": entity}, map[string]int64{entity: 1})
	v := domain.VoiceVersion{ID: domain.ID(), RoleID: domain.ID(), Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	run("speech.voice.create", domain.Row{"id": id, "voice": v}, map[string]int64{id: 1})
	lines := []speechSegmentEdit{{ID: domain.ID(), Text: "欢迎来到 ORAFO。", VoiceVersionID: v.ID}, {ID: domain.ID(), Text: "ORAFO 陪你创作。", VoiceVersionID: v.ID}, {ID: domain.ID(), Text: "让脚步慢下来。", VoiceVersionID: v.ID}}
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
	row, doc := read()
	takes, assets := []string{}, []string{}
	for _, line := range doc.Segments {
		asset, take := domain.ID(), domain.ID()
		assets = append(assets, asset)
		takes = append(takes, take)
		run("asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "metadata.wav", "mime_type": "audio/wav", "size": 1, "sha256": strings.Repeat("0", 64), "storage_key": "pronunciation-test/" + asset, "duration_ms": 1000}, "take": domain.Row{"id": take, "entity_id": entity, "asset_id": asset, "label": "metadata only", "provenance": domain.Row{"kind": "speech_segment", "speechDocumentId": id, "speechSegmentId": line.ID, "speechDigest": domain.SpeechSegmentDigest(line, doc.Voices[0])}}}, nil)
		run("speech.adopt", domain.Row{"id": id, "segmentId": line.ID, "takeId": take}, map[string]int64{id: int64(domain.Number(row, "revision")), take: 1})
		row, doc = read()
	}
	before := f.snapshot(t)
	original := doc
	entry := domain.PronunciationEntryVersion{TermID: domain.ID(), Match: "ORAFO", Replacement: "欧拉佛", Adapter: domain.PronunciationPlainText}
	run("pronunciation.entry.save", domain.Row{"dictionaryId": dictionary, "entry": entry}, map[string]int64{dictionary: 0})
	row, doc = read()
	if !doc.Segments[0].ReadingNeedsConfirmation || !doc.Segments[1].ReadingNeedsConfirmation || !reflect.DeepEqual(original.Segments[2], doc.Segments[2]) {
		t.Fatalf("affected scope wrong: %+v", doc.Segments)
	}
	for i, line := range doc.Segments {
		if line.Text != original.Segments[i].Text || line.ContentRevision != original.Segments[i].ContentRevision || line.SelectedTakeID != takes[i] {
			t.Fatal("dictionary rewrote original or audio selection")
		}
	}
	_, rules, e := PronunciationRules(ctx, s.Pool, p.WorkspaceID, pr.ID, pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	selections := []pronunciationSelection{}
	for _, line := range doc.Segments[:2] {
		preview, e := domain.PreviewSpeechReading(line, doc.Voices[0], rules, 600)
		if e != nil {
			t.Fatal(e)
		}
		selections = append(selections, pronunciationSelection{id, line.ID, preview.PreviewDigest})
	}
	bad := append([]pronunciationSelection{}, selections...)
	bad[1].PreviewDigest = "stale"
	_, e = s.Execute(ctx, p, envelope(p, pr, "pronunciation.confirm", domain.Row{"dictionaryId": dictionary, "selections": bad}, []string{entity}, map[string]int64{dictionary: 1, id: int64(domain.Number(row, "revision"))}))
	if errorCode(e) != "pronunciation_preview_conflict" {
		t.Fatalf("bad confirmation accepted: %v", e)
	}
	_, unchanged := read()
	if !reflect.DeepEqual(unchanged, doc) {
		t.Fatal("failed batch partially confirmed")
	}
	run("pronunciation.confirm", domain.Row{"dictionaryId": dictionary, "selections": selections}, map[string]int64{dictionary: 1, id: int64(domain.Number(row, "revision"))})
	row, doc = read()
	firstReading := doc.Segments[0].Reading
	if firstReading == nil || firstReading.Preview.SentText != "欢迎来到 欧拉佛。" || doc.Segments[0].ReadingNeedsConfirmation || domain.SpeechSelectionCurrent(doc.Segments[0], doc.Voices[0]) || !domain.SpeechSelectionCurrent(doc.Segments[2], doc.Voices[0]) {
		t.Fatal("reading confirmation adopted audio or lost untouched current selection")
	}
	oldAudioDigest := firstReading.Preview.AudioDigest
	entry.Note = "人工读法说明，不发送模型"
	run("pronunciation.entry.save", domain.Row{"dictionaryId": dictionary, "entry": entry}, map[string]int64{dictionary: 1})
	row, doc = read()
	if !doc.Segments[0].ReadingNeedsConfirmation || !reflect.DeepEqual(original.Segments[2], doc.Segments[2]) {
		t.Fatal("note recheck affected unrelated audio")
	}
	_, rules, _ = PronunciationRules(ctx, s.Pool, p.WorkspaceID, pr.ID, pr.BranchID)
	preview, _ := domain.PreviewSpeechReading(doc.Segments[0], doc.Voices[0], rules, 600)
	if preview.AudioDigest != oldAudioDigest || preview.PreviewDigest == firstReading.Preview.PreviewDigest {
		t.Fatal("note-only edit demanded new audio or skipped confirmation")
	}
	reader := p
	reader.Role = "viewer"
	_, e = s.Execute(ctx, reader, envelope(reader, pr, "pronunciation.confirm", domain.Row{"dictionaryId": dictionary, "selections": selections}, []string{entity}, map[string]int64{dictionary: 2, id: int64(domain.Number(row, "revision"))}))
	if errorCode(e) != "forbidden" {
		t.Fatal("viewer confirmed input")
	}
	fork, _ := forkFixture(t, s, p, pr)
	if len(fork.PronunciationDictionaries) != 1 || fork.PronunciationDictionaries[0]["id"] == dictionary {
		t.Fatal("dictionary not isolated in fork")
	}
	fd, e := decodeSpeech(fromAPI(fork.SpeechDocuments[0]))
	if e != nil || !fd.Segments[0].ReadingNeedsConfirmation {
		t.Fatal("fork falsely inherited human input approval")
	}
	// Package import preserves historical reading provenance, but it is never a
	// human approval in the receiving project. Assets are metadata fixtures here.
	snap := f.snapshot(t)
	prepared := map[string]domain.Row{}
	for _, asset := range snap.Assets {
		raw := fromAPI(asset)
		raw["storage_key"] = "pronunciation-domain-fixture"
		prepared[domain.String(raw, "id")] = raw
	}
	imported, e := s.ImportProject(ctx, p, domain.ID(), Hash("pronunciation-portability"), "词典移植", snap, prepared, nil)
	if e != nil {
		t.Fatal(e)
	}
	copy, e := s.Snapshot(ctx, p, imported.Project.ID)
	if e != nil || len(copy.PronunciationDictionaries) != 1 {
		t.Fatalf("import dictionary: %v", e)
	}
	cd, e := decodeSpeech(fromAPI(copy.SpeechDocuments[0]))
	if e != nil || cd.Segments[0].Reading == nil || !cd.Segments[0].ReadingNeedsConfirmation || !cd.Segments[0].SelectionNeedsReview || cd.Segments[0].Reading.DictionaryID == dictionary || cd.Segments[0].Text != doc.Segments[0].Text {
		t.Fatalf("import lost provenance or inherited approval: %v %+v", e, cd)
	}
	if _, e = ValidateArchiveGraph(copy); e != nil {
		t.Fatalf("import is not exportable: %v", e)
	}
	run("pronunciation.entry.withdraw", domain.Row{"dictionaryId": dictionary, "termId": entry.TermID}, map[string]int64{dictionary: 2})
	stored, rules, e := PronunciationRules(ctx, s.Pool, p.WorkspaceID, pr.ID, pr.BranchID)
	if e != nil || len(rules) != 0 {
		t.Fatal("withdrawn rule still active")
	}
	history, e := decodePronunciation(stored)
	if e != nil || len(history.Versions) != 2 {
		t.Fatal("withdrawal erased history")
	}
	after := f.snapshot(t)
	if !reflect.DeepEqual(before.Clips, after.Clips) {
		t.Fatal("dictionary changed timeline")
	}
	for i, take := range takes {
		var asset string
		if e = s.Pool.QueryRow(ctx, `SELECT asset_id FROM takes WHERE id=$1`, take).Scan(&asset); e != nil || asset != assets[i] {
			t.Fatal("existing audio artifact changed")
		}
	}
}
