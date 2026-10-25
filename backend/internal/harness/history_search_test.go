package harness

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/gateway"
)

func TestHistorySearchUnicodeAndQueryValidation(t *testing.T) {
	for _, value := range []string{"", " \t海风 \n", strings.Repeat("🌊", 200), "%_ literal"} {
		if _, err := historySearchQuery(value); err != nil {
			t.Fatal(value, err)
		}
	}
	for _, value := range []string{strings.Repeat("字", 201), "a\x00b", string([]byte{0xff})} {
		if _, err := historySearchQuery(value); err == nil {
			t.Fatal("invalid search accepted")
		}
	}
}

func TestHistorySearchNodeHTTPVisibleProjectionScopeCursorAndRefresh(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("search target")
	svc := personalTestService(t, a, p)
	makeThread := func(instruction, reply string) NodeConversation {
		c := nodeTestCreate(t, svc, project.ID, project.BranchID, target)
		id := uuid.NewString()
		w := personalHTTP(t, svc, "POST", "/canvas-agent/runs", nodeTestCanvas(c, id, instruction, "0"), "")
		if w.Code != 202 {
			t.Fatal(w.Code, w.Body.String())
		}
		nodeTestFinish(t, store.Pool, id, Succeeded, reply)
		return c
	}
	first := makeThread(strings.Repeat("原", 100)+" 火星 100%_", `{"reply":"已保存海风🌊","hidden":"HIDDEN_ONLY","tool_key":"NOT_VISIBLE"}`)
	second := makeThread("另一条 火星 100%_", `{"reply":"可读正文","hidden":"PRIVATE_TOKEN"}`)
	if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET content='HIDDEN_SOURCE_FILE' WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{goal}','"HIDDEN_GOAL_SOURCE"'::jsonb) WHERE id=(SELECT run_id FROM node_conversation_turns WHERE conversation_id=$1 LIMIT 1)`, first.ID); err != nil {
		t.Fatal(err)
	}
	malformed := makeThread("中性原话", `malformed HIDDEN_MALFORMED`)
	var poisonedRun string
	if err := store.Pool.QueryRow(ctx, `SELECT run_id FROM node_conversation_turns WHERE conversation_id=$1`, malformed.ID).Scan(&poisonedRun); err != nil {
		t.Fatal(err)
	}
	other := uuid.NewString()
	if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET actor_id=$2,data=jsonb_set(data,'{scope,actorId}',to_jsonb($2::text)),result=$3 WHERE id=$1`, poisonedRun, other, marshal(gateway.Result{Text: `{"reply":"OTHER_AUTHOR_SECRET"}`})); err != nil {
		t.Fatal(err)
	}
	base := "/node-conversations?projectId=" + project.ID + "&branchId=" + project.BranchID
	get := func(q, cursor string, limit int) NodeConversationPage {
		t.Helper()
		w := personalHTTP(t, svc, "GET", base+"&q="+url.QueryEscape(q)+"&cursor="+cursor+"&limit="+stringLimit(limit), nil, "")
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var page NodeConversationPage
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	for _, q := range []string{"海风🌊", "100%_", "火星"} {
		page := get(" \t"+q+" \n", "", 20)
		if page.Query != q || len(page.Conversations) == 0 {
			t.Fatal(q, page)
		}
	}
	for _, q := range []string{"HIDDEN_ONLY", "NOT_VISIBLE", "PRIVATE_TOKEN", "HIDDEN_MALFORMED", "OTHER_AUTHOR_SECRET", "100XX", "HIDDEN_SOURCE_FILE", "HIDDEN_GOAL_SOURCE"} {
		if page := get(q, "", 20); len(page.Conversations) != 0 {
			t.Fatal("nonvisible or wildcard match", q, page)
		}
	}
	page := get("火星", "", 1)
	if page.NextCursor == "" || len(page.Conversations) != 1 {
		t.Fatal(page)
	}
	next := get(" 火星 ", page.NextCursor, 1)
	if len(next.Conversations) != 1 || next.Conversations[0].ID == page.Conversations[0].ID {
		t.Fatal("same normalized query did not page frozen IDs", next)
	}
	for _, suffix := range []string{"&q=海风🌊", "&q=", "&targetObjectId=" + uuid.NewString() + "&q=火星"} {
		w := personalHTTP(t, svc, "GET", base+"&cursor="+page.NextCursor+suffix, nil, "")
		if w.Code != 400 {
			t.Fatal("cursor moved to another query/scope", w.Code, w.Body.String())
		}
	}
	// Run response updates need not bump the conversation owner counter. A fresh
	// nonempty search must see the latest visible reply instead of a reused set.
	var firstRun string
	if err := store.Pool.QueryRow(ctx, `SELECT run_id FROM node_conversation_turns WHERE conversation_id=$1`, first.ID).Scan(&firstRun); err != nil {
		t.Fatal(err)
	}
	if len(get("新回复", "", 20).Conversations) != 0 {
		t.Fatal("premature match")
	}
	nodeTestFinish(t, store.Pool, firstRun, Succeeded, `{"reply":"新回复"}`)
	if fresh := get("新回复", "", 20); len(fresh.Conversations) != 1 || fresh.Conversations[0].ID != first.ID {
		t.Fatal("fresh search reused stale reply snapshot", fresh)
	}
	// Legacy partial text is ordinary visible history, even without a Run.
	legacy := NodeConversationLegacy{Messages: []CanvasConversationTurnV1{{Role: "agent", Text: "旧片段 独特旧文"}}}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO node_conversation_turns(id,conversation_id,history_order,kind,instruction,instruction_source,creative_mode,section,task,request_digest,legacy) VALUES($1,$2,2,'legacy','','submitted','general','','','fixture',$3)`, uuid.NewString(), second.ID, marshal(legacy)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE node_conversations SET head_order=2,coverage='legacy_partial' WHERE id=$1`, second.ID); err != nil {
		t.Fatal(err)
	}
	if old := get("独特旧文", "", 20); len(old.Conversations) != 1 || old.Conversations[0].ID != second.ID {
		t.Fatal(old)
	}
	for _, q := range []string{"q=a&q=b", "q=%FF", "q=%00", "q=" + url.QueryEscape(strings.Repeat("🌊", 201))} {
		w := personalHTTP(t, svc, "GET", base+"&"+q, nil, "")
		if w.Code != 400 {
			t.Fatal("invalid query accepted", q, w.Code, w.Body.String())
		}
	}
	var attempts int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatal("history read dispatched model work", attempts, err)
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if w := personalHTTP(t, svc, "GET", base+"&q=火星&cursor="+page.NextCursor, nil, ""); w.Code != 403 {
		t.Fatal("revoked author reused search cursor", w.Code, w.Body.String())
	}
}

func stringLimit(n int) string {
	if n == 1 {
		return "1"
	}
	return "20"
}

func TestHistorySearchPersonalHTTPVisibleTextAndPrivateRuns(t *testing.T) {
	a, store, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	svc := personalTestService(t, a, p)
	stamp := time.Now().UTC()
	first := seedPersonalHistoryConversation(t, store.Pool, scope, stamp, "中性标题")
	seedPersonalHistoryTurn(t, store.Pool, scope, first, stamp, "原话 火星 100%_")
	second := seedPersonalHistoryConversation(t, store.Pool, scope, stamp.Add(-time.Second), "另一个标题")
	seedPersonalHistoryTurn(t, store.Pool, scope, second, stamp, "另一原话 火星")
	if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=(SELECT run_id FROM personal_agent_turns WHERE conversation_id=$1 LIMIT 1)`, second, marshal(gateway.Result{Text: `原界面直接显示 JSON {"reply":"可见海风","tool":"RAW_VISIBLE"}`})); err != nil {
		t.Fatal(err)
	}
	poisoned := seedPersonalHistoryConversation(t, store.Pool, scope, stamp, "中性第三条")
	seedPersonalHistoryTurn(t, store.Pool, scope, poisoned, stamp, "中性内容")
	if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET actor_id=$2,data=jsonb_set(data,'{scope,actorId}',to_jsonb($2::text)),result=$3 WHERE id=(SELECT run_id FROM personal_agent_turns WHERE conversation_id=$1 LIMIT 1)`, poisoned, uuid.NewString(), marshal(gateway.Result{Text: "OTHER_AUTHOR_SECRET"})); err != nil {
		t.Fatal(err)
	}
	get := func(q, cursor string, limit int) PersonalConversationPage {
		t.Helper()
		w := personalHTTP(t, svc, "GET", "/personal/conversations?q="+url.QueryEscape(q)+"&limit="+stringLimit(limit)+"&cursor="+cursor, nil, "")
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var page PersonalConversationPage
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	for _, q := range []string{"100%_", "海风", "RAW_VISIBLE"} {
		page := get(" "+q+" ", "", 20)
		if page.Query != q || len(page.Conversations) != 1 {
			t.Fatal(q, page)
		}
	}
	if page := get("OTHER_AUTHOR_SECRET", "", 20); len(page.Conversations) != 0 {
		t.Fatal("private foreign Run participated in a match", page)
	}
	page := get("火星", "", 1)
	if page.NextCursor == "" {
		t.Fatal(page)
	}
	if len(get("火星", page.NextCursor, 1).Conversations) != 1 {
		t.Fatal("missing second page")
	}
	for _, q := range []string{"另字", ""} {
		w := personalHTTP(t, svc, "GET", "/personal/conversations?q="+url.QueryEscape(q)+"&cursor="+page.NextCursor, nil, "")
		if w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for _, q := range []string{"q=a&q=b", "q=%FF", "q=%00", "q=" + url.QueryEscape(strings.Repeat("字", 201))} {
		if w := personalHTTP(t, svc, "GET", "/personal/conversations?"+q, nil, ""); w.Code != 400 {
			t.Fatal(q, w.Code, w.Body.String())
		}
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if w := personalHTTP(t, svc, "GET", "/personal/conversations?q=火星&cursor="+page.NextCursor, nil, ""); w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestHistorySearchTimeout503ReturnsSinglePoolConnection(t *testing.T) {
	for _, kind := range []string{"personal", "node"} {
		t.Run(kind, func(t *testing.T) {
			a, store, p, project, _ := productionFixture(t)
			ctx := context.Background()
			cfg := store.Pool.Config()
			cfg.MaxConns = 1
			one, err := pgxpool.NewWithConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(one.Close)
			store.Pool = one
			a.Repo.Pool = one
			svc := personalTestService(t, a, p)
			table := "personal_history_snapshots"
			path := "/personal/conversations?q=slow"
			if kind == "node" {
				table = "node_conversation_snapshots"
				path = "/node-conversations?projectId=" + project.ID + "&branchId=" + project.BranchID + "&q=slow"
			}
			if _, err = one.Exec(ctx, `CREATE FUNCTION slow_history_search_fixture() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(4);RETURN NEW;END $$;CREATE TRIGGER slow_history_search_fixture BEFORE INSERT ON `+table+` FOR EACH ROW EXECUTE FUNCTION slow_history_search_fixture()`); err != nil {
				t.Fatal(err)
			}
			w := personalHTTP(t, svc, "GET", path, nil, "")
			if w.Code != 503 || !strings.Contains(w.Body.String(), "HISTORY_SEARCH_UNAVAILABLE") {
				t.Fatal("timeout became empty success", w.Code, w.Body.String())
			}
			probe, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			var value int
			if err = one.QueryRow(probe, `SELECT 1`).Scan(&value); err != nil || value != 1 {
				t.Fatal("cancelled query poisoned or retained pool connection", value, err)
			}
		})
	}
}
