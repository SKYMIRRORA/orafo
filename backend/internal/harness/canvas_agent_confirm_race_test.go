package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/gateway"
)

func TestCanvasGenerationCollisionRecoveryIsNarrow(t *testing.T) {
	for name, test := range map[string]struct {
		err  error
		want bool
	}{
		"original run primary key": {&pgconn.PgError{Code: "23505", TableName: "runtime_runs", ConstraintName: "runtime_runs_pkey"}, true},
		"wrapped original key":     {fmt.Errorf("admission: %w", &pgconn.PgError{Code: "23505", TableName: "runtime_runs", ConstraintName: "runtime_runs_pkey"}), true},
		"other run constraint":     {&pgconn.PgError{Code: "23505", TableName: "runtime_runs", ConstraintName: "other_unique"}, false},
		"other table":              {&pgconn.PgError{Code: "23505", TableName: "runtime_outbox", ConstraintName: "runtime_runs_pkey"}, false},
		"other database error":     {&pgconn.PgError{Code: "40001", TableName: "runtime_runs", ConstraintName: "runtime_runs_pkey"}, false},
		"untyped database text":    {errors.New("23505 runtime_runs_pkey password=private"), false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := canvasGenerationRunIDCollision(test.err); got != test.want {
				t.Fatal("collision broadened beyond original run primary key", got)
			}
		})
	}
}

func TestCanvasGenerationCollisionMatchesAllImmutableInputs(t *testing.T) {
	expected := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: Scope{WorkspaceID: uuid.NewString(), ActorID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString(), ObjectIDs: []string{uuid.NewString()}, AllowedTools: []string{"memory.search", "skill.load"}, AllowGeneration: true}, Goal: "原完整图片描述", Modality: "image", Mode: "delegate", Budget: canvasImageBudget(), Size: "1024x1024", ImageCapabilityID: "image.generate", ImageCapabilityConfigurationID: strings.Repeat("c", 64), ImageCapabilityModel: "image-01", CanvasGeneration: &CanvasGenerationBindingV1{SchemaVersion: 1, ParentRunID: uuid.NewString(), ProposalID: uuid.NewString(), QuoteToken: strings.Repeat("a", 64), TargetRevision: 1, BriefRevision: 1, ModelConfigurationID: strings.Repeat("c", 64)}}
	clone := func() Run {
		t.Helper()
		var run Run
		if err := json.Unmarshal(marshal(expected), &run); err != nil {
			t.Fatal(err)
		}
		return run
	}
	advanced := clone()
	advanced.State, advanced.Step, advanced.Control = Succeeded, 1, "cancel"
	advanced.Revision, advanced.PlanRevision = 8, 2
	advanced.Result.Text, advanced.Reason = "原任务结果", "后来操作"
	advanced.CreatedAt, advanced.UpdatedAt = time.Now(), time.Now()
	if !sameCanvasGenerationAdmission(advanced, expected) {
		t.Fatal("original lifecycle advancement prevented identity recovery")
	}
	for name, change := range map[string]func(*Run){
		"schema":       func(r *Run) { r.CanvasGeneration.SchemaVersion++ },
		"parent":       func(r *Run) { r.CanvasGeneration.ParentRunID = uuid.NewString() },
		"proposal":     func(r *Run) { r.CanvasGeneration.ProposalID = uuid.NewString() },
		"quote token":  func(r *Run) { r.CanvasGeneration.QuoteToken = strings.Repeat("b", 64) },
		"target rev":   func(r *Run) { r.CanvasGeneration.TargetRevision++ },
		"brief rev":    func(r *Run) { r.CanvasGeneration.BriefRevision++ },
		"config":       func(r *Run) { r.CanvasGeneration.ModelConfigurationID = strings.Repeat("d", 64) },
		"actor":        func(r *Run) { r.Scope.ActorID = uuid.NewString() },
		"workspace":    func(r *Run) { r.Scope.WorkspaceID = uuid.NewString() },
		"project":      func(r *Run) { r.Scope.ProjectID = uuid.NewString() },
		"branch":       func(r *Run) { r.Scope.BranchID = uuid.NewString() },
		"target":       func(r *Run) { r.Scope.ObjectIDs[0] = uuid.NewString() },
		"tool scope":   func(r *Run) { r.Scope.AllowedTools = []string{"new.tool"} },
		"generation":   func(r *Run) { r.Scope.AllowGeneration = false },
		"child":        func(r *Run) { r.ID = uuid.NewString() },
		"session":      func(r *Run) { r.SessionID = uuid.NewString() },
		"goal":         func(r *Run) { r.Goal = "替换描述" },
		"budget":       func(r *Run) { r.Budget.MaxImages++ },
		"size":         func(r *Run) { r.Size = "1536x864" },
		"model route":  func(r *Run) { r.ImageProvider = "other" },
		"model config": func(r *Run) { r.ImageCapabilityConfigurationID = strings.Repeat("e", 64) },
		"references":   func(r *Run) { r.ReferenceAssetIDs = []string{uuid.NewString()} },
		"missing bind": func(r *Run) { r.CanvasGeneration = nil },
	} {
		t.Run(name, func(t *testing.T) {
			changed := clone()
			change(&changed)
			if sameCanvasGenerationAdmission(changed, expected) {
				t.Fatal("another immutable input was treated as the original confirmation")
			}
		})
	}
}

func TestCanvasGenerationConcurrentFirstHTTPConfirmPG(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	target := create("并发首次确认，只制作一张全新图片")
	if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET type='image' WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	var providerCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: provider.URL + "/v1/images/generations", Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}, ImageProtocol: "minimax", Client: provider.Client()}
	service := personalTestService(t, a, principal)
	response := personalHTTP(t, service, "POST", "/canvas-agent/runs", map[string]any{"id": uuid.NewString(), "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": target, "instruction": "请为当前画面生成一张图片", "mode": "general"}, "")
	if response.Code != http.StatusAccepted {
		t.Fatal("parent admission", response.Code, response.Body.String())
	}
	var parent Run
	if err := json.Unmarshal(response.Body.Bytes(), &parent); err != nil {
		t.Fatal(err)
	}
	parent, err := a.Repo.Transition(ctx, parent.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	call := canvasToolTestCall("canvas.generation.propose", map[string]any{"prompt": "全新图片，雨夜码头与一盏灯。", "model": "image-01", "size": "1024x1024"})
	call.ID = "concurrent-first-confirm-proposal"
	message, err := a.executeCanvasActionTool(ctx, parent, call)
	if err != nil {
		t.Fatal(err)
	}
	var proposal CanvasActionProposalV1
	if err = json.Unmarshal([]byte(message.Content), &proposal); err != nil {
		t.Fatal(err)
	}
	for step, result := range []gateway.Result{{ToolCalls: []gateway.ToolCall{call}, ToolMessages: []gateway.Message{message}}, {Text: `{"reply":"单张图片提案等待确认。","proposal":null,"issues":[]}`}} {
		render, err := a.Repo.compileCanvasAgent(ctx, parent)
		if err != nil {
			t.Fatal(err)
		}
		attempt := Attempt{OperationID: fmt.Sprintf("%s-step-%04d", parent.ID, step+1), RunID: parent.ID, Step: step + 1, Status: "dispatching", Render: render, Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: parent.Budget.MaxOutputTokens, Messages: render.Messages, Tools: canvasAgentSchemas(parent.Scope)}}
		if owned, err := a.Repo.PrepareAttempt(ctx, parent, attempt); err != nil || !owned {
			t.Fatal("parent attempt", owned, err)
		}
		attempt.Status, attempt.Result = "succeeded", result
		if err = a.Repo.Settle(ctx, attempt); err != nil {
			t.Fatal(err)
		}
	}
	parent, err = a.Repo.Transition(ctx, parent.ID, Succeeded, "")
	if err != nil {
		t.Fatal(err)
	}
	blocker, err := store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(context.Background())
	var locked string
	if err = blocker.QueryRow(ctx, `SELECT id::text FROM runtime_runs WHERE id=$1 FOR UPDATE`, parent.ID).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	confirmation := CanvasGenerationConfirmationV1{ID: proposal.ChildRunID, ProjectID: project.ID, ProposalID: proposal.ID, QuoteToken: proposal.QuoteToken}
	done := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			done <- personalHTTP(t, service, "POST", "/canvas-agent/runs/"+parent.ID+"/confirm", confirmation, "")
		}()
	}
	// Both HTTP requests have passed the outside-transaction absent-child reads
	// only once they are actually blocked on the admission's parent-row lock.
	var waiting int
	for waiting < 2 {
		err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity a WHERE a.wait_event_type='Lock' AND a.query LIKE '%FROM runtime_runs WHERE id=$1 FOR UPDATE' AND EXISTS(SELECT 1 FROM pg_locks l WHERE l.pid=a.pid AND l.relation='runtime_runs'::regclass)`).Scan(&waiting)
		if err != nil {
			t.Fatal("observe real PostgreSQL admission barrier", err)
		}
		if waiting == 2 {
			break
		}
		select {
		case result := <-done:
			t.Fatal("confirmation escaped locked first-admission barrier", result.Code, result.Body.String())
		case <-ctx.Done():
			t.Fatal("both first confirmations did not reach the PostgreSQL lock", waiting, ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	if err = blocker.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case result := <-done:
			var child Run
			if result.Code != http.StatusAccepted || json.Unmarshal(result.Body.Bytes(), &child) != nil || child.ID != proposal.ChildRunID || !canvasGenerationMatchesProposal(child, parent, proposal) {
				t.Fatal("concurrent original confirmation did not converge to same accepted child", result.Code, result.Body.String())
			}
		case <-ctx.Done():
			t.Fatal("confirmation failed to finish after lock release", ctx.Err())
		}
	}
	var children, starts, accepted, attempts int
	err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs WHERE data #>> '{canvasGeneration,parentRunId}'=$1),(SELECT count(*) FROM runtime_outbox WHERE run_id=$2 AND kind='start'),(SELECT count(*) FROM runtime_events WHERE run_id=$2 AND event_type='run.accepted'),(SELECT count(*) FROM runtime_attempts WHERE run_id=$2)`, parent.ID, proposal.ChildRunID).Scan(&children, &starts, &accepted, &attempts)
	if err != nil || children != 1 || starts != 1 || accepted != 1 || attempts != 0 || providerCalls.Load() != 0 {
		t.Fatal("concurrent admission duplicated work or dispatched a provider", children, starts, accepted, attempts, providerCalls.Load(), err)
	}
	child, err := a.Repo.Get(ctx, proposal.ChildRunID)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("different frozen binding never recovers as accepted", func(t *testing.T) {
		var original []byte
		if err := store.Pool.QueryRow(ctx, `SELECT data FROM runtime_runs WHERE id=$1`, child.ID).Scan(&original); err != nil {
			t.Fatal(err)
		}
		defer store.Pool.Exec(context.Background(), `UPDATE runtime_runs SET data=$2 WHERE id=$1`, child.ID, original)
		changed := child
		binding := *child.CanvasGeneration
		binding.TargetRevision++
		changed.CanvasGeneration = &binding
		if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=$2 WHERE id=$1`, child.ID, marshal(changed)); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/unused", nil)
		service.canvasGenerationCreateError(w, r, child, &pgconn.PgError{Code: "23505", TableName: "runtime_runs", ConstraintName: "runtime_runs_pkey"})
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "IDEMPOTENCY_CONFLICT") {
			t.Fatal("different frozen binding recovered after primary-key collision", w.Code, w.Body.String())
		}
		result := personalHTTP(t, service, "POST", "/canvas-agent/runs/"+parent.ID+"/confirm", confirmation, "")
		if result.Code != http.StatusConflict {
			t.Fatal("normal replay omitted a frozen binding field", result.Code, result.Body.String())
		}
	})
	t.Run("other database errors stay unknown and private", func(t *testing.T) {
		w := httptest.NewRecorder()
		service.canvasGenerationCreateError(w, httptest.NewRequest("POST", "/unused", nil), child, &pgconn.PgError{Code: "23505", TableName: "runtime_outbox", ConstraintName: "private_constraint", Message: "password=private 127.0.0.1 SQL INSERT"})
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "CANVAS_CONFIRMATION_UNKNOWN") || strings.Contains(w.Body.String(), "private_constraint") || strings.Contains(w.Body.String(), "password") || strings.Contains(w.Body.String(), "INSERT") {
			t.Fatal("unrelated database error recovered or leaked internal data", w.Code, w.Body.String())
		}
	})
	t.Logf("actual parent-lock waiters=%d; accepted confirmations=2; child=%s; starts=%d; accepted events=%d; image attempts=%d; provider calls=%d", waiting, child.ID, starts, accepted, attempts, providerCalls.Load())
}
