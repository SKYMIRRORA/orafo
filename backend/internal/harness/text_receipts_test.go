package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"orafo/internal/gateway"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPostgresFailedTextReceiptPersistsWithoutResendOrCandidate(t *testing.T) {
	for _, tc := range []struct {
		name, content, finish, usage, code, outcome, certainty string
		input, output                                          int
	}{
		{"empty", "", "stop", `,"usage":{"prompt_tokens":19,"completion_tokens":32}`, "OUTPUT_EMPTY", "confirmed_failed", "reported", 19, 32},
		{"length", "", "length", `,"usage":{"prompt_tokens":19,"completion_tokens":32}`, "OUTPUT_INCOMPLETE", "confirmed_incomplete", "reported", 19, 32},
		{"unfinished reasoning", "<think>EXPLICIT MOCK PLANNING", "length", `,"usage":{"prompt_tokens":19,"completion_tokens":32}`, "OUTPUT_INCOMPLETE", "confirmed_incomplete", "reported", 19, 32},
		{"unreported", "", "stop", "", "OUTPUT_EMPTY", "confirmed_failed", "unreported", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testRepository(t)
			ctx := context.Background()
			run := testRun(t, repo)
			if _, err := repo.Transition(ctx, run.ID, Running, ""); err != nil {
				t.Fatal(err)
			}
			var calls, sinks atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				fmt.Fprintf(w, `{"id":"mock-billable-receipt","choices":[{"message":{"role":"assistant","content":%q},"finish_reason":%q}]%s}`, tc.content, tc.finish, tc.usage)
			}))
			defer server.Close()
			a := Activities{Repo: repo, Gateway: &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-M3", APIKey: "test-only", AllowHTTP: true}, Client: server.Client()}, Authorize: func(context.Context, string, string, string) error { return nil }, SpoolRoot: t.TempDir(), Sink: func(context.Context, Run, string, gateway.Artifact) (string, error) {
				sinks.Add(1)
				return "unexpected:candidate", nil
			}}
			for replay := 0; replay < 2; replay++ {
				step, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
				if err != nil || step.Outcome != "failed" || !strings.HasPrefix(step.Reason, tc.code+":") {
					t.Fatalf("bad failed step: %+v %v", step, err)
				}
			}
			attempt, err := repo.Attempt(ctx, run.ID+"-step-0001")
			if err != nil {
				t.Fatal(err)
			}
			check := func(result gateway.Result) {
				t.Helper()
				if result.ProviderRequestID != "mock-billable-receipt" || result.FinishReason != tc.finish || result.Outcome != tc.outcome || result.UsageCertainty != tc.certainty || result.InputTokens != tc.input || result.OutputTokens != tc.output || result.Text != "" || result.Continuation != nil || len(result.ArtifactRefs) != 0 {
					t.Fatalf("receipt incorrectly projected: %+v", result)
				}
			}
			check(attempt.Result)
			if attempt.Status != "failed" || attempt.Error.Retryable || calls.Load() != 1 || sinks.Load() != 0 {
				t.Fatalf("unexpected replay/candidate: %+v calls=%d sinks=%d", attempt, calls.Load(), sinks.Load())
			}
			stored, err := repo.Get(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			check(stored.Result)
			var input, output, attemptCount int
			var budgetStatus string
			if err = repo.Pool.QueryRow(ctx, `SELECT status,actual_input_tokens,actual_output_tokens FROM runtime_budget WHERE operation_id=$1`, attempt.OperationID).Scan(&budgetStatus, &input, &output); err != nil || budgetStatus != "settled" || input != tc.input || output != tc.output {
				t.Fatalf("incorrect budget settlement: %s %d %d %v", budgetStatus, input, output, err)
			}
			if err = repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attemptCount); err != nil || attemptCount != 1 {
				t.Fatal("replay created another attempt", err)
			}
			var snapshot []byte
			if err = repo.Pool.QueryRow(ctx, `SELECT snapshot FROM runtime_checkpoints WHERE run_id=$1 AND step=1`, run.ID).Scan(&snapshot); err != nil {
				t.Fatal(err)
			}
			var receipt struct {
				Result gateway.Result `json:"result"`
			}
			if err = json.Unmarshal(snapshot, &receipt); err != nil {
				t.Fatal(err)
			}
			check(receipt.Result)
			var event []byte
			if err = repo.Pool.QueryRow(ctx, `SELECT payload FROM runtime_events WHERE run_id=$1 AND event_type='attempt.failed'`, run.ID).Scan(&event); err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(event, &receipt); err != nil {
				t.Fatal(err)
			}
			check(receipt.Result)
		})
	}
}
