package httpapi

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"orafo/internal/domain"
)

// These tests use the public command and snapshot routes against the real
// per-test PostgreSQL schema. No worker, model, provider, or media dispatch runs.
type emotionHTTPFixture struct {
	assetSearchHTTPFixture
	entityID string
	recordID string
	source   domain.EmotionSource
	input    domain.EmotionDesignSaveInput
	original domain.Row
	script   domain.Row
}

func emotionHTTPSnapshot(t *testing.T, f assetSearchHTTPFixture) domain.Snapshot {
	t.Helper()
	w := request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"?branchId="+f.project.BranchID, nil, f.cookie, "")
	asRow(t, w, 200)
	var out domain.Snapshot
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
		t.Fatal(e)
	}
	return out
}

func emotionHTTPRow(rows []domain.Row, id string) domain.Row {
	for _, row := range rows {
		if domain.String(row, "id") == id {
			return row
		}
	}
	return nil
}

func newEmotionHTTPFixture(t *testing.T, canonical bool) emotionHTTPFixture {
	t.Helper()
	f := newAssetSearchHTTPFixture(t)
	entityID, recordID := domain.ID(), domain.ID()
	first, second := "雨落😀，她把旧伞收好。", "有人认出了伞柄的名字。"
	text := first + "\r\n" + second
	textHTTPExecute(t, f, textHTTPCommand(f, "entity.create", domain.Row{"id": entityID, "type": "script", "title": "原稿，包含Unicode与换行", "content": text, "properties": domain.Row{}}, []string{entityID}, nil))
	var scriptID, blockOne, blockTwo string
	if canonical {
		scriptID, blockOne, blockTwo = domain.ID(), domain.ID(), domain.ID()
		textHTTPExecute(t, f, textHTTPCommand(f, "script.initialize", domain.Row{"id": scriptID, "entityId": entityID, "blocks": []domain.ScriptBlock{{ID: blockOne, Kind: "action", Text: first, ContentRevision: 1}, {ID: blockTwo, Kind: "action", Text: second, ContentRevision: 1}}, "scenes": []domain.ScriptScene{}}, []string{entityID}, map[string]int64{entityID: 1}))
		text = first + "\n\n" + second
	}
	snapshot := emotionHTTPSnapshot(t, f)
	original := emotionHTTPRow(snapshot.Entities, entityID)
	if original == nil {
		t.Fatal("source entity missing from actual snapshot")
	}
	source := domain.EmotionSource{Kind: "entity", ID: entityID, Revision: int64(domain.Number(original, "revision")), SHA256: domain.ScriptHash(text)}
	var canonicalRow domain.Row
	if canonical {
		canonicalRow = emotionHTTPRow(snapshot.Scripts, scriptID)
		if canonicalRow == nil {
			t.Fatal("canonical document missing from actual snapshot")
		}
		source.Kind, source.ID, source.Revision = "script", scriptID, int64(domain.Number(canonicalRow, "revision"))
	}
	anchor := func(quote, block string, start int) domain.EmotionAnchor {
		a := domain.EmotionAnchor{SourceKind: source.Kind, SourceID: source.ID, SourceRevision: source.Revision, Start: start, End: start + utf8.RuneCountInString(quote), Quote: quote, SHA256: domain.ScriptHash(quote)}
		if canonical {
			a.BlockID, a.BlockRevision, a.BlockSHA256 = block, 1, domain.ScriptHash(quote)
		}
		return a
	}
	firstID, secondID, unrelatedID := domain.ID(), domain.ID(), domain.ID()
	secondStart := utf8.RuneCountInString(first) + 2
	if canonical {
		secondStart = 0
	}
	input := domain.EmotionDesignSaveInput{
		EntityID: entityID,
		RecordID: recordID,
		Source:   &source,
		Intent:   domain.EmotionIntent{Audience: "首次阅读的创作者", Context: "独立短篇", Medium: "text", Primary: []string{"温柔一刀"}, Secondary: []string{}, Aftertaste: "理解旧物的意义", Constraints: []string{"不补死亡设定"}},
		Beats: []domain.EmotionBeat{
			{ID: firstID, Title: "先看见旧伞", Anchor: anchor(first, blockOne, 0), Event: "", Choice: "", Cost: "", Feeling: "先建立关系"},
			{ID: secondID, Title: "重新理解名字", Anchor: anchor(second, blockTwo, secondStart), Event: "认出名字", Choice: "主动回应", Cost: "放慢脚步", Feeling: "亲近"},
			{ID: unrelatedID, Title: "本次不审校的独立节拍", Anchor: anchor(second, blockTwo, secondStart), Event: "", Choice: "", Cost: "", Feeling: ""},
		},
		Reveals: []domain.EmotionReveal{{ID: domain.ID(), Fact: "伞柄上的名字被记住", SetupBeatIDs: []string{firstID}, RevealBeatID: secondID, PayoffBeatIDs: []string{}, AudienceBefore: "普通旧伞", AudienceAfter: "被惦记的旧物"}},
	}
	return emotionHTTPFixture{f, entityID, recordID, source, input, original, canonicalRow}
}

func (f emotionHTTPFixture) command(kind string, payload any, recordRevision int64) domain.Command {
	expected := map[string]int64{f.entityID: int64(domain.Number(f.original, "revision"))}
	if f.source.Kind == "script" {
		expected[f.source.ID] = f.source.Revision
	}
	if recordRevision > 0 {
		expected[f.recordID] = recordRevision
	}
	return textHTTPCommand(f.assetSearchHTTPFixture, kind, payload, []string{f.entityID, f.recordID}, expected)
}

func emotionHTTPRecord(t *testing.T, f emotionHTTPFixture) (domain.EmotionDesignRecord, int64) {
	t.Helper()
	snapshot := emotionHTTPSnapshot(t, f.assetSearchHTTPFixture)
	note := emotionHTTPRow(snapshot.Entities, f.recordID)
	if note == nil || domain.String(note, "type") != "note" {
		t.Fatal("saved design note missing from public snapshot")
	}
	for _, item := range snapshot.BoardItems {
		if domain.String(item, "entityId") == f.recordID || domain.String(item, "entity_id") == f.recordID {
			t.Fatal("design attachment created a visible canvas card")
		}
	}
	value, e := domain.DecodeEmotionDesignRecord(domain.String(note, "content"))
	if e != nil {
		t.Fatal(e)
	}
	if value.OwnerProjectID != f.project.ID || value.OwnerBranchID != f.project.BranchID || value.OwnerEntityID != f.entityID {
		t.Fatal("saved design ownership differs from original command scope")
	}
	return value, int64(domain.Number(note, "revision"))
}

func emotionHTTPUnchangedSourceAndNoRuntime(t *testing.T, f emotionHTTPFixture) {
	t.Helper()
	snapshot := emotionHTTPSnapshot(t, f.assetSearchHTTPFixture)
	if !reflect.DeepEqual(emotionHTTPRow(snapshot.Entities, f.entityID), f.original) {
		t.Fatal("emotion operation changed original source entity")
	}
	if f.script != nil && !reflect.DeepEqual(emotionHTTPRow(snapshot.Scripts, f.source.ID), f.script) {
		t.Fatal("emotion operation changed canonical script")
	}
	var runs, attempts, dispatches, holds int64
	e := f.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_outbox),(SELECT count(*) FROM billing_holds)`).Scan(&runs, &attempts, &dispatches, &holds)
	if e != nil {
		t.Fatal(e)
	}
	if runs != 0 || attempts != 0 || dispatches != 0 || holds != 0 {
		t.Fatalf("emotion metadata/review created execution or billing rows: runs=%d attempts=%d dispatches=%d holds=%d", runs, attempts, dispatches, holds)
	}
}

func TestEmotionDesignHTTPPersistenceReplayCASAndLocalReview(t *testing.T) {
	f := newEmotionHTTPFixture(t, false)
	url := "/api/v1/projects/" + f.project.ID + "/commands"
	save := f.command(domain.EmotionDesignSave, f.input, 0)
	prepared := httpLeaseCommand(t, f.api, f.cookie, f.csrf, save)
	asRow(t, request(f.api, "POST", url, prepared, f.cookie, f.csrf), 200)
	saved, revision := emotionHTTPRecord(t, f)
	if saved.Source == nil || !reflect.DeepEqual(*saved.Source, f.source) || !reflect.DeepEqual(saved.Intent, f.input.Intent) || len(saved.Beats) != 3 || len(saved.Reveals) != 1 || saved.Review != nil {
		t.Fatal("persisted design does not match authored metadata")
	}
	if got := asRow(t, request(f.api, "POST", url, prepared, f.cookie, f.csrf), 200); got["replayed"] != true {
		t.Fatal("same original command did not replay")
	}
	if _, after := emotionHTTPRecord(t, f); after != revision {
		t.Fatal("idempotent replay added a note revision")
	}
	emotionHTTPUnchangedSourceAndNoRuntime(t, f)
	review := domain.EmotionDesignReviewInput{EntityID: f.entityID, RecordID: f.recordID, Source: &f.source, BeatIDs: []string{f.input.Beats[0].ID}}
	textHTTPExecute(t, f.assetSearchHTTPFixture, f.command(domain.EmotionDesignReviewCommand, review, revision))
	reviewed, afterReview := emotionHTTPRecord(t, f)
	if afterReview != revision+1 || reviewed.Review == nil || reviewed.Review.Method != "deterministic" || reviewed.Review.NoteRevision != afterReview || !reflect.DeepEqual(reviewed.Review.BeatIDs, review.BeatIDs) || len(reviewed.Review.Findings) == 0 {
		t.Fatal("saved local structural review lacks exact scope or revision")
	}
	for _, finding := range reviewed.Review.Findings {
		if finding.BeatID == f.input.Beats[2].ID || (finding.BeatID != "" && finding.BeatID != f.input.Beats[0].ID && finding.RevealID != f.input.Reveals[0].ID) {
			t.Fatal("local review exceeded selected beats and their related information links")
		}
	}
	stale := f.input
	stale.Intent.Aftertaste = "stale request must not overwrite saved review"
	staleCommand := httpLeaseCommand(t, f.api, f.cookie, f.csrf, f.command(domain.EmotionDesignSave, stale, afterReview))
	staleCommand["expectedRevisions"] = f.command(domain.EmotionDesignSave, stale, revision).ExpectedRevisions
	if result := asRow(t, request(f.api, "POST", url, staleCommand, f.cookie, f.csrf), 409); result["code"] != "revision_conflict" {
		t.Fatal("stale save did not reach revision comparison")
	}
	actual, afterReject := emotionHTTPRecord(t, f)
	if afterReject != afterReview || !reflect.DeepEqual(actual, reviewed) {
		t.Fatal("stale command changed saved design")
	}
	emotionHTTPUnchangedSourceAndNoRuntime(t, f)
}

func TestEmotionDesignHTTPAuthenticationCSRFAndReservedNoteGuards(t *testing.T) {
	f := newEmotionHTTPFixture(t, false)
	url := "/api/v1/projects/" + f.project.ID + "/commands"
	cmd := f.command(domain.EmotionDesignSave, f.input, 0)
	asRow(t, request(f.api, "POST", url, cmd, nil, ""), 401)
	asRow(t, request(f.api, "POST", url, cmd, f.cookie, ""), 403)
	textHTTPExecute(t, f.assetSearchHTTPFixture, cmd)
	saved, revision := emotionHTTPRecord(t, f)
	forged := domain.Row{"entityId": f.entityID, "recordId": f.recordID, "source": f.source, "beatIds": []string{f.input.Beats[0].ID}, "findings": []domain.Row{{"message": "fake client review"}}}
	validReview := domain.EmotionDesignReviewInput{EntityID: f.entityID, RecordID: f.recordID, Source: &f.source, BeatIDs: []string{f.input.Beats[0].ID}}
	forgedCommand := httpLeaseCommand(t, f.api, f.cookie, f.csrf, f.command(domain.EmotionDesignReviewCommand, validReview, revision))
	forgedCommand["payload"] = forged
	if result := asRow(t, request(f.api, "POST", url, forgedCommand, f.cookie, f.csrf), 400); result["code"] != "emotion_design_invalid" {
		t.Fatal("client supplied findings were not rejected by the strict review contract")
	}
	forgedCommand["payload"] = validReview
	forgedCommand["actor"] = domain.Actor{Kind: "user", ID: domain.ID()}
	if result := asRow(t, request(f.api, "POST", url, forgedCommand, f.cookie, f.csrf), 403); result["code"] != "actor_mismatch" {
		t.Fatal("command actor was not bound to the authenticated session")
	}
	leaseInput := f.input
	leaseInput.Intent.Aftertaste = "仅用于获取当前编辑凭据的未提交变更"
	nulCommand := httpLeaseCommand(t, f.api, f.cookie, f.csrf, f.command(domain.EmotionDesignSave, leaseInput, revision))
	nulInput := leaseInput
	nulInput.Intent.Aftertaste = "不可落库\x00的文字"
	nulCommand["payload"] = nulInput
	if result := asRow(t, request(f.api, "POST", url, nulCommand, f.cookie, f.csrf), 400); result["code"] != "emotion_design_invalid" {
		t.Fatal("escaped NUL was not rejected before database persistence")
	}
	mutate := httpLeaseCommand(t, f.api, f.cookie, f.csrf, f.command(domain.EmotionDesignSave, leaseInput, revision))
	mutate["type"] = "entity.update"
	mutate["payload"] = domain.Row{"id": f.recordID, "content": "client replaced reserved attachment"}
	mutationResult := request(f.api, "POST", url, mutate, f.cookie, f.csrf)
	if result := asRow(t, mutationResult, 400); result["code"] != "emotion_reserved" {
		t.Fatal("generic update did not hit reserved attachment guard")
	}
	actual, after := emotionHTTPRecord(t, f)
	if after != revision || !reflect.DeepEqual(actual, saved) {
		t.Fatal("forged review or generic mutation changed reserved attachment")
	}
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	viewer := f.input
	viewer.Intent.Aftertaste = "viewer must not write"
	asRow(t, request(f.api, "POST", url, f.command(domain.EmotionDesignSave, viewer, revision), f.cookie, f.csrf), 403)
	actual, after = emotionHTTPRecord(t, f)
	if after != revision || !reflect.DeepEqual(actual, saved) {
		t.Fatal("revoked editor permission still changed attachment")
	}
	emotionHTTPUnchangedSourceAndNoRuntime(t, f)
}

func TestEmotionDesignHTTPCanonicalUnicodeAndForeignSource(t *testing.T) {
	f := newEmotionHTTPFixture(t, true)
	textHTTPExecute(t, f.assetSearchHTTPFixture, f.command(domain.EmotionDesignSave, f.input, 0))
	saved, revision := emotionHTTPRecord(t, f)
	if saved.Source == nil || saved.Source.Kind != "script" || saved.Beats[0].Anchor.BlockID == "" || !strings.Contains(saved.Beats[0].Anchor.Quote, "😀") || saved.Beats[1].Anchor.Start != 0 {
		t.Fatal("canonical Unicode anchors were flattened or lost")
	}
	review := domain.EmotionDesignReviewInput{EntityID: f.entityID, RecordID: f.recordID, Source: &f.source, BeatIDs: []string{f.input.Beats[0].ID}}
	textHTTPExecute(t, f.assetSearchHTTPFixture, f.command(domain.EmotionDesignReviewCommand, review, revision))
	_, afterReview := emotionHTTPRecord(t, f)
	otherResponse := request(f.api, "POST", "/api/v1/projects", domain.Row{"name": "另外的原稿范围", "kind": "blank"}, f.cookie, f.csrf)
	asRow(t, otherResponse, 201)
	var otherProject domain.Project
	if e := json.Unmarshal(otherResponse.Body.Bytes(), &otherProject); e != nil {
		t.Fatal(e)
	}
	other := f.assetSearchHTTPFixture
	other.project = otherProject
	foreignID, foreignText := domain.ID(), "其他工程的私有原稿，不得泄露"
	textHTTPExecute(t, other, textHTTPCommand(other, "entity.create", domain.Row{"id": foreignID, "type": "text", "title": "foreign", "content": foreignText, "properties": domain.Row{}}, []string{foreignID}, nil))
	bad := f.input
	bad.Source = &domain.EmotionSource{Kind: "entity", ID: foreignID, Revision: 1, SHA256: domain.ScriptHash(foreignText)}
	bad.Beats, bad.Reveals = []domain.EmotionBeat{}, []domain.EmotionReveal{}
	url := "/api/v1/projects/" + f.project.ID + "/commands"
	foreignCommand := httpLeaseCommand(t, f.api, f.cookie, f.csrf, f.command(domain.EmotionDesignSave, f.input, afterReview))
	foreignCommand["payload"] = bad
	w := request(f.api, "POST", url, foreignCommand, f.cookie, f.csrf)
	if result := asRow(t, w, 400); result["code"] != "emotion_source_changed" {
		t.Fatal("foreign source did not reach source ownership comparison")
	}
	if strings.Contains(w.Body.String(), foreignText) {
		t.Fatal("foreign source content leaked through rejection")
	}
	actual, afterReject := emotionHTTPRecord(t, f)
	if afterReject != afterReview || actual.Source == nil || actual.Source.ID != f.source.ID {
		t.Fatal("foreign source rebound current attachment")
	}
	emotionHTTPUnchangedSourceAndNoRuntime(t, f)
}
