package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

func TestVideoRetrievalTimeoutDurablySettlesBeforeParentDeadline(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	outer, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var posts atomic.Int32
	var providerTerminal atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"task_id": "slow-original"})
			return
		}
		status := "running"
		if providerTerminal.Load() {
			status = "failed"
		}
		json.NewEncoder(w).Encode(map[string]any{"task": map[string]any{"id": "slow-original", "status": status}})
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Video: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-H3", APIKey: "fixture-only", AllowHTTP: true}, VideoProtocol: "minimax", Client: server.Client(), PollInterval: time.Millisecond, VideoRetrievalTimeout: 40 * time.Millisecond}
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{create("slow video")}, AllowGeneration: true}, Goal: "slow video", Mode: "delegate", Modality: "video", Video: &gateway.VideoInput{DurationSeconds: 5, Resolution: "768P", Ratio: "16:9"}, Budget: Budget{MaxSteps: 1, MaxVideos: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}
	if err := a.Repo.Create(outer, run); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Repo.Transition(outer, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	result, err := a.ExecuteStep(outer, StepInput{run.ID, 1})
	if err != nil || result.Outcome != "requires_input" || !strings.Contains(result.Reason, "PROVIDER_RETRIEVAL_PENDING") || outer.Err() != nil {
		t.Fatalf("failed to persist pending receipt with live parent: %+v %v outer=%v", result, err, outer.Err())
	}
	op := fmt.Sprintf("%s-step-%04d", run.ID, 1)
	attempt, err := a.Repo.Attempt(outer, op)
	if err != nil || attempt.Status != "accepted_pending" || attempt.Result.ProviderJob == nil || attempt.Result.ProviderJob.ID != "slow-original" {
		t.Fatal("original receipt not durable", err)
	}
	var budget string
	if err := store.Pool.QueryRow(outer, `SELECT status FROM runtime_budget WHERE operation_id=$1`, op).Scan(&budget); err != nil || budget != "pending_retrieval" {
		t.Fatal("budget lost pending receipt", budget, err)
	}
	// A later explicit continuation retrieves the original task, including a
	// provider-confirmed failure; it never authorizes a second generation POST.
	providerTerminal.Store(true)
	result, err = a.ExecuteStep(outer, StepInput{run.ID, 1})
	if err != nil || result.Outcome != "failed" || posts.Load() != 1 {
		t.Fatalf("retrieval redispatched or lost result: %+v %v posts=%d", result, err, posts.Load())
	}
}
