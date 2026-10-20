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
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestFilmHTTPAcceptedResponseLostRecoversFullReceiptWithoutSecondPost(t *testing.T) {
	f, story := storyHTTPFixture(t)
	prefix := "/api/v1/projects/" + f.project.ID
	var dropped atomic.Bool
	var posts atomic.Int32
	var lostID atomic.Value
	lostID.Store("")
	resultCh := make(chan []byte, 2)
	var actualResult []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == prefix+"/commands" {
			raw, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(raw))
			var c domain.Command
			json.Unmarshal(raw, &c)
			if c.Type == domain.FilmStepApply {
				posts.Add(1)
				if c.CommandID == lostID.Load().(string) && !dropped.Swap(true) {
					rr := httptest.NewRecorder()
					f.api.ServeHTTP(rr, r)
					if rr.Code != 200 {
						t.Errorf("inner mutation failed: %d %s", rr.Code, rr.Body.String())
					}
					resultCh <- append([]byte{}, rr.Body.Bytes()...)
					conn, _, e := w.(http.Hijacker).Hijack()
					if e != nil {
						t.Error(e)
						return
					}
					conn.Close()
					return
				}
			}
		}
		f.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	call := func(method, path string, body any, status int) []byte {
		t.Helper()
		raw, _ := json.Marshal(body)
		q, _ := http.NewRequest(method, server.URL+path, bytes.NewReader(raw))
		q.AddCookie(f.cookie)
		q.Header.Set("Content-Type", "application/json")
		if method != "GET" {
			q.Header.Set("X-CSRF-Token", f.csrf)
		}
		resp, e := server.Client().Do(q)
		if status == 0 {
			if e == nil {
				resp.Body.Close()
				t.Fatal("response was not lost")
			}
			return nil
		}
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		v, e := io.ReadAll(resp.Body)
		if e != nil {
			t.Fatal(e)
		}
		if resp.StatusCode != status {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, v)
		}
		if method == "GET" && status == 200 && resp.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatal("cacheable film reply")
		}
		return v
	}
	save := func(name string, v any) {
		t.Helper()
		dir := os.Getenv("ORAFO_FILM_HTTP_WIRE_DIR")
		if dir == "" {
			return
		}
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		b, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0644); e != nil {
			t.Fatal(e)
		}
	}
	var sp domain.StoryOutlinePreview
	json.Unmarshal(call("POST", prefix+"/scripts/outline-preview", story, 200), &sp)
	sc := textHTTPCommand(f, domain.StoryOutlineApply, domain.StoryOutlineApplyPayload{Request: story, Plan: sp.Plan}, sp.CommandScope.EntityIDs, sp.ExpectedRevisions)
	sc.CommandID = story.CommandID
	sc.Scope = sp.CommandScope
	call("POST", prefix+"/commands", sc, 200)
	src := domain.FilmSourceSelectionV1{SchemaVersion: 1, ScriptDocumentID: sp.Plan.ScriptDocumentID, ScriptRevision: 1, OriginOutlineCommandID: sc.CommandID}
	for _, v := range sp.Plan.Entities {
		if v.Type == "shot" {
			src.Shot = &domain.FilmEntityRefV1{EntityID: v.ID, Revision: 1}
		}
	}
	input, _ := json.Marshal(domain.FilmAuxiliaryCreateInputV1{Type: "audio", Title: "实际HTTP旁白", Content: "一次保存后丢失响应"})
	r := domain.FilmStepRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, Source: src, Operation: domain.FilmStepOperationV1{Kind: "auxiliary-create", Target: domain.FilmEntityRefV1{EntityID: domain.ID()}, Input: input}}
	var preview domain.FilmStepPreviewV1
	json.Unmarshal(call("POST", prefix+"/film/step-preview", r, 200), &preview)
	c := textHTTPCommand(f, domain.FilmStepApply, domain.FilmStepApplyPayloadV1{Request: r, Plan: preview.Plan}, preview.CommandScope.EntityIDs, preview.ExpectedRevisions)
	c.CommandID = r.CommandID
	c.Scope = preview.CommandScope
	lostID.Store(c.CommandID)
	call("POST", prefix+"/commands", c, 0)
	actualResult = <-resultCh
	var receipt domain.FilmStepAcceptedReceiptV1
	json.Unmarshal(call("GET", prefix+"/film/commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, 200), &receipt)
	if posts.Load() != 1 || receipt.State != "accepted" || receipt.Request.CommandID != c.CommandID || receipt.Result.Replayed || len(receipt.Result.Changes) < 2 {
		t.Fatal("wrong recovery or extra POST")
	}
	before := call("GET", prefix+"/film/commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, 200)
	// Keep an occupied original identity distinct from explicit not_found.
	call("GET", prefix+"/film/commands/"+sc.CommandID+"?branchId="+f.project.BranchID, nil, 409)
	var nf domain.FilmStepNotFoundReceiptV1
	json.Unmarshal(call("GET", prefix+"/film/commands/"+domain.ID()+"?branchId="+f.project.BranchID, nil, 200), &nf)
	if nf.State != "not_found" {
		t.Fatal(nf)
	}
	var filmContext domain.FilmContextV1
	json.Unmarshal(call("GET", prefix+"/scripts/"+src.ScriptDocumentID+"/film-context?branchId="+f.project.BranchID, nil, 200), &filmContext)
	if len(filmContext.OrderedShots) != 1 || filmContext.Readiness.CanDeliver {
		t.Fatal("unearned readiness")
	}
	if !bytes.Equal(before, call("GET", prefix+"/film/commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, 200)) {
		t.Fatal("receipt mutated during repeated recovery")
	}
	save("preview", preview)
	save("command", c)
	save("post-result-before-dropped-transport", json.RawMessage(actualResult))
	save("accepted", receipt)
	save("not-found", nf)
	save("film-context", filmContext)
	save("counts", domain.Row{"actualFilmPosts": posts.Load(), "committedResponseDropped": dropped.Load(), "recoveryMethod": "GET", "providerCalls": 0})
	// The same dropped-response path protects an actual original ASR dispatch job.
	audio := r.Operation.Target.EntityID
	asset, take := domain.ID(), domain.ID()
	fixture := textHTTPCommand(f, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "http-transcript-metadata.wav", "mime_type": "audio/wav", "size": 1, "sha256": strings.Repeat("d", 64), "storage_key": "test-only/" + asset, "duration_ms": 4460}, "take": domain.Row{"id": take, "entity_id": audio, "asset_id": asset, "label": "metadata only; no provider call"}}, []string{audio}, nil)
	if _, e := f.store.Execute(context.Background(), f.actor, fixture); e != nil {
		t.Fatal(e)
	}
	transcriptInput, _ := json.Marshal(domain.FilmTranscriptStartInputV1{TakeID: take, SourceRange: domain.FilmSourceRangeV1{StartTick: 0, EndTick: 4460, Timebase: 1000}, Language: "zh", Granularity: "sentence"})
	tr := domain.FilmStepRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, Source: src, Operation: domain.FilmStepOperationV1{Kind: "transcript-start", Target: domain.FilmEntityRefV1{EntityID: audio, Revision: 1}, Input: transcriptInput}}
	var tp domain.FilmStepPreviewV1
	json.Unmarshal(call("POST", prefix+"/film/step-preview", tr, 200), &tp)
	var jobs int
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM transcription_jobs`).Scan(&jobs); e != nil || jobs != 0 {
		t.Fatal("preview dispatched durable job", jobs, e)
	}
	tc := textHTTPCommand(f, domain.FilmStepApply, domain.FilmStepApplyPayloadV1{Request: tr, Plan: tp.Plan}, tp.CommandScope.EntityIDs, tp.ExpectedRevisions)
	tc.CommandID = tr.CommandID
	tc.Scope = tp.CommandScope
	lostID.Store(tc.CommandID)
	dropped.Store(false)
	call("POST", prefix+"/commands", tc, 0)
	transcriptResult := <-resultCh
	var accepted domain.FilmStepAcceptedReceiptV1
	json.Unmarshal(call("GET", prefix+"/film/commands/"+tc.CommandID+"?branchId="+f.project.BranchID, nil, 200), &accepted)
	if accepted.State != "accepted" || accepted.Request.CommandID != tc.CommandID || posts.Load() != 2 {
		t.Fatal("ASR unknown recovery resent")
	}
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM transcription_jobs WHERE id=$1`, tc.CommandID).Scan(&jobs); e != nil || jobs != 1 {
		t.Fatal("single durable job", jobs, e)
	}
	save("transcript-start-preview", tp)
	save("transcript-start-command", tc)
	save("transcript-start-post-before-dropped-transport", json.RawMessage(transcriptResult))
	save("transcript-start-accepted", accepted)
	save("transcript-start-recovery-counts", domain.Row{"totalFilmPosts": posts.Load(), "actualTranscriptStartPosts": 1, "transcriptionJobs": jobs, "providerCalls": 0, "recoveryMethod": "GET"})
	// Explicit test replay exercises server idempotency; recovery above used GET only.
	replayRaw := call("POST", prefix+"/commands", tc, 200)
	var replay domain.Result
	json.Unmarshal(replayRaw, &replay)
	if !replay.Replayed {
		t.Fatal("ASR replay not identified")
	}
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM transcription_jobs WHERE id=$1`, tc.CommandID).Scan(&jobs); e != nil || jobs != 1 {
		t.Fatal("replay duplicated job", jobs, e)
	}

}
func TestFilmHTTPUsageU1ReplacementUndoAndDurableReject(t *testing.T) {
	f, story := storyHTTPFixture(t)
	prefix := "/api/v1/projects/" + f.project.ID
	raw := request(f.api, "POST", prefix+"/scripts/outline-preview", story, f.cookie, f.csrf)
	if raw.Code != 200 {
		t.Fatal(raw.Body.String())
	}
	var sp domain.StoryOutlinePreview
	json.Unmarshal(raw.Body.Bytes(), &sp)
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
	takes := []string{domain.ID(), domain.ID()}
	for _, take := range takes {
		asset := domain.ID()
		if _, e := f.store.Execute(context.Background(), f.actor, textHTTPCommand(f, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "metadata-fixture.mp4", "mime_type": "video/mp4", "size": 1, "sha256": strings.Repeat("c", 64), "storage_key": "http-domain-test/" + asset, "duration_ms": 8000}, "take": domain.Row{"id": take, "entity_id": src.Shot.EntityID, "asset_id": asset, "label": "HTTP metadata fixture"}}, []string{src.Shot.EntityID}, nil)); e != nil {
			t.Fatal("metadata fixture import", e)
		}
	}
	snap, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	track := ""
	for _, v := range snap.Tracks {
		if domain.String(v, "kind") == "video" {
			track = domain.String(v, "id")
		}
	}
	step := func(kind string, input any) domain.Command {
		t.Helper()
		body, _ := json.Marshal(input)
		r := domain.FilmStepRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, Source: src, Operation: domain.FilmStepOperationV1{Kind: kind, Target: *src.Shot, Input: body}}
		rr := request(f.api, "POST", prefix+"/film/step-preview", r, f.cookie, f.csrf)
		if rr.Code != 200 {
			t.Fatal("preview", rr.Code, rr.Body.String())
		}
		var p domain.FilmStepPreviewV1
		json.Unmarshal(rr.Body.Bytes(), &p)
		c := textHTTPCommand(f, domain.FilmStepApply, domain.FilmStepApplyPayloadV1{Request: r, Plan: p.Plan}, p.CommandScope.EntityIDs, p.ExpectedRevisions)
		c.CommandID = r.CommandID
		c.Scope = p.CommandScope
		return c
	}
	ids := []string{domain.ID(), domain.ID()}
	for i, id := range ids {
		textHTTPExecute(t, f, step("usage-upsert", domain.FilmUsageUpsertInputV1{UsageID: id, TimelineID: domain.String(snap.Timeline, "id"), TrackID: track, TakeID: takes[0], StartTick: int64(i * 5000), SourceInTick: 500, DurationTick: 3000, Volume: 0.7}))
	}
	snap, e = f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	var u2 domain.Row
	for _, v := range snap.Clips {
		if domain.String(v, "id") == ids[1] {
			u2 = v
		}
	}
	src.Usage = &domain.FilmUsageRefV1{ID: ids[0], Revision: 1, TakeID: takes[0]}
	c := step("usage-replace", domain.FilmUsageReplaceInputV1{UsageID: ids[0], OldTakeID: takes[0], NewTakeID: takes[1], SourceMap: domain.FilmSourceMapV1{OldStartTick: 0, OldEndTick: 8000, NewStartTick: 0, NewEndTick: 8000, Evidence: "作者确认完整源范围对应"}})
	textHTTPExecute(t, f, c)
	src.Usage = &domain.FilmUsageRefV1{ID: ids[0], Revision: 2, TakeID: takes[1]}
	undo := step("usage-replacement-undo", domain.FilmUsageReplacementUndoInputV1{OriginalCommandID: c.CommandID})
	textHTTPExecute(t, f, undo)
	got := asRow(t, request(f.api, "GET", prefix+"/film/commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, f.cookie, ""), 200)
	if got["state"] != "accepted" || got["undoneBy"] != undo.CommandID {
		t.Fatal("original receipt undo marker")
	}
	snap, e = f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range snap.Clips {
		if domain.String(v, "id") == ids[1] && !reflect.DeepEqual(u2, v) {
			t.Fatal("HTTP U1 action changed U2")
		}
		if domain.String(v, "id") == ids[0] && domain.String(v, "takeId") != takes[0] {
			t.Fatal("HTTP undo did not restore U1")
		}
	}
	// A stale exact source yields a durable typed record. It cannot be inferred from a generic 4xx.
	src.Usage = nil
	stale := step("take-select", domain.FilmTakeSelectInputV1{TakeID: takes[1]})
	if _, e = f.store.Pool.Exec(context.Background(), `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, src.Shot.EntityID); e != nil {
		t.Fatal(e)
	}
	rejected := asRow(t, request(f.api, "POST", prefix+"/commands", stale, f.cookie, f.csrf), 409)
	if rejected["code"] != "film_step_rejected" {
		t.Fatal(rejected)
	}
	get := asRow(t, request(f.api, "GET", prefix+"/film/commands/"+stale.CommandID+"?branchId="+f.project.BranchID, nil, f.cookie, ""), 200)
	if get["state"] != "rejected" || get["retryable"] != false {
		t.Fatal(get)
	}
}
