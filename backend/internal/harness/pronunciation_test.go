package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestPronunciationSourceChangeBeforeDispatchMakesNoProviderRequest(t *testing.T) {
	f := newSpeechFixture(t)
	ctx := context.Background()
	dictionary := domain.ID()
	entry := domain.PronunciationEntryVersion{TermID: domain.ID(), Match: "第一句", Replacement: "欧拉佛", Adapter: domain.PronunciationPlainText}
	f.command(t, "pronunciation.entry.save", domain.Row{"dictionaryId": dictionary, "entry": entry}, map[string]int64{dictionary: 0})
	row, e := f.s.SpeechDocument(ctx, f.p, f.project.ID, f.project.BranchID, f.entity)
	if e != nil {
		t.Fatal(e)
	}
	var doc domain.SpeechDocument
	json.Unmarshal(marshal(row["document"]), &doc)
	_, rules, e := data.PronunciationRules(ctx, f.s.Pool, f.p.WorkspaceID, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	preview, e := domain.PreviewSpeechReading(doc.Segments[0], doc.Voices[0], rules, 600)
	if e != nil {
		t.Fatal(e)
	}
	f.command(t, "pronunciation.confirm", domain.Row{"dictionaryId": dictionary, "selections": []domain.Row{{"documentId": f.id, "segmentId": doc.Segments[0].ID, "previewDigest": preview.PreviewDigest}}}, map[string]int64{dictionary: 1, f.id: int64(domain.Number(row, "revision"))})
	row, _ = f.s.SpeechDocument(ctx, f.p, f.project.ID, f.project.BranchID, f.entity)
	json.Unmarshal(marshal(row["document"]), &doc)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(500) }))
	defer server.Close()
	g := &gateway.Gateway{Speech: gateway.Channel{Endpoint: server.URL, Model: "qwen3-tts-flash", APIKey: "mock-only", AllowHTTP: true}, SpeechProtocol: "dashscope", Client: server.Client()}
	f.a.Gateway = g
	in := f.request(0)
	in.SpeechSegment.ReadingID = doc.Segments[0].Reading.ID
	if rec := speechPOST(f.service(g), in); rec.Code != 202 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	entry.Replacement = "改过的读法"
	f.command(t, "pronunciation.entry.save", domain.Row{"dictionaryId": dictionary, "entry": entry}, map[string]int64{dictionary: 1})
	if e = f.a.Repo.TransitionForTest(ctx, in.ID); e != nil {
		t.Fatal(e)
	}
	out, e := f.a.ExecuteStep(ctx, StepInput{in.ID, 1})
	if e != nil || out.Outcome != "requires_input" || calls.Load() != 0 {
		t.Fatalf("stale queued reading dispatched: %+v %v calls=%d", out, e, calls.Load())
	}
	var attempts int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, in.ID).Scan(&attempts); e != nil {
		t.Fatal(e)
	}
	if attempts != 0 {
		t.Fatal("stale input consumed provider attempt")
	}
}

func TestPronunciationRuntimeExactSentTextRecoveryAndReadonlyReceipts(t *testing.T) {
	f := newSpeechFixture(t)
	ctx := context.Background()
	dictionary := domain.ID()
	entry := domain.PronunciationEntryVersion{TermID: domain.ID(), Match: "第一句", Replacement: "欧拉佛", Adapter: domain.PronunciationPlainText}
	f.command(t, "pronunciation.entry.save", domain.Row{"dictionaryId": dictionary, "entry": entry}, map[string]int64{dictionary: 0})
	read := func() (domain.Row, domain.SpeechDocument) {
		t.Helper()
		row, e := f.s.SpeechDocument(ctx, f.p, f.project.ID, f.project.BranchID, f.entity)
		if e != nil {
			t.Fatal(e)
		}
		var d domain.SpeechDocument
		if e = json.Unmarshal(marshal(row["document"]), &d); e != nil {
			t.Fatal(e)
		}
		return row, d
	}
	row, doc := read()
	_, rules, e := data.PronunciationRules(ctx, f.s.Pool, f.p.WorkspaceID, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	preview, e := domain.PreviewSpeechReading(doc.Segments[0], doc.Voices[0], rules, 600)
	if e != nil {
		t.Fatal(e)
	}
	var posts atomic.Int32
	var ready atomic.Bool
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			var body struct{ Input struct{ Text, Voice string } }
			if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
				t.Error(e)
			}
			if body.Input.Text != "欧拉佛保持原声。" || body.Input.Voice != "Cherry" {
				t.Errorf("actual frozen provider payload wrong: %+v", body)
			}
			json.NewEncoder(w).Encode(domain.Row{"request_id": "pronunciation-fixed-ticket", "output": domain.Row{"audio": domain.Row{"url": server.URL + "/speech.wav"}}})
			return
		}
		if !ready.Load() {
			w.WriteHeader(503)
			return
		}
		w.Write(mediaTestWAV())
	}))
	defer server.Close()
	g := &gateway.Gateway{Speech: gateway.Channel{Endpoint: server.URL, Model: "qwen3-tts-flash", APIKey: "mock-only", AllowHTTP: true}, SpeechProtocol: "dashscope", Client: server.Client(), DownloadClient: server.Client()}
	f.a.Gateway = g
	svc := f.service(g)
	in := f.request(0)
	if rec := speechPOST(svc, in); rec.Code != 400 || !strings.Contains(rec.Body.String(), "PRONUNCIATION_CONFIRMATION_REQUIRED") {
		t.Fatalf("unconfirmed dispatched %d %s", rec.Code, rec.Body.String())
	}
	confirmed := f.command(t, "pronunciation.confirm", domain.Row{"dictionaryId": dictionary, "selections": []domain.Row{{"documentId": f.id, "segmentId": doc.Segments[0].ID, "previewDigest": preview.PreviewDigest}}}, map[string]int64{dictionary: 1, f.id: int64(domain.Number(row, "revision"))})
	_, doc = read()
	in.SpeechSegment.ReadingID = doc.Segments[0].Reading.ID
	rec := speechPOST(svc, in)
	if rec.Code != 202 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var saved Run
	json.Unmarshal(rec.Body.Bytes(), &saved)
	if saved.Speech.Text != preview.SentText || saved.SpeechSegment.Text != f.segments[0].Text || saved.SpeechSegment.Reading.Preview.Matches[0].Rule.Version != 1 {
		t.Fatal("original/reading provenance conflated")
	}
	if e = f.a.Repo.TransitionForTest(ctx, in.ID); e != nil {
		t.Fatal(e)
	}
	first, e := f.a.ExecuteStep(ctx, StepInput{in.ID, 1})
	if e != nil || !strings.Contains(first.Reason, "PROVIDER_RETRIEVAL_PENDING") {
		t.Fatal(first, e)
	}
	entry.Replacement = "新读法"
	f.command(t, "pronunciation.entry.save", domain.Row{"dictionaryId": dictionary, "entry": entry}, map[string]int64{dictionary: 1})
	if _, e = f.s.Pool.Exec(ctx, `UPDATE projects SET paused_at=now(),paused_by=$2,pause_reason='isolated lifecycle fixture' WHERE id=$1`, f.project.ID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	ready.Store(true)
	fresh := *f.a
	fresh.Repo = NewRepository(f.s.Pool)
	done, e := fresh.ExecuteStep(ctx, StepInput{in.ID, 1})
	if e != nil || done.Outcome != "completed" || posts.Load() != 1 || len(done.Result.ArtifactRefs) != 1 {
		t.Fatal(done, e, posts.Load())
	}
	var raw []byte
	var selected bool
	if e = f.s.Pool.QueryRow(ctx, `SELECT provenance,selected FROM takes WHERE id=$1`, strings.TrimPrefix(done.Result.ArtifactRefs[0], "take:")).Scan(&raw, &selected); e != nil {
		t.Fatal(e)
	}
	var prov domain.Row
	json.Unmarshal(raw, &prov)
	if selected || prov["stale"] != true || prov["speechSentText"] != "欧拉佛保持原声。" || prov["speechText"] != f.segments[0].Text {
		t.Fatalf("late result corrupted current work: %s", raw)
	}
	if rec = speechPOST(svc, f.request(1)); rec.Code != 400 || !strings.Contains(rec.Body.String(), "PROJECT_PRODUCTION_PAUSED") {
		t.Fatalf("paused new run admitted %d %s", rec.Code, rec.Body.String())
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		svc.Handler().ServeHTTP(r, httptest.NewRequest("GET", path, nil))
		return r
	}
	params := "?projectId=" + f.project.ID + "&branchId=" + f.project.BranchID
	if r := get("/pronunciation" + params); r.Code != 200 || !strings.Contains(r.Body.String(), "新读法") {
		t.Fatal("viewer cannot read current dictionary", r.Code, r.Body.String())
	}
	if r := get("/pronunciation/commands/" + confirmed.CommandID + params); r.Code != 200 || !strings.Contains(r.Body.String(), confirmed.CommandID) {
		t.Fatal("viewer cannot GET old receipt", r.Code, r.Body.String())
	}
	if r := get("/pronunciation/commands/" + domain.ID() + params); r.Code != 404 {
		t.Fatal("missing receipt not 404")
	}
	if r := get("/pronunciation/commands/" + confirmed.CommandID + "?projectId=" + f.project.ID + "&branchId=" + domain.ID()); r.Code != 404 {
		t.Fatal("receipt leaked across branch")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if r := get("/pronunciation/commands/" + confirmed.CommandID + params); r.Code == 200 {
		t.Fatal("disabled member read receipt")
	}
	if posts.Load() != 1 {
		t.Fatal("read-only reconciliation sent provider POST")
	}
}
