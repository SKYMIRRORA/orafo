package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type speechFixture struct {
	a          *Activities
	s          *data.Store
	p          data.Principal
	project    domain.Project
	entity, id string
	voice      domain.VoiceVersion
	segments   []domain.SpeechSegment
}

func newSpeechFixture(t *testing.T) speechFixture {
	t.Helper()
	a, s, p, pr, _ := productionFixture(t)
	f := speechFixture{a: a, s: s, p: p, project: pr, entity: domain.ID(), id: domain.ID()}
	f.command(t, "entity.create", domain.Row{"id": f.entity, "type": "audio", "title": "逐句 Runtime fixture"}, nil)
	f.command(t, "speech.initialize", domain.Row{"id": f.id, "entityId": f.entity}, map[string]int64{f.entity: 1})
	f.voice = domain.VoiceVersion{ID: domain.ID(), RoleID: domain.ID(), Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	f.command(t, "speech.voice.create", domain.Row{"id": f.id, "voice": f.voice}, map[string]int64{f.id: 1})
	f.voice.Version = 1
	f.segments = []domain.SpeechSegment{{ID: domain.ID(), Text: "第一句保持原声。", VoiceVersionID: f.voice.ID, ContentRevision: 1}, {ID: domain.ID(), Text: "第二句仅此修改。", VoiceVersionID: f.voice.ID, ContentRevision: 1}}
	f.save(t, 2)
	return f
}
func (f speechFixture) command(t *testing.T, kind string, body domain.Row, revs map[string]int64) domain.Result {
	t.Helper()
	r, e := f.s.Execute(context.Background(), f.p, domain.Command{CommandID: domain.ID(), CorrelationID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Payload: marshal(body), Scope: domain.Scope{EntityIDs: []string{f.entity}}, ExpectedRevisions: revs})
	if e != nil {
		t.Fatalf("%s: %v", kind, e)
	}
	return r
}
func (f speechFixture) save(t *testing.T, revision int64) {
	lines := []domain.Row{}
	for _, s := range f.segments {
		lines = append(lines, domain.Row{"id": s.ID, "text": s.Text, "voiceVersionId": s.VoiceVersionID, "pauseAfterMs": s.PauseAfterMS})
	}
	f.command(t, "speech.save", domain.Row{"id": f.id, "segments": lines}, map[string]int64{f.id: revision})
}
func (f speechFixture) service(g *gateway.Gateway) *Service {
	s := NewService(f.s.Pool, nil, g)
	s.SetAuthorize(func(r *http.Request) (string, string, error) {
		var role string
		e := f.s.Pool.QueryRow(r.Context(), `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, f.p.WorkspaceID, f.p.UserID).Scan(&role)
		if e != nil || r.Method != "GET" && role != "owner" && role != "editor" {
			return "", "", &RuntimeError{"AUTH_REVOKED", "read only"}
		}
		return f.p.WorkspaceID, f.p.UserID, nil
	})
	s.SetProjectAccess(func(ctx context.Context, ws, actor, project string) error {
		return f.s.CheckProject(ctx, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	})
	return s
}
func (f speechFixture) request(line int) CreateRunRequest {
	return CreateRunRequest{ID: domain.ID(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.entity, Mode: "delegate", Modality: "speech", Budget: Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 1, MaxDurationSeconds: 300}, SpeechSegment: &SpeechSegmentSelection{DocumentID: f.id, SegmentID: f.segments[line].ID, ExpectedContentRevision: f.segments[line].ContentRevision, VoiceVersionID: f.voice.ID}}
}
func speechPOST(s *Service, in any) *httptest.ResponseRecorder {
	r := httptest.NewRecorder()
	s.Handler().ServeHTTP(r, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(in))))
	return r
}

func TestSpeechRuntimeFrozenSentenceRecoveryAndLateCandidate(t *testing.T) {
	f := newSpeechFixture(t)
	ctx := context.Background()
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
			if body.Input.Text != f.segments[0].Text || body.Input.Voice != "Cherry" {
				t.Error("frozen text changed")
			}
			json.NewEncoder(w).Encode(domain.Row{"request_id": "fixed-line-receipt", "output": domain.Row{"audio": domain.Row{"url": server.URL + "/line.wav"}}})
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
	rec := speechPOST(svc, in)
	if rec.Code != 202 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "configurationId") {
		t.Fatal("configuration fingerprint leaked")
	}
	var saved Run
	json.Unmarshal(rec.Body.Bytes(), &saved)
	if saved.SpeechSegment == nil || saved.Speech.Text != f.segments[0].Text {
		t.Fatal("not frozen")
	}
	if e := f.a.Repo.TransitionForTest(ctx, in.ID); e != nil {
		t.Fatal(e)
	}
	first, e := f.a.ExecuteStep(ctx, StepInput{in.ID, 1})
	if e != nil || !strings.Contains(first.Reason, "PROVIDER_RETRIEVAL_PENDING") {
		t.Fatal(first, e)
	}
	f.segments[0].Text = "请求后修订，不应覆盖"
	f.save(t, 3)
	ready.Store(true)
	fresh := *f.a
	fresh.Repo = NewRepository(f.s.Pool)
	done, e := fresh.ExecuteStep(ctx, StepInput{in.ID, 1})
	if e != nil || done.Outcome != "completed" || posts.Load() != 1 || len(done.Result.ArtifactRefs) != 1 {
		t.Fatal(done, e, posts.Load())
	}
	var provenance []byte
	var selected bool
	if e = f.s.Pool.QueryRow(ctx, `SELECT provenance,selected FROM takes WHERE id=$1`, strings.TrimPrefix(done.Result.ArtifactRefs[0], "take:")).Scan(&provenance, &selected); e != nil {
		t.Fatal(e)
	}
	var p domain.Row
	json.Unmarshal(provenance, &p)
	if p["kind"] != "speech_segment" || p["stale"] != true || p["speechText"] == f.segments[0].Text || selected {
		t.Fatalf("late candidate mishandled %s", provenance)
	}
	old := f.request(0)
	if rec = speechPOST(svc, old); rec.Code != 409 {
		t.Fatal("old source admitted", rec.Code, rec.Body.String())
	}
	get := httptest.NewRecorder()
	svc.Handler().ServeHTTP(get, httptest.NewRequest("GET", "/speech-documents?projectId="+f.project.ID+"&branchId="+f.project.BranchID+"&entityId="+f.entity, nil))
	if get.Code != 200 || !strings.Contains(get.Body.String(), "speech_segment") || strings.Contains(get.Body.String(), "configurationId") {
		t.Fatal(get.Code, get.Body.String())
	}
	var page struct {
		Candidates []struct {
			URL string `json:"url"`
		}
	}
	if e = json.Unmarshal(get.Body.Bytes(), &page); e != nil || len(page.Candidates) != 1 || !strings.HasSuffix(page.Candidates[0].URL, "/file") {
		t.Fatal("candidate must use authenticated file route", get.Body.String(), e)
	}
}

// Kept local to tests: production transitions still go through the workflow.
func (r *Repository) TransitionForTest(ctx context.Context, id string) error {
	_, e := r.Transition(ctx, id, Running, "")
	return e
}

func TestSpeechAdmissionRejectsOverrideLocksAndRevokedRole(t *testing.T) {
	f := newSpeechFixture(t)
	g := &gateway.Gateway{Speech: gateway.Channel{Endpoint: "https://example.invalid", Model: "qwen3-tts-flash", APIKey: "mock-only"}, SpeechProtocol: "dashscope"}
	s := f.service(g)
	in := f.request(0)
	in.Speech = &gateway.SpeechInput{Text: "injected", Voice: "Cherry"}
	if r := speechPOST(s, in); r.Code != 400 {
		t.Fatal(r.Code)
	}
	in = f.request(0)
	f.command(t, "speech.lock", domain.Row{"id": f.id, "segmentId": f.segments[0].ID, "locked": true}, map[string]int64{f.id: 3})
	if r := speechPOST(s, in); r.Code != 400 {
		t.Fatal("locked generated", r.Code, r.Body.String())
	}
	if _, e := f.s.Pool.Exec(context.Background(), `UPDATE memberships SET role='reviewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if r := speechPOST(s, f.request(1)); r.Code != 403 {
		t.Fatal("reviewer generated", r.Code)
	}
	r := httptest.NewRecorder()
	s.Handler().ServeHTTP(r, httptest.NewRequest("GET", "/speech-documents?projectId="+f.project.ID+"&branchId="+f.project.BranchID+"&entityId="+f.entity, nil))
	if r.Code != 200 {
		t.Fatal("reviewer cannot inspect", r.Code, r.Body.String())
	}
}

func TestSpeechConcurrentAdmissionKeepsOneActiveRequestPerSentence(t *testing.T) {
	f := newSpeechFixture(t)
	g := &gateway.Gateway{Speech: gateway.Channel{Endpoint: "https://example.invalid", Model: "qwen3-tts-flash", APIKey: "mock-only"}, SpeechProtocol: "dashscope"}
	s := f.service(g)
	var wg sync.WaitGroup
	results := make(chan int, 2)
	start := make(chan struct{})
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); <-start; results <- speechPOST(s, f.request(0)).Code }()
	}
	close(start)
	wg.Wait()
	close(results)
	accepted, conflict := 0, 0
	for status := range results {
		if status == 202 {
			accepted++
		} else if status == 409 {
			conflict++
		} else {
			t.Fatalf("unexpected status %d", status)
		}
	}
	if accepted != 1 || conflict != 1 {
		t.Fatalf("duplicate active requests accepted=%d conflict=%d", accepted, conflict)
	}
	if rec := speechPOST(s, f.request(1)); rec.Code != 202 {
		t.Fatal("independent sibling blocked", rec.Code, rec.Body.String())
	}
}
