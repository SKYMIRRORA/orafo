package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func TestDevCapStopsImageCallsBeforeProvider(t *testing.T) {
	a, _, p, project, create := productionFixture(t)
	target := create("雨夜街角")
	a.DevImageCap = 2
	var calls atomic.Int32
	a.Gateway = countingImageGateway(t, &calls, false)
	ctx := context.Background()
	var last Run
	for i := 0; i < 3; i++ {
		run := imageCapRun(p, project.ID, project.BranchID, target)
		if e := a.Repo.Create(ctx, run); e != nil {
			t.Fatal(e)
		}
		if _, e := a.SetState(ctx, StateChange{RunID: run.ID, State: Running, Reason: ""}); e != nil {
			t.Fatal(e)
		}
		step, e := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if e != nil {
			t.Fatalf("step %d: %v", i+1, e)
		}
		last = settleImageStep(t, a, run.ID, step)
	}
	if calls.Load() != 2 {
		t.Fatalf("gateway calls = %d, want 2", calls.Load())
	}
	if last.State != Failed || !strings.HasPrefix(last.Reason, "DEV_CAP_REACHED") || !strings.Contains(last.Reason, "已达到开发期出图上限（2 张）") {
		t.Fatalf("third run state=%s reason=%s", last.State, last.Reason)
	}
	var code, certainty string
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT error->>'code', error->>'certainty' FROM runtime_attempts WHERE run_id=$1`, last.ID).Scan(&code, &certainty); e != nil || code != "DEV_CAP_REACHED" || certainty != "not_dispatched" {
		t.Fatalf("attempt code=%s certainty=%s err=%v", code, certainty, e)
	}
}

func TestFailedImageCallStillCounts(t *testing.T) {
	a, _, p, project, create := productionFixture(t)
	target := create("雨夜街角")
	var calls atomic.Int32
	a.Gateway = countingImageGateway(t, &calls, true)
	ctx := context.Background()
	run := imageCapRun(p, project.ID, project.BranchID, target)
	if e := a.Repo.Create(ctx, run); e != nil {
		t.Fatal(e)
	}
	if _, e := a.SetState(ctx, StateChange{RunID: run.ID, State: Running, Reason: ""}); e != nil {
		t.Fatal(e)
	}
	if _, e := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 1 {
		t.Fatalf("gateway calls = %d, want 1", calls.Load())
	}
	var units int64
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT COALESCE(SUM(units),0)::bigint FROM provider_usage WHERE workspace_id=$1::uuid AND modality='image'`, p.WorkspaceID).Scan(&units); e != nil || units != 1 {
		t.Fatalf("image units = %d, err=%v", units, e)
	}
}

func TestUsageEndpointSumsByProject(t *testing.T) {
	a, store, p, first, _ := productionFixture(t)
	ctx := context.Background()
	second, e := store.CreateProject(ctx, p, "用量项目乙", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	otherWorkspace, otherProject := uuid.NewString(), uuid.NewString()
	if _, e = store.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'别处')`, otherWorkspace); e != nil {
		t.Fatal(e)
	}
	if _, e = store.Pool.Exec(ctx, `INSERT INTO projects(id,workspace_id,branch_id,board_id,timeline_id,name,kind) VALUES($1,$2,$3,$3,$3,'别处的项目','blank')`, otherProject, otherWorkspace, uuid.NewString()); e != nil {
		t.Fatal(e)
	}
	insertUsage(t, store, p.WorkspaceID, first.ID, "image", 2)
	insertUsage(t, store, p.WorkspaceID, first.ID, "text", 11)
	insertUsage(t, store, p.WorkspaceID, second.ID, "image", 4)
	insertUsage(t, store, p.WorkspaceID, second.ID, "text", 20)
	insertUsage(t, store, otherWorkspace, otherProject, "image", 9)

	svc := NewService(store.Pool, nil, a.Gateway)
	svc.DevImageCap = 0
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(func(c context.Context, workspace, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: workspace, UserID: actor}, project)
	})
	anon := httptest.NewRecorder()
	NewService(store.Pool, nil, a.Gateway).Handler().ServeHTTP(anon, httptest.NewRequest(http.MethodGet, "/usage", nil))
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status %d", anon.Code)
	}
	workspace := getUsage(t, svc, "/usage")
	if workspace.Caps.Images != nil || workspace.Project != nil || workspace.Used.Images != 6 || workspace.Used.TextTokens != 31 || workspace.Used.VideoSeconds != 0 || workspace.Used.SpeechSeconds != 0 {
		t.Fatalf("workspace usage %+v", workspace)
	}
	if workspace.Measurements.Images.CountingPolicy != "pre_dispatch_reservation" || workspace.Measurements.Images.Certainty != "reserved" || workspace.Measurements.TextTokens.CountingPolicy != "provider_reported_only" || workspace.Measurements.TextTokens.Certainty != "reported" {
		t.Fatalf("usage must distinguish reserved image calls from reported tokens: %+v", workspace.Measurements)
	}
	if workspace.Measurements.VideoSeconds.CountingPolicy != "not_collected" || workspace.Measurements.SpeechSeconds.CountingPolicy != "not_collected" {
		t.Fatalf("zero totals must not imply collected audio/video usage: %+v", workspace.Measurements)
	}
	own := getUsage(t, svc, "/usage?projectId="+first.ID)
	if own.Project == nil || own.Used.Images != 6 || own.Project.Images != 2 || own.Project.TextTokens != 11 || own.Project.VideoSeconds != 0 || own.Project.SpeechSeconds != 0 {
		t.Fatalf("project usage %+v", own)
	}
	if own.Measurements != workspace.Measurements {
		t.Fatal("project and workspace totals must use the same measurement policies")
	}
	other := getUsage(t, svc, "/usage?projectId="+second.ID)
	if other.Project == nil || other.Project.Images != 4 || other.Project.TextTokens != 20 || other.Used.Images != 6 {
		t.Fatalf("second project usage %+v", other)
	}
	denied := httptest.NewRecorder()
	svc.Handler().ServeHTTP(denied, httptest.NewRequest(http.MethodGet, "/usage?projectId="+otherProject, nil))
	if denied.Code != http.StatusNotFound {
		t.Fatalf("foreign project status %d body %s", denied.Code, denied.Body.String())
	}
	svc.DevImageCap = 80
	capped := getUsage(t, svc, "/usage")
	if capped.Caps.Images == nil || *capped.Caps.Images != 80 || capped.Project != nil {
		t.Fatalf("capped usage %+v", capped)
	}
}

func imageCapRun(p data.Principal, projectID, branchID, target string) Run {
	return Run{
		ID: uuid.NewString(), SessionID: uuid.NewString(),
		Scope:        Scope{WorkspaceID: p.WorkspaceID, ProjectID: projectID, BranchID: branchID, ActorID: p.UserID, ObjectIDs: []string{target}, AllowGeneration: true},
		Goal:         "雨夜街角",
		Modality:     "image",
		Mode:         "delegate",
		Size:         "1024x1024",
		Budget:       Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 64, MaxDurationSeconds: 600},
		State:        Queued,
		Revision:     1,
		PlanRevision: 1,
	}
}

func countingImageGateway(t *testing.T, calls *atomic.Int32, fail bool) *gateway.Gateway {
	t.Helper()
	var buf bytes.Buffer
	if e := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); e != nil {
		t.Fatal(e)
	}
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		if fail {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"mock provider rejected"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]string{"b64_json": encoded}}})
	}))
	t.Cleanup(server.Close)
	return &gateway.Gateway{Image: gateway.Channel{Endpoint: server.URL, Model: "mock-image", APIKey: "test-only", AllowHTTP: true}, Client: server.Client(), ImageResponseFormat: "b64_json"}
}

func settleImageStep(t *testing.T, a *Activities, id string, step StepResult) Run {
	t.Helper()
	state, reason := State(""), step.Reason
	switch step.Outcome {
	case "failed":
		state = Failed
	case "completed":
		state = Succeeded
		reason = "Required output is registered as a candidate; adoption and review are separate"
	default:
		t.Fatalf("run %s outcome %s reason %s", id, step.Outcome, step.Reason)
	}
	if _, e := a.SetState(context.Background(), StateChange{RunID: id, State: state, Reason: reason}); e != nil {
		t.Fatal(e)
	}
	got, e := a.Repo.Get(context.Background(), id)
	if e != nil {
		t.Fatal(e)
	}
	return got
}

func insertUsage(t *testing.T, store *data.Store, workspace, project, modality string, units int) {
	t.Helper()
	_, e := store.Pool.Exec(context.Background(), `INSERT INTO provider_usage(id,workspace_id,project_id,run_id,modality,units) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6)`, uuid.NewString(), workspace, project, uuid.NewString(), modality, units)
	if e != nil {
		t.Fatal(e)
	}
}

type usageBody struct {
	Caps struct {
		Images *float64 `json:"images"`
	} `json:"caps"`
	Used                usageNumbers       `json:"used"`
	Project             *usageNumbers      `json:"project"`
	Measurements        UsageMeasurements  `json:"measurements"`
	ProjectMeasurements *UsageMeasurements `json:"projectMeasurements"`
}

type usageNumbers struct {
	Images        float64 `json:"images"`
	VideoSeconds  float64 `json:"videoSeconds"`
	SpeechSeconds float64 `json:"speechSeconds"`
	TextTokens    float64 `json:"textTokens"`
}

func getUsage(t *testing.T, svc *Service, path string) usageBody {
	t.Helper()
	rec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status %d body %s", path, rec.Code, rec.Body.String())
	}
	var body usageBody
	if e := json.Unmarshal(rec.Body.Bytes(), &body); e != nil {
		t.Fatal(e)
	}
	return body
}
