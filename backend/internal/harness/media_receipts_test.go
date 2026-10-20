package harness

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"sync/atomic"
	"testing"
)

func mediaTestWAV() []byte {
	b := make([]byte, 2044)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:20], 16)
	binary.LittleEndian.PutUint16(b[20:22], 1)
	binary.LittleEndian.PutUint16(b[22:24], 1)
	binary.LittleEndian.PutUint32(b[24:28], 24000)
	binary.LittleEndian.PutUint32(b[28:32], 48000)
	binary.LittleEndian.PutUint16(b[32:34], 2)
	binary.LittleEndian.PutUint16(b[34:36], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:44], 2000)
	return b
}

func TestMediaReceiptPostgresRecoveryBudgetPrivacyAndRevocation(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	id := create("原文")
	var posts, gets atomic.Int32
	var ready, revoked atomic.Bool
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"request_id": "tts-original", "output": map[string]any{"audio": map[string]any{"url": server.URL + "/audio.wav?secret=signed-fixture"}}})
			return
		}
		gets.Add(1)
		if !ready.Load() {
			w.WriteHeader(503)
			return
		}
		if revoked.Load() {
			_, e := store.Pool.Exec(ctx, `UPDATE memberships SET role='reviewer' WHERE user_id=$1`, p.UserID)
			if e != nil {
				t.Error(e)
			}
		}
		w.Write(mediaTestWAV())
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Speech: gateway.Channel{Endpoint: server.URL, Model: "qwen3-tts-flash", APIKey: "mock-only", AllowHTTP: true}, SpeechProtocol: "dashscope", Client: server.Client(), DownloadClient: server.Client()}
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{id}, AllowGeneration: true}, Goal: "按原文合成", Mode: "delegate", Modality: "speech", Speech: &gateway.SpeechInput{Text: "原文", Voice: "Cherry", Language: "Chinese"}, Budget: Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}
	if e := a.Repo.Create(ctx, run); e != nil {
		t.Fatal(e)
	}
	if _, e := a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	first, e := a.ExecuteStep(ctx, StepInput{run.ID, 1})
	if e != nil || first.Outcome != "requires_input" || !strings.Contains(first.Reason, "PROVIDER_RETRIEVAL_PENDING") {
		t.Fatal(first, e)
	}
	op := fmt.Sprintf("%s-step-%04d", run.ID, 1)
	attempt, e := a.Repo.Attempt(ctx, op)
	if e != nil || attempt.Status != "accepted_pending" || attempt.Result.ProviderJob == nil || !strings.Contains(attempt.Result.ProviderJob.DownloadURL, "signed-fixture") {
		t.Fatal("protected ticket missing", e)
	}
	var budget string
	store.Pool.QueryRow(ctx, `SELECT status FROM runtime_budget WHERE operation_id=$1`, op).Scan(&budget)
	if budget != "pending_retrieval" {
		t.Fatal(budget)
	}
	response := httptest.NewRecorder()
	writeJSON(response, 200, map[string]any{"attempts": []Attempt{attempt}})
	if strings.Contains(response.Body.String(), "downloadUrl") || strings.Contains(response.Body.String(), "configurationId") || strings.Contains(response.Body.String(), "signed-fixture") {
		t.Fatal("private receipt exposed")
	}
	for _, table := range []string{"runtime_runs", "runtime_checkpoints", "runtime_events"} {
		var leaked int
		store.Pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` x WHERE to_jsonb(x)::text LIKE '%signed-fixture%'`).Scan(&leaked)
		if leaked != 0 {
			t.Fatalf("signed URL escaped protected attempt: %s", table)
		}
	}
	ready.Store(true)
	revoked.Store(true)
	// A fresh Activities object retrieves the persisted request, not a current UI draft.
	fresh := *a
	fresh.Repo = NewRepository(store.Pool)
	blocked, e := fresh.ExecuteStep(ctx, StepInput{run.ID, 1})
	if e != nil || blocked.Outcome != "blocked" || !strings.Contains(blocked.Reason, "AUTH_REVOKED") {
		t.Fatal(blocked, e)
	}
	var count int
	store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1`, project.ID).Scan(&count)
	if count != 0 {
		t.Fatal("revoked role published output")
	}
	_, e = store.Pool.Exec(ctx, `UPDATE memberships SET role='owner' WHERE user_id=$1`, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	revoked.Store(false)
	completed, e := fresh.ExecuteStep(ctx, StepInput{run.ID, 1})
	if e != nil || completed.Outcome != "completed" || len(completed.Result.ArtifactRefs) != 1 || posts.Load() != 1 || gets.Load() != 2 {
		t.Fatal("recovery duplicated provider or lost candidate", completed, e, posts.Load(), gets.Load())
	}
	if _, e = fresh.ExecuteStep(ctx, StepInput{run.ID, 1}); e != nil || posts.Load() != 1 {
		t.Fatal("settled replay dispatched", e)
	}
	store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&count)
	if count != 1 {
		t.Fatal("new attempt allocated")
	}
	store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1 AND selected`, project.ID).Scan(&count)
	if count != 0 {
		t.Fatal("candidate auto adopted")
	}
}
func TestMediaUnknownWithoutTicketNeverResubmits(t *testing.T) {
	a, _, p, project, create := productionFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Speech: gateway.Channel{Endpoint: server.URL, Model: "qwen3-tts-flash", APIKey: "mock", AllowHTTP: true}, SpeechProtocol: "dashscope", Client: server.Client()}
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{create("text")}, AllowGeneration: true}, Goal: "text", Modality: "speech", Mode: "delegate", Speech: &gateway.SpeechInput{Text: "text", Voice: "Cherry", Language: "English"}, Budget: Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}
	if e := a.Repo.Create(ctx, run); e != nil {
		t.Fatal(e)
	}
	a.Repo.Transition(ctx, run.ID, Running, "")
	for i := 0; i < 2; i++ {
		out, e := a.ExecuteStep(ctx, StepInput{run.ID, 1})
		if e != nil || out.Outcome != "unknown_outcome" {
			t.Fatal(out, e)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("unknown POST repeated")
	}
}
func TestBriefUnsupportedReferenceIsExplicit(t *testing.T) {
	repo := &Repository{}
	run := Run{Modality: "image", Brief: &domain.BriefInputSnapshot{Ready: true, References: []domain.Row{{"bindingId": "image-binding", "spec": domain.ReferenceSpec{Role: "style", Range: domain.ReferenceRange{Kind: "whole"}}}}}}
	e := repo.checkBrief(context.Background(), run)
	if e == nil || !strings.Contains(e.Error(), "CONTROL_UNSUPPORTED") || !strings.Contains(e.Error(), "image-binding") {
		t.Fatal(e)
	}
}
