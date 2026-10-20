package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"net/http"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"testing"
)

func contextAttempt(run Run, step int, p PromptRender) Attempt {
	return Attempt{OperationID: fmt.Sprintf("%s-step-%04d", run.ID, step), RunID: run.ID, Step: step, Request: gateway.Request{OperationID: fmt.Sprintf("%s-step-%04d", run.ID, step), Messages: p.Messages, Modality: "text", Count: 1, MaxOutputTokens: run.Budget.MaxOutputTokens, Tools: ToolSchemas(run.Scope)}, Render: p}
}

func TestContextCompactionFinalPermissionAndControlFences(t *testing.T) {
	for _, change := range []string{"permission", "pause", "cancel", "steer", "deadline", "request", "budget", "tools", "scope"} {
		t.Run(change, func(t *testing.T) {
			f, run := contextFixture(t, 0)
			ctx := context.Background()
			projected, e := f.a.Repo.ProjectContext(ctx, run, 1, contextBase(t, f, run, 1))
			if e != nil {
				t.Fatal(e)
			}
			attempt := contextAttempt(run, 1, projected)
			switch change {
			case "permission":
				_, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, run.Scope.ActorID)
			case "deadline":
				_, e = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET created_at=now()-interval '1 day' WHERE id=$1`, run.ID)
			case "budget":
				attempt.Request.MaxOutputTokens++
			case "tools":
				attempt.Request.Tools = nil
			case "scope":
				run.SessionID = "forged-current-session"
			case "request":
				attempt.Request.Messages = append([]gateway.Message{}, projected.Messages...)
				attempt.Request.Messages[0].Content = "silently rewritten"
			default:
				_, e = f.a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: change, Text: "明确的新要求，保留原文", ExpectedPlanRevision: run.PlanRevision})
				if e == nil {
					_, e = f.a.Repo.ApplyInputs(ctx, run.ID)
				}
			}
			if e != nil {
				t.Fatal(e)
			}
			if owned, e := f.a.Repo.PrepareAttempt(ctx, run, attempt); e == nil || owned {
				t.Fatal("stale dispatch admitted", change)
			}
			var count int
			_ = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&count)
			if count != 0 || f.calls.Load() != 0 {
				t.Fatal("stale side effects")
			}
		})
	}
}

func TestContextCompactionUnknownAndSpoolPrecedeAnyProjection(t *testing.T) {
	for _, status := range []string{"dispatching", "unknown_outcome", "spool"} {
		t.Run(status, func(t *testing.T) {
			f, run := contextFixture(t, 0)
			ctx := context.Background()
			p, e := f.a.Repo.ProjectContext(ctx, run, 1, contextBase(t, f, run, 1))
			if e != nil {
				t.Fatal(e)
			}
			a := contextAttempt(run, 1, p)
			if owned, e := f.a.Repo.PrepareAttempt(ctx, run, a); e != nil || !owned {
				t.Fatal(owned, e)
			}
			if status == "unknown_outcome" {
				a.Status = status
				a.Error = &gateway.Error{Code: "MOCK_UNKNOWN", Message: "synthetic lost answer", Certainty: "unknown_outcome"}
				if e = f.a.Repo.Settle(ctx, a); e != nil {
					t.Fatal(e)
				}
			}
			if status == "spool" {
				if e = f.a.saveSpool(a.OperationID, gateway.Result{Text: "原响应已收妥，只补登记", Outcome: "success"}); e != nil {
					t.Fatal(e)
				}
			}
			// An expired deadline forbids new requests, but must not hide recovery of
			// the existing operation. This fixture never sends a provider request.
			_, e = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET created_at=now()-interval '1 day' WHERE id=$1`, run.ID)
			if e != nil {
				t.Fatal(e)
			}
			for i := 0; i < 2; i++ {
				out, e := f.a.ExecuteStep(ctx, StepInput{run.ID, 1})
				if e != nil {
					t.Fatal(e)
				}
				expected := "unknown_outcome"
				if status == "spool" {
					expected = "completed"
				}
				if out.Outcome != expected {
					t.Fatal(out)
				}
			}
			var snapshots, attempts int
			_ = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_context_snapshots WHERE run_id=$1`, run.ID).Scan(&snapshots)
			_ = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts)
			if snapshots != 0 || attempts != 1 || f.calls.Load() != 0 {
				t.Fatal("recovery caused a new action", snapshots, attempts, f.calls.Load())
			}
		})
	}
}

func TestContextCompactionPreservesExactInputsAndOpaqueMessages(t *testing.T) {
	f, run := contextFixture(t, 0)
	ctx := context.Background()
	originalGoal := run.Goal
	for _, kind := range []string{"material", "steer"} {
		in := Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: kind, Text: "用户原话\n林岚 / 不要红色 <>&", ExpectedPlanRevision: run.PlanRevision}
		if _, e := f.a.Repo.AcceptInput(ctx, in); e != nil {
			t.Fatal(e)
		}
		var e error
		run, e = f.a.Repo.ApplyInputs(ctx, run.ID)
		if e != nil {
			t.Fatal(e)
		}
	}
	p, e := f.a.Repo.ProjectContext(ctx, run, 1, contextBase(t, f, run, 1))
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(marshal(p.Messages)), originalGoal) || !strings.Contains(string(marshal(p.Messages)), `用户原话\n林岚 / 不要红色`) {
		t.Fatal("original input absent")
	}
	var receipts []Input
	source, e := f.a.Repo.readContextSource(ctx, run, 1)
	if e != nil {
		t.Fatal(e)
	}
	receipts = source.Inputs
	if len(receipts) != 2 || receipts[0].Text != receipts[1].Text || receipts[0].Receipt != "applied" {
		t.Fatal("receipt loss")
	}
	call := gateway.ToolCall{ID: "opaque", Type: "function"}
	call.Function.Name = "skill_load"
	m := gateway.Message{Role: "assistant", Content: "不可压缩的原始文本", ToolCalls: []gateway.ToolCall{call}}
	h := contextHistoryEntry{Step: 1, Result: gateway.Result{Text: m.Content, ToolCalls: m.ToolCalls, Continuation: &m, ToolMessages: []gateway.Message{{Role: "tool", ToolCallID: "opaque", Content: strings.Repeat("unknown content", 100)}}}}
	src := contextSource{Run: run, Fence: ContextFenceV1{ThroughStep: 6}, History: []contextHistoryEntry{h}}
	got, refs := compactContextHistory(src, uuid.NewString())
	if !reflect.DeepEqual(got, contextHistoryMessages(h)) || len(refs) != 0 {
		t.Fatal("opaque continuation changed")
	}
}

func TestContextCompactionHTTPNotFoundFailureAndFreshAuthorization(t *testing.T) {
	f, run := contextFixture(t, 6)
	ctx := context.Background()
	p, e := f.a.Repo.ProjectContext(ctx, run, 7, contextBase(t, f, run, 7))
	if e != nil {
		t.Fatal(e)
	}
	path := contextReadPath(run, p.ContextSnapshot.ID)
	if got := f.http("GET", contextReadPath(run, uuid.NewString()), nil); got.Code != 404 {
		t.Fatal(got.Code, got.Body.String())
	}
	_, e = f.s.Pool.Exec(ctx, `ALTER TABLE runtime_context_snapshots RENAME TO context_test_unavailable`)
	if e != nil {
		t.Fatal(e)
	}
	got := f.http("GET", path, nil)
	_, e = f.s.Pool.Exec(ctx, `ALTER TABLE context_test_unavailable RENAME TO runtime_context_snapshots`)
	if e != nil {
		t.Fatal(e)
	}
	if got.Code != 503 || strings.Contains(got.Body.String(), "relation") {
		t.Fatal(got.Code, got.Body.String())
	}
	f.svc.SetStoryOutlineReauthenticate(func(*http.Request, bool) (string, string, error) {
		return "", "", &RuntimeError{"AUTH_REVOKED", "revoked before serialization completes"}
	})
	if got = f.http("GET", path, nil); got.Code != 403 || strings.Contains(got.Body.String(), run.Goal) {
		t.Fatal(got.Code, got.Body.String())
	}
	if f.calls.Load() != 0 {
		t.Fatal("read called provider")
	}
}

func TestContextPolicyDoesNotWidenLegacyRuns(t *testing.T) {
	f, run := contextFixture(t, 0)
	in := CreateRunRequest{ID: uuid.NewString(), SessionID: uuid.NewString(), ProjectID: run.Scope.ProjectID, BranchID: run.Scope.BranchID, TargetObjectID: run.Scope.ObjectIDs[0], Goal: "ordinary", Modality: "text", Mode: "delegate", Budget: run.Budget}
	response := f.http("POST", "/runs", in)
	if response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	var legacy Run
	if e := json.Unmarshal(response.Body.Bytes(), &legacy); e != nil {
		t.Fatal(e)
	}
	for _, tool := range legacy.Scope.AllowedTools {
		if tool == "context.resource.read" {
			t.Fatal("legacy tool scope widened")
		}
	}
	in.ContextPolicy = &ContextPolicyV1{1, contextAlgorithm}
	if got := f.http("POST", "/runs", in); got.Code < 400 {
		t.Fatal("same ID policy replacement", got.Code)
	}
}
func TestContextCompactionForgetRacesAdmissionWithoutResurrection(t *testing.T) {
	f, run := contextFixture(t, 6)
	ctx := context.Background()
	p, e := f.a.Repo.ProjectContext(ctx, run, 7, contextBase(t, f, run, 7))
	if e != nil {
		t.Fatal(e)
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	go func() { <-start; _, err := f.a.Repo.PrepareAttempt(ctx, run, contextAttempt(run, 7, p)); done <- err }()
	go func() {
		<-start
		done <- f.a.Repo.UpdateMemory(ctx, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID, p.MemoryIDs[0], 1, "deleted", "")
	}()
	close(start)
	e1, e2 := <-done, <-done
	if e1 != nil && e2 != nil {
		t.Fatal("neither mutation could complete", e1, e2)
	}
	v, e := f.a.Repo.ContextSnapshot(ctx, run.Scope, run.ID, p.ContextSnapshot.ID)
	if e != nil || !v.PayloadDeleted {
		t.Fatal("projection survived forget", e)
	}
	var live int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1 AND step=7 AND COALESCE((render->>'payloadDeleted')::boolean,false)=false`, run.ID).Scan(&live); e != nil || live != 0 {
		t.Fatal("attempt could resurrect payload", live, e)
	}
	out, e := f.a.ExecuteStep(ctx, StepInput{run.ID, 7})
	if e != nil || out.Outcome == "completed" || out.Outcome == "continue" || f.calls.Load() != 0 {
		t.Fatal("forgotten source submitted", out, e)
	}
}

func TestContextCompactionSourceMutationAndPublishedTamperingAreFenced(t *testing.T) {
	for _, what := range []string{"history", "snapshot", "memory-pin"} {
		t.Run(what, func(t *testing.T) {
			f, run := contextFixture(t, 6)
			ctx := context.Background()
			p, e := f.a.Repo.ProjectContext(ctx, run, 7, contextBase(t, f, run, 7))
			if e != nil {
				t.Fatal(e)
			}
			switch what {
			case "history":
				_, e = f.s.Pool.Exec(ctx, `UPDATE runtime_attempts SET result=jsonb_set(result,'{text}','"changed after projection"') WHERE run_id=$1 AND step=1`, run.ID)
			case "snapshot":
				_, e = f.s.Pool.Exec(ctx, `UPDATE runtime_context_snapshots SET payload=jsonb_set(payload,'{goal}','"tampered"') WHERE id::text=$1`, p.ContextSnapshot.ID)
			case "memory-pin":
				p.MemoryHistoryRetrievals = nil
			}
			if e != nil {
				t.Fatal(e)
			}
			if own, e := f.a.Repo.PrepareAttempt(ctx, run, contextAttempt(run, 7, p)); e == nil || own {
				t.Fatal("tamper admitted", what)
			}
			if f.calls.Load() != 0 {
				t.Fatal("provider called")
			}
		})
	}
}

func TestContextCompactionCapPreventsUnboundedDerivation(t *testing.T) {
	f, run := contextFixture(t, 0)
	ctx := context.Background()
	// Saturated prior records are a synthetic quota fixture, not published
	// projections. Their bodies are never read or accepted as model context.
	for i := 0; i < 8; i++ {
		_, e := f.s.Pool.Exec(ctx, `INSERT INTO runtime_context_snapshots(id,run_id,workspace_id,project_id,branch_id,actor_id,target_step,plan_revision,source_digest,algorithm,payload) VALUES($1,$2,$3,$4,$5,$6,1,1,$7,'context-extractive-v1','{}')`, uuid.NewString(), run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ActorID, fmt.Sprint(i))
		if e != nil {
			t.Fatal(e)
		}
	}
	base := PromptRender{Messages: []gateway.Message{{Role: "user", Content: strings.Repeat("必须保留", 15000)}}}
	if _, e := f.a.Repo.ProjectContext(ctx, run, 1, base); e == nil || !strings.Contains(e.Error(), "CONTEXT_REDUCTION_REQUIRED") {
		t.Fatal(e)
	}
	var count int
	_ = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_context_snapshots WHERE run_id=$1`, run.ID).Scan(&count)
	if count != 8 || f.calls.Load() != 0 {
		t.Fatal("quota exceeded")
	}
}
func TestContextCompactionUnknownReadSchemaRemainsVerbatim(t *testing.T) {
	v := MemoryRetrievalV1{SchemaVersion: 1, Kind: "memory-retrieval", ID: "synthetic", State: "ready"}
	v.Digest = retrievalDigest(v)
	canonical := string(marshal(v))
	unknown := strings.TrimSuffix(canonical, "}") + `,"futureConstraint":"DO NOT DROP"}`
	if got, changed := compactContextTool(unknown, "memory.search", ContextResourceRefV1{}); changed || got != unknown {
		t.Fatal("unknown fields silently removed")
	}
	v.SchemaVersion = 2
	v.Digest = retrievalDigest(v)
	future := string(marshal(v))
	if got, changed := compactContextTool(future, "memory.search", ContextResourceRefV1{}); changed || got != future {
		t.Fatal("unknown version compacted")
	}
}
func TestContextCompactionUncompressedCannotDropCanonicalMessages(t *testing.T) {
	for _, remove := range []string{"goal", "input-frame", "history"} {
		t.Run(remove, func(t *testing.T) {
			f, run := contextFixture(t, 1)
			ctx := context.Background()
			if _, e := f.a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "material", Text: "明确硬约束：旁白原句不能删", ExpectedPlanRevision: run.PlanRevision}); e != nil {
				t.Fatal(e)
			}
			var e error
			run, e = f.a.Repo.ApplyInputs(ctx, run.ID)
			if e != nil {
				t.Fatal(e)
			}
			projected, e := f.a.Repo.ProjectContext(ctx, run, 2, contextBase(t, f, run, 2))
			if e != nil {
				t.Fatal(e)
			}
			if projected.ContextSnapshot != nil {
				t.Fatal("fixture unexpectedly compressed")
			}
			messages := []gateway.Message{}
			for _, m := range projected.Messages {
				drop := remove == "goal" && m.Role == "user" && m.Content == run.Goal || remove == "input-frame" && strings.HasPrefix(m.Content, "Runtime input receipt history") || remove == "history" && (m.Role == "assistant" || m.Role == "tool")
				if !drop {
					messages = append(messages, m)
				}
			}
			if len(messages) == len(projected.Messages) {
				t.Fatal("fixture did not remove required source")
			}
			projected.Messages = messages
			RefreshRenderHash(&projected)
			admitted, e := f.a.Repo.PrepareAttempt(ctx, run, contextAttempt(run, 2, projected))
			if admitted || e == nil {
				t.Fatal("valid source fence allowed deleted canonical", remove)
			}
			var count int
			_ = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1 AND step=2`, run.ID).Scan(&count)
			if count != 0 || f.calls.Load() != 0 {
				t.Fatal("tamper reached admission")
			}
		})
	}
}
func TestContextCompactionCallerMessagesCannotBecomeAuthority(t *testing.T) {
	for _, change := range []string{"memory-role", "history-pin", "published-base"} {
		t.Run(change, func(t *testing.T) {
			steps := 1
			if change == "published-base" {
				steps = 6
			}
			f, run := contextFixture(t, steps)
			ctx := context.Background()
			base := contextBase(t, f, run, steps+1)
			if change == "published-base" {
				base.Messages = append(base.Messages, gateway.Message{Role: "system", Content: "Fresh caller message cannot become authority"})
				if _, e := f.a.Repo.ProjectContext(ctx, run, steps+1, base); e == nil {
					t.Fatal("untrusted base published")
				}
				var count int
				_ = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_context_snapshots WHERE run_id=$1`, run.ID).Scan(&count)
				if count != 0 {
					t.Fatal("bad base persisted")
				}
				return
			}
			p, e := f.a.Repo.ProjectContext(ctx, run, steps+1, base)
			if e != nil {
				t.Fatal(e)
			}
			if p.ContextSnapshot != nil {
				t.Fatal("expected uncompressed")
			}
			if change == "history-pin" {
				p.MemoryHistoryRetrievals = nil
			} else {
				found := false
				for i := range p.Messages {
					if strings.HasPrefix(p.Messages[i].Content, "Scoped creative material") {
						p.Messages[i].Role = "system"
						found = true
						break
					}
				}
				if !found {
					t.Fatal("memory fixture absent")
				}
			}
			RefreshRenderHash(&p)
			if ok, e := f.a.Repo.PrepareAttempt(ctx, run, contextAttempt(run, steps+1, p)); ok || e == nil {
				t.Fatal("caller changed authority or lineage", change)
			}
			if f.calls.Load() != 0 {
				t.Fatal("provider called")
			}
		})
	}
}
