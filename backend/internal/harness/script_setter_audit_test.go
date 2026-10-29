package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/gateway"
)

// These are the bytes returned by the actual loopback text provider, not a
// replacement of the persisted Run or Attempt. Invalid proposals remain
// available for inspection but must not cross the canonical apply boundary.
func TestScriptSetterPGCandidateWireDoesNotRepairAmbiguousOutput(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		valid       bool
	}{
		{"duplicate issues", `{"reply":"候选","document":"不能自动写回","issues":["原稿冲突"],"issues":[]}`, false},
		{"escaped duplicate issues", `{"reply":"候选","document":"不能自动写回","issues":["原稿冲突"],"iss\u0075es":[]}`, false},
		{"duplicate document", `{"reply":"候选","document":"原提案","document":"偷偷替换","issues":[]}`, false},
		{"unpaired high surrogate", `{"reply":"候选","document":"损坏正文\ud800","issues":[]}`, false},
		{"unpaired low surrogate", `{"reply":"候选","document":"损坏正文\udc00","issues":[]}`, false},
		{"unpaired surrogate reply", `{"reply":"损坏\ud800","document":"看似有效正文","issues":[]}`, false},
		{"paired emoji", `{"reply":"候选","document":"林晓放下药箱。\ud83d\ude42","issues":[]}`, true},
		{"literal escaped unicode", `{"reply":"候选","document":"纸上原文是\\ud800。","issues":[]}`, true},
		{"legitimate replacement scalar", `{"reply":"候选","document":"林晓看见纸上的�字。","issues":[]}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSetterPGFixture(t)
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				f.calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": tc.reply}}}, "usage": map[string]any{"prompt_tokens": 13, "completion_tokens": 29}})
			}))
			t.Cleanup(provider.Close)
			f.a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "MiniMax-M3", APIKey: "isolated-loopback-only", AllowHTTP: true}, Client: provider.Client()}
			ctx := context.Background()
			var before string
			if e := f.s.Pool.QueryRow(ctx, `SELECT content FROM creative_entities WHERE id=$1`, f.scope.ObjectIDs[0]).Scan(&before); e != nil {
				t.Fatal(e)
			}
			run, brief := f.completed(t)
			in := f.applyRequest(run, brief)
			w := f.http(t, "POST", "/script-setter/v2/apply", in)
			if tc.valid && w.Code != http.StatusOK || !tc.valid && (w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"code":"SCRIPT_SETTER_RESULT_REQUIRED"`)) {
				t.Errorf("strict candidate status: got %d valid=%v body=%s", w.Code, tc.valid, w.Body)
			}
			var after, persistedRun, persistedAttempt string
			var revision int64
			var records, commands int
			if e := f.s.Pool.QueryRow(ctx, `SELECT content,revision FROM creative_entities WHERE id=$1`, in.ScriptEntityID).Scan(&after, &revision); e != nil {
				t.Fatal(e)
			}
			if e := f.s.Pool.QueryRow(ctx, `SELECT result->>'text' FROM runtime_runs WHERE id=$1`, run.ID).Scan(&persistedRun); e != nil {
				t.Fatal(e)
			}
			if e := f.s.Pool.QueryRow(ctx, `SELECT result->>'text' FROM runtime_attempts WHERE run_id=$1 AND step=1`, run.ID).Scan(&persistedAttempt); e != nil {
				t.Fatal(e)
			}
			if e := f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM script_setter_records WHERE kind='apply'),(SELECT count(*) FROM commands WHERE id=$1)`, in.CommandID).Scan(&records, &commands); e != nil {
				t.Fatal(e)
			}
			if f.calls.Load() != 1 || persistedRun != tc.reply || persistedAttempt != tc.reply {
				t.Error("provider result was changed, replaced or regenerated")
			}
			if tc.valid {
				if after == before || revision != 2 || records != 1 || commands != 1 || !strings.Contains(after, `"messages"`) {
					t.Error("valid strict candidate failed ordinary canonical write")
				}
			} else if after != before || revision != 1 || records != 0 || commands != 0 {
				t.Errorf("invalid candidate crossed canonical boundary: revision=%d records=%d commands=%d", revision, records, commands)
			}
		})
	}
}

func TestScriptSetterPGMemberAndNodeRunIdentitiesCannotCross(t *testing.T) {
	f := newSetterPGFixture(t)
	ctx := context.Background()
	definition := creativeTeamTestDefinition("episode_writer", "PRIVATE_MEMBER_PERSONA_PROMPT")
	definition.ConversationPolicy = &creativeteam.ConversationPolicy{ToolIDs: []string{"project_list"}, MaxSteps: 2}
	creativeTeamTestPublish(t, f.s, f.p, definition, 0, 0)
	memberScope := Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID}
	conversation, _, e := f.a.Repo.CreatePersonalConversation(ctx, memberScope, uuid.NewString(), "成员原会话", "episode_writer")
	if e != nil {
		t.Fatal(e)
	}
	brief, _ := f.save(t, setterTestSelection(), 0)
	setter := f.create(t, f.request(t, brief))
	if _, _, e = f.a.Repo.CreatePersonalTurn(ctx, memberScope, conversation.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: setter.ID, Text: "尝试借用设定器Run"}); e == nil {
		t.Fatal("member accepted an original node Run identity")
	}
	member, created, e := f.a.Repo.CreatePersonalTurn(ctx, memberScope, conversation.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "成员自己的请求"})
	if e != nil || !created || member.PersonalAgent == nil || member.PersonalAgent.MemberPersonaID != "episode_writer" {
		t.Fatal("member positive setup", e)
	}
	original := map[string]string{}
	for _, id := range []string{setter.ID, member.ID} {
		var data string
		if e := f.s.Pool.QueryRow(ctx, `SELECT data::text FROM runtime_runs WHERE id=$1`, id).Scan(&data); e != nil {
			t.Fatal(e)
		}
		original[id] = data
	}
	borrowed := f.request(t, brief)
	borrowed.ID = member.ID
	w := f.http(t, "POST", "/runs", borrowed)
	if w.Code < 400 || w.Code > 499 || strings.Contains(w.Body.String(), "PRIVATE_MEMBER_PERSONA_PROMPT") {
		t.Fatal("setter accepted/disclosed member Run", w.Code, w.Body)
	}
	var runs, attempts, turns int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM personal_agent_turns)`).Scan(&runs, &attempts, &turns); e != nil || runs != 2 || attempts != 0 || turns != 1 || f.calls.Load() != 0 {
		t.Fatal("cross identity produced a new Run/Attempt/turn/provider", runs, attempts, turns, f.calls.Load(), e)
	}
	for id, before := range original {
		var after string
		if e = f.s.Pool.QueryRow(ctx, `SELECT data::text FROM runtime_runs WHERE id=$1`, id).Scan(&after); e != nil || after != before {
			t.Fatal("cross identity changed an original frozen Run", e)
		}
	}
}
