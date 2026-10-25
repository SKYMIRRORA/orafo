package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/webread"
	"strings"
	"sync"
	"testing"
	"time"
)

type webReadTestClient struct {
	mu               sync.Mutex
	starts, gets     int
	lost, wrongProof bool
	operations       map[string]webread.Operation
}

func webReadTestOperation(req webread.Request) webread.Operation {
	hash, _ := webread.Validate(req)
	imageID := "sha256:" + strings.Repeat("1", 64)
	var pngBytes bytes.Buffer
	_ = png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 1280, 800)))
	now := time.Now().UTC()
	o := webread.Operation{SchemaVersion: 1, OperationID: req.OperationID, RequestHash: hash, ProfileDigest: webread.RendererProfileDigest(imageID), State: "succeeded", Sealed: true, TerminationProven: true, StartedAt: now.Add(-time.Second), FinishedAt: &now}
	metadata := []webread.PageMetadata{}
	for i, u := range req.URLs {
		p := webread.Page{Index: i, URL: u, FinalURL: u, FetchedAt: now, Title: "controlled fixture", HTML: []byte("<h1>controlled</h1>"), DOM: "<html><head></head><body><h1>controlled</h1></body></html>", Text: "controlled", Screenshot: pngBytes.Bytes(), Hops: []webread.Hop{{URL: u, IPs: []string{"1.1.1.1"}, Status: 200}}, Renderer: webread.Receipt{Kind: "docker-offline-chromium-v1", ImageDigest: imageID, ContainerID: strings.Repeat("2", 64), NetworkMode: "none", ReadOnlyRoot: true, CapDropAll: true, User: "1000:1000", TerminationProven: true}}
		p.HTMLSHA256 = webread.Sum(p.HTML)
		p.DOMSHA256 = webread.Sum([]byte(p.DOM))
		p.TextSHA256 = webread.Sum([]byte(p.Text))
		p.ScreenshotSHA256 = webread.Sum(p.Screenshot)
		o.Pages = append(o.Pages, p)
		var meta webread.PageMetadata
		b, _ := json.Marshal(p)
		_ = json.Unmarshal(b, &meta)
		metadata = append(metadata, meta)
	}
	o.Report, _ = json.Marshal(webread.Report{SchemaVersion: 1, Profile: webread.Profile, PolicyVersion: webread.PolicyVersion, RequestHash: hash, URLs: req.URLs, Pages: metadata})
	o.ReportSHA256 = webread.Sum(o.Report)
	return o
}
func (f *webReadTestClient) Start(_ context.Context, r webread.Request) (webread.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
	o := webReadTestOperation(r)
	if f.operations == nil {
		f.operations = map[string]webread.Operation{}
	}
	f.operations[r.OperationID] = o
	if f.lost {
		f.lost = false
		return webread.Operation{}, io.EOF
	}
	return o, nil
}
func (f *webReadTestClient) Get(_ context.Context, id string) (webread.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	return f.operations[id], nil
}
func (f *webReadTestClient) Cancel(_ context.Context, id string) (webread.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.operations[id]
	o.State = "cancelled"
	o.TerminationProven = true
	if f.wrongProof {
		o.ProfileDigest = "wrong"
	}
	return o, nil
}
func webReadDBFixture(t *testing.T) (*WebReadRuntime, WebReadRequestV1, Scope, *webReadTestClient) {
	t.Helper()
	a, _, media, scope := sandboxDBFixture(t)
	req := WebReadRequestV1{ID: uuid.NewString(), SessionID: uuid.NewString(), ProjectID: media.ProjectID, BranchID: media.BranchID, URLs: []string{"https://example.com/"}}
	f := &webReadTestClient{}
	return &WebReadRuntime{Repo: a.Repo, Client: f, ProfileDigest: webread.RendererProfileDigest("sha256:" + strings.Repeat("1", 64))}, req, scope, f
}
func TestWebReadRequestAndFactoryFailClosed(t *testing.T) {
	in := WebReadRequestV1{ID: uuid.NewString(), SessionID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString(), URLs: []string{"https://example.com/"}}
	if e := ValidateWebReadRequestV1(in); e != nil {
		t.Fatal(e)
	}
	in.URLs = []string{"https://example.com/?secret=x"}
	if e := ValidateWebReadRequestV1(in); e == nil {
		t.Fatal("query admitted")
	}
	for _, key := range []string{"URL", "TOKEN", "PROFILE_DIGEST", "CA_FILE", "CERT_FILE", "KEY_FILE"} {
		t.Setenv("ORAFO_WEB_READ_"+key, "")
	}
	if v, e := NewWebReadRuntimeFromEnv(nil); e != nil || v != nil {
		t.Fatal(e)
	}
	t.Setenv("ORAFO_WEB_READ_TOKEN", "partial")
	if _, e := NewWebReadRuntimeFromEnv(nil); e == nil {
		t.Fatal("partial config silently disabled")
	}
}

func TestWebReadPGCapacityRejectsBeforeChildAdmission(t *testing.T) {
	w, in, scope, _ := webReadDBFixture(t)
	ctx := context.Background()
	if _, e := w.Repo.Pool.Exec(ctx, `UPDATE billing_subscriptions SET ends_at=now()-interval '1 minute' WHERE workspace_id=$1`, scope.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	_, _, e := w.Repo.CreateWebReadRun(ctx, scope, in, w.ProfileDigest)
	var typed *RuntimeError
	if !errors.As(e, &typed) || typed.Code != "MEMBERSHIP_CAPACITY" {
		t.Fatalf("capacity denial lost its safe classification: %v", e)
	}
	var runs, starts int
	if e = w.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs WHERE id=$1),(SELECT count(*) FROM sandbox_web_reads WHERE run_id=$1)`, in.ID).Scan(&runs, &starts); e != nil || runs != 0 || starts != 0 {
		t.Fatalf("denied request created a child Run or external dispatch: %d/%d %v", runs, starts, e)
	}
}

func TestWebReadPGBeforeStartSuppressedCancelAndOriginalResume(t *testing.T) {
	for _, finish := range []string{"cancel", "resume"} {
		t.Run(finish, func(t *testing.T) {
			a, scope, plan := collaborationControlFixture(t)
			ctx := context.Background()
			parent := collaborationActivate(t, a, plan)
			childID := ""
			a.CollaborationTools = &CollaborationToolExecutor{Execute: func(_ context.Context, _ Scope, intent CollaborationToolIntent) (json.RawMessage, error) {
				childID = intent.ChildRunID
				return nil, collaborationError("COLLABORATION_TOOL_PENDING", "original claim only")
			}}
			if _, e := a.executeCollaborationTool(ctx, parent, 1, collaborationCall("web-suppress-original", "web_read", `{"index":0}`)); e == nil || childID == "" {
				t.Fatal("missing original durable tool claim", e)
			}
			client := &webReadTestClient{}
			w := &WebReadRuntime{Repo: a.Repo, Client: client, ProfileDigest: webread.RendererProfileDigest("sha256:" + strings.Repeat("1", 64))}
			in := WebReadRequestV1{ID: childID, SessionID: childID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, URLs: []string{"https://example.com/"}}
			run, _, e := w.Repo.CreateWebReadRun(ctx, scope, in, w.ProfileDigest)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = w.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
				t.Fatal(e)
			}
			control := "cancel"
			if finish == "resume" {
				control = "pause"
			}
			// The database trigger changes the real parent barrier after the
			// committed-send event, before Step can call its actual admission gate.
			ddl := fmt.Sprintf(`CREATE FUNCTION web_suppress_gate() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.run_id='%s' AND NEW.event_type='web_read.send_committed' THEN UPDATE production_plans SET control='%s' WHERE id='%s'; END IF; RETURN NEW; END $$; CREATE TRIGGER web_suppress_gate AFTER INSERT ON runtime_events FOR EACH ROW EXECUTE FUNCTION web_suppress_gate()`, run.ID, control, plan.ID)
			if _, e = a.Repo.Pool.Exec(ctx, ddl); e != nil {
				t.Fatal(e)
			}
			result, e := w.Step(ctx, run.ID)
			if e != nil || result.Outcome != "requires_input" || client.starts != 0 || client.gets != 0 {
				t.Fatal("suppressed branch sent or queried an operation", result, client.starts, client.gets, e)
			}
			detail, e := w.Repo.WebReadDetail(ctx, run)
			if e != nil || detail.DispatchCount != 0 || detail.State != "prepared" || !detail.TerminationProven {
				t.Fatal("positive no-Start fact missing", detail, e)
			}
			var events int
			if e = w.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_events WHERE run_id=$1 AND event_type='web_read.send_suppressed' AND payload->>'beforeStart'='true'`, run.ID).Scan(&events); e != nil || events != 1 {
				t.Fatal(events, e)
			}
			if finish == "cancel" {
				if e = w.Stop(ctx, run.ID); e != nil {
					t.Fatal(e)
				}
				detail, e = w.Repo.WebReadDetail(ctx, run)
				if e != nil || detail.State != "cancelled" || !detail.TerminationProven || client.starts != 0 || client.gets != 0 {
					t.Fatal("never-sent cancel did not close", detail, e)
				}
				return
			}
			if _, e = w.Repo.Transition(ctx, run.ID, WaitingInput, "parent paused before Start"); e != nil {
				t.Fatal(e)
			}
			if _, e = w.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "resume", ExpectedPlanRevision: run.PlanRevision}); e != nil {
				t.Fatal(e)
			}
			if _, e = w.Repo.ApplyInputs(ctx, run.ID); e != nil {
				t.Fatal(e)
			}
			if _, e = w.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
				t.Fatal(e)
			}
			if _, e = a.Repo.Pool.Exec(ctx, `DROP TRIGGER web_suppress_gate ON runtime_events`); e != nil {
				t.Fatal(e)
			}
			if _, e = a.Repo.Pool.Exec(ctx, `UPDATE production_plans SET control='' WHERE id=$1`, plan.ID); e != nil {
				t.Fatal(e)
			}
			result, e = w.Step(ctx, run.ID)
			if e != nil || result.Outcome != "completed" || client.starts != 1 {
				t.Fatal("original no-Start intent was not resumable exactly once", result, client.starts, e)
			}
			detail, e = w.Repo.WebReadDetail(ctx, run)
			if e != nil || detail.OperationID != run.WebRead.OperationID || detail.DispatchCount != 1 || detail.State != "succeeded" {
				t.Fatal(detail, e)
			}
		})
	}
}
func TestWebReadPGIdentityResourcesPrivateAndByteIntegrity(t *testing.T) {
	w, in, scope, f := webReadDBFixture(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			run, _, e := w.Repo.CreateWebReadRun(ctx, scope, in, w.ProfileDigest)
			if e != nil || run.ID != in.ID {
				t.Errorf("concurrent original %v", e)
			}
		}()
	}
	wg.Wait()
	changed := in
	changed.URLs = []string{"https://example.org/"}
	if _, _, e := w.Repo.CreateWebReadRun(ctx, scope, changed, w.ProfileDigest); e == nil {
		t.Fatal("changed request accepted")
	}
	run, e := w.Repo.Get(ctx, in.ID)
	if e != nil || run.WebRead == nil {
		t.Fatal("binding lost", e)
	}
	if _, e = w.Repo.Transition(ctx, in.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	out, e := w.Step(ctx, in.ID)
	if e != nil || out.Outcome != "completed" {
		t.Fatal(out, e)
	}
	detail, e := w.Repo.WebReadDetail(ctx, run)
	if e != nil || detail.State != "succeeded" || len(detail.Resources) != 5 || len(detail.Pages) != 1 || detail.Pages[0].Text != "controlled" || detail.Pages[0].DOMSHA256 == "" || f.starts != 1 || detail.DispatchCount != 1 {
		t.Fatal(detail, e)
	}
	for _, resource := range detail.Resources {
		b, mime, e := w.Repo.WebReadArtifact(ctx, run, resource.Slot)
		if e != nil || mime != resource.MediaType || len(b) != resource.Size || webread.Sum(b) != resource.SHA256 {
			t.Fatal(resource, e)
		}
	}
	var takes int
	if e = w.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1`, scope.ProjectID).Scan(&takes); e != nil || takes != 0 {
		t.Fatal("created Take", takes, e)
	}
	s := &Service{Repo: w.Repo}
	s.SetAuthorize(func(*http.Request) (string, string, error) { return scope.WorkspaceID, uuid.NewString(), nil })
	s.SetProjectAccess(func(context.Context, string, string, string) error { return nil })
	r := httptest.NewRequest("GET", "/runs/"+run.ID+"/web-read", nil)
	response := httptest.NewRecorder()
	s.Handler().ServeHTTP(response, r)
	if response.Code != 404 {
		t.Fatalf("foreign author read=%d", response.Code)
	}
	if _, e = w.Repo.Pool.Exec(ctx, `UPDATE sandbox_web_read_artifacts SET data=convert_to('corrupt','UTF8'),size=7 WHERE run_id=$1 AND output_slot='page-0-dom'`, run.ID); e != nil {
		t.Fatal(e)
	}
	if _, _, e = w.Repo.WebReadArtifact(ctx, run, "page-0-dom"); e == nil {
		t.Fatal("corrupted byte resource served")
	}
}
func TestWebReadPGLostReplyOnlyGETAndStopProof(t *testing.T) {
	w, in, scope, f := webReadDBFixture(t)
	ctx := context.Background()
	run, _, e := w.Repo.CreateWebReadRun(ctx, scope, in, w.ProfileDigest)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = w.Repo.Transition(ctx, in.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	f.lost = true
	first, e := w.Step(ctx, run.ID)
	if e != nil || first.Outcome != "requires_input" {
		t.Fatal(first, e)
	}
	second, e := w.Step(ctx, run.ID)
	if e != nil || second.Outcome != "completed" || f.starts != 1 || f.gets != 1 {
		t.Fatal("unknown resent", second, f.starts, f.gets, e)
	}
	w2, in2, scope2, f2 := webReadDBFixture(t)
	run2, _, e := w2.Repo.CreateWebReadRun(ctx, scope2, in2, w2.ProfileDigest)
	if e != nil {
		t.Fatal(e)
	}
	req := webread.Request{OperationID: run2.WebRead.OperationID, URLs: in2.URLs}
	hash, _ := webread.Validate(req)
	f2.operations = map[string]webread.Operation{req.OperationID: webReadTestOperation(req)}
	if _, e = w2.Repo.Pool.Exec(ctx, `UPDATE sandbox_web_reads SET dispatch_count=1,exec_hash=$2,state='unknown' WHERE run_id=$1`, run2.ID, hash); e != nil {
		t.Fatal(e)
	}
	f2.wrongProof = true
	if e = w2.Stop(ctx, run2.ID); e == nil {
		t.Fatal("wrong termination identity accepted")
	}
	detail, e := w2.Repo.WebReadDetail(ctx, run2)
	if e != nil || detail.State != "stopping" || detail.TerminationProven {
		t.Fatal(detail, e)
	}
	f2.wrongProof = false
	if e = w2.Stop(ctx, run2.ID); e != nil {
		t.Fatal(e)
	}
	detail, e = w2.Repo.WebReadDetail(ctx, run2)
	if e != nil || detail.State != "cancelled" || !detail.TerminationProven || len(detail.Resources) != 0 || f2.starts != 0 {
		t.Fatal(detail, e)
	}
}
