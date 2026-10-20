package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

func TestAutomaticMemoryGoalQueryBudgetsUnicodeWithoutChangingLegacyIdentity(t *testing.T) {
	scope := Scope{WorkspaceID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString(), ActorID: uuid.NewString(), ObjectIDs: []string{uuid.NewString()}}
	for _, goal := range []string{"tone", strings.Repeat("界", 4000), strings.Repeat("🎬", 4000)} {
		q := defaultMemoryQuery(scope, "run:original:step:1", goal)
		wantID := uuid.NewSHA1(uuid.NameSpaceOID, marshal([]string{"orafo-memory-v1", scope.WorkspaceID, scope.ProjectID, scope.ActorID, "run:original:step:1"})).String()
		if q.Query != goal || q.ID != wantID {
			t.Fatal("legacy query bytes or immutable identity changed")
		}
		if err := validateMemoryRetrievalInput(q); err != nil {
			t.Fatal(err)
		}
	}
	goal := "KEEP_INITIAL_BRIEF\n" + strings.Repeat("修正🎬界", 2000) + "\nKEEP_FINAL_DIAGNOSTIC"
	q := defaultMemoryQuery(scope, "run:original:step:1", goal)
	if utf8.RuneCountInString(q.Query) != 4000 || !utf8.ValidString(q.Query) || !strings.HasPrefix(q.Query, "KEEP_INITIAL_BRIEF") || !strings.HasSuffix(q.Query, "KEEP_FINAL_DIAGNOSTIC") || !strings.Contains(q.Query, imageHash([]byte(goal))) {
		t.Fatal("bounded deterministic head/tail/full-goal proof missing")
	}
	if err := validateMemoryRetrievalInput(q); err != nil {
		t.Fatal(err)
	}
	if replay := defaultMemoryQuery(scope, "run:original:step:1", goal); string(marshal(replay)) != string(marshal(q)) {
		t.Fatal("same original request did not replay exactly")
	}
	changed := []rune(goal)
	changed[len(changed)/2] = '变'
	other := defaultMemoryQuery(scope, "run:original:step:1", string(changed))
	if other.ID != q.ID || other.Query == q.Query {
		t.Fatal("omitted middle mutation became invisible to immutable request hash")
	}
	explicit := q
	explicit.Query = strings.Repeat("🎬", 4001)
	if validateMemoryRetrievalInput(explicit) == nil {
		t.Fatal("public query limit was relaxed")
	}
}

func TestLongGoalMemoryProjectionHTTPReplayAndActualProviderGoal(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	memoryTestCreate(t, f.a.Repo, f.scope, "tone", "保持安静叙事", nil)
	goal := "完整创作要求 KEEP_INITIAL_BRIEF\n" + strings.Repeat("镜🎬", 1600) + "\nMODEL_ONLY_MIDDLE_KEEP\n" + strings.Repeat("景🎬", 1600) + "\nKEEP_FINAL_REPAIR_DIAGNOSTIC"
	if utf8.RuneCountInString(goal) <= 4000 || len(goal) > 32000 {
		t.Fatal("fixture outside real admission bounds")
	}
	var mu sync.Mutex
	var wire []gateway.Message
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		var body struct {
			Messages []gateway.Message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		mu.Lock()
		wire = append([]gateway.Message{}, body.Messages...)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"LOCAL long-goal candidate"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":5}}`))
	}))
	t.Cleanup(server.Close)
	f.a.Gateway.Text.Endpoint = server.URL
	f.a.Gateway.Client = server.Client()
	request := CreateRunRequest{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.scope.ObjectIDs[0], Goal: goal, Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 128, MaxDurationSeconds: 600}}
	if response := f.http("POST", "/runs", request); response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	run, err := f.a.Repo.Transition(ctx, request.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "completed" {
		t.Fatalf("long goal blocked before model: %+v %v", step, err)
	}
	mu.Lock()
	actualGoal, projectionLeaked := false, false
	for _, message := range wire {
		actualGoal = actualGoal || message.Content == goal
		projectionLeaked = projectionLeaked || strings.Contains(message.Content, "automatic-memory-goal-projection-v1")
	}
	mu.Unlock()
	if !actualGoal || projectionLeaked || f.calls.Load() != 1 {
		t.Fatal("bounded retrieval query replaced or truncated actual provider Goal")
	}
	q := defaultMemoryQuery(run.Scope, fmt.Sprintf("run:%s:step:1", run.ID), goal)
	q.RunID, q.Step = run.ID, 1
	var before string
	if err := f.s.Pool.QueryRow(ctx, `SELECT payload::text FROM runtime_memory_retrievals WHERE id=$1`, q.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	var record MemoryRetrievalV1
	if json.Unmarshal([]byte(before), &record) != nil || record.Request == nil || record.Request.Query != q.Query || len(record.Selected) != 1 {
		t.Fatal("actual retrieval projection not auditable")
	}
	// Context compaction reconstructs its trusted base from the exact same
	// immutable query projection, while Compile still receives the full Goal.
	tx, err := f.s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rebuilt, err := trustedContextBaseTx(ctx, tx, run, 1, &MemoryRetrievalPinV1{ID: record.ID, Digest: record.Digest})
	_ = tx.Rollback(ctx)
	if err != nil {
		t.Fatal("compaction could not reconstruct the original projected query", err)
	}
	foundFullGoal := false
	for _, message := range rebuilt.Messages {
		foundFullGoal = foundFullGoal || message.Content == goal
	}
	if !foundFullGoal {
		t.Fatal("trusted compaction base truncated actual Goal")
	}
	// Original HTTP request and original ExecuteStep can be read/replayed but
	// do not create another retrieval row, attempt, or provider request.
	if response := f.http("POST", "/runs", request); response.Code != 202 {
		t.Fatal("original create replay", response.Code, response.Body.String())
	}
	if result, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || result.Outcome != "completed" {
		t.Fatal(result, err)
	}
	if _, _, err := f.a.Repo.RetrieveStepMemories(ctx, run, 1); err != nil {
		t.Fatal(err)
	}
	var after string
	var rows, attempts int
	if err := f.s.Pool.QueryRow(ctx, `SELECT payload::text FROM runtime_memory_retrievals WHERE id=$1`, q.ID).Scan(&after); err != nil || before != after {
		t.Fatal("original retrieval replaced", err)
	}
	_ = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_memory_retrievals WHERE run_id=$1`, run.ID).Scan(&rows)
	_ = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts)
	if rows != 1 || attempts != 1 || f.calls.Load() != 1 {
		t.Fatalf("replay dispatched: retrieval=%d attempts=%d provider=%d", rows, attempts, f.calls.Load())
	}
	saved, err := f.a.Repo.Get(ctx, run.ID)
	if err != nil || saved.Goal != goal {
		t.Fatal("stored full audit goal changed", err)
	}
	// Changing only the omitted middle keeps this retrieval identity, but must
	// conflict with its immutable full-goal digest rather than reusing it.
	changed := strings.Replace(goal, "MODEL_ONLY_MIDDLE_KEEP", "MUTATED_ONLY_MIDDLE", 1)
	conflict := defaultMemoryQuery(run.Scope, fmt.Sprintf("run:%s:step:1", run.ID), changed)
	conflict.RunID, conflict.Step = run.ID, 1
	if _, err := f.a.Repo.RetrieveMemories(ctx, run.Scope, conflict); err == nil || !strings.Contains(err.Error(), "MEMORY_RETRIEVAL_CONFLICT") {
		t.Fatal("same ID changed request silently replayed", err)
	}
	request.Goal = changed
	if response := f.http("POST", "/runs", request); response.Code != 409 {
		t.Fatal("same Run ID changed goal not rejected", response.Code, response.Body.String())
	}
	// Explicit tools and the public retrieval endpoint keep the original limit.
	rawQuery := strings.Repeat("🎬", 4001)
	if _, err := f.a.Repo.RetrieveToolMemories(ctx, run, "too-large-explicit", rawQuery); err == nil || !strings.Contains(err.Error(), "MEMORY_INPUT_INVALID") {
		t.Fatal("explicit tool query silently projected", err)
	}
	external := q
	external.ID = uuid.NewString()
	external.RunID = ""
	external.Step = 0
	external.Query = rawQuery
	if response := f.http("POST", "/memory-retrievals", external); response.Code != 400 || !strings.Contains(response.Body.String(), "MEMORY_INPUT_INVALID") {
		t.Fatal("external query limit relaxed", response.Code, response.Body.String())
	}
	if f.calls.Load() != 1 {
		t.Fatal("negative checks generated another provider request")
	}
}
