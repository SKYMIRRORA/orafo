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

func research201Wire(t *testing.T, name string, v any) {
	t.Helper()
	if dir := os.Getenv("ORAFO_RESEARCH_201_WIRE"); dir != "" {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, name+".json"), marshal(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func TestResearch201VersionSelectionAndLegacyWire(t *testing.T) {
	old, e := ResolveSkill("orafo.research-draft@2.0.0")
	if e != nil {
		t.Fatal(e)
	}
	next, e := ResolveSkill("orafo.research-draft@2.0.1")
	if e != nil || !ValidateMethod(next, nil).Valid {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(old, builtinResearchMethodV2()) || old.DomainExecution.Research.PackageSHA256 == next.DomainExecution.Research.PackageSHA256 {
		t.Fatal("old method mutated")
	}
	if researchMethodCompilerForPackage(old.DomainExecution.Research.PackageSHA256) != "" || researchMethodCompilerForPackage(next.DomainExecution.Research.PackageSHA256) != researchMethodCompilerV201 {
		t.Fatal("version not fixed")
	}
	_, _, m := researchPromptFixture(t)
	s := ResearchMethodModelSelectionV1{SchemaVersion: 1, Material: m}
	raw := string(marshal(s))
	if strings.Contains(raw, `"compiler"`) {
		t.Fatal("legacy selection gained field")
	}
	r, e := compileResearchMethodSelectionPrompt(s)
	want, e2 := compileResearchMethodPrompt(m)
	if e != nil || e2 != nil || !reflect.DeepEqual(r, want) {
		t.Fatal("legacy renderer changed", e, e2)
	}
	for _, stage := range []string{"claims", "outline", "section", "spoken-script", "shot-script"} {
		s.Material.Request.Stage = stage
		a, e := researchMethodSelectionTools(s)
		b, e2 := researchMethodToolSchemas(stage)
		if e != nil || e2 != nil || string(marshal(a)) != string(marshal(b)) {
			t.Fatal("legacy schema changed", stage, e, e2)
		}
	}
	s.Compiler = "unverified-new"
	if _, e = compileResearchMethodSelectionPrompt(s); e == nil {
		t.Fatal("unknown compiler")
	}
	research201Wire(t, "definitions", []Skill{old, next})
}

func withoutDescriptions(v any) any {
	switch x := v.(type) {
	case map[string]any:
		o := map[string]any{}
		for k, v := range x {
			if k != "description" {
				o[k] = withoutDescriptions(v)
			}
		}
		return o
	case []any:
		o := make([]any, len(x))
		for i, v := range x {
			o[i] = withoutDescriptions(v)
		}
		return o
	default:
		return v
	}
}
func TestResearch201ExactStageCoordinateSchemaAndActualHTTPWire(t *testing.T) {
	for _, stage := range []string{"section", "spoken-script", "shot-script"} {
		t.Run(stage, func(t *testing.T) {
			_, _, m := researchPromptFixture(t)
			m.Request.Stage = stage
			section, claim, other := domain.ID(), domain.ID(), domain.ID()
			m.Request.SectionID = section
			m.Outline = &domain.ResearchMethodOutlineV1{Sections: []domain.ResearchMethodOutlineSectionV1{{ID: section, Title: "所选章节", Purpose: "只覆盖本节", ClaimIDs: []string{claim}}, {ID: domain.ID(), Title: "其他章节", Purpose: "不生成", ClaimIDs: []string{other}}}}
			if stage != "section" {
				m.Request.SectionID = ""
				m.Draft = &domain.ResearchMethodDraftV1{Text: domain.ResearchMethodTextPinV1{Document: domain.ScriptDocument{Blocks: []domain.ScriptBlock{{ID: claim, Text: "原稿😀"}}}}}
			}
			m.Digest = ""
			m.Digest = imageHash(marshal(m))
			s := ResearchMethodModelSelectionV1{Compiler: researchMethodCompilerV201, Material: m}
			render, e := compileResearchMethodSelectionPrompt(s)
			if e != nil {
				t.Fatal(e)
			}
			tools, e := researchMethodSelectionTools(s)
			if e != nil {
				t.Fatal(e)
			}
			legacy, e := researchMethodToolSchemas(stage)
			if e != nil {
				t.Fatal(e)
			}
			var n, o any
			_ = json.Unmarshal(marshal(tools), &n)
			_ = json.Unmarshal(marshal(legacy), &o)
			if !reflect.DeepEqual(withoutDescriptions(n), withoutDescriptions(o)) {
				t.Fatal("strict shape changed")
			}
			last := render.Messages[len(render.Messages)-1].Content
			if stage == "section" {
				var scope struct {
					IDs []string `json:"selectedSectionClaimIds"`
				}
				_ = json.Unmarshal([]byte(last), &scope)
				if !reflect.DeepEqual(scope.IDs, []string{claim}) || strings.Contains(last, other) {
					t.Fatal("wrong selected section")
				}
				if !strings.Contains(string(marshal(tools)), "THIS response section.paragraphs") {
					t.Fatal("ambiguous block coordinate")
				}
			} else if !strings.Contains(last, "originalArticleBlockIds") || !strings.Contains(last, claim) {
				t.Fatal("missing source block scope")
			}
			if render.Compiler != researchMethodCompilerV201 || strings.Contains(render.Messages[0].Content, "Quote anchors use Unicode scalar offsets in the explicitly supplied original interval") {
				t.Fatal("old coordinate ambiguity retained")
			}
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var body map[string]json.RawMessage
				if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
					t.Error(e)
				}
				if _, ok := body["tool_choice"]; ok {
					t.Error("unverified tool_choice added")
				}
				if string(body["messages"]) != string(marshal(render.Messages)) || string(body["tools"]) != string(marshal(tools)) {
					t.Error("actual HTTP bytes differ")
				}
				research201Wire(t, stage+"-provider-request", body)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{\"not\":\"a tool\"}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2}}`))
			}))
			defer server.Close()
			g := gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "synthetic", APIKey: "synthetic-only", AllowHTTP: true}, Client: server.Client()}
			result, e := g.Generate(context.Background(), gateway.Request{OperationID: "only-" + stage, Modality: "text", Count: 1, MaxOutputTokens: m.MaxOutputTokens, Messages: render.Messages, Tools: tools})
			if e != nil || calls.Load() != 1 || len(result.ToolCalls) != 0 || result.Text != `{"not":"a tool"}` {
				t.Fatal("content fallback/retry", e, result)
			}
			research201Wire(t, stage+"-render", render)
		})
	}
}

func research201Installed(t *testing.T, f *promptFixture, in ResearchMethodInvocationRequestV1, version string) ResearchMethodInvocationRequestV1 {
	t.Helper()
	s, e := ResolveSkill("orafo.research-draft@" + version)
	if e != nil {
		t.Fatal(e)
	}
	installed := methodEnabled(t, f, s)
	in.SkillRef = methodRef(s)
	in.MethodSelection = MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}
	return in
}
func TestResearch201PGFrozenVersionAttemptAndOriginalFailedResponse(t *testing.T) {
	for _, kind := range []string{"old-content", "new-content", "new-malformed-tool", "new-valid-tool"} {
		t.Run(kind, func(t *testing.T) {
			var calls atomic.Int32
			var expected ResearchMethodModelPreviewV1
			arguments := `{"schemaVersion":1,"stage":"claims","claims":{"claims":[{"id":"11111111-1111-4111-8111-111111111111","kind":"opinion","text":"仅为作者观点。","qualification":"不是事实核验。","evidence":[]}],"notes":[]}}`
			if kind == "new-malformed-tool" {
				arguments = `{"schemaVersion":1,"stage":"claims","claims":{"claims":[],"notes":["unescaped "quote""]}}`
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var body map[string]json.RawMessage
				_ = json.NewDecoder(r.Body).Decode(&body)
				want, _ := researchMethodSelectionTools(expected.Selection)
				if string(body["messages"]) != string(marshal(expected.Render.Messages)) || string(body["tools"]) != string(marshal(want)) {
					t.Error("dispatch differs from frozen preview")
				}
				if _, ok := body["tool_choice"]; ok {
					t.Error("unverified provider feature")
				}
				message := domain.Row{"role": "assistant", "content": arguments}
				finish := "stop"
				if strings.Contains(kind, "tool") {
					call := gateway.ToolCall{ID: "test-research", Type: "function"}
					call.Function.Name = researchMethodTool
					call.Function.Arguments = arguments
					message = domain.Row{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}
					finish = "tool_calls"
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": message, "finish_reason": finish}}, "usage": domain.Row{"prompt_tokens": 12, "completion_tokens": 23}})
			}))
			defer server.Close()
			f, in := researchAdmissionFixtureConfigured(t, func(f *promptFixture) {
				f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}
				f.a.Gateway.Client = server.Client()
			})
			version := "2.0.1"
			if kind == "old-content" {
				version = "2.0.0"
			}
			in = research201Installed(t, f, in, version)
			expected = researchQueuedModel(t, f, in)
			compiler := ""
			if version == "2.0.1" {
				compiler = researchMethodCompilerV201
			}
			if expected.Selection.Compiler != compiler {
				t.Fatal("wrong immutable compiler")
			}
			ctx := context.Background()
			read, e := f.a.Repo.ResearchMethodModelReceipt(ctx, f.scope, in.InvocationID, expected.Request.Action.MessageID)
			if e != nil || !reflect.DeepEqual(read.Preview, &expected) {
				t.Fatal("original receipt", e)
			}
			tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
			if e != nil || len(tick.Dispatch) != 1 {
				t.Fatal(e, tick)
			}
			if _, e = f.a.SetState(ctx, StateChange{RunID: expected.RunID, State: Running}); e != nil {
				t.Fatal(e)
			}
			step, e := f.a.ExecuteStep(ctx, StepInput{RunID: expected.RunID, Step: 1})
			if e != nil {
				t.Fatal(e)
			}
			a, e := f.a.Repo.Attempt(ctx, expected.RunID+"-step-0001")
			if e != nil {
				t.Fatal(e)
			}
			if kind == "new-valid-tool" {
				if a.Status != "succeeded" || step.Result.Outcome != "research_method_candidate" {
					t.Fatal(a.Status, step)
				}
			} else {
				code := "RESEARCH_PROPOSAL_TOOL_REQUIRED"
				if kind == "new-malformed-tool" {
					code = "RESEARCH_PROPOSAL_INVALID"
				}
				if a.Status != "failed" || a.Error == nil || a.Error.Code != code {
					t.Fatal(a.Status, a.Error)
				}
				if kind == "new-malformed-tool" {
					if len(a.Result.ToolCalls) != 1 || a.Result.ToolCalls[0].Function.Arguments != arguments {
						t.Fatal("invalid raw tool changed")
					}
				} else if a.Result.Text != arguments {
					t.Fatal("raw content changed")
				}
			}
			if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: expected.RunID, Step: 1}); e != nil || calls.Load() != 1 {
				t.Fatal("implicit retry", e, calls.Load())
			}
			current := researchCurrent(t, f, in.InvocationID)
			if len(current.Working.Claims) != 0 || len(current.Working.ClaimReviews) != 0 {
				t.Fatal("model acquired human approval")
			}
			research201Wire(t, kind+"-preview", expected)
			research201Wire(t, kind+"-attempt", a)
			research201Wire(t, kind+"-receipt", read)
		})
	}
}

func TestResearch201PGCompilerDowngradeBlockedByFrozenLock(t *testing.T) {
	for _, version := range []string{"2.0.0", "2.0.1"} {
		t.Run(version, func(t *testing.T) {
			f, in := researchAdmissionFixture(t)
			in = research201Installed(t, f, in, version)
			p := researchQueuedModel(t, f, in)
			ctx := context.Background()
			run, e := f.a.Repo.Get(ctx, p.RunID)
			if e != nil {
				t.Fatal(e)
			}
			run.ResearchMethodModel.Compiler = ""
			if version == "2.0.0" {
				run.ResearchMethodModel.Compiler = researchMethodCompilerV201
			}
			run.ResearchMethodModel.Digest = ""
			run.ResearchMethodModel.Digest = textRevisionHash(run.ResearchMethodModel)
			// Even self-consistent forged stored selections cannot replace the original
			// admitted package compiler. Test-only DB mutation, rolled back afterwards.
			tx, e := f.s.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback(ctx)
			if _, e = tx.Exec(ctx, `UPDATE research_method_generations SET frozen=$2 WHERE run_id=$1`, run.ID, marshal(run.ResearchMethodModel)); e != nil {
				t.Fatal(e)
			}
			e = lockResearchMethodModel(ctx, tx, run)
			if e == nil || !strings.Contains(e.Error(), "原方法版本") {
				t.Fatal("compiler swap escaped admitted lock", e)
			}
			if f.calls.Load() != 0 {
				t.Fatal("guard dispatched")
			}
		})
	}
}
