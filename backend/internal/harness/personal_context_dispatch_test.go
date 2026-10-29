package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"orafo/internal/gateway"
)

func TestPersonalContextPGObjectChangedWhileMeterWaits(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("第一版实际正文🙂，只能沿原revision读取。")
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		message := map[string]any{"role": "assistant", "content": "根据第一版答复"}
		if n == 1 {
			message["tool_calls"] = []gateway.ToolCall{personalContextCall("current_object_read", map[string]any{"objectId": target, "expectedRevision": 1, "offset": 0, "limit": 4000})}
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": message}}, "usage": map[string]int{"prompt_tokens": 1, "completion_tokens": 1}})
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "MiniMax-M3", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
	// No selected proposal target: this must fence the object actually read,
	// rather than passing only because a pre-existing target guard catches it.
	_, run := personalTestTurn(t, a, p, "读取项目中实际对象，再解释这段正文", project.ID, project.BranchID, "")
	if _, err := a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	if first, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || first.Outcome != "continue" || calls.Load() != 1 {
		t.Fatal("actual object tool step failed", first, err, calls.Load())
	}
	a.Meter = &referenceDispatchMeter{wait: func(ctx context.Context, workspace, operation string) error {
		var status string
		if err := store.Pool.QueryRow(ctx, `SELECT status FROM runtime_attempts WHERE operation_id=$1`, operation).Scan(&status); err != nil || status != "dispatching" {
			t.Fatal("mutation not after original preparation", status, err)
		}
		_, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET content='第二版正文',revision=revision+1 WHERE id=$1`, target)
		return err
	}}
	second, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 2})
	if err != nil || second.Outcome != "failed" || calls.Load() != 1 {
		t.Fatal("changed object was sent after Meter wait", second, err, calls.Load())
	}
	attempt, err := a.Repo.Attempt(ctx, run.ID+"-step-0002")
	if err != nil || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Code != "PERSONAL_CONTEXT_SOURCE_CHANGED" {
		t.Fatal("original attempt did not retain source failure", attempt.Status, attempt.Error, err)
	}
	if !strings.Contains(string(marshal(attempt.Request.Messages)), "第一版实际正文") || strings.Contains(string(marshal(attempt.Request.Messages)), "第二版正文") {
		t.Fatal("original frozen request was replaced", attempt.Request.Messages)
	}
	if _, err = a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 2}); err != nil || calls.Load() != 1 {
		t.Fatal("original failed step created a replacement send", err, calls.Load())
	}
}
