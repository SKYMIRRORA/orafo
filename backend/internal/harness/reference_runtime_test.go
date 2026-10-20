package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type refRuntimeFixture struct {
	a                             *Activities
	s                             *data.Store
	p                             data.Principal
	project                       domain.Project
	svc                           *Service
	assetStore                    *assets.Service
	source, target, binding, take string
	raw                           []byte
	calls                         atomic.Int32
	during                        func()
	server                        *httptest.Server
	status                        int
}

func newRefRuntimeFixture(t *testing.T, policy string) *refRuntimeFixture {
	t.Helper()
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	f := &refRuntimeFixture{a: a, s: s, p: p, project: project, target: create("参考图目标")}
	_, f.raw = referenceFixture(t, "image/png")
	f.source = uuid.NewString()
	f.command(t, "entity.create", domain.Row{"id": f.source, "type": "character", "title": "固定人物"}, nil)
	f.assetStore = &assets.Service{Store: s, Root: t.TempDir()}
	_, take, e := f.assetStore.Register(ctx, p, project.ID, f.source, "source.png", "image/png", bytes.NewReader(f.raw))
	if e != nil {
		t.Fatal(e)
	}
	f.take = take.ID
	f.selectTake(t, take.ID)
	var revision int64
	if e = s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.source).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	f.binding = uuid.NewString()
	spec := domain.ReferenceSpec{SourceEntityID: f.source, TargetEntityID: f.target, Name: "已确认人物引用", Role: "identity", VersionPolicy: policy, SourceRevision: revision, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}}
	if policy == "fixed" {
		spec.TakeID = take.ID
	}
	f.command(t, "reference.bind", domain.Row{"id": f.binding, "spec": spec}, map[string]int64{f.source: revision})
	a.Repo.LoadBrief = func(c context.Context, scope Scope) (domain.BriefInputSnapshot, error) {
		return s.ResolveBriefInputs(c, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	}
	a.LoadAsset = func(c context.Context, scope Scope, id string) ([]byte, error) {
		path, e := f.assetStore.Resolve(c, p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(path)
	}
	a.Sink = func(c context.Context, run Run, op string, file gateway.Artifact) (string, error) {
		if e := a.Authorize(c, run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID); e != nil {
			return "", e
		}
		_, take, e := f.assetStore.RegisterOperationInBranchWithProvenance(c, p, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if f.status != 0 {
			w.WriteHeader(f.status)
			return
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		refs, ok := body["subject_reference"].([]any)
		if !ok || len(refs) != 1 {
			t.Error("provider missed real reference")
		} else {
			ref := refs[0].(map[string]any)
			if ref["type"] != "character" || ref["image_file"] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(f.raw) {
				t.Error("provider received wrong immutable original")
			}
		}
		if f.during != nil {
			f.during()
		}
		json.NewEncoder(w).Encode(map[string]any{"id": "reference-mock", "data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(f.raw)}}})
	}))
	t.Cleanup(f.server.Close)
	a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: f.server.URL, Model: "image-01", APIKey: "offline-contract-key", AllowHTTP: true}, ImageProtocol: "minimax", Client: f.server.Client()}
	f.svc = NewService(s.Pool, nil, a.Gateway)
	f.svc.Repo = a.Repo
	f.svc.SetAssetLoader(a.LoadAsset)
	f.svc.SetProjectAccess(a.Authorize)
	f.svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		if e := a.Authorize(r.Context(), p.WorkspaceID, p.UserID, project.ID); e != nil {
			return "", "", e
		}
		return p.WorkspaceID, p.UserID, nil
	})
	return f
}
func (f *refRuntimeFixture) command(t *testing.T, kind string, body domain.Row, revisions map[string]int64) {
	t.Helper()
	_, e := f.s.Execute(context.Background(), f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: kind, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{f.source, f.target}}, ExpectedRevisions: revisions, Payload: marshal(body)})
	if e != nil {
		t.Fatalf("%s: %v", kind, e)
	}
}
func (f *refRuntimeFixture) selectTake(t *testing.T, id string) {
	t.Helper()
	revs := map[string]int64{}
	for _, r := range []struct{ table, id string }{{"takes", id}, {"creative_entities", f.source}} {
		var rev int64
		if e := f.s.Pool.QueryRow(context.Background(), "SELECT revision FROM "+r.table+" WHERE id=$1", r.id).Scan(&rev); e != nil {
			t.Fatal(e)
		}
		revs[r.id] = rev
	}
	f.command(t, "take.select", domain.Row{"id": id}, revs)
}
func (f *refRuntimeFixture) request(t *testing.T) CreateRunRequest {
	t.Helper()
	scope := Scope{WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.p.UserID, ObjectIDs: []string{f.target}}
	brief, e := f.a.Repo.LoadBrief(context.Background(), scope)
	if e != nil {
		t.Fatal(e)
	}
	return CreateRunRequest{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.target, Goal: "清晨人物半身像", Modality: "image", Mode: "delegate", Size: "1024x1024", Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1, MaxDurationSeconds: 600}, ReferenceInputs: []ReferenceInputSelection{{f.binding, 1}}, ExpectedReferenceModel: "image-01", ExpectedBriefDigest: ReferenceBriefDigest(brief)}
}
func (f *refRuntimeFixture) send(in any) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(in))))
	return rec
}
func (f *refRuntimeFixture) start(t *testing.T, in CreateRunRequest) Run {
	t.Helper()
	if rec := f.send(in); rec.Code != 202 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	run, e := f.a.Repo.Transition(context.Background(), in.ID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	return run
}
func (f *refRuntimeFixture) newTake(t *testing.T) string {
	t.Helper()
	_, take, e := f.assetStore.Register(context.Background(), f.p, f.project.ID, f.source, "second.png", "image/png", bytes.NewReader(f.raw))
	if e != nil {
		t.Fatal(e)
	}
	return take.ID
}

func TestReferenceGETPreflightChecksJPEGBytesBeforeSubmission(t *testing.T) {
	f := newRefRuntimeFixture(t, "current")
	ctx := context.Background()
	for _, tc := range []struct {
		name             string
		orientation      *uint16
		malformed, ready bool
	}{
		{name: "no-orientation", ready: true},
		{name: "normal", orientation: func() *uint16 { v := uint16(1); return &v }(), ready: true},
		{name: "rotated", orientation: func() *uint16 { v := uint16(6); return &v }()},
		{name: "broken-tiff", malformed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, raw := referenceFixture(t, "image/jpeg")
			tiff := referenceEXIFTIFF(binary.LittleEndian, tc.orientation)
			if tc.malformed {
				tiff = tiff[:7]
			}
			raw = referenceJPEGWithTIFF(raw, tiff)
			_, take, e := f.assetStore.Register(ctx, f.p, f.project.ID, f.source, tc.name+".jpg", "image/jpeg", bytes.NewReader(raw))
			if e != nil {
				t.Fatal(e)
			}
			f.selectTake(t, take.ID)
			rec := httptest.NewRecorder()
			f.svc.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/reference-inputs?projectId="+f.project.ID+"&branchId="+f.project.BranchID+"&targetObjectId="+f.target+"&modality=image", nil))
			var response struct {
				Ready       bool         `json:"ready"`
				References  []domain.Row `json:"references"`
				Unsupported []domain.Row `json:"unsupported"`
			}
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &response) != nil {
				t.Fatal(rec.Code, rec.Body.String())
			}
			if response.Ready != tc.ready {
				t.Fatal(tc.name, rec.Body.String())
			}
			if tc.ready {
				if len(response.References) != 1 || len(response.Unsupported) != 0 {
					t.Fatal(rec.Body.String())
				}
			} else if len(response.References) != 0 || len(response.Unsupported) != 1 || !strings.Contains(rec.Body.String(), "REFERENCE_ORIENTATION_UNVERIFIED") {
				t.Fatal(rec.Body.String())
			}
			if f.calls.Load() != 0 {
				t.Fatal("preflight must never call provider")
			}
		})
	}
}

// Creative starts at run.Step+1. Step zero is never a production attempt.
// Keep its rejection explicit while the legacy reference fixtures exercise step one.
func TestReferenceZeroStepRejectedBeforeDispatch(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	run := f.start(t, f.request(t))
	step, err := f.a.ExecuteStep(context.Background(), StepInput{RunID: run.ID, Step: 0})
	if err != nil || step.Outcome != "failed" || !strings.Contains(step.Reason, "MEMORY_INPUT_INVALID") {
		t.Fatal("zero step must not enter a provider attempt", step, err)
	}
	var attempts, retrievals int
	if err = f.s.Pool.QueryRow(context.Background(), `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if err = f.s.Pool.QueryRow(context.Background(), `SELECT count(*) FROM runtime_memory_retrievals WHERE run_id=$1`, run.ID).Scan(&retrievals); err != nil {
		t.Fatal(err)
	}
	if attempts != 0 || retrievals != 0 || f.calls.Load() != 0 {
		t.Fatal("invalid zero step was recorded or dispatched", attempts, retrievals, f.calls.Load())
	}
}

func TestReferenceHTTPFrozenSourceAndIdempotentCandidate(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	in := f.request(t)
	run := f.start(t, in)
	if run.ReferenceModel != "image-01" || len(run.ReferenceInputs) != 1 || run.ReferenceInputs[0].TakeID != f.take {
		t.Fatal("input not frozen")
	}
	if rec := f.send(in); rec.Code != 202 || strings.Contains(rec.Body.String(), "referenceConfigurationId") {
		t.Fatal("idempotent run/public privacy", rec.Code)
	}
	second := f.newTake(t)
	f.selectTake(t, second)
	step, e := f.a.ExecuteStep(context.Background(), StepInput{RunID: run.ID, Step: 1})
	if e != nil || step.Outcome != "completed" {
		t.Fatalf("fixed source redirected or blocked %+v %v", step, e)
	}
	if _, e = f.a.ExecuteStep(context.Background(), StepInput{RunID: run.ID, Step: 1}); e != nil {
		t.Fatal(e)
	}
	var count, selected int
	var provenance []byte
	if e = f.s.Pool.QueryRow(context.Background(), `SELECT count(*),count(*) FILTER(WHERE selected) FROM takes WHERE entity_id=$1`, f.target).Scan(&count, &selected); e != nil {
		t.Fatal(e)
	}
	if count != 1 || selected != 0 || f.calls.Load() != 1 {
		t.Fatal("duplicate or auto-adopted", count, selected, f.calls.Load())
	}
	f.s.Pool.QueryRow(context.Background(), `SELECT provenance FROM takes WHERE entity_id=$1`, f.target).Scan(&provenance)
	if !bytes.Contains(provenance, []byte(f.take)) || !bytes.Contains(provenance, []byte(`"stale": false`)) {
		t.Fatal("frozen provenance missing", string(provenance))
	}
	var request []byte
	f.s.Pool.QueryRow(context.Background(), `SELECT request FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&request)
	if bytes.Contains(request, []byte("data:image")) {
		t.Fatal("base64 persisted in attempt")
	}
}
func TestReferenceCurrentChangeAndUnsupportedRolesBlockBeforeDispatch(t *testing.T) {
	f := newRefRuntimeFixture(t, "current")
	in := f.request(t)
	run := f.start(t, in)
	f.selectTake(t, f.newTake(t))
	step, e := f.a.ExecuteStep(context.Background(), StepInput{RunID: run.ID, Step: 1})
	if e != nil || step.Outcome != "requires_input" || f.calls.Load() != 0 {
		t.Fatal("stale current source dispatched", step, e)
	}
	in.ID = uuid.NewString()
	if rec := f.send(in); rec.Code != 409 {
		t.Fatal("stale review admission", rec.Code, rec.Body.String())
	}
	fresh := f.request(t)
	if rec := f.send(fresh); rec.Code != 202 {
		t.Fatal("explicit fresh review rejected", rec.Code, rec.Body.String())
	}
	for _, bad := range []string{"viewer", "reviewer"} {
		f.s.Pool.Exec(context.Background(), `UPDATE memberships SET role=$2 WHERE user_id=$1`, f.p.UserID, bad)
		fresh.ID = uuid.NewString()
		if rec := f.send(fresh); rec.Code != 403 {
			t.Fatal("read-only submitted", bad, rec.Code)
		}
	}
}
func TestReferenceProjectLockSerializesDispatchWithSourceEdit(t *testing.T) {
	f := newRefRuntimeFixture(t, "current")
	in := f.request(t)
	run := f.start(t, in)
	ctx := context.Background()
	tx, e := f.s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `UPDATE projects SET updated_at=now() WHERE id=$1`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		_, e := f.a.Repo.PrepareAttempt(ctx, run, Attempt{OperationID: "locked-ref", RunID: run.ID, Request: gateway.Request{Modality: "image", Count: 1, MaxOutputTokens: 1}})
		done <- e
	}()
	select {
	case e := <-done:
		t.Fatalf("admission ignored project lock: %v", e)
	case <-time.After(100 * time.Millisecond):
	}
	if _, e = tx.Exec(ctx, `UPDATE reference_bindings SET revision=revision+1 WHERE id=$1`, f.binding); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("new reference revision admitted")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("lock did not release")
	}
	var n int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&n)
	if n != 0 {
		t.Fatal("intent reserved before reviewed source fence")
	}
}
func TestReferenceLateOutputRetainedButRevocationPreventsPublishing(t *testing.T) {
	f := newRefRuntimeFixture(t, "current")
	in := f.request(t)
	run := f.start(t, in)
	f.during = func() {
		f.s.Pool.Exec(context.Background(), `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID)
	}
	step, e := f.a.ExecuteStep(context.Background(), StepInput{RunID: run.ID, Step: 1})
	if e != nil || step.Outcome != "blocked" {
		t.Fatal(step, e)
	}
	var n int
	f.s.Pool.QueryRow(context.Background(), `SELECT count(*) FROM takes WHERE entity_id=$1`, f.target).Scan(&n)
	if n != 0 {
		t.Fatal("published after revocation")
	}
	f.s.Pool.Exec(context.Background(), `UPDATE memberships SET role='owner' WHERE user_id=$1`, f.p.UserID)
	f.during = nil
	step, e = f.a.ExecuteStep(context.Background(), StepInput{RunID: run.ID, Step: 1})
	if e != nil || step.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal("spool recovery generated again", step, e, f.calls.Load())
	}
}

func TestReferenceUnknownOutcomeNeverReposts(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	run := f.start(t, f.request(t))
	f.status = 502
	for i := 0; i < 2; i++ {
		step, e := f.a.ExecuteStep(context.Background(), StepInput{RunID: run.ID, Step: 1})
		if e != nil || step.Outcome != "unknown_outcome" {
			t.Fatal(step, e)
		}
	}
	if f.calls.Load() != 1 {
		t.Fatal("unknown paid result retried", f.calls.Load())
	}
}
func TestReferenceVideoHTTPRecipeAndInjectionGuard(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	ctx := context.Background()
	var raw []byte
	if e := f.s.Pool.QueryRow(ctx, `SELECT spec FROM reference_bindings WHERE id=$1`, f.binding).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var spec domain.ReferenceSpec
	json.Unmarshal(raw, &spec)
	spec.Role = "firstFrame"
	var revision int64
	f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.source).Scan(&revision)
	f.command(t, "reference.update", domain.Row{"id": f.binding, "spec": spec}, map[string]int64{f.binding: 1, f.source: revision})
	f.a.Gateway.Video = gateway.Channel{Endpoint: "https://example.invalid/v2", Model: "MiniMax-H3", APIKey: "fixture-no-network"}
	f.a.Gateway.VideoProtocol = "minimax"
	in := f.request(t)
	in.ReferenceInputs[0].ExpectedRevision = 2
	in.Modality = "video"
	in.ExpectedReferenceModel = "MiniMax-H3"
	in.Size = ""
	in.Budget.MaxImages = 0
	in.Budget.MaxVideos = 1
	in.Video = &gateway.VideoInput{DurationSeconds: 4, Resolution: "768P", Ratio: "adaptive"}
	if rec := f.send(in); rec.Code != 202 {
		t.Fatal("video recipe rejected", rec.Code, rec.Body.String())
	}
	saved, e := f.a.Repo.Get(ctx, in.ID)
	if e != nil || saved.Video.Ratio != "adaptive" || saved.ReferenceInputs[0].Role != "firstFrame" {
		t.Fatal("video reference recipe lost", e)
	}
	in.ID = uuid.NewString()
	in.Video.Ratio = "16:9"
	if rec := f.send(in); rec.Code != 400 {
		t.Fatal("fixed ratio silently ignored", rec.Code)
	}
	in.Video.Ratio = "adaptive"
	in.ExpectedReferenceModel = "MiniMax-H3-Max"
	if rec := f.send(in); rec.Code != 409 {
		t.Fatal("model changed silently", rec.Code)
	}
	in.ExpectedReferenceModel = "MiniMax-H3"
	var injection map[string]any
	json.Unmarshal(marshal(in), &injection)
	injection["referenceInputs"] = []any{map[string]any{"bindingId": f.binding, "expectedRevision": 2, "url": "https://arbitrary.invalid/photo.png"}}
	if rec := f.send(injection); rec.Code != 400 || !strings.Contains(rec.Body.String(), "INVALID_JSON") {
		t.Fatal("caller injected reference URL", rec.Code)
	}
	if f.calls.Load() != 0 {
		t.Fatal("preflight called provider")
	}
}
