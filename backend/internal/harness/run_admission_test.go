package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func protectedImageFixture(t *testing.T) (*Service, *data.Store, data.Principal, Scope, ProtectedImageRunRequest) {
	t.Helper()
	a, s, p, project, create := productionFixture(t)
	target := create("immutable picture source")
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: project.ID, BranchID: project.BranchID}
	source := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	mask := image.NewNRGBA(source.Bounds())
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: 17, G: 80, B: 230, A: 255})
			mask.SetNRGBA(x, y, color.NRGBA{A: 255})
		}
	}
	mask.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	encode := func(v image.Image) []byte {
		var b bytes.Buffer
		if e := png.Encode(&b, v); e != nil {
			t.Fatal(e)
		}
		return b.Bytes()
	}
	sourceID, maskID, takeID := domain.ID(), domain.ID(), domain.ID()
	files := map[string][]byte{sourceID: encode(source), maskID: encode(mask)}
	for id, b := range files {
		meta := domain.Row{}
		if id == maskID {
			meta = domain.Row{"purpose": "mask", "sourceAssetId": sourceID}
		}
		_, e := s.Pool.Exec(context.Background(), `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height,metadata) VALUES($1,$2,$3,'synthetic.png','image/png',$4,$5,$6,3,2,$7)`, id, p.WorkspaceID, project.ID, len(b), imageHash(b), "synthetic/"+id, marshal(meta))
		if e != nil {
			t.Fatal(e)
		}
	}
	if _, e := s.Pool.Exec(context.Background(), `INSERT INTO takes(id,workspace_id,project_id,branch_id,entity_id,asset_id,label) VALUES($1,$2,$3,$4,$5,$6,'synthetic source')`, takeID, p.WorkspaceID, project.ID, project.BranchID, target, sourceID); e != nil {
		t.Fatal(e)
	}
	svc := NewService(s.Pool, nil, &gateway.Gateway{Image: gateway.Channel{Endpoint: "http://127.0.0.1:1/generations", Model: "synthetic-model", APIKey: "synthetic-only", AllowHTTP: true}})
	svc.Repo = a.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetStoryOutlineReauthenticate(func(*http.Request, bool) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(func(c context.Context, w, u, proj string) error {
		return s.CheckProject(c, data.Principal{WorkspaceID: w, UserID: u}, proj)
	})
	svc.SetAssetLoader(func(c context.Context, sc Scope, id string) ([]byte, error) {
		if sc.ProjectID != project.ID {
			return nil, errors.New("wrong scope")
		}
		v, ok := files[id]
		if !ok {
			return nil, errors.New("object temporarily unavailable")
		}
		return v, nil
	})
	in := ProtectedImageRunRequest{AdmissionVersion: 1, ID: domain.ID(), SessionID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Goal: "只修这个细节。保留背景 <原文> 😀", Modality: "image", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 500, MaxDurationSeconds: 900}, Size: "3x2", ImageEdit: ImageEditRequest{SourceAssetID: sourceID, SourceTakeID: takeID, MaskAssetID: maskID}}
	return svc, s, p, scope, in
}
func protectedWire(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("ORAFO_PROTECTED_WIRE_DIR")
	if dir == "" {
		return
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, name+".json"), append(marshalPretty(v), '\n'), 0644); e != nil {
		t.Fatal(e)
	}
}
func marshalPretty(v any) []byte { b, _ := json.MarshalIndent(v, "", "  "); return b }
func TestProtectedImageAdmissionHTTPResponseLossAndOriginalProof(t *testing.T) {
	svc, s, _, scope, in := protectedImageFixture(t)
	handler := svc.Handler()
	var posts atomic.Int32
	result := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == "/runs" && posts.Add(1) == 1 {
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, r)
			if rr.Code != 202 {
				t.Errorf("commit %d %s", rr.Code, rr.Body.String())
			}
			result <- rr.Body.Bytes()
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			conn.Close()
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	_, e := server.Client().Post(server.URL+"/runs", "application/json", bytes.NewReader(marshal(in)))
	if e == nil {
		t.Fatal("response must be lost")
	}
	raw := <-result
	var original ProtectedImageRunResponse
	if e = json.Unmarshal(raw, &original); e != nil {
		t.Fatal(e)
	}
	if original.Admission.State != "accepted" {
		t.Fatal(string(raw))
	}
	route := "/projects/" + scope.ProjectID + "/branches/" + scope.BranchID + "/run-admissions/" + in.ID
	get := func() RunAdmission {
		t.Helper()
		r, e := server.Client().Get(server.URL + route)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		var a RunAdmission
		if r.StatusCode != 200 || json.Unmarshal(b, &a) != nil {
			t.Fatalf("get %d %s", r.StatusCode, b)
		}
		if r.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatal("cache")
		}
		return a
	}
	found := get()
	if found.RequestHash != original.Admission.RequestHash || found.CanonicalRequest != original.Admission.CanonicalRequest || imageHash([]byte(found.CanonicalRequest)) != found.RequestHash {
		t.Fatal("original proof lost")
	}
	if _, e = s.Pool.Exec(context.Background(), `UPDATE takes SET revision=revision+1 WHERE id=$1`, in.ImageEdit.SourceTakeID); e != nil {
		t.Fatal(e)
	}
	if again := get(); again.ImageEditInputDigest != found.ImageEditInputDigest {
		t.Fatal("historical admission changed with current source")
	}
	retried, e := svc.createProtectedImageRun(context.Background(), scope, in)
	if e != nil || retried.Run.ID != in.ID {
		t.Fatal("same request did not recover before source revalidation", e)
	}
	var runs, outbox, attempts int
	if e = s.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_outbox),(SELECT count(*) FROM runtime_attempts)`).Scan(&runs, &outbox, &attempts); e != nil || runs != 1 || outbox != 1 || attempts != 0 || posts.Load() != 1 {
		t.Fatal(runs, outbox, attempts, posts.Load(), e)
	}
	protectedWire(t, "run-request", in)
	protectedWire(t, "run-post202", original)
	protectedWire(t, "run-get-accepted", found)
	absent, e := svc.Repo.RunAdmission(context.Background(), scope, domain.ID())
	if e != nil || absent.State != "not_found" {
		t.Fatal(absent, e)
	}
	protectedWire(t, "run-get-not-found", absent)
	if _, e = s.Pool.Exec(context.Background(), `DELETE FROM runtime_run_admissions WHERE run_id=$1`, in.ID); e != nil {
		t.Fatal(e)
	}
	legacy := get()
	if legacy.State != "legacy_unverifiable" || legacy.Request != nil {
		t.Fatal(legacy)
	}
	protectedWire(t, "run-get-legacy", legacy)
}
func TestProtectedImageAdmissionRejectedTransientAndConcurrent(t *testing.T) {
	svc, s, _, scope, in := protectedImageFixture(t)
	ctx := context.Background()
	bad := in
	bad.ID = domain.ID()
	bad.Size = "9x9"
	_, e := svc.createProtectedImageRun(ctx, scope, bad)
	var rejected *runAdmissionError
	if !errors.As(e, &rejected) {
		t.Fatal(e)
	}
	got, e := svc.Repo.RunAdmission(ctx, scope, bad.ID)
	if e != nil || got.State != "rejected" || got.Request.Size != "9x9" {
		t.Fatal(got, e)
	}
	protectedWire(t, "run-get-rejected", got)
	oldLoader := svc.loadAsset
	svc.loadAsset = func(context.Context, Scope, string) ([]byte, error) { return nil, errors.New("transient object store") }
	transient := in
	transient.ID = domain.ID()
	if _, e = svc.createProtectedImageRun(ctx, scope, transient); e == nil {
		t.Fatal("accepted missing object")
	}
	empty, e := svc.Repo.RunAdmission(ctx, scope, transient.ID)
	if e != nil || empty.State != "not_found" {
		t.Fatal("temporary failure persisted", e)
	}
	svc.loadAsset = oldLoader
	var wg sync.WaitGroup
	failures := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := svc.createProtectedImageRun(ctx, scope, in)
			if e == nil && v.Run.ID != in.ID {
				e = errors.New("wrong identity")
			}
			failures <- e
		}()
	}
	wg.Wait()
	close(failures)
	for e := range failures {
		if e != nil {
			t.Fatal(e)
		}
	}
	changed := in
	changed.Goal += " altered"
	if _, e = svc.createProtectedImageRun(ctx, scope, changed); e == nil {
		t.Fatal("different request sameID")
	}
	var runs, starts int
	if e = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_outbox)`).Scan(&runs, &starts); e != nil || runs != 1 || starts != 1 {
		t.Fatal(runs, starts, e)
	}
	run, e := svc.Repo.Get(ctx, in.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = svc.Repo.AcceptInput(ctx, Input{RunID: in.ID, MessageID: domain.ID(), Kind: "steer", Text: "changed", ExpectedPlanRevision: run.PlanRevision}); e == nil {
		t.Fatal("original goal mutated")
	}
	legacy := Run{ID: bad.ID, SessionID: in.SessionID, Scope: scope, Goal: "legacy", Budget: in.Budget}
	if e = svc.Repo.Create(ctx, legacy); e == nil {
		t.Fatal("legacy reused durable rejection")
	}
	if _, e = s.Pool.Exec(ctx, `ALTER TABLE runtime_run_admissions RENAME TO temporarily_unavailable`); e != nil {
		t.Fatal(e)
	}
	rr := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rr, httptest.NewRequest("GET", "/projects/"+scope.ProjectID+"/branches/"+scope.BranchID+"/run-admissions/"+in.ID, nil))
	if rr.Code != 503 {
		t.Fatal("SQL failure became absence", rr.Code, rr.Body.String())
	}
	if _, e = s.Pool.Exec(ctx, `ALTER TABLE temporarily_unavailable RENAME TO runtime_run_admissions`); e != nil {
		t.Fatal(e)
	}
}
func TestProtectedImageAdmissionStrictDecoder(t *testing.T) {
	good := `{"admissionVersion":1,"id":"00000000-0000-4000-8000-000000000001","sessionId":"00000000-0000-4000-8000-000000000002","projectId":"00000000-0000-4000-8000-000000000003","branchId":"00000000-0000-4000-8000-000000000004","targetObjectId":"00000000-0000-4000-8000-000000000005","goal":"edit","modality":"image","mode":"delegate","budget":{"maxSteps":1,"maxImages":1,"maxAudio":0,"maxVideos":0,"maxOutputTokens":500,"maxDurationSeconds":900},"size":"3x2","imageEdit":{"sourceAssetId":"00000000-0000-4000-8000-000000000006","sourceTakeId":"00000000-0000-4000-8000-000000000007","maskAssetId":"00000000-0000-4000-8000-000000000008"}}`
	var v ProtectedImageRunRequest
	if e := json.Unmarshal([]byte(good), &v); e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{strings.Replace(good, `"goal":"edit"`, `"goal":"edit","goal":"again"`, 1), strings.Replace(good, `"maxAudio":0,`, "", 1), strings.Replace(good, `"goal":"edit"`, `"goal":null`, 1), strings.Replace(good, `"modality":"image"`, `"skillRef":"x","modality":"image"`, 1), strings.Replace(good, `"maxSteps":1`, `"maxSteps":1,"maxSteps":1`, 1)} {
		if e := json.Unmarshal([]byte(raw), &v); e == nil {
			t.Fatal("loose decode", raw)
		}
	}
}

func TestProtectedImageAdmissionCapabilityAndWorkerSourceFence(t *testing.T) {
	svc, s, _, scope, in := protectedImageFixture(t)
	ctx := context.Background()
	svc.Gateway.Image.Endpoint = "http://127.0.0.1:1/generate-only"
	if _, e := svc.createProtectedImageRun(ctx, scope, in); e == nil {
		t.Fatal("generate-only was treated as image.edit")
	}
	absent, e := svc.Repo.RunAdmission(ctx, scope, in.ID)
	if e != nil || absent.State != "not_found" {
		t.Fatal("unavailable capability permanently rejected", e)
	}
	svc.Gateway.Image.Endpoint = ""
	svc.Gateway.ImageEditEndpoint = "http://127.0.0.1:1/edits"
	out, e := svc.createProtectedImageRun(ctx, scope, in)
	if e != nil {
		t.Fatal("edit-only unavailable", e)
	}
	run, e := svc.Repo.Transition(ctx, out.Run.ID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	a := &Activities{Repo: svc.Repo, LoadAsset: svc.loadAsset}
	edit, e := a.prepareImageEdit(ctx, run)
	if e != nil {
		t.Fatal(e)
	}
	attempt := Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Request: gateway.Request{OperationID: run.ID + "-step-0001", Modality: "image", Count: 1, Size: run.Size, MaxOutputTokens: run.Budget.MaxOutputTokens, ImageEdit: edit}}
	if _, e = s.Pool.Exec(ctx, `UPDATE takes SET revision=revision+1 WHERE id=$1`, in.ImageEdit.SourceTakeID); e != nil {
		t.Fatal(e)
	}
	if _, e = svc.Repo.PrepareAttempt(ctx, run, attempt); e == nil {
		t.Fatal("worker admitted changed source")
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&count); e != nil || count != 0 {
		t.Fatal(count, e)
	}
	original, e := svc.Repo.RunAdmission(ctx, scope, in.ID)
	if e != nil || original.RequestHash != out.Admission.RequestHash {
		t.Fatal("worker changed historical admission", e)
	}
}

func TestProtectedImageAdmissionGlobalIdentityScopeAndCorruption(t *testing.T) {
	svc, s, _, scope, in := protectedImageFixture(t)
	ctx := context.Background()
	in.Size = "bad-size"
	_, e := svc.createProtectedImageRun(ctx, scope, in)
	var refusal *runAdmissionError
	if !errors.As(e, &refusal) {
		t.Fatal(e)
	}
	assertConflict := func(e error) {
		t.Helper()
		var re *RuntimeError
		if !errors.As(e, &re) || re.Code != "IDEMPOTENCY_CONFLICT" {
			t.Fatal("global ID was not retained", e)
		}
	}
	film := CreateFilmRunRequest{SchemaVersion: 1, RunID: in.ID, SessionID: in.SessionID, BranchID: in.BranchID, Source: domain.FilmSourceSelectionV1{SchemaVersion: 1, ScriptDocumentID: domain.ID(), ScriptRevision: 1, OriginOutlineCommandID: domain.ID(), Shot: &domain.FilmEntityRefV1{EntityID: in.TargetObjectID, Revision: 1}}, Generation: FilmGenerationV1{Kind: "shot-image", Prompt: "closed image", Size: "1024x1024"}, Budget: in.Budget}
	_, e = svc.createFilmRun(ctx, scope, film)
	assertConflict(e)
	svc.Repo.ConfigureStoryOutlineStore()
	brief, e := svc.Repo.StoryOutlineContext(ctx, scope)
	if e != nil {
		t.Fatal(e)
	}
	story := CreateStoryOutlineRunRequest{SchemaVersion: 1, RunID: in.ID, SessionID: in.SessionID, BranchID: in.BranchID, Idea: "preserve original identity", BriefID: brief.Brief.BriefID, BriefRevision: brief.Brief.Revision, BriefDigest: brief.BriefDigest, Budget: domain.StoryOutlineBudget{MaxSteps: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 120}}
	_, e = svc.Repo.CreateStoryOutlineRun(ctx, scope, story)
	assertConflict(e)
	svc.Repo.LoadTextRevisionSources = func(context.Context, pgx.Tx, domain.TextRevisionScope) ([]domain.TextRevisionSource, []domain.TextRevisionSpeechSource, []domain.TextRevisionSpeechOwner, error) {
		t.Error("collision reached mutable source load")
		return nil, nil, nil, errors.New("must not load")
	}
	text := CreateTextRevisionRunRequest{RunID: in.ID, SessionID: in.SessionID, BranchID: in.BranchID, Goal: "same occupied ID", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 500, MaxDurationSeconds: 120}, Selection: TextRevisionSelectionRequest{Targets: []TextRevisionTargetSelection{{Target: domain.TextRevisionTarget{Kind: "entity-content", ResourceID: in.TargetObjectID}, ExpectedRevision: 1, BeforeSHA256: strings.Repeat("a", 64)}}, SpeechSegments: []domain.SpeechRevisionMark{}}}
	_, e = svc.Repo.CreateTextRevisionRun(ctx, scope, text)
	assertConflict(e)
	_, e = svc.Repo.FilmRunAdmission(ctx, scope, in.ID)
	assertConflict(e)
	_, e = svc.Repo.StoryOutlineRunAdmission(ctx, scope, in.ID)
	assertConflict(e)
	newer := in
	newer.ID = domain.ID()
	newer.Size = "3x2"
	accepted, e := svc.createProtectedImageRun(ctx, scope, newer)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE runtime_run_admissions SET request_hash=$2 WHERE run_id=$1`, newer.ID, strings.Repeat("a", 64)); e != nil {
		t.Fatal(e)
	}
	rr := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rr, httptest.NewRequest("GET", "/projects/"+scope.ProjectID+"/branches/"+scope.BranchID+"/run-admissions/"+newer.ID, nil))
	if rr.Code != 503 {
		t.Fatal("bad hash accepted", rr.Code)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE runtime_run_admissions SET request_hash=$2 WHERE run_id=$1`, newer.ID, accepted.Admission.RequestHash); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, scope.ActorID); e != nil {
		t.Fatal(e)
	}
	rr = httptest.NewRecorder()
	svc.Handler().ServeHTTP(rr, httptest.NewRequest("GET", "/projects/"+scope.ProjectID+"/branches/"+scope.BranchID+"/run-admissions/"+newer.ID, nil))
	if rr.Code != 200 {
		t.Fatal("viewer cannot recover", rr.Code, rr.Body.String())
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, scope.ActorID); e != nil {
		t.Fatal(e)
	}
	rr = httptest.NewRecorder()
	svc.Handler().ServeHTTP(rr, httptest.NewRequest("GET", "/projects/"+scope.ProjectID+"/branches/"+scope.BranchID+"/run-admissions/"+newer.ID, nil))
	if rr.Code == 200 {
		t.Fatal("revoked member read")
	}
}
