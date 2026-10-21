package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/gateway"
)

func TestPersonalHistoryQueryBoundaries(t *testing.T) {
	for _, query := range []string{"", "?cursor=", "?limit=100", "?limit=1&cursor="} {
		_, limit, err := personalHistoryQuery(httptest.NewRequest("GET", "/personal/conversations"+query, nil), 30)
		if err != nil || limit < 1 || limit > 100 {
			t.Fatalf("valid page %q rejected: %d %v", query, limit, err)
		}
	}
	_, defaultLimit, _ := personalHistoryQuery(httptest.NewRequest("GET", "/personal/conversations", nil), 30)
	if defaultLimit != 30 {
		t.Fatal("list default changed", defaultLimit)
	}
	for _, query := range []string{"?limit=", "?limit=0", "?limit=101", "?limit=1.5", "?limit=1&limit=2", "?cursor=&cursor=", "?q=private", "?cursor=%zz", "?cursor=not-a-token"} {
		if _, _, err := personalHistoryQuery(httptest.NewRequest("GET", "/personal/conversations"+query, nil), 50); err == nil {
			t.Fatal("invalid page accepted", query)
		}
	}
}

func seedPersonalHistoryConversation(t *testing.T, pool *pgxpool.Pool, scope Scope, stamp time.Time, title string) string {
	t.Helper()
	id := uuid.NewString()
	if _, err := pool.Exec(context.Background(), `INSERT INTO personal_agent_conversations(id,workspace_id,actor_id,title,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$5)`, id, scope.WorkspaceID, scope.ActorID, title, stamp); err != nil {
		t.Fatal(err)
	}
	return id
}

func seedPersonalHistoryTurn(t *testing.T, pool *pgxpool.Pool, scope Scope, conversation string, stamp time.Time, text string) string {
	t.Helper()
	id, runID := uuid.NewString(), uuid.NewString()
	run := Run{ID: runID, SessionID: conversation, Scope: scope, Goal: text, Modality: "text", Mode: "discuss", State: Succeeded, Revision: 1, PlanRevision: 1, PersonalAgent: &PersonalAgentBindingV1{SchemaVersion: 1, ConversationID: conversation, MessageID: id, MemoryRevisions: map[string]int64{}}}
	if _, err := pool.Exec(context.Background(), `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,result,created_at,updated_at) VALUES($1,$2,'',$3,$4,'succeeded',$5,$6,$7,$7)`, runID, scope.WorkspaceID, scope.ActorID, conversation, marshal(run), marshal(gateway.Result{Text: "stored synthetic answer"}), stamp); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO personal_agent_turns(id,conversation_id,run_id,request,text,created_at) VALUES($1,$2,$3,$4,$5,$6)`, id, conversation, runID, marshal(PersonalMessageRequest{ID: id, RunID: runID, Text: text}), text, stamp); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPersonalHistoryHTTPReadsAllFrozenPagesWithoutDispatch(t *testing.T) {
	a, store, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	stamp := time.Date(2026, 1, 1, 0, 0, 0, 123000, time.UTC)
	conversationIDs := []string{}
	for i := 0; i < 137; i++ {
		conversationIDs = append(conversationIDs, seedPersonalHistoryConversation(t, store.Pool, scope, stamp, fmt.Sprintf("historical topic %03d", i)))
	}
	conversation := conversationIDs[0]
	turnIDs := map[string]bool{}
	turnPositions := map[string]int{}
	longText := strings.Repeat("旧文", 3000)
	for i := 0; i < 143; i++ {
		text := fmt.Sprintf("stored interaction %03d", i)
		if i == 0 {
			text = longText
		}
		id := seedPersonalHistoryTurn(t, store.Pool, scope, conversation, stamp, text)
		turnIDs[id], turnPositions[id] = true, i
	}
	svc := personalTestService(t, a, p)
	getList := func(cursor string) PersonalConversationPage {
		t.Helper()
		w := personalHTTP(t, svc, "GET", "/personal/conversations?limit=19&cursor="+url.QueryEscape(cursor), nil, "")
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var page PersonalConversationPage
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	first := getList("")
	if len(first.Conversations) != 19 || first.NextCursor == "" || first.SnapshotExpiresAt.IsZero() || !personalID(first.NextCursor) {
		t.Fatal("missing first-page metadata", first)
	}
	if again := getList(""); again.NextCursor != first.NextCursor || !again.SnapshotExpiresAt.Equal(first.SnapshotExpiresAt) {
		t.Fatal("unchanged polling created another snapshot", first, again)
	}
	seenConversations := map[string]bool{}
	for _, row := range first.Conversations {
		seenConversations[row.ID] = true
	}
	moved := ""
	for _, id := range conversationIDs {
		if !seenConversations[id] {
			moved = id
			break
		}
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE personal_agent_conversations SET title='renamed during paging',revision=revision+1,updated_at=now() WHERE id=$1`, moved); err != nil {
		t.Fatal(err)
	}
	newConversation := seedPersonalHistoryConversation(t, store.Pool, scope, time.Now().Add(time.Hour), "new after list snapshot")
	cursor, pages, renamedSeen := first.NextCursor, 1, false
	for cursor != "" {
		page := getList(cursor)
		for _, row := range page.Conversations {
			if seenConversations[row.ID] || row.ID == newConversation {
				t.Fatal("moving rows duplicated or new row entered old snapshot", row.ID)
			}
			seenConversations[row.ID] = true
			if row.ID == moved {
				renamedSeen = row.Title == "renamed during paging"
			}
		}
		if page.NextCursor == cursor || pages > 20 {
			t.Fatal("list cursor stopped advancing")
		}
		cursor, pages = page.NextCursor, pages+1
	}
	if len(seenConversations) != 137 || !renamedSeen || getList("").Conversations[0].ID != newConversation {
		t.Fatal("frozen list lost rows or failed to read current metadata", len(seenConversations), renamedSeen)
	}
	getTurns := func(cursor string) PersonalTurnPage {
		t.Helper()
		w := personalHTTP(t, svc, "GET", "/personal/conversations/"+conversation+"?limit=23&cursor="+url.QueryEscape(cursor), nil, "")
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var page PersonalTurnPage
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	turnFirst := getTurns("")
	if len(turnFirst.Turns) != 23 || turnFirst.OlderCursor == "" || turnFirst.Conversation.ID != conversation {
		t.Fatal("missing first turn page", turnFirst)
	}
	if again := getTurns(""); again.OlderCursor != turnFirst.OlderCursor {
		t.Fatal("polling duplicated turn snapshot")
	}
	newTurn := seedPersonalHistoryTurn(t, store.Pool, scope, conversation, time.Now(), "new after turn snapshot")
	var beforeRuns, beforeOutbox int
	if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_outbox)`).Scan(&beforeRuns, &beforeOutbox); err != nil {
		t.Fatal(err)
	}
	seenTurns := map[string]bool{}
	fullTextSeen := false
	collect := func(page PersonalTurnPage) {
		t.Helper()
		for i, row := range page.Turns {
			if seenTurns[row.ID] || !turnIDs[row.ID] || row.ID == newTurn {
				t.Fatal("turn page duplicated/lost frozen identity", row.ID)
			}
			if i > 0 && turnPositions[page.Turns[i-1].ID] >= turnPositions[row.ID] {
				t.Fatal("turn page not in accepted server order for tied timestamps")
			}
			seenTurns[row.ID] = true
			if row.HistoryOrder != strconv.Itoa(turnPositions[row.ID]+1) {
				t.Fatal("wire order is not this conversation's accepted order", row.ID, row.HistoryOrder)
			}
			if row.Text == longText && row.Run.Goal == longText {
				fullTextSeen = true
			}
		}
	}
	collect(turnFirst)
	cursor, pages = turnFirst.OlderCursor, 1
	for cursor != "" {
		page := getTurns(cursor)
		collect(page)
		if page.OlderCursor == cursor || pages > 20 {
			t.Fatal("turn cursor stopped advancing")
		}
		cursor, pages = page.OlderCursor, pages+1
	}
	if len(seenTurns) != 143 || !fullTextSeen {
		t.Fatal("history was limited/truncated", len(seenTurns), fullTextSeen)
	}
	fresh := getTurns("")
	if fresh.Turns[len(fresh.Turns)-1].ID != newTurn {
		t.Fatal("new snapshot omitted latest turn")
	}
	var afterRuns, afterOutbox int
	if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_outbox)`).Scan(&afterRuns, &afterOutbox); err != nil || beforeRuns != afterRuns || beforeOutbox != afterOutbox {
		t.Fatal("history read dispatched work", beforeRuns, afterRuns, beforeOutbox, afterOutbox, err)
	}
}

func TestPersonalHistoryRejectsExpiredForeignAndRevokedPages(t *testing.T) {
	a, store, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	stamp := time.Now()
	c1 := seedPersonalHistoryConversation(t, store.Pool, scope, stamp, "private topic one")
	c2 := seedPersonalHistoryConversation(t, store.Pool, scope, stamp, "private topic two")
	for i := 0; i < 3; i++ {
		seedPersonalHistoryTurn(t, store.Pool, scope, c1, stamp, "private stored text")
	}
	svc := personalTestService(t, a, p)
	var list PersonalConversationPage
	var turns PersonalTurnPage
	if err := json.Unmarshal(personalHTTP(t, svc, "GET", "/personal/conversations?limit=1", nil, "").Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(personalHTTP(t, svc, "GET", "/personal/conversations/"+c1+"?limit=1", nil, "").Body.Bytes(), &turns); err != nil {
		t.Fatal(err)
	}
	if list.NextCursor == "" || turns.OlderCursor == "" {
		t.Fatal("fixture has no cursors")
	}
	peer := uuid.NewString()
	if _, err := store.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'history-peer','synthetic-unused')`, peer); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), p.WorkspaceID, peer); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ path, actor string }{
		{"/personal/conversations?cursor=" + list.NextCursor, peer},
		{"/personal/conversations?cursor=" + turns.OlderCursor, ""},
		{"/personal/conversations/" + c2 + "?cursor=" + turns.OlderCursor, ""},
		{"/personal/conversations/" + c1 + "?cursor=" + list.NextCursor, ""},
		{"/personal/conversations?cursor=" + uuid.NewString(), ""},
	} {
		w := personalHTTP(t, svc, "GET", test.path, nil, test.actor)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "PERSONAL_HISTORY_CURSOR_INVALID") || strings.Contains(w.Body.String(), "private stored text") {
			t.Fatal("foreign/invalid cursor disclosed data", test.path, w.Code, w.Body.String())
		}
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE personal_history_snapshots SET expires_at=now()-interval '1 minute' WHERE id=(SELECT snapshot_id FROM personal_history_cursors WHERE token=$1)`, turns.OlderCursor); err != nil {
		t.Fatal(err)
	}
	w := personalHTTP(t, svc, "GET", "/personal/conversations/"+c1+"?cursor="+turns.OlderCursor, nil, "")
	if w.Code != 400 || !strings.Contains(w.Body.String(), "PERSONAL_HISTORY_CURSOR_EXPIRED") {
		t.Fatal("expired cursor silently restarted", w.Code, w.Body.String())
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"/personal/conversations?cursor=" + list.NextCursor, "/personal/conversations/" + c1} {
		w := personalHTTP(t, svc, "GET", endpoint, nil, "")
		if w.Code != 403 || !strings.Contains(w.Body.String(), "AUTH_REVOKED") || strings.Contains(w.Body.String(), "private stored text") {
			t.Fatal("revoked reader recovered history", w.Code, w.Body.String())
		}
	}
}

func TestPersonalHistorySingleConnectionHydration(t *testing.T) {
	a, store, p, _, _ := productionFixture(t)
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c := seedPersonalHistoryConversation(t, store.Pool, scope, time.Now(), "one connection")
	for i := 0; i < 3; i++ {
		seedPersonalHistoryTurn(t, store.Pool, scope, c, time.Now(), "one connection stored answer")
	}
	config := store.Pool.Config()
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := NewRepository(pool)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	page, err := repo.PersonalTurnsPage(ctx, scope, c, "", 2)
	if err != nil || len(page.Turns) != 2 || page.OlderCursor == "" {
		t.Fatal("single-connection initial read blocked", err, page)
	}
	older, err := repo.PersonalTurnsPage(ctx, scope, c, page.OlderCursor, 2)
	if err != nil || len(older.Turns) != 1 || older.OlderCursor != "" {
		t.Fatal("single-connection old-page read blocked", err, older)
	}
	if _, err = repo.PersonalConversationsPage(ctx, scope, "", 1); err != nil {
		t.Fatal("single-connection list blocked", err)
	}
	if _, err = repo.PersonalHistoryTurn(ctx, scope, c, older.Turns[0].ID); err != nil {
		t.Fatal("single-connection original turn blocked", err)
	}
	if _, err = repo.PersonalHistoryTurnByRun(ctx, scope, c, older.Turns[0].Run.ID); err != nil {
		t.Fatal("single-connection original run blocked", err)
	}
	_ = a // Fixture retains its own original pool; this read used only pool above.
}

func TestPersonalHistoryOriginalPointersRemainPrivateOutsidePage(t *testing.T) {
	a, store, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	stamp := time.Now()
	c := seedPersonalHistoryConversation(t, store.Pool, scope, stamp, "old pending pointer")
	other := seedPersonalHistoryConversation(t, store.Pool, scope, stamp, "different conversation")
	oldID := seedPersonalHistoryTurn(t, store.Pool, scope, c, stamp.Add(-time.Hour), "original private interaction")
	seedPersonalHistoryTurn(t, store.Pool, scope, c, stamp, "latest interaction")
	var parentRun string
	if err := store.Pool.QueryRow(ctx, `SELECT run_id FROM personal_agent_turns WHERE id=$1`, oldID).Scan(&parentRun); err != nil {
		t.Fatal(err)
	}
	proposalID, childRun := uuid.NewString(), uuid.NewString()
	frozen := personalImageFrozen{Proposal: PersonalProposal{ID: proposalID, Kind: "image", RunID: parentRun, ChildRunID: childRun, ArtifactRefs: []string{}}}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO personal_agent_proposals(id,conversation_id,run_id,tool_call_id,data,child_run_id) VALUES($1,$2,$3,'original-proposal',$4,$5)`, proposalID, c, parentRun, marshal(frozen), childRun); err != nil {
		t.Fatal(err)
	}
	page, err := a.Repo.PersonalTurnsPage(ctx, scope, c, "", 1)
	if err != nil || len(page.Turns) != 1 || page.Turns[0].ID == oldID {
		t.Fatal("fixture original must be outside first page", err, page)
	}
	svc := personalTestService(t, a, p)
	var beforeRuns, beforeOutbox int
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_outbox)`).Scan(&beforeRuns, &beforeOutbox); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"/turns/" + oldID, "/turns/by-run/" + parentRun, "/turns/by-run/" + childRun} {
		w := personalHTTP(t, svc, "GET", "/personal/conversations/"+c+suffix, nil, "")
		if w.Code != 200 {
			t.Fatal("original private pointer not recovered", suffix, w.Code, w.Body.String())
		}
		var body struct {
			Turn PersonalTurn `json:"turn"`
		}
		if err = json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Turn.ID != oldID || body.Turn.Run.ID != parentRun || len(body.Turn.Proposals) != 1 || body.Turn.Proposals[0].ChildRunID != childRun {
			t.Fatal("pointer recovered another execution", err, body)
		}
		w = personalHTTP(t, svc, "GET", "/personal/conversations/"+other+suffix, nil, "")
		if w.Code != 404 || strings.Contains(w.Body.String(), "original private interaction") {
			t.Fatal("pointer crossed conversation", suffix, w.Code, w.Body.String())
		}
	}
	peer := uuid.NewString()
	if _, err = store.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'pointer-peer','synthetic-unused')`, peer); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), p.WorkspaceID, peer); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"/turns/" + oldID, "/turns/by-run/" + parentRun, "/turns/by-run/" + childRun} {
		w := personalHTTP(t, svc, "GET", "/personal/conversations/"+c+suffix, nil, peer)
		if w.Code != 404 || strings.Contains(w.Body.String(), "original private interaction") {
			t.Fatal("pointer crossed owner", suffix, w.Code, w.Body.String())
		}
	}
	w := personalHTTP(t, svc, "GET", "/personal/conversations/"+c+"/turns/"+uuid.NewString(), nil, "")
	if w.Code != 404 {
		t.Fatal("missing original pointer must stay unresolved", w.Code, w.Body.String())
	}
	w = personalHTTP(t, svc, "GET", "/personal/conversations/"+c+"/turns/"+oldID+"?cursor=", nil, "")
	if w.Code != 400 || !strings.Contains(w.Body.String(), "PERSONAL_HISTORY_PAGE_INVALID") {
		t.Fatal("original pointer accepted unexpected query", w.Code, w.Body.String())
	}
	var afterRuns, afterOutbox int
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_outbox)`).Scan(&afterRuns, &afterOutbox); err != nil || afterRuns != beforeRuns || afterOutbox != beforeOutbox {
		t.Fatal("original pointer read dispatched work", beforeRuns, afterRuns, beforeOutbox, afterOutbox, err)
	}
}

func TestPersonalHistoryHundredThousandTurnsUseHeadAndBoundedIndex(t *testing.T) {
	// Load a real pre-095 legacy history, then run the actual upgrade. A bulk
	// fixture must not simulate 100,000 ordinary one-message transactions in a
	// single INSERT that repeatedly updates the same parent counter tuple.
	store, scope, migrations := personalHistoryBefore95Fixture(t)
	ctx := context.Background()
	repo := NewRepository(store.Pool)
	c := seedPersonalHistoryConversation(t, store.Pool, scope, time.Now(), "100000 stored synthetic turns")
	if _, err := store.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,result)
	 SELECT md5('r16-scale-run-'||i)::uuid::text,$1,'',$2,$3,'succeeded',
	 jsonb_build_object('scope',jsonb_build_object('workspaceId',$1::text,'actorId',$2::text),'goal','synthetic scale history'),
	 '{"text":"synthetic stored result"}'::jsonb FROM generate_series(1,100000) AS source(i)`, scope.WorkspaceID, scope.ActorID, c); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO personal_agent_turns(id,conversation_id,run_id,request,text)
	 SELECT md5('r16-scale-turn-'||i)::uuid::text,$1,md5('r16-scale-run-'||i)::uuid::text,'{}'::jsonb,'synthetic stored interaction' FROM generate_series(1,100000) AS source(i)`, c); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO personal_agent_conversations(id,workspace_id,actor_id,title) SELECT md5('r16-scale-other-topic-'||i)::uuid::text,$1,$2,'other private topic' FROM generate_series(1,1000) AS source(i)`, scope.WorkspaceID, scope.ActorID); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, migrations); err != nil {
		t.Fatal(err)
	}
	first, err := repo.personalHistoryIDs(ctx, scope, "turns", c, "", 2)
	if err != nil || len(first.IDs) != 2 || first.Next == "" {
		t.Fatal("large first page failed", err, first)
	}
	for i := 0; i < 5; i++ {
		page, err := repo.personalHistoryIDs(ctx, scope, "turns", c, "", 2)
		if err != nil || page.Next != first.Next || !page.ExpiresAt.Equal(first.ExpiresAt) {
			t.Fatal("unchanged large polling rebuilt history", err, page)
		}
	}
	var snapshotCount, itemCount int
	var head int64
	if err = store.Pool.QueryRow(ctx, `SELECT count(*),max(head_order) FROM personal_history_snapshots WHERE kind='turns' AND conversation_id=$1`, c).Scan(&snapshotCount, &head); err != nil {
		t.Fatal(err)
	}
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM personal_history_snapshot_items i JOIN personal_history_snapshots s ON s.id=i.snapshot_id WHERE s.kind='turns' AND s.conversation_id=$1`, c).Scan(&itemCount); err != nil || snapshotCount != 1 || itemCount != 0 {
		t.Fatal("large history copied source identities or polling snapshots", snapshotCount, itemCount, err)
	}
	// These are the exact bounded counter/page source queries, not an estimate
	// of total history size. Real EXPLAIN ANALYZE must read at most three rows.
	for _, query := range []string{
		`EXPLAIN (ANALYZE,FORMAT JSON) SELECT history_tail FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3`,
		`EXPLAIN (ANALYZE,FORMAT JSON) SELECT id,history_order FROM personal_agent_turns WHERE conversation_id=$1 AND history_order<=$2 ORDER BY history_order DESC LIMIT 3`,
	} {
		var raw []byte
		args := []any{c}
		sourceRelation := "personal_agent_turns"
		if strings.Contains(query, "$3") {
			args = append(args, scope.WorkspaceID, scope.ActorID)
			sourceRelation = "personal_agent_conversations"
		} else if strings.Contains(query, "$2") {
			args = append(args, head)
		}
		if err = store.Pool.QueryRow(ctx, query, args...).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var plan any
		if err = json.Unmarshal(raw, &plan); err != nil {
			t.Fatal(err)
		}
		indexNodes := 0
		var inspect func(any)
		inspect = func(value any) {
			switch node := value.(type) {
			case []any:
				for _, child := range node {
					inspect(child)
				}
			case map[string]any:
				if node["Relation Name"] == sourceRelation {
					kind, _ := node["Node Type"].(string)
					rows, _ := node["Actual Rows"].(float64)
					if !strings.Contains(kind, "Index") || rows > 3 {
						t.Fatalf("source query scanned beyond bounded index page: %s", raw)
					}
					indexNodes++
				}
				for _, child := range node {
					inspect(child)
				}
			}
		}
		inspect(plan)
		if indexNodes == 0 {
			t.Fatalf("source query did not use the history index: %s", raw)
		}
	}
	newID := seedPersonalHistoryTurn(t, store.Pool, scope, c, time.Now().Add(-time.Hour), "new accepted turn with an older display timestamp")
	older, err := repo.personalHistoryIDs(ctx, scope, "turns", c, first.Next, 2)
	if err != nil || len(older.IDs) != 2 {
		t.Fatal(err, older)
	}
	for _, id := range older.IDs {
		if id == newID {
			t.Fatal("new accepted order entered old snapshot")
		}
	}
	fresh, err := repo.personalHistoryIDs(ctx, scope, "turns", c, "", 2)
	if err != nil || len(fresh.IDs) != 2 || fresh.IDs[0] != newID {
		t.Fatal("fresh head omitted new accepted order", err, fresh)
	}
}

func TestPersonalHistoryExpiresListPayloadAndVersionsOnlyOnWrites(t *testing.T) {
	a, store, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	for i := 0; i < 3; i++ {
		seedPersonalHistoryConversation(t, store.Pool, scope, time.Now(), fmt.Sprintf("versioned %d", i))
	}
	first, err := a.Repo.PersonalConversationsPage(ctx, scope, "", 1)
	if err != nil || first.NextCursor == "" {
		t.Fatal(err, first)
	}
	var originalVersion int64
	if err = store.Pool.QueryRow(ctx, `SELECT revision FROM personal_history_owner_versions WHERE workspace_id=$1 AND actor_id=$2`, scope.WorkspaceID, scope.ActorID).Scan(&originalVersion); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		page, err := a.Repo.PersonalConversationsPage(ctx, scope, "", 1)
		if err != nil || page.NextCursor != first.NextCursor {
			t.Fatal("list polling failed O(1) version reuse", err, page)
		}
	}
	var currentVersion int64
	if err = store.Pool.QueryRow(ctx, `SELECT revision FROM personal_history_owner_versions WHERE workspace_id=$1 AND actor_id=$2`, scope.WorkspaceID, scope.ActorID).Scan(&currentVersion); err != nil || currentVersion != originalVersion {
		t.Fatal("reads bumped list source version", originalVersion, currentVersion, err)
	}
	var expiredSnapshot string
	if err = store.Pool.QueryRow(ctx, `UPDATE personal_history_snapshots SET expires_at=now()-interval '1 minute' WHERE id=(SELECT snapshot_id FROM personal_history_cursors WHERE token=$1) RETURNING id`, first.NextCursor).Scan(&expiredSnapshot); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.PersonalConversationsPage(ctx, scope, "", 1); err != nil {
		t.Fatal(err)
	}
	var payload, metadata int
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM personal_history_snapshot_items WHERE snapshot_id=$1),(SELECT count(*) FROM personal_history_snapshots WHERE id=$1)`, expiredSnapshot).Scan(&payload, &metadata); err != nil || payload != 0 || metadata != 1 {
		t.Fatal("expired payload retained or expiry explanation lost", payload, metadata, err)
	}
	if _, err = a.Repo.PersonalConversationsPage(ctx, scope, first.NextCursor, 1); err == nil || !strings.Contains(err.Error(), "这次历史读取已过期") {
		t.Fatal("expired bookmark could not explain its state", err)
	}
}

func TestPersonalHistoryOrderIsReadOnlyPrivateAndConsistentAcrossRoutes(t *testing.T) {
	a, store, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c := seedPersonalHistoryConversation(t, store.Pool, scope, time.Now(), "canonical wire ordering")
	other := seedPersonalHistoryConversation(t, store.Pool, scope, time.Now(), "another private counter")
	for i := 0; i < 4; i++ {
		seedPersonalHistoryTurn(t, store.Pool, scope, other, time.Now(), "other private activity")
	}
	svc := personalTestService(t, a, p)
	noMemories := false
	in := PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "store one original request", UseMemories: &noMemories}
	var original PersonalTurn
	for attempt := 0; attempt < 2; attempt++ {
		w := personalHTTP(t, svc, "POST", "/personal/conversations/"+c+"/messages", in, "")
		if w.Code != 202 {
			t.Fatal("original create/replay failed", w.Code, w.Body.String())
		}
		var body struct {
			Turn PersonalTurn `json:"turn"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Turn.HistoryOrder != "1" || body.Turn.ID != in.ID || body.Turn.Run.ID != in.RunID {
			t.Fatal("post leaked global count or changed immutable order", err, body)
		}
		original = body.Turn
	}
	page, err := a.Repo.PersonalTurnsPage(ctx, scope, c, "", 50)
	if err != nil || len(page.Turns) != 1 || page.Turns[0].HistoryOrder != original.HistoryOrder {
		t.Fatal("page order differs from accepted POST", err, page)
	}
	for _, suffix := range []string{"/turns/" + original.ID, "/turns/by-run/" + original.Run.ID} {
		w := personalHTTP(t, svc, "GET", "/personal/conversations/"+c+suffix, nil, "")
		var body struct {
			Turn PersonalTurn `json:"turn"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Turn.HistoryOrder != original.HistoryOrder {
			t.Fatal("original-pointer order changed", suffix, w.Code, w.Body.String())
		}
	}
	w := personalHTTP(t, svc, "POST", "/personal/conversations/"+c+"/messages", map[string]any{"id": uuid.NewString(), "runId": uuid.NewString(), "text": "try overriding order", "historyOrder": "999"}, "")
	if w.Code != 400 || !strings.Contains(w.Body.String(), "PERSONAL_INPUT_INVALID") {
		t.Fatal("client could submit read-only server order", w.Code, w.Body.String())
	}
	var ownRuns int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM personal_agent_turns WHERE conversation_id=$1`, c).Scan(&ownRuns); err != nil || ownRuns != 1 {
		t.Fatal("replay/order rejection added a turn", ownRuns, err)
	}
}
