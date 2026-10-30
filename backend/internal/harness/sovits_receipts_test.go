package harness

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"orafo/internal/gateway"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
)

func TestSovitsRuntimePostgresLostResponseRecoversOriginalPrivateReceipt(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	sink := a.Sink
	a.Sink = func(c context.Context, r Run, op string, artifact gateway.Artifact) (string, error) {
		ref, err := sink(c, r, op, artifact)
		if err != nil {
			t.Errorf("original candidate registration: %v", err)
		}
		return ref, err
	}
	entityID := create("原文")
	const basePath = "/v1/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const token = "test-bridge-token-abcdefghijklmnopqrstuvwxyz"
	var posts, gets atomic.Int32
	var reject atomic.Bool
	var original gateway.ProviderJob
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-ORAFO-Sovits-Protocol", "presets-v1")
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("missing bridge authentication")
		}
		if r.Method == "POST" {
			posts.Add(1)
			op := r.Header.Get("X-Client-Request-Id")
			attempt, err := a.Repo.Attempt(ctx, op)
			if err != nil || attempt.Status != "accepted_pending" || attempt.Result.ProviderJob == nil || len(attempt.Result.ProviderJob.RequestHash) != 64 {
				t.Error("durable Runtime checkpoint missing before POST", attempt.Status, err)
				w.WriteHeader(500)
				return
			}
			original = *attempt.Result.ProviderJob
			// The private bridge cached its original WAV, then lost its response.
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
			return
		}
		gets.Add(1)
		if r.Method != "GET" || r.URL.Path != basePath+"/operations/"+original.ID || r.Header.Get("X-ORAFO-Sovits-Request-SHA256") != original.RequestHash {
			t.Error("wrong original receipt GET", r.Method, r.URL.Path)
		}
		w.Header().Set("X-ORAFO-Sovits-Request-SHA256", original.RequestHash)
		if reject.Load() {
			w.WriteHeader(422)
			_, _ = w.Write([]byte(`{"code":"ORIGINAL_REQUEST_REJECTED","certainty":"confirmed_failed"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"audio": base64.StdEncoding.EncodeToString(mediaTestWAV()), "sample_rate": 24000, "duration": 9999}})
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{AudioSovits: gateway.Channel{Endpoint: server.URL + basePath, Model: "gptsovits-v2", APIKey: token, AllowHTTP: true}, AudioSovitsVoices: []string{"narrator"}, Client: server.Client()}
	a.Meter = store
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{entityID}, AllowGeneration: true}, Goal: "按原文合成", Mode: "delegate", Modality: "speech", Speech: &gateway.SpeechInput{Model: "gptsovits-v2", Text: "原文", Voice: "narrator", Language: "Chinese", Format: "wav", SampleRate: 24000}, Budget: Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}
	if err := a.Repo.Create(ctx, run); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	first, err := a.ExecuteStep(ctx, StepInput{run.ID, 1})
	if err != nil || first.Outcome != "requires_input" || !strings.Contains(first.Reason, "PROVIDER_RETRIEVAL_PENDING") || strings.Contains(first.Reason, "供应商已受理") {
		t.Fatal(first, err)
	}
	op := fmt.Sprintf("%s-step-%04d", run.ID, 1)
	assertHold := func(operation, expected string, credits int64) {
		t.Helper()
		var status, sku string
		var reserved int64
		var settled *int64
		err := store.Pool.QueryRow(ctx, `SELECT status,reserved_credits,settled_credits,sku FROM billing_holds WHERE workspace_id=$1 AND operation_id=$2`, principal.WorkspaceID, operation).Scan(&status, &reserved, &settled, &sku)
		amountMatches := expected == "held" && settled == nil || expected != "held" && settled != nil && *settled == credits
		if err != nil || status != expected || reserved != 1 || !amountMatches || sku != "speech.sovits.local" {
			t.Fatal("wrong original Meter hold", status, reserved, settled, sku, err)
		}
	}
	assertHold(op, "held", 0)
	attempt, err := a.Repo.Attempt(ctx, op)
	if err != nil || attempt.Result.ProviderJob == nil || *attempt.Result.ProviderJob != original || original.ID != op {
		t.Fatal(attempt, err)
	}
	var accepted, recorded int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FILTER(WHERE event_type='provider.accepted'),count(*) FILTER(WHERE event_type='provider.dispatch_recorded') FROM runtime_events WHERE run_id=$1`, run.ID).Scan(&accepted, &recorded); err != nil || accepted != 0 || recorded != 1 {
		t.Fatal("dispatch marker falsely claimed acceptance", accepted, recorded, err)
	}
	changed := original
	changed.RequestHash = strings.Repeat("0", 64)
	if err := a.Repo.CheckpointProvider(ctx, op, changed); err == nil {
		t.Fatal("changed receipt replaced original")
	}
	response := httptest.NewRecorder()
	writeJSON(response, 200, map[string]any{"attempts": []Attempt{attempt}})
	if strings.Contains(response.Body.String(), "requestHash") || strings.Contains(response.Body.String(), "configurationId") || strings.Contains(response.Body.String(), original.RequestHash) {
		t.Fatal("private request digest exposed")
	}
	fresh := *a
	fresh.Repo = NewRepository(store.Pool)
	completed, err := fresh.ExecuteStep(ctx, StepInput{run.ID, 1})
	if err != nil || completed.Outcome != "completed" || len(completed.Result.ArtifactRefs) != 1 || posts.Load() != 1 || gets.Load() != 1 {
		t.Fatal(completed, err, posts.Load(), gets.Load())
	}
	if _, err := fresh.ExecuteStep(ctx, StepInput{run.ID, 1}); err != nil || posts.Load() != 1 || gets.Load() != 1 {
		t.Fatal("settled replay dispatched", err)
	}
	assertHold(op, "settled", 1)
	var attempts, selected int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatal(attempts, err)
	}
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1 AND selected`, project.ID).Scan(&selected); err != nil || selected != 0 {
		t.Fatal("candidate auto-adopted", selected, err)
	}
	// A second original journal receipt explicitly rejects synthesis. Its
	// initial unknown hold stays reserved until that exact GET rejection.
	reject.Store(true)
	rejectedRun := run
	rejectedRun.ID, rejectedRun.SessionID = uuid.NewString(), uuid.NewString()
	if err := a.Repo.Create(ctx, rejectedRun); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Repo.Transition(ctx, rejectedRun.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ExecuteStep(ctx, StepInput{rejectedRun.ID, 1}); err != nil {
		t.Fatal(err)
	}
	rejectedOperation := fmt.Sprintf("%s-step-%04d", rejectedRun.ID, 1)
	assertHold(rejectedOperation, "held", 0)
	if _, err := fresh.ExecuteStep(ctx, StepInput{rejectedRun.ID, 1}); err != nil {
		t.Fatal(err)
	}
	assertHold(rejectedOperation, "released", 0)
	rejected, err := a.Repo.Attempt(ctx, rejectedOperation)
	if err != nil || rejected.Status != "failed" || rejected.Error == nil || rejected.Error.Certainty != "confirmed_failed" || posts.Load() != 2 || gets.Load() != 2 {
		t.Fatal("original rejection did not settle exactly once", rejected, err, posts.Load(), gets.Load())
	}
}

func TestSovitsPrivateRequestHashIsRedactedWithoutMutatingStoredReceipt(t *testing.T) {
	job := gateway.ProviderJob{Kind: "gptsovits-tts", ID: "original", ConfigurationID: "private-config", RequestHash: "private-request-hash"}
	result := gateway.Result{ProviderJob: &job}
	public := publicProviderResult(result)
	if public.ProviderJob.RequestHash != "" || job.RequestHash != "private-request-hash" {
		t.Fatal("redaction mutated original or exposed digest")
	}
	raw, _ := json.Marshal(publicRuntimeValue(map[string]any{"nested": result}))
	if strings.Contains(string(raw), "requestHash") || strings.Contains(string(raw), "private-request-hash") {
		t.Fatal(string(raw))
	}
}
