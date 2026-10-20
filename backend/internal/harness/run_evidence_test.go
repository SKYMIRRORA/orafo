package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func evidenceService(a *Activities, store *data.Store, p data.Principal) *Service {
	svc := NewService(store.Pool, nil, a.Gateway)
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(a.Authorize)
	return svc
}

func evidencePost(svc *Service, input any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(input)
	rec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/runs", bytes.NewReader(raw)))
	return rec
}

func evidenceInput(project domain.Project, target string) CreateRunRequest {
	return CreateRunRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Goal: "MOCK frozen target evidence", Modality: "image", Mode: "delegate", Size: "1024x1024", Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 64, MaxDurationSeconds: 600}}
}

func TestOrdinaryRunTargetEvidenceSurvivesReplayEditAndCandidate(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	target := create("original content")
	var calls atomic.Int32
	a.Gateway = countingImageGateway(t, &calls, false)
	svc := evidenceService(a, store, p)
	ctx := context.Background()
	in := evidenceInput(project, target)
	if response := evidencePost(svc, in); response.Code != http.StatusAccepted {
		t.Fatal(response.Code, response.Body.String())
	}
	run, err := svc.Repo.Get(ctx, in.ID)
	if err != nil || run.TargetSnapshot == nil || run.TargetSnapshot.SchemaVersion != 1 || run.TargetSnapshot.EntityID != target || run.TargetSnapshot.Revision != 1 {
		t.Fatal("admission did not record the observed target", run.TargetSnapshot, err)
	}
	_, err = store.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.update", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{target}}, ExpectedRevisions: map[string]int64{target: 1}, Payload: marshal(domain.Row{"id": target, "content": "manual edit during generation"})})
	if err != nil {
		t.Fatal(err)
	}
	if response := evidencePost(svc, in); response.Code != http.StatusAccepted {
		t.Fatal("idempotent replay after edit failed", response.Code, response.Body.String())
	}
	run, err = NewRepository(store.Pool).Get(ctx, in.ID)
	if err != nil || run.TargetSnapshot == nil || run.TargetSnapshot.Revision != 1 {
		t.Fatal("replay refroze a newer target", run.TargetSnapshot, err)
	}
	baseSink := a.Sink
	a.Sink = func(c context.Context, saved Run, op string, file gateway.Artifact) (string, error) {
		file.Provenance = ArtifactProvenance(saved, file.Provenance)
		return baseSink(c, saved, op, file)
	}
	if _, err = a.SetState(ctx, StateChange{RunID: in.ID, State: Running}); err != nil {
		t.Fatal(err)
	}
	step, err := a.ExecuteStep(ctx, StepInput{RunID: in.ID, Step: 1})
	if err != nil || step.Outcome != "completed" {
		t.Fatal("target edit blocked the retained candidate", step, err)
	}
	completed := settleImageStep(t, a, in.ID, step)
	if completed.TargetSnapshot == nil || completed.TargetSnapshot.Revision != 1 || calls.Load() != 1 {
		t.Fatal("state persistence lost original evidence or repeated dispatch", completed.TargetSnapshot, calls.Load())
	}
	var provenance []byte
	var selected bool
	if err = store.Pool.QueryRow(ctx, `SELECT provenance,selected FROM takes WHERE entity_id=$1 AND provenance->>'runId'=$2`, target, in.ID).Scan(&provenance, &selected); err != nil {
		t.Fatal(err)
	}
	var saved struct {
		TargetSnapshot *TargetSnapshot `json:"targetSnapshot"`
	}
	if err = json.Unmarshal(provenance, &saved); err != nil || selected || saved.TargetSnapshot == nil || saved.TargetSnapshot.Revision != 1 || saved.TargetSnapshot.EntityID != target {
		t.Fatal("candidate was adopted or lost its source revision", string(provenance), selected, err)
	}
	var content string
	if err = store.Pool.QueryRow(ctx, `SELECT content FROM creative_entities WHERE id=$1`, target).Scan(&content); err != nil || content != "manual edit during generation" {
		t.Fatal("generation overwrote manual content", content, err)
	}
	// A historical record remains unknown even though the target still exists.
	if _, err = store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=data-'targetSnapshot' WHERE id=$1`, in.ID); err != nil {
		t.Fatal(err)
	}
	legacy, err := svc.Repo.Get(ctx, in.ID)
	if err != nil || legacy.TargetSnapshot != nil {
		t.Fatal("historical target evidence was inferred", legacy.TargetSnapshot, err)
	}
	// New client fields are not allowed to impersonate the server snapshot.
	var injected map[string]any
	_ = json.Unmarshal(marshal(in), &injected)
	injected["id"] = uuid.NewString()
	injected["targetSnapshot"] = TargetSnapshot{SchemaVersion: 1, EntityID: target, Revision: 999}
	if response := evidencePost(svc, injected); response.Code != http.StatusBadRequest {
		t.Fatal("client forged a target snapshot", response.Code)
	}
	projectInput := in
	projectInput.ID, projectInput.TargetObjectID = uuid.NewString(), ""
	if response := evidencePost(svc, projectInput); response.Code != http.StatusAccepted {
		t.Fatal("project-level run rejected", response.Code, response.Body.String())
	}
	projectRun, err := svc.Repo.Get(ctx, projectInput.ID)
	if err != nil || projectRun.TargetSnapshot != nil {
		t.Fatal("project-level run gained a target", projectRun.TargetSnapshot, err)
	}
}

func TestOrdinaryFailedRunExecutionEvidenceIsDurableAndScoped(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			a, store, p, project, create := productionFixture(t)
			target := create("failure evidence")
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("x-request-id", "original-receipt")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"error":"fixture rejection"}`))
			}))
			defer server.Close()
			a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: server.URL, Model: "original-model", APIKey: "fixture-private-key", AllowHTTP: true}, Client: server.Client(), ImageResponseFormat: "b64_json"}
			svc := evidenceService(a, store, p)
			ctx := context.Background()
			in := evidenceInput(project, target)
			if response := evidencePost(svc, in); response.Code != http.StatusAccepted {
				t.Fatal(response.Code, response.Body.String())
			}
			if _, err := a.SetState(ctx, StateChange{RunID: in.ID, State: Running}); err != nil {
				t.Fatal(err)
			}
			step, err := a.ExecuteStep(ctx, StepInput{RunID: in.ID, Step: 1})
			if err != nil {
				t.Fatal(err)
			}
			if status == http.StatusBadRequest && step.Outcome != "failed" || status == http.StatusServiceUnavailable && step.Outcome != "unknown_outcome" {
				t.Fatal("failure certainty changed", step)
			}
			a.Gateway.Image.Model = "future-configured-model"
			fresh, err := NewRepository(store.Pool).Get(ctx, in.ID)
			if err != nil || fresh.Result.Execution == nil || fresh.Result.Execution.ProviderModel != "original-model" || fresh.Result.Execution.DispatchState != "attempted" || fresh.Result.ProviderRequestID != "original-receipt" {
				t.Fatal("failed run lost dispatched evidence", fresh.Result, err)
			}
			var stored gateway.Result
			var result []byte
			if err = store.Pool.QueryRow(ctx, `SELECT result FROM runtime_attempts WHERE run_id=$1`, in.ID).Scan(&result); err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(result, &stored); err != nil || stored.Execution == nil || stored.Execution.OperationID != fresh.Result.Execution.OperationID {
				t.Fatal("attempt evidence lost", err)
			}
			rec := httptest.NewRecorder()
			svc.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/runs/"+in.ID, nil))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "original-model") {
				t.Fatal("HTTP evidence unavailable", rec.Code, rec.Body.String())
			}
			for _, forbidden := range []string{server.URL, "fixture-private-key", "future-configured-model"} {
				if strings.Contains(rec.Body.String(), forbidden) {
					t.Fatal("private or current configuration leaked", forbidden)
				}
			}
			if status == http.StatusServiceUnavailable {
				if _, err = a.ExecuteStep(ctx, StepInput{RunID: in.ID, Step: 1}); err != nil {
					t.Fatal(err)
				}
				if calls.Load() != 1 {
					t.Fatal("unknown outcome was dispatched again", calls.Load())
				}
			}
			// A cap rejection has no dispatch evidence, even if another Run did.
			a.DevImageCap = 1
			blocked := evidenceInput(project, target)
			if response := evidencePost(svc, blocked); response.Code != http.StatusAccepted {
				t.Fatal(response.Code, response.Body.String())
			}
			if _, err = a.SetState(ctx, StateChange{RunID: blocked.ID, State: Running}); err != nil {
				t.Fatal(err)
			}
			if _, err = a.ExecuteStep(ctx, StepInput{RunID: blocked.ID, Step: 1}); err != nil {
				t.Fatal(err)
			}
			capped, err := svc.Repo.Get(ctx, blocked.ID)
			if err != nil || capped.Result.Execution != nil || calls.Load() != 1 {
				t.Fatal("pre-dispatch rejection gained evidence or dispatched", capped.Result, calls.Load(), err)
			}
			svc.SetProjectAccess(func(context.Context, string, string, string) error { return &RuntimeError{"AUTH_REVOKED", "revoked"} })
			denied := httptest.NewRecorder()
			svc.Handler().ServeHTTP(denied, httptest.NewRequest(http.MethodGet, "/runs/"+in.ID, nil))
			if denied.Code == http.StatusOK || strings.Contains(denied.Body.String(), "original-model") {
				t.Fatal("revoked read exposed execution", denied.Code)
			}
		})
	}
}
