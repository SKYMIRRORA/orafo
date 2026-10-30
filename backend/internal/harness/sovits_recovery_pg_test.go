package harness

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

func TestSovitsCheckpointRejectsUnboundTicketsBeforeDB(t *testing.T) {
	for _, mutate := range []func(*gateway.ProviderJob){
		func(j *gateway.ProviderJob) { j.ID = "another-operation" },
		func(j *gateway.ProviderJob) { j.DownloadURL = "https://example.invalid/audio.wav" },
		func(j *gateway.ProviderJob) { j.Characters = 0 },
		func(j *gateway.ProviderJob) { j.Characters = 2001 },
		func(j *gateway.ProviderJob) { j.Kind = "unsupported-audio" },
		func(j *gateway.ProviderJob) { j.RequestHash = "" },
	} {
		job := gateway.ProviderJob{Kind: "gptsovits-tts", ID: "original", ConfigurationID: strings.Repeat("a", 64), RequestHash: strings.Repeat("b", 64), Characters: 2}
		mutate(&job)
		// No pool is present: malformed private tickets must fail before DB.
		if err := (&Repository{}).CheckpointProvider(context.Background(), "original", job); err == nil || err.Error() != "PROVIDER_RECEIPT_INVALID" {
			t.Fatal("unbound receipt accepted", err)
		}
	}
}

func TestSovitsAcceptedReceiptPGSurvivesWorkerSpoolLoss(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	const key = "loopback-only-sovits-token-abcdefghijklmnopqrstuvwxyz"
	basePath := "/v1/" + strings.Repeat("a", 64)
	var posts, gets atomic.Int32
	var operation string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-ORAFO-Sovits-Protocol", "presets-v1")
		if r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("X-Client-Request-Id") != operation {
			t.Error("original authentication or ID lost")
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == basePath+"/tts":
			posts.Add(1)
		case r.Method == http.MethodGet && r.URL.Path == basePath+"/operations/"+operation:
			gets.Add(1)
			stored, err := a.Repo.Attempt(ctx, operation)
			if err != nil || stored.Result.ProviderJob == nil || stored.Result.ProviderJob.RequestHash != r.Header.Get("X-ORAFO-Sovits-Request-SHA256") {
				t.Error("original request digest lost", err)
				w.WriteHeader(502)
				return
			}
			w.Header().Set("X-ORAFO-Sovits-Request-SHA256", stored.Result.ProviderJob.RequestHash)
		default:
			t.Error("unexpected bridge operation", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"audio": base64.StdEncoding.EncodeToString(mediaTestWAV()), "sample_rate": 24000}})
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{AudioSovits: gateway.Channel{Endpoint: server.URL + basePath, Model: "gptsovits-v2", APIKey: key, AllowHTTP: true}, AudioSovitsVoices: []string{"fixture"}, Client: server.Client()}
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{create("保留原稿")}, AllowGeneration: true}, Goal: "朗读原文", Modality: "speech", Mode: "delegate", Speech: &gateway.SpeechInput{Text: "保留原稿", Voice: "fixture", Language: "Chinese", Model: "gptsovits-v2", SampleRate: 24000, Format: "wav"}, Budget: Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}
	if err := a.Repo.Create(ctx, run); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	current, err := a.Repo.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	run = current
	operation = fmt.Sprintf("%s-step-%04d", run.ID, 1)
	req := gateway.Request{OperationID: operation, Modality: "speech", Count: 1, Speech: run.Speech}
	if ok, err := a.Repo.PrepareAttempt(ctx, run, Attempt{OperationID: operation, Step: 1, Request: req}); err != nil || !ok {
		t.Fatal("original intent", ok, err)
	}
	req.Checkpoint = func(c context.Context, job gateway.ProviderJob) error {
		return a.Repo.CheckpointProvider(c, operation, job)
	}
	if result, err := a.Gateway.Generate(ctx, req); err != nil || len(result.Artifacts) != 1 {
		t.Fatal("original accepted result was not checkpointed", err)
	}
	// Do not retain the returned inline bytes: this models the crash between
	// the committed checkpoint and the worker's durable spool/archive.
	before, err := a.Repo.Attempt(ctx, operation)
	if err != nil || before.Status != "accepted_pending" || before.Result.ProviderJob == nil {
		t.Fatal("original database receipt", before.Status, err)
	}
	var budget string
	if err := store.Pool.QueryRow(ctx, `SELECT status FROM runtime_budget WHERE operation_id=$1`, operation).Scan(&budget); err != nil || budget != "pending_retrieval" {
		t.Fatal("original budget not retained", budget, err)
	}
	fresh := *a
	fresh.Repo = NewRepository(store.Pool)
	fresh.SpoolRoot = t.TempDir()
	fresh.Gateway.AudioSovits.APIKey = strings.Repeat("b", 40)
	if result, err := fresh.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || result.Outcome != "requires_input" || gets.Load() != 0 {
		t.Fatal("changed configuration queried the old ticket", result, err, gets.Load())
	}
	fresh.Gateway.AudioSovits.APIKey = key
	completed, err := fresh.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || completed.Outcome != "completed" || len(completed.Result.ArtifactRefs) != 1 || posts.Load() != 1 || gets.Load() != 1 {
		t.Fatal("original ticket did not archive with GET only", completed, err, posts.Load(), gets.Load())
	}
	if _, err := fresh.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || posts.Load() != 1 || gets.Load() != 1 {
		t.Fatal("settled replay dispatched again", err)
	}
	for _, check := range []struct {
		query string
		want  int
	}{
		{`SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, 1},
		{`SELECT count(*) FROM runtime_budget WHERE run_id=$1`, 1},
	} {
		var n int
		if err := store.Pool.QueryRow(ctx, check.query, run.ID).Scan(&n); err != nil || n != check.want {
			t.Fatal("new attempt/budget allocated", n, err)
		}
	}
	var candidates, selected int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE selected) FROM takes WHERE project_id=$1`, project.ID).Scan(&candidates, &selected); err != nil || candidates != 1 || selected != 0 {
		t.Fatal("candidate missing or automatically adopted", candidates, selected, err)
	}
}

func TestSovitsUnknownWithoutTicketPGNeverResubmits(t *testing.T) {
	a, _, p, project, create := productionFixture(t)
	ctx := context.Background()
	var posts, gets atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
		} else {
			gets.Add(1)
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{AudioSovits: gateway.Channel{Endpoint: server.URL + "/v1/" + strings.Repeat("a", 64), Model: "gptsovits-v2", APIKey: strings.Repeat("a", 40), AllowHTTP: true}, AudioSovitsVoices: []string{"fixture"}, Client: server.Client()}
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{create("unknown原稿")}, AllowGeneration: true}, Goal: "原稿", Modality: "speech", Mode: "delegate", Speech: &gateway.SpeechInput{Text: "原稿", Voice: "fixture", Language: "Chinese", Model: "gptsovits-v2", SampleRate: 24000, Format: "wav"}, Budget: Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}
	if err := a.Repo.Create(ctx, run); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	// Seed an actual historical attempt shape: older workers could lose the
	// POST response before storing any provider receipt. New code must not
	// invent a digest or issue even a GET for that unbound legacy operation.
	current, err := a.Repo.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	operation := run.ID + "-step-0001"
	request := gateway.Request{OperationID: operation, Modality: "speech", Count: 1, Speech: run.Speech}
	if ok, err := a.Repo.PrepareAttempt(ctx, current, Attempt{OperationID: operation, Step: 1, Request: request}); err != nil || !ok {
		t.Fatal("historical original intent", ok, err)
	}
	legacy, err := a.Repo.Attempt(ctx, operation)
	if err != nil {
		t.Fatal(err)
	}
	legacy.Status = "unknown_outcome"
	legacy.Result = gateway.Result{Outcome: "unknown_outcome", UsageCertainty: "unreported"}
	legacy.Error = &gateway.Error{Code: "PROVIDER_OUTCOME_UNKNOWN", Message: "Historical response lost without a provider receipt", Certainty: "unknown_outcome"}
	if err := a.Repo.Settle(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		result, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || result.Outcome != "unknown_outcome" {
			t.Fatal(result, err)
		}
	}
	if posts.Load() != 0 || gets.Load() != 0 {
		t.Fatal("unknown without accepted receipt was reissued", posts.Load(), gets.Load())
	}
	attempt, err := a.Repo.Attempt(ctx, run.ID+"-step-0001")
	if err != nil || attempt.Status != "unknown_outcome" || attempt.Result.ProviderJob != nil {
		t.Fatal("unknown became accepted", attempt.Status, err)
	}
	// A historical accepted ticket without a request digest also remains
	// readable as its original record, but cannot acquire a fabricated binding.
	legacyRun := run
	legacyRun.ID, legacyRun.SessionID = uuid.NewString(), uuid.NewString()
	if err := a.Repo.Create(ctx, legacyRun); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Repo.Transition(ctx, legacyRun.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	current, err = a.Repo.Get(ctx, legacyRun.ID)
	if err != nil {
		t.Fatal(err)
	}
	legacyOperation := legacyRun.ID + "-step-0001"
	request.OperationID = legacyOperation
	if ok, err := a.Repo.PrepareAttempt(ctx, current, Attempt{OperationID: legacyOperation, Step: 1, Request: request}); err != nil || !ok {
		t.Fatal(ok, err)
	}
	legacy, err = a.Repo.Attempt(ctx, legacyOperation)
	if err != nil {
		t.Fatal(err)
	}
	legacy.Status = "accepted_pending"
	oldTicket := gateway.ProviderJob{Kind: "gptsovits-tts", ID: legacyOperation, ConfigurationID: strings.Repeat("c", 64), Characters: len([]rune(run.Speech.Text))}
	legacy.Result = gateway.Result{Outcome: "accepted", ProviderJob: &oldTicket, ProviderRequestID: legacyOperation, UsageCertainty: "unreported"}
	if err := a.Repo.Settle(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		result, err := a.ExecuteStep(ctx, StepInput{RunID: legacyRun.ID, Step: 1})
		if err != nil || result.Outcome != "requires_input" {
			t.Fatal(result, err)
		}
	}
	retained, err := a.Repo.Attempt(ctx, legacyOperation)
	if err != nil || retained.Status != "accepted_pending" || retained.Result.ProviderJob == nil || *retained.Result.ProviderJob != oldTicket || posts.Load() != 0 || gets.Load() != 0 {
		t.Fatal("legacy ticket was rebound or dispatched", retained, err)
	}
}
