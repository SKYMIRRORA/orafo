package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func archiveInput(c NodeConversation, archived bool) NodeConversationArchiveRequest {
	return NodeConversationArchiveRequest{OperationID: uuid.NewString(), ProjectID: c.ProjectID, BranchID: c.BranchID, TargetObjectID: c.TargetObjectID, ExpectedMetadataRevision: c.MetadataRevision, Archived: archived}
}
func archivePOST(t *testing.T, s *Service, c NodeConversation, in NodeConversationArchiveRequest) *httptest.ResponseRecorder {
	t.Helper()
	return personalHTTP(t, s, "POST", "/node-conversations/"+c.ID+"/archive-operations", in, "")
}
func archiveGET(t *testing.T, s *Service, c NodeConversation, in NodeConversationArchiveRequest) NodeConversationArchiveReceipt {
	t.Helper()
	w := personalHTTP(t, s, "GET", "/node-conversations/"+c.ID+"/archive-operations/"+in.OperationID, nil, "")
	var out NodeConversationArchiveReceipt
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatalf("archive GET %d %s", w.Code, w.Body.String())
	}
	return out
}
func TestNodeConversationArchiveStrictInputsAndCookieOnly(t *testing.T) {
	c := NodeConversation{ProjectID: uuid.NewString(), BranchID: uuid.NewString(), TargetObjectID: uuid.NewString(), MetadataRevision: "1"}
	in := archiveInput(c, true)
	if !nodeArchiveRequestValid(in) {
		t.Fatal("valid metadata rejected")
	}
	for _, rev := range []string{"0", "01", "-1", "1.0", "9223372036854775808"} {
		in.ExpectedMetadataRevision = rev
		if nodeArchiveRequestValid(in) {
			t.Fatal(rev)
		}
	}
	s := NewService(nil, nil, nil)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/node-conversations/"+uuid.NewString()+"/archive-operations", nil)
	r.Header.Set("Authorization", "Bearer fixture")
	s.Handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, value := range []string{"1", "TRUE", "", "false&archived=true"} {
		r := httptest.NewRequest("GET", "/node-conversations?projectId="+c.ProjectID+"&branchId="+c.BranchID+"&archived="+value, nil)
		if _, _, _, _, err := nodePageQuery(r, true); err == nil {
			t.Fatal("invalid archive query", value)
		}
	}
	in.ExpectedMetadataRevision = "1"
	raw, _ := json.Marshal(in)
	for name, body := range map[string]string{
		"null-action":       strings.Replace(string(raw), `"archived":true`, `"archived":null`, 1),
		"duplicate-action":  strings.Replace(string(raw), `"archived":true`, `"archived":true,"archived":false`, 1),
		"numeric-revision":  strings.Replace(string(raw), `"expectedMetadataRevision":"1"`, `"expectedMetadataRevision":1`, 1),
		"hidden-body-field": strings.TrimSuffix(string(raw), "}") + `,"instruction":"must not be stored"}`,
		"trailing-document": string(raw) + ` {}`,
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest("POST", "/node-conversations/"+uuid.NewString()+"/archive-operations", strings.NewReader(body))
			s.Handler().ServeHTTP(w, r)
			if w.Code != 400 || !strings.Contains(w.Body.String(), "NODE_CONVERSATION_REQUEST_INVALID") {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}
func TestNodeConversationArchiveTypedDigestGolden(t *testing.T) {
	id := func(n string) string { return "10000000-0000-4000-8000-00000000000" + n }
	in := NodeConversationArchiveRequest{OperationID: id("7"), ProjectID: id("4"), BranchID: id("5"), TargetObjectID: id("6"), ExpectedMetadataRevision: "9007199254740993", Archived: true}
	typed := struct {
		ThreadID string                         `json:"threadId"`
		Request  NodeConversationArchiveRequest `json:"request"`
	}{id("8"), in}
	raw, _ := json.Marshal(typed)
	t.Log("typed JSON", string(raw), "digest", nodeDigest(typed))
	const expected = "be798c35572b735936aaaeaa0ab2bcee9a9aa00a9a4616f963a2a04ce187f370"
	if nodeDigest(typed) != expected {
		t.Fatal("Go/TS golden digest drift", nodeDigest(typed))
	}
}
func TestNodeConversationArchiveExactFieldNamesBeforeAuthority(t *testing.T) {
	in := NodeConversationArchiveRequest{OperationID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString(), TargetObjectID: uuid.NewString(), ExpectedMetadataRevision: "1", Archived: true}
	raw, _ := json.Marshal(in)
	fields := map[string]any{"Archived": false, "ARCHIVED": true, "OperationID": uuid.NewString(), "ProjectID": uuid.NewString(), "BranchID": uuid.NewString(), "TargetObjectID": uuid.NewString(), "ExpectedMetadataRevision": "2", "operationID": in.OperationID}
	for alias, value := range fields {
		t.Run(alias, func(t *testing.T) {
			calls := 0
			s := NewService(nil, nil, nil)
			s.SetAuthorize(func(*http.Request) (string, string, error) {
				calls++
				return "", "", nodeError("UNAUTHORIZED", "no database should be reached")
			})
			extra, _ := json.Marshal(value)
			body := strings.TrimSuffix(string(raw), "}") + `,"` + alias + `":` + string(extra) + `}`
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/node-conversations/"+uuid.NewString()+"/archive-operations", strings.NewReader(body)))
			if w.Code != 400 || !strings.Contains(w.Body.String(), "NODE_CONVERSATION_REQUEST_INVALID") || calls != 0 {
				t.Fatalf("alias %s HTTP%d authorityCalls%d %s", alias, w.Code, calls, w.Body.String())
			}
		})
	}
	for _, key := range []string{"operationId", "projectId", "branchId", "targetObjectId", "expectedMetadataRevision", "archived"} {
		for _, mode := range []string{"missing", "null"} {
			t.Run(mode+"-"+key, func(t *testing.T) {
				var body map[string]json.RawMessage
				if err := json.Unmarshal(raw, &body); err != nil {
					t.Fatal(err)
				}
				if mode == "missing" {
					delete(body, key)
				} else {
					body[key] = json.RawMessage("null")
				}
				request, _ := json.Marshal(body)
				calls := 0
				s := NewService(nil, nil, nil)
				s.SetAuthorize(func(*http.Request) (string, string, error) {
					calls++
					return "", "", nodeError("UNAUTHORIZED", "no database should be reached")
				})
				w := httptest.NewRecorder()
				s.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/node-conversations/"+uuid.NewString()+"/archive-operations", strings.NewReader(string(request))))
				if w.Code != 400 || calls != 0 {
					t.Fatal(w.Code, calls, w.Body.String())
				}
			})
		}
	}
}
func TestNodeConversationArchiveAliasRequestsNeverWriteMetadata(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, create("closed archive request"))
	ctx := context.Background()
	calls := 0
	authorize := s.authorize
	s.SetAuthorize(func(r *http.Request) (string, string, error) { calls++; return authorize(r) })
	for _, alias := range []string{`"Archived":false`, `"OperationID":"` + uuid.NewString() + `"`, `"ExpectedMetadataRevision":"2"`, `"ARCHIVED":true`} {
		raw, _ := json.Marshal(archiveInput(c, true))
		body := strings.TrimSuffix(string(raw), "}") + "," + alias + "}"
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/node-conversations/"+c.ID+"/archive-operations", strings.NewReader(body)))
		if w.Code != 400 {
			t.Errorf("case alias was accepted or persisted HTTP%d %s", w.Code, w.Body.String())
		}
	}
	if calls != 0 {
		t.Errorf("invalid ingress reached authority %d times", calls)
	}
	var revision string
	var archived bool
	if err := store.Pool.QueryRow(ctx, `SELECT metadata_revision::text,archived FROM node_conversations WHERE id=$1`, c.ID).Scan(&revision, &archived); err != nil || revision != "1" || archived {
		t.Errorf("invalid ingress changed original metadata: %s %v %v", revision, archived, err)
	}
	for _, table := range []string{"node_conversation_archive_operations", "node_conversation_turns", "runtime_runs", "runtime_attempts", "billing_holds", "provider_usage"} {
		var n int
		if err := store.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != 0 {
			t.Errorf("invalid ingress wrote %s %d %v", table, n, err)
		}
	}
	// A required false is a real action, not an absent field. The same canonical
	// six keys continue to work; the typed request digest remains unchanged.
	if !t.Failed() {
		in := archiveInput(c, false)
		if w := archivePOST(t, s, c, in); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		receipt := archiveGET(t, s, c, in)
		if receipt.Archived || receipt.MetadataRevision != "2" || receipt.Request.Archived {
			t.Fatal(receipt)
		}
	}
}
func TestNodeConversationArchiveUnknownRunAndLargeMetadataRemainExact(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	s := personalTestService(t, a, p)
	ctx := context.Background()
	c := nodeTestCreate(t, s, project.ID, project.BranchID, create("unknown original"))
	run := nodeTestCanvas(c, uuid.NewString(), "original unchanged", "0")
	if w := personalHTTP(t, s, "POST", "/canvas-agent/runs", run, ""); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET state='waiting_external',reason='unknown_outcome' WHERE id=$1`, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE node_conversations SET metadata_revision=9007199254740993 WHERE id=$1`, c.ID); err != nil {
		t.Fatal(err)
	}
	var before string
	if err := store.Pool.QueryRow(ctx, `SELECT md5(to_jsonb(r)::text) FROM runtime_runs r WHERE id=$1`, run.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	c.MetadataRevision = "9007199254740993"
	in := archiveInput(c, true)
	if w := archivePOST(t, s, c, in); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if receipt := archiveGET(t, s, c, in); receipt.MetadataRevision != "9007199254740994" {
		t.Fatal(receipt)
	}
	if w := personalHTTP(t, s, "POST", "/canvas-agent/runs", run, ""); w.Code != 202 {
		t.Fatal("original unknown replay was changed", w.Code, w.Body.String())
	}
	var after string
	if err := store.Pool.QueryRow(ctx, `SELECT md5(to_jsonb(r)::text) FROM runtime_runs r WHERE id=$1`, run.ID).Scan(&after); err != nil || after != before {
		t.Fatal(before, after, err)
	}
	w := personalHTTP(t, s, "GET", "/node-conversations/"+c.ID, nil, "")
	var detail NodeConversationDetail
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil || len(detail.Turns) != 1 || detail.Turns[0].RunID != run.ID || detail.Turns[0].Run.State != WaitingExternal || detail.Turns[0].Run.Reason != "unknown_outcome" {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, table := range []string{"runtime_attempts", "billing_holds", "provider_usage"} {
		var n int
		if err := store.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != 0 {
			t.Fatal(table, n, err)
		}
	}
}
func TestNodeConversationArchiveConcurrentSameOperationReplaysOnce(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, create("same operation"))
	in := archiveInput(c, true)
	var wg sync.WaitGroup
	responses := make(chan *httptest.ResponseRecorder, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); responses <- archivePOST(t, s, c, in) }()
	}
	wg.Wait()
	close(responses)
	var first string
	for w := range responses {
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		if first != "" && first != w.Body.String() {
			t.Fatal("replay receipt changed")
		}
		first = w.Body.String()
	}
	var count int
	var revision string
	if err := store.Pool.QueryRow(context.Background(), `SELECT metadata_revision::text FROM node_conversations WHERE id=$1`, c.ID).Scan(&revision); err != nil || revision != "2" {
		t.Fatal(revision, err)
	}
	if err := store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM node_conversation_archive_operations WHERE operation_id=$1`, in.OperationID).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
func TestNodeConversationArchiveLostACKReplayCASAndMetadataOnly(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, create("archive private"))
	in := archiveInput(c, true)
	if w := archivePOST(t, s, c, in); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	} // Discard the successful ACK.
	original := archiveGET(t, s, c, in)
	if original.State != "applied" || !original.Archived || original.MetadataRevision != "2" {
		t.Fatal(original)
	}
	active, e := a.Repo.NodeConversationsPage(ctx, nodeScope(Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}, c), "", "", 30)
	if e != nil || len(active.Conversations) != 0 {
		t.Fatal(active, e)
	}
	archived, e := a.Repo.NodeConversationsArchivePage(ctx, nodeScope(Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}, c), "", "", 30, true)
	if e != nil || len(archived.Conversations) != 1 || !archived.Conversations[0].ReadOnly {
		t.Fatal(archived, e)
	}
	restore := archiveInput(archived.Conversations[0], false)
	if w := archivePOST(t, s, c, restore); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := archivePOST(t, s, c, in); w.Code != 200 {
		t.Fatal("legal original replay after restore", w.Code, w.Body.String())
	}
	if got := archiveGET(t, s, c, in); !reflect.DeepEqual(got, original) {
		t.Fatal("historical receipt changed", got, original)
	}
	changed := in
	changed.Archived = false
	if w := archivePOST(t, s, c, changed); w.Code != 409 {
		t.Fatal("rebound op", w.Code)
	}
	stale := archiveInput(c, true)
	if w := archivePOST(t, s, c, stale); w.Code != 409 {
		t.Fatal("stale metadata CAS", w.Code, w.Body.String())
	}
	rejected := archiveGET(t, s, c, stale)
	if rejected.State != "conflict" || rejected.MetadataRevision != "3" || rejected.Archived {
		t.Fatal(rejected)
	}
	if w := archivePOST(t, s, c, stale); w.Code != 409 {
		t.Fatal(w.Code)
	}
	var runs, attempts, holds, usage, turns int
	if e = store.Pool.QueryRow(ctx, `SELECT(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM billing_holds),(SELECT count(*) FROM provider_usage),(SELECT count(*) FROM node_conversation_turns)`).Scan(&runs, &attempts, &holds, &usage, &turns); e != nil || runs+attempts+holds+usage+turns != 0 {
		t.Fatal(runs, attempts, holds, usage, turns, e)
	}
	for _, key := range []string{"title", "instruction", "prompt", "text", "draft"} {
		if strings.Contains(string(marshal(original)), `"`+key+`"`) {
			t.Fatal("receipt leaked body field", key)
		}
	}
}
func TestNodeConversationArchiveAcceptedRunStillReplaysAndCompletes(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, create("archive running"))
	request := nodeTestCanvas(c, uuid.NewString(), "原要求完整保留", "0")
	if w := personalHTTP(t, s, "POST", "/canvas-agent/runs", request, ""); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	in := archiveInput(c, true)
	if w := archivePOST(t, s, c, in); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := personalHTTP(t, s, "POST", "/canvas-agent/runs", request, ""); w.Code != 202 {
		t.Fatal("archive blocked original replay", w.Code, w.Body.String())
	}
	if w := personalHTTP(t, s, "POST", "/canvas-agent/runs", nodeTestCanvas(c, uuid.NewString(), "不得新发", "1"), ""); w.Code != 409 {
		t.Fatal("archive admitted fresh run", w.Code, w.Body.String())
	}
	nodeTestFinish(t, store.Pool, request.ID, Succeeded, `{"reply":"归档后原回执仍保留","proposal":null,"issues":[]}`)
	var detail NodeConversationDetail
	w := personalHTTP(t, s, "GET", "/node-conversations/"+c.ID, nil, "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil || len(detail.Turns) != 1 || detail.Turns[0].RunID != request.ID || detail.Turns[0].Instruction != request.Instruction || !strings.Contains(detail.Turns[0].Run.Result.Text, "归档后原回执") {
		t.Fatal(w.Code, w.Body.String())
	}
	var count int
	if e := store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM runtime_runs`).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
}
func TestNodeConversationArchiveConcurrentDifferentOperationsCAS(t *testing.T) {
	a, _, p, project, create := productionFixture(t)
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, create("archive race"))
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for _, state := range []bool{false, true} {
		wg.Add(1)
		go func(state bool) { defer wg.Done(); statuses <- archivePOST(t, s, c, archiveInput(c, state)).Code }(state)
	}
	wg.Wait()
	close(statuses)
	ok, conflicts := 0, 0
	for code := range statuses {
		if code == 200 {
			ok++
		} else if code == 409 {
			conflicts++
		} else {
			t.Fatal(code)
		}
	}
	if ok != 1 || conflicts != 1 {
		t.Fatal(ok, conflicts)
	}
}
func TestNodeConversationArchiveFrozenListFilterAndSearchCursor(t *testing.T) {
	a, _, p, project, create := productionFixture(t)
	s := personalTestService(t, a, p)
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: project.ID, BranchID: project.BranchID}
	all := map[string]NodeConversation{}
	for i := 0; i < 3; i++ {
		c := nodeTestCreate(t, s, project.ID, project.BranchID, create("archive cursor"))
		all[c.ID] = c
	}
	first, err := a.Repo.NodeConversationsPage(context.Background(), scope, "", "", 1)
	if err != nil || first.NextCursor == "" {
		t.Fatal(first, err)
	}
	var moved NodeConversation
	for id, c := range all {
		if id != first.Conversations[0].ID {
			moved = c
			break
		}
	}
	if w := archivePOST(t, s, moved, archiveInput(moved, true)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err = a.Repo.NodeConversationsArchivePage(context.Background(), scope, "", first.NextCursor, 1, true); err == nil {
		t.Fatal("active cursor used in archive filter")
	}
	seen := map[string]bool{first.Conversations[0].ID: true}
	for cursor := first.NextCursor; cursor != ""; {
		page, e := a.Repo.NodeConversationsPage(context.Background(), scope, "", cursor, 1)
		if e != nil {
			t.Fatal(e)
		}
		for _, c := range page.Conversations {
			if seen[c.ID] {
				t.Fatal("duplicate", c.ID)
			}
			seen[c.ID] = true
		}
		cursor = page.NextCursor
	}
	if len(seen) != 3 {
		t.Fatal("snapshot skipped moved topic", seen)
	}
	fresh, err := a.Repo.NodeConversationsPage(context.Background(), scope, "", "", 10)
	if err != nil || len(fresh.Conversations) != 2 {
		t.Fatal(fresh, err)
	}
	archived, err := a.Repo.NodeConversationsArchivePage(context.Background(), scope, "", "", 10, true, "文稿")
	if err != nil || len(archived.Conversations) != 1 || archived.Conversations[0].ID != moved.ID {
		t.Fatal(archived, err)
	}
}
func TestNodeConversationArchiveCurrentPermissionTargetRemovalAndPrivateScope(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	s := personalTestService(t, a, p)
	ctx := context.Background()
	target := create("removed archive target")
	c := nodeTestCreate(t, s, project.ID, project.BranchID, target)
	in := archiveInput(c, true)
	peer := uuid.NewString()
	if _, e := store.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'archive-peer','synthetic-unused')`, peer); e != nil {
		t.Fatal(e)
	}
	if _, e := store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role)VALUES($1,$2,$3,'editor')`, uuid.NewString(), p.WorkspaceID, peer); e != nil {
		t.Fatal(e)
	}
	for _, verb := range []string{"POST", "GET"} {
		path := "/node-conversations/" + c.ID + "/archive-operations"
		var body any = in
		if verb == "GET" {
			path += "/" + in.OperationID
			body = nil
		}
		if w := personalHTTP(t, s, verb, path, body, peer); w.Code != 404 {
			t.Fatal("foreign actor", verb, w.Code, w.Body.String())
		}
	}
	bad := in
	bad.TargetObjectID = uuid.NewString()
	if w := archivePOST(t, s, c, bad); w.Code != 404 {
		t.Fatal("wrong target scope", w.Code)
	}
	if _, e := store.Pool.Exec(ctx, `DELETE FROM board_items WHERE entity_id=$1;`, target); e != nil {
		t.Fatal(e)
	}
	if _, e := store.Pool.Exec(ctx, `DELETE FROM creative_entities WHERE id=$1`, target); e != nil {
		t.Fatal(e)
	}
	if _, e := store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if w := archivePOST(t, s, c, in); w.Code != 200 {
		t.Fatal("private read-only metadata organization denied", w.Code, w.Body.String())
	}
	if _, e := store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if w := personalHTTP(t, s, "GET", "/node-conversations/"+c.ID+"/archive-operations/"+in.OperationID, nil, ""); w.Code != 403 {
		t.Fatal("revoked", w.Code, w.Body.String())
	}
}
func TestNodeConversationArchiveCommitFailureRollsBackMetadataAndReceipt(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, create("atomic archive"))
	in := archiveInput(c, true)
	ctx := context.Background()
	if _, e := store.Pool.Exec(ctx, `CREATE FUNCTION reject_archive_commit()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'fixture archive commit failure';END;$$;CREATE CONSTRAINT TRIGGER reject_archive_commit AFTER INSERT ON node_conversation_archive_operations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION reject_archive_commit()`); e != nil {
		t.Fatal(e)
	}
	if _, e := a.Repo.ArchiveNodeConversation(ctx, Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}, c.ID, in); e == nil {
		t.Fatal("commit failed to reject")
	}
	var archived bool
	var rev string
	var ops int
	if e := store.Pool.QueryRow(ctx, `SELECT archived,metadata_revision::text,(SELECT count(*) FROM node_conversation_archive_operations) FROM node_conversations WHERE id=$1`, c.ID).Scan(&archived, &rev, &ops); e != nil || archived || rev != "1" || ops != 0 {
		t.Fatal(archived, rev, ops, e)
	}
	if _, e := store.Pool.Exec(ctx, `DROP TRIGGER reject_archive_commit ON node_conversation_archive_operations;DROP FUNCTION reject_archive_commit()`); e != nil {
		t.Fatal(e)
	}
	if w := archivePOST(t, s, c, in); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}
func TestNodeConversationArchiveSingleConnectionCancellationReleasesPool(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	s := personalTestService(t, a, p)
	c := nodeTestCreate(t, s, project.ID, project.BranchID, create("max1 archive"))
	cfg := store.Pool.Config()
	cfg.MaxConns = 1
	pool, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	repo := NewRepository(pool)
	owner := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	in := archiveInput(c, true)
	out, e := repo.ArchiveNodeConversation(context.Background(), owner, c.ID, in)
	if e != nil || out.State != "applied" {
		t.Fatal(out, e)
	}
	if _, e = repo.NodeConversationArchiveOperation(context.Background(), owner, c.ID, in.OperationID); e != nil {
		t.Fatal(e)
	}
	locker, e := store.Pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer locker.Rollback(context.Background())
	if _, e = locker.Exec(context.Background(), `SELECT user_id FROM memberships WHERE workspace_id=$1 AND user_id=$2 FOR UPDATE`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	_, e = repo.NodeConversationArchiveOperation(ctx, owner, c.ID, in.OperationID)
	if !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal("lock timeout", e)
	}
	_ = locker.Rollback(context.Background())
	fresh, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	if _, e = repo.NodeConversationArchiveOperation(fresh, owner, c.ID, in.OperationID); e != nil {
		t.Fatal("pool not released", e)
	}
}
