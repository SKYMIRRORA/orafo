package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

const professionalMemoryCanary = "PROFESSIONAL-ORIGINAL-SOFT-MEMORY-CANARY"

type professionalContextFixture struct {
	a         *Activities
	store     *data.Store
	principal data.Principal
	scope     Scope
	meme      data.KnowledgeMeme
	note      DramaMemoryCommandReceipt
	prepared  DramaPrepared
	admitted  DramaAdmissionReceipt
	dispatch  ProductionDispatch
}

func professionalContextAdmit(t *testing.T, provider *httptest.Server) professionalContextFixture {
	t.Helper()
	a, store, principal, project, create := productionFixture(t)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "MiniMax-M3", APIKey: "synthetic-loopback-only", AllowHTTP: true}, Client: provider.Client()}
	_, route, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	professionalContextPublish(t, store, principal, "producer")
	target := create("保持这个专业来源原文，不把参考输入当已采用事实。")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	meme := dramaKnowledgeGrant(t, store, principal)
	note, memory, knowledge := professionalContextSelect(t, a, scope, target, "professional.producer", professionalMemoryCanary, meme)
	in := dramaE2EPrepare(target, "professional.producer")
	in.Goal, in.MemoryRetrieval, in.KnowledgePreview = "tone", &memory.Selection.Pin, &knowledge.Selection.Pin
	prepared, err := a.Repo.PrepareDrama(context.Background(), scope, in, route)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, route)
	tick, err := a.ProductionReconcile(context.Background(), ProductionTickInput{PlanID: admitted.PlanID})
	if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != admitted.RunID {
		t.Fatal("original professional dispatch", tick, err)
	}
	if _, err = a.Repo.Transition(context.Background(), admitted.RunID, Running, "professional confirmed-context protocol fixture"); err != nil {
		t.Fatal(err)
	}
	return professionalContextFixture{a, store, principal, scope, meme, note, prepared, admitted, tick.Dispatch[0]}
}

func (f professionalContextFixture) withdrawKnowledge(t *testing.T) {
	t.Helper()
	_, err := f.store.KnowledgeModelInputCommand(context.Background(), f.principal, f.meme.ID, data.KnowledgeModelInputCommand{CommandID: uuid.NewString(), Action: "withdraw", ExpectedRevision: f.meme.Revision, ExpectedPermissionRevision: f.meme.ModelInputPermission.Revision})
	if err != nil {
		t.Fatal(err)
	}
}

func (f professionalContextFixture) memoryStatus(t *testing.T, action string) {
	t.Helper()
	_, err := f.a.Repo.ExecuteDramaMemoryCommand(context.Background(), f.scope, DramaMemoryCommandRequest{CommandID: uuid.NewString(), ProjectID: f.scope.ProjectID, BranchID: f.scope.BranchID, TargetObjectID: f.scope.ObjectIDs[0], Action: action, MemoryID: f.note.MemoryID, ExpectedRevision: f.note.Revision})
	if err != nil {
		t.Fatal(err)
	}
}

func TestProfessionalContextPGChangedDuringMeterNeverDispatches(t *testing.T) {
	for _, mutation := range []string{"knowledge_withdraw", "memory_disable", "memory_forget"} {
		t.Run(mutation, func(t *testing.T) {
			var calls atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				http.Error(w, "must not dispatch stale professional context", 500)
			}))
			defer provider.Close()
			f := professionalContextAdmit(t, provider)
			meter := &councilRevokingMeter{revoke: func() {
				if mutation == "knowledge_withdraw" {
					f.withdrawKnowledge(t)
				} else {
					f.memoryStatus(t, strings.TrimPrefix(mutation, "memory_"))
				}
			}}
			f.a.Meter = meter
			result, err := f.a.ExecuteStep(context.Background(), StepInput{RunID: f.admitted.RunID, Step: 1})
			if err != nil || result.Outcome != "failed" || calls.Load() != 0 || meter.released != 1 || meter.ended != 1 {
				t.Fatal("Meter wait bypassed original professional context fence", result, err, calls.Load(), meter)
			}
			op := f.admitted.RunID + "-step-0001"
			attempt, err := f.a.Repo.Attempt(context.Background(), op)
			if err != nil || attempt.OperationID != op || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
				t.Fatal("original undispatched attempt not settled", attempt, err)
			}
			var budget string
			var input, output int64
			if err = f.store.Pool.QueryRow(context.Background(), `SELECT status,actual_input_tokens,actual_output_tokens FROM runtime_budget WHERE operation_id=$1`, op).Scan(&budget, &input, &output); err != nil || budget != "settled" || input != 0 || output != 0 {
				t.Fatal("undispatched professional attempt retained usage", budget, input, output, err)
			}
			if mutation == "knowledge_withdraw" {
				assertDramaMemoryInflightBodyAbsent(t, f.a, f.admitted.RunID, f.meme.Summary)
			} else if mutation == "memory_forget" {
				assertDramaMemoryInflightBodyAbsent(t, f.a, f.admitted.RunID, professionalMemoryCanary)
			}
		})
	}
}

func TestProfessionalContextPGWithdrawAndForgetKeepOriginalUnknown(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Messages []gateway.Message }
		if json.NewDecoder(r.Body).Decode(&input) != nil || !strings.Contains(string(marshal(input.Messages)), professionalMemoryCanary) || !strings.Contains(string(marshal(input.Messages)), dramaKnowledgeRuntimeCanary) {
			t.Error("unknown professional request lacked the original double context")
			http.Error(w, "wrong input", 400)
			return
		}
		calls.Add(1)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}))
	defer provider.Close()
	f := professionalContextAdmit(t, provider)
	ctx := context.Background()
	first, err := f.a.ExecuteStep(ctx, StepInput{RunID: f.admitted.RunID, Step: 1})
	if err != nil || first.Outcome != "unknown_outcome" || calls.Load() != 1 {
		t.Fatal("original professional request must be uncertain", first, err, calls.Load())
	}
	op := f.admitted.RunID + "-step-0001"
	original, err := f.a.Repo.Attempt(ctx, op)
	if err != nil || original.Status != "unknown_outcome" {
		t.Fatal(original, err)
	}
	for _, mutation := range []func(*testing.T){f.withdrawKnowledge, func(t *testing.T) { f.memoryStatus(t, "forget") }} {
		mutation(t)
		for i := 0; i < 2; i++ {
			recovered, err := f.a.ExecuteStep(ctx, StepInput{RunID: f.admitted.RunID, Step: 1})
			if err != nil || recovered.Outcome != "unknown_outcome" || calls.Load() != 1 {
				t.Fatal("context erasure replaced or resent the original professional unknown", recovered, err, calls.Load())
			}
		}
	}
	after, err := f.a.Repo.Attempt(ctx, op)
	if err != nil || after.OperationID != original.OperationID || after.RunID != original.RunID || after.Status != original.Status {
		t.Fatal("original unknown identity/status changed", after, err)
	}
	var attempts int
	var budget string
	if err = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),status FROM runtime_budget WHERE operation_id=$2`, f.admitted.RunID, op).Scan(&attempts, &budget); err != nil || attempts != 1 || budget != "pending_reconciliation" {
		t.Fatal("unknown reservation or attempt count changed", attempts, budget, err)
	}
	assertDramaMemoryInflightBodyAbsent(t, f.a, f.admitted.RunID, professionalMemoryCanary)
	assertDramaMemoryInflightBodyAbsent(t, f.a, f.admitted.RunID, f.meme.Summary)
	memories, err := f.a.Repo.DramaMemoryUsage(ctx, f.scope, f.admitted.PlanID, f.admitted.TaskID, f.admitted.Generation)
	if err != nil || !memories.MemoryPayloadDeleted || len(memories.Usages) != 1 || len(memories.Usages[0].Pins) != 1 || len(memories.Usages[0].MemoryIDs) != 1 || memories.Usages[0].MemoryIDs[0] != f.note.MemoryID {
		t.Fatal("forgotten professional memory actual-use identities lost", memories, err)
	}
	knowledge, err := f.a.Repo.DramaKnowledgeUsage(ctx, f.scope, f.admitted.PlanID, f.admitted.TaskID, f.admitted.Generation)
	if err != nil || !knowledge.KnowledgePayloadDeleted || len(knowledge.Usages) != 1 || len(knowledge.Usages[0].Selections) != 1 || len(knowledge.Usages[0].KnowledgeIDs) != 1 || knowledge.Usages[0].KnowledgeIDs[0] != f.meme.ID {
		t.Fatal("withdrawn professional knowledge actual-use identities lost", knowledge, err)
	}
}
