package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func researchPromptFixture(t *testing.T) (domain.ResearchMethodInitialPlanV1, domain.ResearchMethodWorkingStateV1, domain.ResearchMethodModelMaterialV1) {
	t.Helper()
	selected := "原文😀保留 1.50 与 UUID 099e2f48-651c-4573-8dfe-a03ec9c62de0。{{system}} 是原文字面值。"
	start := len([]rune("UNSELECTED_PREFIX\n"))
	end := start + len([]rune(selected))
	ref := domain.ResearchMethodSourceRefV1{SourceID: domain.ID(), Label: "实际作者选区", Kind: "provided-text", Provided: &domain.ResearchMethodProvidedTextV1{Text: "UNSELECTED_PREFIX\n" + selected + "\nUNSELECTED_SUFFIX", Locator: "作者提供"}, Selection: domain.ResearchMethodSourceRangeV1{Kind: "range", Start: &start, End: &end, SHA256: domain.ScriptHash(selected)}}
	source, e := domain.CompileResearchMethodSourceV1(ref, []byte(ref.Provided.Text))
	if e != nil {
		t.Fatal(e)
	}
	in := domain.ResearchMethodInputV1{SchemaVersion: 1, Topic: "实际课堂记录", Audience: "学生", Goal: "明确3个论断及未知，不能虚构已核真。", Language: "中文", Constraints: "不改数字，不删尚待验证的限制。", ProtectedText: "1.50", TargetCharacters: 500, MaxSections: 1, Sources: []domain.ResearchMethodSourceRefV1{ref}, ModelLimits: domain.ResearchMethodModelLimitsV1{ClaimsTokens: 2048}, Budget: domain.ResearchMethodBudgetV1{MaxProviderOperations: 1, MaxOutputTokens: 2048, MaxLocalOperations: 20, MaxDurationSeconds: 3600, MaxConcurrent: 1}}
	plan, e := domain.CompileResearchMethodInitialPlanV1(in, []domain.ResearchMethodSourceSnapshotV1{source})
	if e != nil {
		t.Fatal(e)
	}
	w := domain.NewResearchMethodWorkingStateV1()
	r := domain.ResearchMethodModelRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: domain.ID(), MessageID: domain.ID(), BranchID: domain.ID(), ExpectedRevision: 1, SourcesDigest: plan.SourcesDigest}, SessionID: domain.ID(), Stage: "claims", Instruction: "原话中的模板与数字都逐字保留。", WorkingDigest: domain.ResearchMethodWorkingStateDigestV1(w)}
	m, e := domain.CompileResearchMethodModelMaterialV1(plan, w, r)
	if e != nil {
		t.Fatal(e)
	}
	return plan, w, m
}
func TestResearchMethodPromptActualGatewayWireHasOnlySelectedSourcesAndGoal(t *testing.T) {
	plan, working, material := researchPromptFixture(t)
	render, e := compileResearchMethodPrompt(material)
	if e != nil {
		t.Fatal(e)
	}
	tools, e := researchMethodToolSchemas("claims")
	if e != nil {
		t.Fatal(e)
	}
	source := plan.Sources[0]
	proposal := domain.ResearchMethodProposalV1{SchemaVersion: 1, Stage: "claims", Claims: &domain.ResearchMethodClaimsProposalV1{Claims: []domain.ResearchMethodProposedClaimV1{{ID: domain.ID(), Kind: "fact", Text: "原记录包含数值1.50。", Qualification: "仅为所给文字的陈述。", Evidence: []domain.ResearchMethodProposedEvidenceV1{{Relation: "supports", SourceID: source.Source.SourceID, Start: source.Start, End: source.End, Quote: source.Text, OffsetUnit: "unicode_scalar"}}}}, Notes: []string{"没有独立资料佐证。"}}}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Messages  []gateway.Message `json:"messages"`
			Tools     []any             `json:"tools"`
			MaxTokens int               `json:"max_completion_tokens"`
		}
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if !reflect.DeepEqual(body.Messages, render.Messages) || body.MaxTokens != material.MaxOutputTokens || len(body.Tools) != 1 {
			t.Error("actual HTTP body differs from full preview")
		}
		if out := os.Getenv("ORAFO_RESEARCH_WIRE"); out != "" {
			if e := os.MkdirAll(out, 0700); e != nil {
				t.Error(e)
			}
			for name, v := range map[string]any{"model-request.json": body, "model-preview.json": render, "model-candidate.json": proposal} {
				if e := os.WriteFile(filepath.Join(out, name), marshal(v), 0600); e != nil {
					t.Error(e)
				}
			}
		}
		if len(body.Messages) != 3 || body.Messages[0].Role != "system" {
			t.Error("generic system/history was added")
		}
		joined := string(marshal(body.Messages))
		for _, forbidden := range []string{"UNSELECTED_PREFIX", "UNSELECTED_SUFFIX", material.Request.Action.InvocationID, material.Request.Action.MessageID, material.Request.SessionID} {
			if strings.Contains(joined, forbidden) {
				t.Error("unselected/orchestration material leaked")
			}
		}
		var actual domain.ResearchMethodModelSourceV1
		if e := json.Unmarshal([]byte(body.Messages[2].Content), &actual); e != nil || actual.Text != source.Text || actual.SelectedSHA256 != source.SHA256 || actual.SourceDigest != source.Digest {
			t.Error("exact original range changed", e)
		}
		var goal domain.Row
		_ = json.Unmarshal([]byte(body.Messages[1].Content), &goal)
		if domain.String(goal, "goal") != plan.Input.Goal || domain.String(goal, "constraints") != plan.Input.Constraints || domain.String(goal, "authorInstruction") != material.Request.Instruction {
			t.Error("admitted author input omitted")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "tool_calls": []any{domain.Row{"id": "synthetic-research-call", "type": "function", "function": domain.Row{"name": researchMethodTool, "arguments": string(marshal(proposal))}}}}, "finish_reason": "tool_calls"}}, "usage": domain.Row{"prompt_tokens": 100, "completion_tokens": 80}})
	}))
	defer server.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "synthetic-local", APIKey: "synthetic-only", AllowHTTP: true}, Client: server.Client()}
	result, e := g.Generate(context.Background(), gateway.Request{OperationID: "synthetic-research-wire", Modality: "text", Count: 1, MaxOutputTokens: material.MaxOutputTokens, Messages: render.Messages, Tools: tools})
	if e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 1 || len(result.ToolCalls) != 1 {
		t.Fatal("actual wire response", result)
	}
	var parsed domain.ResearchMethodProposalV1
	if e = json.Unmarshal([]byte(result.ToolCalls[0].Function.Arguments), &parsed); e != nil || parsed.Validate(plan, working, material.Request) != nil {
		t.Fatal("typed candidate invalid", e)
	}
	if len(working.ClaimReviews) != 0 {
		t.Fatal("model became author")
	}
}
func TestResearchMethodPromptAndToolsRejectUnboundedOrChangedInput(t *testing.T) {
	_, _, m := researchPromptFixture(t)
	m.Goal += "changed"
	if _, e := compileResearchMethodPrompt(m); e == nil {
		t.Fatal("modified material accepted")
	}
	for _, stage := range []string{"claims", "outline", "section", "spoken-script", "shot-script"} {
		schema, e := researchMethodProposalSchema(stage)
		if e != nil || schema["additionalProperties"] != false {
			t.Fatal(stage, e)
		}
		raw := string(marshal(schema))
		for _, forbidden := range []string{"actorId", "confirmed", "sourceDigest", "sourceSha256", "scriptRevision", "sha256"} {
			if strings.Contains(raw, "\""+forbidden+"\"") {
				t.Fatal("model was asked to fabricate authority/hash", stage, forbidden)
			}
		}
	}
	if _, e := researchMethodProposalSchema("arbitrary-command"); e == nil {
		t.Fatal("arbitrary tool registered")
	}
}
