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
	"orafo/internal/gateway"
)

func TestPersonalHistoryObjectManifestRequiresProof(t *testing.T) {
	for _, version := range []int{0, 1} {
		run := Run{PersonalAgent: &PersonalAgentBindingV1{LoopPolicyVersion: version}}
		render := PromptRender{Messages: []gateway.Message{{Role: "assistant", Content: "unproven inherited answer"}}}
		if _, err := personalContextRenderObjectPins(run, render); err == nil {
			t.Fatal("an absent history manifest became proof of empty dependencies", version)
		}
		appendPersonalContextObjectSources(&render, 0, nil, true)
		if pins, err := personalContextRenderObjectPins(run, render); err != nil || len(pins) != 0 {
			t.Fatal("a checked empty manifest cannot preserve ordinary discussion", pins, err)
		}
		render.Sources = append(render.Sources, SourceMap{MessageIndex: 0, Source: personalContextObjectSourcePrefix + uuid.NewString(), Revision: 1})
		if _, err := personalContextRenderObjectPins(run, render); err == nil {
			t.Fatal("object dependencies changed without changing the checked manifest")
		}
	}
	id := uuid.NewString()
	pins := map[string]personalContextObjectPin{id: {Revision: 1}}
	if err := mergePersonalContextObjectPins(pins, map[string]personalContextObjectPin{id: {Revision: 2}}); err == nil {
		t.Fatal("mixed object revisions were accepted")
	}
}

func TestPersonalHistoryObjectPGTransitiveSourcesWithheldAndMeterFenced(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	objectID := create("历史原对象正文🙂，其来源必须随答案接续。")
	firstAnswer, nextAnswer := "基于原对象的第一份派生答复", "继承第一份答案的第二份派生答复"
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		n := calls.Add(1)
		message := map[string]any{"role": "assistant", "content": firstAnswer}
		if n == 1 {
			message["content"] = ""
			message["tool_calls"] = []gateway.ToolCall{personalContextCall("current_object_read", map[string]any{"objectId": objectID, "expectedRevision": 1, "offset": 0, "limit": 4000})}
		} else if n == 3 {
			message["content"] = nextAnswer
		} else if n > 3 {
			t.Error("history recovery unexpectedly issued an additional provider request")
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": message}}, "usage": map[string]int{"prompt_tokens": 2, "completion_tokens": 2}})
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-M3", APIKey: "loopback-only", AllowHTTP: true}, Client: server.Client()}
	conversation, first := personalTestTurn(t, a, p, "读取当前项目对象原文，解释原文，不制作媒体。", project.ID, project.BranchID, "")
	run := func(value Run, steps int) {
		t.Helper()
		if _, err := a.Repo.Transition(ctx, value.ID, Running, ""); err != nil {
			t.Fatal(err)
		}
		for step := 1; step <= steps; step++ {
			result, err := a.ExecuteStep(ctx, StepInput{RunID: value.ID, Step: step})
			want := "continue"
			if step == steps {
				want = "completed"
			}
			if err != nil || result.Outcome != want {
				t.Fatalf("original step %d: %+v %v", step, result, err)
			}
		}
		if _, err := a.Repo.Transition(ctx, value.ID, Succeeded, ""); err != nil {
			t.Fatal(err)
		}
	}
	run(first, 2)
	next := func(text string) Run {
		t.Helper()
		value, _, err := a.Repo.CreatePersonalTurn(ctx, Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}, conversation.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: text, ProjectID: project.ID, BranchID: project.BranchID})
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	second := next("继续分析上一轮观点，不新增制作。")
	render, err := a.Repo.compilePersonal(ctx, second)
	if err != nil || !strings.Contains(string(marshal(render.Messages)), firstAnswer) {
		t.Fatal("a valid original answer was withheld", err)
	}
	pins, err := personalContextRenderObjectPins(second, render)
	if err != nil || pins[objectID].Revision != 1 {
		t.Fatal("recent answer lost its object provenance", pins, err)
	}
	// The paged history reader must retain the same original source, separately
	// from the original user statement, before any revocation occurs.
	user, err := a.Repo.personalContextHistoryRead(ctx, second, string(marshal(map[string]any{"cursor": "", "limit": 4000})))
	if err != nil {
		t.Fatal(err)
	}
	assistantCursor := user["nextCursor"].(string)
	answer, err := a.Repo.personalContextHistoryRead(ctx, second, string(marshal(map[string]any{"cursor": assistantCursor, "limit": 4000})))
	if err != nil || !strings.Contains(string(marshal(answer)), firstAnswer) || answer["objectSources"].(map[string]int64)[objectID] != 1 {
		t.Fatal("paged answer lost an actual original object pin", answer, err)
	}
	run(second, 1)
	third := next("再次接续原讨论，不把原建议当作确认。")
	render, err = a.Repo.compilePersonal(ctx, third)
	if err != nil || !strings.Contains(string(marshal(render.Messages)), firstAnswer) || !strings.Contains(string(marshal(render.Messages)), nextAnswer) {
		t.Fatal("transitive valid history was lost", err)
	}
	pins, err = personalContextRenderObjectPins(third, render)
	if err != nil || pins[objectID].Revision != 1 {
		t.Fatal("second-generation answer lost original provenance", pins, err)
	}
	if _, err = a.Repo.Transition(ctx, third.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	a.Meter = &referenceDispatchMeter{wait: func(ctx context.Context, workspace, operation string) error {
		_, e := store.Pool.Exec(ctx, "UPDATE creative_entities SET revision=revision+1,content='更版后的内容' WHERE id=$1", objectID)
		return e
	}}
	result, err := a.ExecuteStep(ctx, StepInput{RunID: third.ID, Step: 1})
	if err != nil || result.Outcome != "failed" || calls.Load() != 3 {
		t.Fatal("inherited object changed after Meter but was sent", result, calls.Load(), err)
	}
	attempt, err := a.Repo.Attempt(ctx, third.ID+"-step-0001")
	if err != nil || attempt.Error == nil || attempt.Error.Code != "PERSONAL_CONTEXT_SOURCE_CHANGED" {
		t.Fatal("original refusal missing", attempt.Error, err)
	}
	for _, deleted := range []bool{false, true} {
		if deleted {
			if _, err = store.Pool.Exec(ctx, "DELETE FROM board_items WHERE entity_id=$1", objectID); err != nil {
				t.Fatal(err)
			}
			if _, err = store.Pool.Exec(ctx, "DELETE FROM creative_entities WHERE id=$1", objectID); err != nil {
				t.Fatal(err)
			}
		}
		render, err = a.Repo.compilePersonal(ctx, third)
		body := string(marshal(render.Messages))
		if err != nil || strings.Contains(body, firstAnswer) || strings.Contains(body, nextAnswer) || !strings.Contains(body, first.Goal) || !strings.Contains(body, second.Goal) {
			t.Fatal("changed/deleted object did not withhold only derived answers", deleted, body, err)
		}
		entry, e := a.Repo.personalContextHistoryRead(ctx, third, string(marshal(map[string]any{"cursor": "", "limit": 4000})))
		if e != nil {
			t.Fatal(e)
		}
		stale, e := a.Repo.personalContextHistoryRead(ctx, third, string(marshal(map[string]any{"cursor": entry["nextCursor"], "limit": 4000})))
		if e != nil || stale["coverage"].(map[string]any)["withheld"] != "answer_object_source_withdrawn_or_unprovable" || strings.Contains(string(marshal(stale)), nextAnswer) {
			t.Fatal("paged stale derived answer reintroduced", stale, e)
		}
	}
	if calls.Load() != 3 {
		t.Fatal("history reads dispatched a provider")
	}
}
