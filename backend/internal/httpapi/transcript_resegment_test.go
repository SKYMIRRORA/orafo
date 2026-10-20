package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTranscriptResegmentHTTPResponseLossUndoAndDurableRejected(t *testing.T) {
	f, story := storyHTTPFixture(t)
	ctx := context.Background()
	prefix := "/api/v1/projects/" + f.project.ID
	setup := func(method, path string, body any, status int) []byte {
		t.Helper()
		w := request(f.api, method, prefix+path, body, f.cookie, f.csrf)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	var sp domain.StoryOutlinePreview
	if e := json.Unmarshal(setup("POST", "/scripts/outline-preview", story, 200), &sp); e != nil {
		t.Fatal(e)
	}
	sc := textHTTPCommand(f, domain.StoryOutlineApply, domain.StoryOutlineApplyPayload{Request: story, Plan: sp.Plan}, sp.CommandScope.EntityIDs, sp.ExpectedRevisions)
	sc.CommandID = story.CommandID
	sc.Scope = sp.CommandScope
	textHTTPExecute(t, f, sc)
	src := domain.FilmSourceSelectionV1{SchemaVersion: 1, ScriptDocumentID: sp.Plan.ScriptDocumentID, ScriptRevision: 1, OriginOutlineCommandID: sc.CommandID}
	for _, v := range sp.Plan.Entities {
		if v.Type == "shot" {
			src.Shot = &domain.FilmEntityRefV1{EntityID: v.ID, Revision: 1}
		}
	}
	target := domain.FilmEntityRefV1{EntityID: domain.ID()}
	step := func(kind string, input any) (domain.Command, domain.FilmStepPreviewV1) {
		t.Helper()
		raw, _ := json.Marshal(input)
		r := domain.FilmStepRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, Source: src, Operation: domain.FilmStepOperationV1{Kind: kind, Target: target, Input: raw}}
		var p domain.FilmStepPreviewV1
		if e := json.Unmarshal(setup("POST", "/film/step-preview", r, 200), &p); e != nil {
			t.Fatal(e)
		}
		c := textHTTPCommand(f, domain.FilmStepApply, domain.FilmStepApplyPayloadV1{Request: r, Plan: p.Plan}, p.CommandScope.EntityIDs, p.ExpectedRevisions)
		c.CommandID = r.CommandID
		c.Scope = p.CommandScope
		return c, p
	}
	create, _ := step("auxiliary-create", domain.FilmAuxiliaryCreateInputV1{Type: "audio", Title: "HTTP人工分句", Content: "synthetic source only; no provider"})
	textHTTPExecute(t, f, create)
	target.Revision = 1
	asset, take, usage := domain.ID(), domain.ID(), domain.ID()
	imp := textHTTPCommand(f, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "metadata-only-20s.wav", "mime_type": "audio/wav", "size": 1, "sha256": strings.Repeat("e", 64), "storage_key": "http-fixture/" + asset, "duration_ms": 20000}, "take": domain.Row{"id": take, "entity_id": target.EntityID, "asset_id": asset, "label": "synthetic ASR source"}}, []string{target.EntityID}, nil)
	if _, e := f.store.Execute(ctx, f.actor, imp); e != nil {
		t.Fatal("synthetic metadata fixture", e)
	}
	snap, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	track := ""
	for _, r := range snap.Tracks {
		if domain.String(r, "kind") == "audio" {
			track = domain.String(r, "id")
		}
	}
	insert, _ := step("usage-upsert", domain.FilmUsageUpsertInputV1{UsageID: usage, TimelineID: domain.String(snap.Timeline, "id"), TrackID: track, TakeID: take, DurationTick: 20000, Volume: 1})
	textHTTPExecute(t, f, insert)
	start, _ := step("transcript-start", domain.FilmTranscriptStartInputV1{TakeID: take, SourceRange: domain.FilmSourceRangeV1{StartTick: 0, EndTick: 20000, Timebase: 1000}, Language: "zh", Granularity: "sentence"})
	textHTTPExecute(t, f, start)
	var source []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT source FROM transcription_jobs WHERE id=$1`, start.CommandID).Scan(&source); e != nil {
		t.Fatal(e)
	}
	old := domain.ID()
	confidence := 0.7
	doc := domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Speakers: []domain.TranscriptSpeaker{{ID: "s1", Label: "原声"}}, Segments: []domain.TranscriptSegment{{ID: old, StartTick: 120, EndTick: 18200, Text: "原提供方一整段。", SpeakerID: "s1", Alignment: "provider", Confidence: &confidence}}}
	if _, e = f.store.Pool.Exec(ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document,original_document) VALUES($1,$2,$3,$4,$5,$6,$6)`, start.CommandID, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, source, doc); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE transcription_jobs SET state='ready',receipt='{"fixtureOnly":true,"providerCalls":0}' WHERE id=$1`, start.CommandID); e != nil {
		t.Fatal(e)
	}
	src.Usage = &domain.FilmUsageRefV1{ID: usage, Revision: 1, TakeID: take}
	captions, _ := step("transcript-apply-captions", domain.FilmTranscriptApplyCaptionsInputV1{TranscriptID: start.CommandID, UsageID: usage, SegmentIDs: []string{old}, ReplaceCaptionIDs: []string{}})
	textHTTPExecute(t, f, captions)
	draft := domain.TranscriptResegmentV1{SourceSegmentIDs: []string{old}, ConfirmTiming: true, Segments: []domain.TranscriptResegmentSegmentV1{{ID: domain.ID(), SourceSegmentIDs: []string{old}, StartTick: 120, EndTick: 15000, Text: "作者填写第一部分。", SpeakerID: "s1"}, {ID: domain.ID(), SourceSegmentIDs: []string{old}, StartTick: 15000, EndTick: 18280, Text: "最后一句。", SpeakerID: "s1"}}}
	input := domain.FilmTranscriptCorrectInputV1{TranscriptID: start.CommandID, Resegment: &draft, Reason: "已回听并明确确认手填时间"}
	c, preview := step("transcript-correct", input)
	stale, _ := step("transcript-correct", input)
	var posts atomic.Int32
	var gets atomic.Int32
	results := make(chan []byte, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == prefix+"/commands" {
			posts.Add(1)
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			results <- append([]byte{}, rr.Body.Bytes()...)
			if rr.Code != 200 {
				t.Errorf("mutation before drop failed: %d %s", rr.Code, rr.Body.String())
			}
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
			return
		}
		if r.Method == "GET" {
			gets.Add(1)
		}
		f.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	drop := func(cmd domain.Command) []byte {
		t.Helper()
		wire := httpLeaseCommand(t, f.api, f.cookie, f.csrf, cmd)
		raw, _ := json.Marshal(wire)
		q, _ := http.NewRequest("POST", server.URL+prefix+"/commands", bytes.NewReader(raw))
		q.AddCookie(f.cookie)
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("X-CSRF-Token", f.csrf)
		resp, e := server.Client().Do(q)
		if e == nil {
			resp.Body.Close()
			t.Fatal("response was not dropped")
		}
		return <-results
	}
	get := func(id string) []byte {
		t.Helper()
		q, _ := http.NewRequest("GET", server.URL+prefix+"/film/commands/"+id+"?branchId="+f.project.BranchID, nil)
		q.AddCookie(f.cookie)
		resp, e := server.Client().Do(q)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatal(resp.StatusCode, string(b))
		}
		return b
	}
	save := func(name string, value any) {
		t.Helper()
		dir := os.Getenv("ORAFO_TRANSCRIPT_RESEGMENT_HTTP_WIRE_DIR")
		if dir == "" {
			return
		}
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		b, e := json.MarshalIndent(value, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0644); e != nil {
			t.Fatal(e)
		}
	}
	actual := drop(c)
	acceptedRaw := get(c.CommandID)
	var accepted domain.FilmStepAcceptedReceiptV1
	if e = json.Unmarshal(acceptedRaw, &accepted); e != nil || accepted.State != "accepted" || len(accepted.Result.Changes) != 2 || accepted.Request.CommandID != c.CommandID {
		t.Fatal("accepted", e)
	}
	if !bytes.Equal(acceptedRaw, get(c.CommandID)) {
		t.Fatal("GET receipt drift")
	}
	save("resegment-preview", preview)
	save("resegment-command", c)
	save("resegment-post-result-before-drop", json.RawMessage(actual))
	save("resegment-accepted", accepted)
	rejectedPost := setup("POST", "/commands", stale, 409)
	var rejected domain.FilmStepRejectedReceiptV1
	if e = json.Unmarshal(get(stale.CommandID), &rejected); e != nil || rejected.State != "rejected" || rejected.Retryable {
		t.Fatal("durable stale", e)
	}
	save("resegment-rejected", rejected)
	save("resegment-rejected-post", json.RawMessage(rejectedPost))
	unknownID := domain.ID()
	var missing domain.FilmStepNotFoundReceiptV1
	if e = json.Unmarshal(get(unknownID), &missing); e != nil || missing.State != "not_found" || missing.Identity.CommandID != unknownID {
		t.Fatal("missing", e)
	}
	save("not-found", missing)
	undo, undoPreview := step("transcript-correct", domain.FilmTranscriptCorrectInputV1{TranscriptID: start.CommandID, UndoOriginalCommandID: c.CommandID, Reason: "作者明确撤回这次分句"})
	undoResult := drop(undo)
	var undone domain.FilmStepAcceptedReceiptV1
	if e = json.Unmarshal(get(undo.CommandID), &undone); e != nil || undone.State != "accepted" || len(undone.Result.Changes) != 2 {
		t.Fatal("undo receipt", e)
	}
	var original domain.FilmStepAcceptedReceiptV1
	if e = json.Unmarshal(get(c.CommandID), &original); e != nil || original.UndoneBy == nil || *original.UndoneBy != undo.CommandID {
		t.Fatal("original undo marker", e)
	}
	var current, originalDoc []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT document,original_document FROM transcripts WHERE id=$1`, start.CommandID).Scan(&current, &originalDoc); e != nil || !bytes.Equal(current, originalDoc) {
		t.Fatal("original document not restored", e)
	}
	var count int
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=ANY($1::uuid[])`, []string{c.CommandID, undo.CommandID}).Scan(&count); e != nil || count != 2 || posts.Load() != 2 {
		t.Fatal("duplicate mutation", count, posts.Load(), e)
	}
	save("undo-preview", undoPreview)
	save("undo-command", undo)
	save("undo-post-result-before-drop", json.RawMessage(undoResult))
	save("undo-accepted", undone)
	save("original-after-undo", original)
	save("counts", domain.Row{"actualDroppedFilmPOSTs": posts.Load(), "explicitGETs": gets.Load(), "committedCommands": count, "recoveryPOSTs": 0, "providerCalls": 0, "source": "synthetic ASR result after actual local command transactions"})
}
func TestTranscriptResegmentOpenAPIClosedVariants(t *testing.T) {
	schema := OpenAPI()["components"].(domain.Row)["schemas"].(domain.Row)
	film := schema["FilmTranscriptCorrectInputV1"].(domain.Row)["oneOf"].([]domain.Row)
	if len(film) != 3 {
		t.Fatal("film modes")
	}
	generic := CommandPayloadSchemas()["transcript.correct"]["oneOf"].([]domain.Row)
	if len(generic) != 2 {
		t.Fatal("generic undo widened")
	}
	for _, s := range append(film, generic...) {
		if s["additionalProperties"] != false {
			t.Fatal("open input")
		}
	}
	confirm := schema["TranscriptResegmentV1"].(domain.Row)["properties"].(domain.Row)["confirmTiming"].(domain.Row)
	if confirm["const"] != true {
		t.Fatal("confirmation missing")
	}
}
