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

func TestProfessionalContextPGCompletedCandidatePurgesBothSourcesWithoutRecreation(t *testing.T) {
	for _, first := range []string{"knowledge", "memory"} {
		t.Run(first+"_then_other", func(t *testing.T) {
			professionalContextCompletedCandidatePurgesBothSources(t, first)
		})
	}
}

func professionalContextCompletedCandidatePurgesBothSources(t *testing.T, first string) {
	t.Helper()
	var calls atomic.Int32
	payload := professionalPayloadFixtures(t)["producer"]
	payload["summary"] = "本次待审方案明确使用 " + professionalMemoryCanary + " 和 " + dramaKnowledgeRuntimeCanary
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Messages []gateway.Message }
		if json.NewDecoder(r.Body).Decode(&input) != nil || !strings.Contains(string(marshal(input.Messages)), professionalMemoryCanary) || !strings.Contains(string(marshal(input.Messages)), dramaKnowledgeRuntimeCanary) {
			t.Error("completed professional candidate did not consume the exact original context")
			http.Error(w, "wrong input", 400)
			return
		}
		var contract struct{ TaskType, InputDigest string }
		for _, message := range input.Messages {
			var candidate struct{ TaskType, InputDigest string }
			if message.Role == "user" && json.Unmarshal([]byte(message.Content), &candidate) == nil && candidate.TaskType != "" {
				contract = candidate
			}
		}
		if contract.TaskType != "professional.producer" {
			t.Error("wrong professional contract", contract)
			http.Error(w, "wrong task", 400)
			return
		}
		n := calls.Add(1)
		switch n {
		case 1:
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("context-read", "drama_professional_input_read", map[string]any{"inputRefId": "professional-source"})}, "")
		case 2:
			actual := canvasObservedTool(t, input.Messages, "context-read")
			var read professionalRead
			if json.Unmarshal(marshal(actual), &read) != nil || !read.Coverage.Complete || read.Coverage.ReadReceiptID == "" {
				t.Error("missing actual professional source read", actual)
				http.Error(w, "missing read", 400)
				return
			}
			payload["evidence"] = map[string]any{"sourceRefIds": []string{read.InputRefID}, "readReceiptIds": []string{read.Coverage.ReadReceiptID}}
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("context-submit", "drama_professional_producer_submit", map[string]any{"expectedInputDigest": contract.InputDigest, "payload": payload, "replacesProposalId": nil})}, "")
		case 3:
			canvasMockReply(w, n, nil, dramaE2ERoleResult(contract.TaskType, contract.InputDigest, payload))
		default:
			t.Error("completed original candidate was dispatched again", n)
			http.Error(w, "unexpected resend", 500)
		}
	}))
	defer provider.Close()
	f := professionalContextAdmit(t, provider)
	ctx := context.Background()
	var sourceBefore string
	if err := f.store.Pool.QueryRow(ctx, `SELECT md5(to_jsonb(e)::text) FROM creative_entities e WHERE id=$1`, f.scope.ObjectIDs[0]).Scan(&sourceBefore); err != nil {
		t.Fatal(err)
	}
	for step := 1; step <= 3; step++ {
		result, err := f.a.ExecuteStep(ctx, StepInput{RunID: f.admitted.RunID, Step: step})
		want := "continue"
		if step == 3 {
			want = "completed"
		}
		if err != nil || result.Outcome != want {
			t.Fatal("original completed professional candidate", step, result, err)
		}
	}
	if _, err := f.a.Repo.Transition(ctx, f.admitted.RunID, Succeeded, "original professional result complete"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.a.ProductionFinish(ctx, f.dispatch); err != nil {
		t.Fatal(err)
	}
	var report, budgetBefore string
	if err := f.store.Pool.QueryRow(ctx, `SELECT (SELECT report::text FROM production_artifacts WHERE task_id=$1 AND generation=$2),(SELECT md5(jsonb_agg(to_jsonb(b) ORDER BY operation_id)::text) FROM runtime_budget b WHERE run_id=$3)`, f.admitted.TaskID, f.admitted.Generation, f.admitted.RunID).Scan(&report, &budgetBefore); err != nil || !strings.Contains(report, professionalMemoryCanary) || !strings.Contains(report, f.meme.Summary) {
		t.Fatal("actual candidate did not retain both explicit fixture contributions", report, err)
	}
	protectedBefore := professionalContextProtectedRows(t, f)
	if first == "knowledge" {
		f.withdrawKnowledge(t)
		f.memoryStatus(t, "forget")
	} else {
		f.memoryStatus(t, "forget")
		f.withdrawKnowledge(t)
	}
	for i := 0; i < 2; i++ {
		if _, err := f.a.ProductionFinish(ctx, f.dispatch); err != nil {
			t.Fatal("original finish after erasure", err)
		}
	}
	var count, attempts int
	var sourceAfter, budgetAfter string
	if err := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_artifacts WHERE task_id=$1 AND generation=$2),(SELECT report::text FROM production_artifacts WHERE task_id=$1 AND generation=$2),(SELECT md5(to_jsonb(e)::text) FROM creative_entities e WHERE id=$3),(SELECT md5(jsonb_agg(to_jsonb(b) ORDER BY operation_id)::text) FROM runtime_budget b WHERE run_id=$4),(SELECT count(*) FROM runtime_attempts WHERE run_id=$4)`, f.admitted.TaskID, f.admitted.Generation, f.scope.ObjectIDs[0], f.admitted.RunID).Scan(&count, &report, &sourceAfter, &budgetAfter, &attempts); err != nil || count != 1 || attempts != 3 || calls.Load() != 3 || sourceAfter != sourceBefore || budgetAfter != budgetBefore || !strings.Contains(report, `"knowledgePayloadDeleted": true`) || !strings.Contains(report, `"memoryPayloadDeleted": true`) || strings.Contains(report, professionalMemoryCanary) || strings.Contains(report, f.meme.Summary) {
		t.Fatal("erased professional candidate recreated, charged, or changed canonical source", count, attempts, calls.Load(), report, sourceAfter, budgetAfter, err)
	}
	if protectedAfter := professionalContextProtectedRows(t, f); protectedAfter != protectedBefore {
		t.Fatal("source erasure changed original Run/proposal/tool/artifact identities or status", protectedBefore, protectedAfter)
	}
	var proposalCount, toolCount int
	var proposalsDeleted, toolResultsDeleted bool
	var derivativeBodies string
	if err := f.store.Pool.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2),
 (SELECT count(*) FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2),
 (SELECT bool_and(payload @> '{"payloadDeleted":true,"memoryPayloadDeleted":true,"knowledgePayloadDeleted":true}'::jsonb) FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2),
 (SELECT bool_and(status='succeeded' AND result @> '{"payloadDeleted":true,"memoryPayloadDeleted":true,"knowledgePayloadDeleted":true}'::jsonb AND request @> '{"payloadDeleted":true}'::jsonb) FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2),
 jsonb_build_array(
  (SELECT jsonb_agg(payload ORDER BY id) FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2),
  (SELECT jsonb_agg(jsonb_build_array(request,result,error) ORDER BY call_id) FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2)
 )::text`, f.admitted.TaskID, f.admitted.Generation).Scan(&proposalCount, &toolCount, &proposalsDeleted, &toolResultsDeleted, &derivativeBodies); err != nil || proposalCount != 2 || toolCount != 2 || !proposalsDeleted || !toolResultsDeleted || strings.Contains(derivativeBodies, professionalMemoryCanary) || strings.Contains(derivativeBodies, f.meme.Summary) {
		t.Fatal("original proposal/tool receipts lost dual tombstones or retained context body", proposalCount, toolCount, proposalsDeleted, toolResultsDeleted, derivativeBodies, err)
	}
	assertDramaMemoryInflightBodyAbsent(t, f.a, f.admitted.RunID, professionalMemoryCanary)
	assertDramaMemoryInflightBodyAbsent(t, f.a, f.admitted.RunID, f.meme.Summary)
	memories, err := f.a.Repo.DramaMemoryUsage(ctx, f.scope, f.admitted.PlanID, f.admitted.TaskID, f.admitted.Generation)
	if err != nil || !memories.MemoryPayloadDeleted || len(memories.Usages) != 3 {
		t.Fatal("original successful memory-use metadata lost", memories, err)
	}
	knowledge, err := f.a.Repo.DramaKnowledgeUsage(ctx, f.scope, f.admitted.PlanID, f.admitted.TaskID, f.admitted.Generation)
	if err != nil || !knowledge.KnowledgePayloadDeleted || len(knowledge.Usages) != 3 {
		t.Fatal("original successful knowledge-use metadata lost", knowledge, err)
	}
	currentMeme, err := f.store.KnowledgeMeme(ctx, f.principal, f.meme.ID)
	if err != nil || currentMeme.Summary != f.meme.Summary || currentMeme.ModelInputPermission == nil || currentMeme.ModelInputPermission.Status != "revoked" {
		t.Fatal("withdrawal must retain the original knowledge document", currentMeme.ID, err)
	}
}

// Compare original row identity/status independently of the bodies deliberately
// erased by either source. Accounting and canonical source have separate exact
// row hashes above; erasure never creates a replacement Run, receipt or artifact.
func professionalContextProtectedRows(t *testing.T, f professionalContextFixture) string {
	t.Helper()
	var raw string
	if err := f.store.Pool.QueryRow(context.Background(), `SELECT jsonb_build_array(
 (SELECT to_jsonb(r)-'data'-'result'-'updated_at' FROM runtime_runs r WHERE id=$3),
 (SELECT jsonb_agg(to_jsonb(p)-'payload' ORDER BY id) FROM drama_agent_proposals p WHERE task_id=$1 AND generation=$2),
 (SELECT jsonb_agg(to_jsonb(c)-'request'-'result'-'error' ORDER BY call_id) FROM drama_agent_tool_calls c WHERE task_id=$1 AND generation=$2),
 (SELECT jsonb_agg(to_jsonb(a)-'report' ORDER BY id) FROM production_artifacts a WHERE task_id=$1 AND generation=$2)
)::text`, f.admitted.TaskID, f.admitted.Generation, f.admitted.RunID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return raw
}
