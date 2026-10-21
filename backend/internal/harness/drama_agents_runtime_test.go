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

	"orafo/internal/drama"
	"orafo/internal/gateway"
)

func dramaRuntimeFixture() (Run, DramaTaskBinding) {
	digest := strings.Repeat("a", 64)
	source := dramaBlockRead{ScriptRefID: "script-1", ScriptRevision: 3, DocumentDigest: digest, Blocks: []dramaScriptBlock{{BlockID: "b1", Kind: "action", SceneID: "sc1", Text: "林青把钥匙放到桌上。"}, {BlockID: "b2", Kind: "dialogue", SceneID: "sc1", Text: "钥匙在这里。"}, {BlockID: "b3", Kind: "action", SceneID: "sc1", Text: "对方没有伸手。"}}, SceneIDs: []string{"sc1"}, Coverage: dramaReadCoverage{ReadReceiptID: "frozen-index", Complete: true, CoveredIDs: []string{"b1", "b2", "b3"}, OmittedIDs: []string{}}}
	binding := DramaTaskBinding{TaskID: "task-1", Generation: 1, RoleID: "script_reviewer", RoleRevision: 1, TaskType: "script.audit", InputDigest: digest, Manifest: marshal(map[string]any{"anchors": []any{}, "evidence": []any{}, "readReceipts": []any{}}), Resources: []DramaFrozenResource{{InputRefID: "script-1", Kind: "script_document", ID: "script-1", Revision: 3, Digest: digest, Data: marshal(source)}}, Limits: map[string]int{"maxContextBytes": 100000, "inputTokenLimit": 100000, "maxContextItems": 20, "maxModelSteps": 3, "maxToolCalls": 6}}
	run := Run{ID: "run-1", Goal: "检查这一场的因果和行动", Modality: "text", Mode: "discuss", Budget: Budget{MaxSteps: 3, MaxOutputTokens: 4000}, Scope: Scope{AllowedTools: []string{"drama.script.revision.read", "drama.review.findings.submit"}}, ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: drama.Profile, SourceDigest: digest}}
	return run, binding
}

func TestDramaRuntimeFrozenPagingRequiresOriginalIssuedCursor(t *testing.T) {
	_, binding := dramaRuntimeFixture()
	first, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "script-1", MaxBlocks: 1}, "read-call-1", nil)
	if err != nil || first.NextCursor == nil || first.Coverage.Complete || len(first.Blocks) != 1 || first.Blocks[0].BlockID != "b1" {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	if _, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "script-1", Cursor: *first.NextCursor}, "read-call-2", nil); err == nil {
		t.Fatal("unpersisted issued cursor accepted")
	}
	second, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "script-1", Cursor: *first.NextCursor}, "read-call-2", []json.RawMessage{marshal(first)})
	if err != nil || !second.Coverage.Complete || second.NextCursor != nil || len(second.Blocks) != 2 || second.Blocks[0].BlockID != "b2" {
		t.Fatalf("second=%+v err=%v", second, err)
	}
	single, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "script-1", BlockIDs: []string{"b1"}}, "selected", nil)
	if err != nil || len(single.Blocks) != 1 {
		t.Fatalf("selected scope leaked blocks: %+v %v", single, err)
	}
	if _, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "other"}, "cross-resource", nil); err == nil {
		t.Fatal("arbitrary input accepted")
	}
	if _, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "script-1", Cursor: *first.NextCursor, BlockIDs: []string{"b2"}}, "changed-selection", []json.RawMessage{marshal(first)}); err == nil {
		t.Fatal("cursor changed scope")
	}
}

func dramaRuntimeReview(read dramaBlockRead) json.RawMessage {
	return marshal(map[string]any{"reviewedRefId": "script-1", "reviewScope": map[string]any{"episodeIds": []string{}, "sceneIds": []string{"sc1"}, "blockIds": []string{"b1", "b2", "b3"}}, "coverage": map[string]any{"readReceiptIds": []string{read.Coverage.ReadReceiptID}, "omittedTargets": []string{}}, "criteria": []any{map[string]any{"criterion": "causality", "outcome": "supported", "anchorIds": []string{"b1"}, "explanation": "先放下钥匙，再说明位置，对方的反应有可见动作。"}}, "findings": []any{}, "resolvedFindingIds": []string{}, "unresolved": []string{}})
}

func TestDramaRuntimeEvidenceCannotSubstituteAnotherSource(t *testing.T) {
	_, binding := dramaRuntimeFixture()
	read, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "script-1"}, "read-all", nil)
	if err != nil {
		t.Fatal(err)
	}
	payload := dramaRuntimeReview(read)
	if err := validateDramaEvidence(binding, payload, []json.RawMessage{marshal(read)}); err != nil {
		t.Fatal(err)
	}
	if err := validateDramaEvidence(binding, payload, nil); err == nil {
		t.Fatal("metadata/index was treated as actual reading")
	}
	writer := binding
	writer.RoleID = "episode_writer"
	writer.TaskType = "episode.draft"
	if err := validateDramaEvidence(writer, marshal(map[string]any{"baseRefId": "script-1", "mode": "patch", "blocks": []any{}, "patches": []any{}}), []json.RawMessage{marshal(read)}); err == nil {
		t.Fatal("draft task consumed a patch payload")
	}
	writer.TaskType = "episode.revise"
	if err := validateDramaEvidence(writer, marshal(map[string]any{"baseRefId": "script-1", "mode": "create", "blocks": []any{}, "patches": []any{}}), []json.RawMessage{marshal(read)}); err == nil {
		t.Fatal("revision task consumed a full draft payload")
	}
	if err := validateDramaEvidence(writer, marshal(map[string]any{"baseRefId": "script-1", "mode": "patch", "blocks": []any{}, "patches": []any{map[string]any{"blockId": "b1", "expectedContentRevision": 4}}}), []json.RawMessage{marshal(read)}); err == nil {
		t.Fatal("patch expected revision differs from frozen base")
	}
	partial, _ := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "script-1", MaxBlocks: 1}, "partial", nil)
	if err := validateDramaEvidence(binding, payload, []json.RawMessage{marshal(partial)}); err == nil {
		t.Fatal("partial read treated as whole script")
	}
	other := binding.Resources[0]
	other.InputRefID = "candidate-script"
	other.ID = "candidate-1"
	other.Kind = "candidate_script"
	var candidate dramaBlockRead
	_ = json.Unmarshal(other.Data, &candidate)
	candidate.ScriptRefID = "candidate-1"
	candidate.DocumentDigest = strings.Repeat("b", 64)
	other.Data = marshal(candidate)
	binding.Resources = append(binding.Resources, other)
	if err := validateDramaEvidence(binding, payload, []json.RawMessage{marshal(read)}); err == nil {
		t.Fatal("same block ids covered a different candidate source")
	}
}

func TestDramaRuntimeCompilerIsFixedAndBoundsTheEntireRequest(t *testing.T) {
	run, binding := dramaRuntimeFixture()
	render, err := compileDramaAgentPrompt(run, binding, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(marshal(render.Messages)), "林青把钥匙") {
		t.Fatal("unread prose was silently substituted for a tool read")
	}
	if strings.Contains(string(marshal(render.Messages)), "session history") {
		t.Fatal("unrelated history compiled")
	}
	tiny := binding
	tiny.Limits = map[string]int{"maxContextBytes": 1, "inputTokenLimit": 1, "maxContextItems": 20}
	if _, err := compileDramaAgentPrompt(run, tiny, nil); err == nil {
		t.Fatal("oversized required schema/context silently truncated")
	}
	unsafe := run
	unsafe.Scope.AllowGeneration = true
	if _, err := compileDramaAgentPrompt(unsafe, binding, nil); err == nil {
		t.Fatal("media permission accepted")
	}
	tools, err := dramaAgentSchemas(binding.TaskType, run.Scope)
	if err != nil || len(tools) != 2 {
		t.Fatalf("tools=%v err=%v", tools, err)
	}
	if strings.Contains(string(marshal(tools)), `"$ref"`) || strings.Contains(string(marshal(tools)), "provider") {
		t.Fatal("unresolved schemas or provider dispatch exposed")
	}
}

func TestDramaRuntimeReviewAnchorsStayInSelectedCandidate(t *testing.T) {
	_, binding := dramaRuntimeFixture()
	base, _ := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "script-1"}, "base-read", nil)
	candidate := dramaBlockRead{ScriptRefID: "candidate-1", ScriptRevision: 1, DocumentDigest: strings.Repeat("b", 64), Blocks: []dramaScriptBlock{{BlockID: "c1", Kind: "action", SceneID: "sc1", Text: "她拆开信封，手停了一下。"}}, SceneIDs: []string{"sc1"}, Coverage: dramaReadCoverage{ReadReceiptID: "candidate-index", Complete: true, CoveredIDs: []string{"c1"}, OmittedIDs: []string{}}}
	binding.Resources = append(binding.Resources, DramaFrozenResource{InputRefID: "candidate-script", Kind: "candidate_script", ID: "artifact-1", Revision: 1, Digest: strings.Repeat("c", 64), Data: marshal(candidate)}, DramaFrozenResource{InputRefID: "candidate-source", Kind: "production_artifact", ID: "artifact-1", Revision: 1, Digest: strings.Repeat("d", 64), Data: marshal(map[string]any{"schemaVersion": 1})})
	candidateRead, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "candidate-script"}, "candidate-read", nil)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	_ = json.Unmarshal(dramaRuntimeReview(base), &payload)
	payload["reviewedRefId"] = "candidate-source"
	payload["reviewScope"].(map[string]any)["blockIds"] = []string{"c1"}
	payload["coverage"].(map[string]any)["readReceiptIds"] = []string{base.Coverage.ReadReceiptID, candidateRead.Coverage.ReadReceiptID}
	criterion := payload["criteria"].([]any)[0].(map[string]any)
	criterion["anchorIds"] = []string{"c1"}
	receipts := []json.RawMessage{marshal(base), marshal(candidateRead)}
	if err := validateDramaEvidence(binding, marshal(payload), receipts); err != nil {
		t.Fatal(err)
	}
	criterion["anchorIds"] = []string{"b1"}
	if err := validateDramaEvidence(binding, marshal(payload), receipts); err == nil {
		t.Fatal("base-only anchor accepted as evidence about selected candidate")
	}
}

// This is a real local HTTP provider protocol test, not a creative-quality or
// durable Production test. Database/outbox replay is exercised separately.
func TestDramaRuntimeLocalProviderReadThenBoundRoleResult(t *testing.T) {
	run, binding := dramaRuntimeFixture()
	read, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "script-1"}, "call-read", nil)
	if err != nil {
		t.Fatal(err)
	}
	roleResult := marshal(drama.RoleResult{SchemaVersion: 1, TaskType: binding.TaskType, InputDigest: binding.InputDigest, Payload: dramaRuntimeReview(read), Unresolved: []string{}})
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var wire struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []any             `json:"tools"`
		}
		if json.NewDecoder(r.Body).Decode(&wire) != nil || len(wire.Tools) != 2 {
			t.Error("missing exact task tools")
		}
		n := calls.Add(1)
		if n == 1 {
			fmt.Fprint(w, `{"id":"fixture-first","choices":[{"message":{"content":"","tool_calls":[{"id":"call-read","type":"function","function":{"name":"drama_script_revision_read","arguments":"{\"inputRefId\":\"script-1\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
			return
		}
		last := wire.Messages[len(wire.Messages)-1]
		if last.Role != "tool" || last.ToolCallID != "call-read" || !strings.Contains(last.Content, "林青把钥匙") {
			t.Error("original source read receipt missing from second model step")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "fixture-final", "choices": []any{map[string]any{"message": map[string]any{"content": string(roleResult)}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 15, "completion_tokens": 8}})
	}))
	defer server.Close()
	t.Setenv("ORAFO_TEXT_ENDPOINT", server.URL)
	t.Setenv("ORAFO_TEXT_MODEL", "explicit-drama-local-fixture")
	t.Setenv("ORAFO_TEXT_API_KEY", "explicit-local-test-only")
	t.Setenv("ORAFO_TEXT_THINKING", "")
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	g := gateway.FromEnv()
	render, err := compileDramaAgentPrompt(run, binding, nil)
	if err != nil {
		t.Fatal(err)
	}
	tools, _ := dramaAgentSchemas(binding.TaskType, run.Scope)
	first, err := g.Generate(context.Background(), gateway.Request{OperationID: "fixture-step-1", Modality: "text", Count: 1, MaxOutputTokens: 1000, Messages: render.Messages, Tools: tools})
	if err != nil || len(first.ToolCalls) != 1 {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	history := []gateway.Message{{Role: "assistant", ToolCalls: first.ToolCalls}, {Role: "tool", ToolCallID: first.ToolCalls[0].ID, Content: string(marshal(read))}}
	render, err = compileDramaAgentPrompt(run, binding, history)
	if err != nil {
		t.Fatal(err)
	}
	final, err := g.Generate(context.Background(), gateway.Request{OperationID: "fixture-step-2", Modality: "text", Count: 1, MaxOutputTokens: 1000, Messages: render.Messages, Tools: tools})
	if err != nil || calls.Load() != 2 || drama.ValidatePayload(binding.TaskType, []byte(final.Text)) != nil {
		t.Fatalf("final=%+v err=%v", final, err)
	}
	step := attemptStep(Attempt{Status: "succeeded", Step: 2, Result: gateway.Result{Outcome: "drama_agent_candidate", Text: final.Text}})
	if step.Outcome != "completed" {
		t.Fatalf("final candidate did not stop bounded loop: %+v", step)
	}
}
