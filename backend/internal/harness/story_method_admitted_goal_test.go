package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/skills"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
)

const storyGoalText = "本次目标：只做3镜，并给出3句中文旁白。禁止新增人物；保留编号 41c88c07-8f57-4aa6-a27f-8fca3d09efa9 与 English quoted words。<>&😀"

func storyGoalWire(t *testing.T, name string, v any) {
	t.Helper()
	root := os.Getenv("ORAFO_STORY_GOAL_WIRE")
	if root == "" {
		return
	}
	d := filepath.Join(root, t.Name())
	if e := os.MkdirAll(d, 0700); e != nil {
		t.Fatal(e)
	}
	raw, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(d, name+".json"), append(raw, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}
func storyGoalFixture(t *testing.T, legacy bool, goal string, handler http.HandlerFunc) (*promptFixture, StoryMethodInvocationRequestV1, StoryMethodIdeaRequestV1, StoryMethodIdeaPreviewV1) {
	t.Helper()
	ctx := context.Background()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	f, in := storyMethodPGFixture(t, func(f *promptFixture) {
		f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}
		f.a.Gateway.Client = server.Client()
	})
	skill := builtinStoryShortV022()
	if legacy {
		skill = builtinStoryShortV021()
	}
	installed := methodEnabled(t, f, skill)
	in.SkillRef = methodRef(skill)
	in.MethodSelection = MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}
	f.svc.SetStoryOutlineReauthenticate(func(r *http.Request, _ bool) (string, string, error) { return f.svc.authorize(r) })
	f.a.Repo.ConfigureStoryOutlineStore()
	brief, e := f.a.Repo.StoryOutlineContext(ctx, f.scope)
	if e != nil {
		t.Fatal(e)
	}
	in.Input.Saved = nil
	in.Input.Original = &domain.StoryMethodOriginalIdeaV1{Idea: "作者原话：修钟人带父亲的旧钟回海岛。原始内容不改。<>&😀", BriefID: brief.Brief.BriefID, BriefRevision: brief.Brief.Revision, BriefDigest: brief.BriefDigest}
	in.Input.Goal = goal
	p, e := f.a.Repo.PreviewStoryMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	admit, e := f.a.Repo.CreateStoryMethodInvocation(ctx, f.scope, CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway)
	if e != nil || admit.State != "accepted" {
		t.Fatal(admit, e)
	}
	request := StoryMethodIdeaRequestV1{Action: storyItemAction(t, f, in.InvocationID, 0), SessionID: domain.ID(), Budget: domain.StoryOutlineBudget{MaxSteps: 1, MaxOutputTokens: 4096, MaxDurationSeconds: 120}}
	preview, e := f.svc.PreviewStoryMethodIdea(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	storyGoalWire(t, "admission", admit)
	storyGoalWire(t, "idea-preview", preview)
	return f, in, request, preview
}
func storyGoalReply(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"id": "synthetic-goal-contract", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []gateway.ToolCall{storyCall()}}, "finish_reason": "tool_calls"}}, "usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 21}})
}
func TestStoryMethodAdmittedGoalPGActualWireAndLegacyRecovery(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "new-v022"
		if legacy {
			name = "old-v021"
		}
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			var body struct {
				Messages []gateway.Message `json:"messages"`
			}
			f, in, request, preview := storyGoalFixture(t, legacy, storyGoalText, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
					t.Error(e)
				}
				storyGoalWire(t, "actual-provider-payload", body)
				storyGoalReply(w)
			})
			if (preview.Selection.AdmittedGoal == nil) != legacy || (preview.Render == nil) != legacy {
				t.Fatal("opt-in preview/version mismatch")
			}
			if !legacy && (preview.Selection.AdmittedGoal.Goal != in.Input.Goal || preview.Original.Input.Idea != in.Input.Original.Idea || preview.Selection.AdmittedGoal.SkillRef != in.SkillRef) {
				t.Fatal("source changed")
			}
			ctx := context.Background()
			create := CreateStoryMethodIdeaV1{Request: request, ExpectedPreviewDigest: preview.Digest}
			receipt, e := f.svc.CreateStoryMethodIdea(ctx, f.scope, create)
			if e != nil || receipt.State != "applied" {
				t.Fatal(receipt, e)
			}
			originalRun, e := f.a.Repo.Get(ctx, preview.RunID)
			if e != nil {
				t.Fatal(e)
			}
			// The globally registered new builtin must not rewrite this fixed old version.
			replay, e := f.svc.CreateStoryMethodIdea(ctx, f.scope, create)
			if e != nil || !reflect.DeepEqual(receipt, replay) {
				t.Fatal("original receipt changed", e)
			}
			tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
			if e != nil || len(tick.Dispatch) != 1 {
				t.Fatal(tick, e)
			}
			if _, e = f.a.SetState(ctx, StateChange{RunID: preview.RunID, State: Running}); e != nil {
				t.Fatal(e)
			}
			out, e := f.a.ExecuteStep(ctx, StepInput{RunID: preview.RunID, Step: 1})
			if e != nil || out.Result.Outcome != "story_method_outline_candidate" {
				t.Fatal(out, e)
			}
			var op string
			if e = f.s.Pool.QueryRow(ctx, `SELECT operation_id FROM runtime_attempts WHERE run_id=$1 AND step=1`, preview.RunID).Scan(&op); e != nil {
				t.Fatal(e)
			}
			attempt, e := f.a.Repo.Attempt(ctx, op)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(marshal(body.Messages), marshal(attempt.Request.Messages)) {
				t.Fatal("saved request differs from actual wire")
			}
			goalCount := 0
			for _, m := range body.Messages {
				if m.Content == in.Input.Goal {
					goalCount++
				}
			}
			if legacy {
				if goalCount != 0 || attempt.Render.EstimatedTokens == 0 {
					t.Fatal("old behavior changed")
				}
			} else {
				if goalCount != 1 || !bytes.Equal(marshal(preview.Render.Messages), marshal(body.Messages)) {
					t.Fatal("goal omitted, duplicated or preview differs")
				}
				if attempt.Render.EstimatedTokens != (utf8.RuneCount(marshal(body.Messages))+2)/3 {
					t.Fatal("goal missing from full input estimate")
				}
				sourceFound := false
				for _, s := range attempt.Render.Sources {
					if s.Variable == "input.goal" && s.Source == "story-method.admission:"+preview.Selection.AdmittedGoal.AdmissionRequestHash {
						sourceFound = true
					}
				}
				if !sourceFound || !strings.Contains(storyAdmittedGoalInstructions, "scenes.heading/scenes.action") || !strings.Contains(storyAdmittedGoalInstructions, "全文遵守") {
					t.Fatal("goal provenance or complete-language instruction missing")
				}
			}
			if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: preview.RunID, Step: 1}); e != nil {
				t.Fatal(e)
			}
			after, e := f.a.Repo.Attempt(ctx, op)
			if e != nil || !bytes.Equal(marshal(attempt), marshal(after)) || calls.Load() != 1 {
				t.Fatal("settled attempt redispatched or changed", e)
			}
			commands := storyCount(t, f.s, "commands")
			read := f.http("GET", "/runs/"+preview.RunID, nil)
			if read.Code != 200 {
				t.Fatal(read.Code, read.Body.String())
			}
			storyGoalWire(t, "actual-run-get", json.RawMessage(read.Body.Bytes()))
			readReceipt, e := f.a.Repo.StoryMethodIdeaReceipt(ctx, f.scope, in.InvocationID, request.Action.MessageID)
			if e != nil || !reflect.DeepEqual(receipt, readReceipt) || storyCount(t, f.s, "commands") != commands {
				t.Fatal("GET changed evidence", e)
			}
			current, e := f.a.Repo.Get(ctx, preview.RunID)
			if e != nil || !reflect.DeepEqual(current.StoryMethodIdea, originalRun.StoryMethodIdea) || !reflect.DeepEqual(current.StoryOutlineSelection, originalRun.StoryOutlineSelection) {
				t.Fatal("fixed sources changed", e)
			}
			storyGoalWire(t, "attempt", attempt)
			storyGoalWire(t, "original-receipt-get", readReceipt)
		})
	}
}
func TestStoryMethodAdmittedGoalPGRejectsChangedSourceBeforeDispatch(t *testing.T) {
	for _, phase := range []string{"before-create", "before-provider"} {
		t.Run(phase, func(t *testing.T) {
			var calls atomic.Int32
			f, in, request, preview := storyGoalFixture(t, false, storyGoalText, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); storyGoalReply(w) })
			ctx := context.Background()
			create := CreateStoryMethodIdeaV1{Request: request, ExpectedPreviewDigest: preview.Digest}
			if phase == "before-provider" {
				if got, e := f.svc.CreateStoryMethodIdea(ctx, f.scope, create); e != nil || got.State != "applied" {
					t.Fatal(got, e)
				}
			}
			if _, e := f.s.Pool.Exec(ctx, `UPDATE story_method_invocations SET input=jsonb_set(input,'{goal}',to_jsonb('substituted foreign goal'::text)) WHERE invocation_id=$1`, in.InvocationID); e != nil {
				t.Fatal(e)
			}
			if phase == "before-create" {
				got, e := f.svc.CreateStoryMethodIdea(ctx, f.scope, create)
				if e != nil || got.State != "rejected" || got.Code != "STORY_METHOD_IDEA_REJECTED" {
					t.Fatal("changed input did not produce durable rejection", got, e)
				}
				again, e := f.svc.CreateStoryMethodIdea(ctx, f.scope, create)
				if e != nil || !reflect.DeepEqual(got, again) {
					t.Fatal("original rejected proof changed", e)
				}
			} else {
				_, _ = f.a.SetState(ctx, StateChange{RunID: preview.RunID, State: Running})
				out, e := f.a.ExecuteStep(ctx, StepInput{RunID: preview.RunID, Step: 1})
				if e == nil && out.Outcome == "completed" {
					t.Fatal("changed source dispatched")
				}
			}
			if calls.Load() != 0 {
				t.Fatal("provider called with changed goal")
			}
		})
	}
}
func TestStoryMethodAdmittedGoalStrictLegacyAndBudget(t *testing.T) {
	old, new := builtinStoryShortV021(), builtinStoryShortV022()
	if methodSkillHash(old) != "1acb957b55083bc4087cdacbbd6545f3192fad8ba787a3ecaac84efc5ca8860e" || bytes.Contains(marshal(old), []byte("ideaContext")) {
		t.Fatal("old published definition changed")
	}
	if new.DomainExecution.Story.IdeaContext != domain.AdmittedStoryGoalV1 || new.DomainExecution.Validate() != nil {
		t.Fatal("new contract absent")
	}
	p, e := skills.StoryShortV022()
	if e != nil || p.Metadata.DomainExecution.IdeaContext != domain.AdmittedStoryGoalV1 {
		t.Fatal(p, e)
	}
	for _, v := range []string{"null", `"other"`} {
		var got Skill
		raw := bytes.Replace(marshal(new), []byte(`"ideaContext":"admitted-goal-v1"`), []byte(`"ideaContext":`+v), 1)
		if json.Unmarshal(raw, &got) == nil {
			t.Fatal("invalid goal policy accepted", v)
		}
	}
	a := StoryMethodAdmittedGoalV1{Context: domain.AdmittedStoryGoalV1, Goal: strings.Repeat("😀", 2000), AdmissionRequestHash: strings.Repeat("a", 64), SkillRef: methodRef(new), SkillHash: methodSkillHash(new)}
	if a.validate() != nil {
		t.Fatal("exact 8000 bytes rejected")
	}
	a.Goal += "a"
	if a.validate() == nil {
		t.Fatal("over-limit goal accepted")
	}
}

func TestStoryMethodAdmittedGoalPGRejectsStrippedProofAndFullContext(t *testing.T) {
	var calls atomic.Int32
	f, _, request, preview := storyGoalFixture(t, false, storyGoalText, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); storyGoalReply(w) })
	ctx := context.Background()
	receipt, e := f.svc.CreateStoryMethodIdea(ctx, f.scope, CreateStoryMethodIdeaV1{Request: request, ExpectedPreviewDigest: preview.Digest})
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	run, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil {
		t.Fatal(e)
	}
	// A coherent re-hash cannot downgrade an admitted opt-in to the legacy path.
	for _, kind := range []string{"removed", "substituted"} {
		copy := run
		selection := *run.StoryMethodIdea
		if kind == "removed" {
			selection.AdmittedGoal = nil
		} else {
			goal := *selection.AdmittedGoal
			goal.Goal = "a different but locally valid goal"
			selection.AdmittedGoal = &goal
		}
		selection.Digest = ""
		selection.Digest = textRevisionHash(selection)
		copy.StoryMethodIdea = &selection
		if e = validateStoryMethodIdeaRun(copy); e != nil {
			t.Fatal("fixture must pass local digest validation", e)
		}
		tx, err := f.s.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		err = checkStoryMethodIdeaTx(ctx, tx, copy)
		_ = tx.Rollback(ctx)
		if err == nil {
			t.Fatal("original admission did not reject", kind)
		}
	}
	// Both bounds cover the complete messages, not only the newly added goal.
	for _, content := range []string{strings.Repeat("a", 73000), strings.Repeat("中", 32000)} {
		render := PromptRender{Messages: []gateway.Message{{Role: "user", Content: content}}}
		if e = appendStoryMethodAdmittedGoal(run, &render); e == nil {
			t.Fatal("oversized combined context accepted")
		}
		if render.Messages[0].Content != content || render.Messages[len(render.Messages)-1].Content != storyGoalText {
			t.Fatal("rejected material was truncated")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("validation invoked provider")
	}
}
