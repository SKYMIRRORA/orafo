package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func storyHTTPFixture(t *testing.T) (assetSearchHTTPFixture, domain.StoryOutlineRequest) {
	t.Helper()
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	tx, e := f.store.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	brief, e := data.ReadStoryOutlineBriefTx(ctx, tx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	input := domain.StoryOutlineInput{SchemaVersion: 1, RunID: domain.ID(), SessionID: domain.ID(), BranchID: f.project.BranchID, Idea: "修钟人等女儿回家。", BriefID: brief.BriefID, BriefRevision: brief.Revision, BriefDigest: data.BriefInputDigest(brief), ReadReferences: []string{}, Budget: domain.StoryOutlineBudget{MaxSteps: 1, MaxOutputTokens: 2000, MaxDurationSeconds: 120}}
	digest, e := domain.StoryOutlineInputDigest(input)
	if e != nil {
		t.Fatal(e)
	}
	suggestion := domain.StoryOutlineSuggestion{SchemaVersion: 1, Title: "门铃", Synopsis: "老人放下旧表，女儿推门。", Scenes: []domain.StoryOutlineScene{{LocalKey: "scene_1", Heading: "内景 钟表铺 黄昏", ActionKey: "action_1", Action: "老人停下修表。门铃响起。🕰️"}}, Shots: []domain.StoryOutlineShot{{LocalKey: "shot_1", SceneKey: "scene_1", SourceKey: "action_1", Title: "停下的手", Description: "近景，老人停下修表的手。", DurationSeconds: 5}}, Assumptions: []string{"女儿已离家多年为创作假设。"}}
	source := data.StoryOutlineResolvedProposal{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID, Input: input, Proposal: domain.StoryOutlineProposal{SchemaVersion: 1, ID: domain.ID(), RunID: input.RunID, InputDigest: digest, Suggestion: suggestion}}
	if _, e = f.store.Pool.Exec(ctx, `CREATE TABLE test_story_http_sources(id uuid PRIMARY KEY,source jsonb NOT NULL)`); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(source)
	if _, e = f.store.Pool.Exec(ctx, `INSERT INTO test_story_http_sources VALUES($1,$2)`, source.Proposal.ID, raw); e != nil {
		t.Fatal(e)
	}
	f.api.StoryOutlineResolver = func(ctx context.Context, tx pgx.Tx, p data.Principal, project, branch string, ref data.StoryOutlineProposalRef) (data.StoryOutlineResolvedProposal, error) {
		var out data.StoryOutlineResolvedProposal
		var raw []byte
		e := tx.QueryRow(ctx, `SELECT source FROM test_story_http_sources WHERE id=$1`, ref.ProposalID).Scan(&raw)
		if e != nil {
			return out, e
		}
		e = json.Unmarshal(raw, &out)
		return out, e
	}
	draft := domain.StoryOutlineDraft{Revision: 2, Suggestion: suggestion, SelectedSceneKeys: []string{"scene_1"}, SelectedShotKeys: []string{"shot_1"}}
	draft.Suggestion.Title = "归来"
	draft.Suggestion.Synopsis = "门铃响起时，老人终于放下等待多年的旧表。"
	return f, domain.StoryOutlineRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, Proposal: domain.StoryOutlineProposalRef{RunID: input.RunID, ProposalID: source.Proposal.ID}, Draft: draft}
}
func TestStoryOutlineHTTPPOSTResultGETSemanticReceiptAndUndo(t *testing.T) {
	f, r := storyHTTPFixture(t)
	server := httptest.NewServer(f.api)
	defer server.Close()
	prefix := "/api/v1/projects/" + f.project.ID
	posts := 0
	call := func(method, path string, body any, status int) []byte {
		t.Helper()
		var reader io.Reader
		if body != nil {
			raw, e := json.Marshal(body)
			if e != nil {
				t.Fatal(e)
			}
			reader = bytes.NewReader(raw)
		}
		q, e := http.NewRequest(method, server.URL+path, reader)
		if e != nil {
			t.Fatal(e)
		}
		q.AddCookie(f.cookie)
		q.Header.Set("Content-Type", "application/json")
		if method != "GET" {
			q.Header.Set("X-CSRF-Token", f.csrf)
		}
		if path == prefix+"/commands" {
			posts++
		}
		resp, e := server.Client().Do(q)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		raw, e := io.ReadAll(resp.Body)
		if e != nil {
			t.Fatal(e)
		}
		if resp.StatusCode != status {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, raw)
		}
		if method == "GET" && resp.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatal("receipt must not cache")
		}
		return raw
	}
	save := func(name string, raw []byte) {
		t.Helper()
		if out := os.Getenv("ORAFO_STORY_EVIDENCE"); out != "" {
			dir := filepath.Join(out, t.Name())
			if e := os.MkdirAll(dir, 0755); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(filepath.Join(dir, name+".json"), raw, 0644); e != nil {
				t.Fatal(e)
			}
		}
	}
	requestRaw, _ := json.MarshalIndent(r, "", "  ")
	save("apply-preview-request", requestRaw)
	praw := call("POST", prefix+"/scripts/outline-preview", r, 200)
	save("apply-preview", praw)
	var p domain.StoryOutlinePreview
	if e := json.Unmarshal(praw, &p); e != nil {
		t.Fatal(e)
	}
	c := textHTTPCommand(f, domain.StoryOutlineApply, domain.StoryOutlineApplyPayload{Request: r, Plan: p.Plan}, p.CommandScope.EntityIDs, p.ExpectedRevisions)
	c.CommandID = r.CommandID
	c.Scope = p.CommandScope
	intent, _ := json.MarshalIndent(c, "", "  ")
	save("apply-semantic-command", intent)
	post := call("POST", prefix+"/commands", c, 200)
	save("apply-post-result", post)
	var postObject domain.Row
	json.Unmarshal(post, &postObject)
	if postObject["state"] != nil || postObject["request"] != nil || postObject["commandId"] != c.CommandID {
		t.Fatal("POST is CommandResult, not semantic receipt")
	}
	get := call("GET", prefix+"/scripts/outline-commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, 200)
	save("apply-get-receipt", get)
	var accepted data.StoryOutlineAcceptedReceipt
	if e := json.Unmarshal(get, &accepted); e != nil {
		t.Fatal(e)
	}
	if accepted.State != "accepted" || accepted.Request.Type != domain.StoryOutlineApply || accepted.Request.CommandID != c.CommandID || !reflect.DeepEqual(accepted.Request.Scope, c.Scope) || accepted.RequestHash == "" {
		t.Fatal("GET failed semantic identity")
	}
	result, _ := json.Marshal(accepted.Result)
	var gotResult domain.Row
	json.Unmarshal(result, &gotResult)
	if !reflect.DeepEqual(postObject, gotResult) {
		t.Fatal("POST result differs from GET accepted result")
	}
	// Discarding the original response then GET never sends a second command.
	call("GET", prefix+"/scripts/outline-commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, 200)
	if posts != 1 {
		t.Fatal("receipt recovery replayed POST")
	}
	u := domain.StoryOutlineUndoRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, OriginalCommandID: c.CommandID}
	uraw := call("POST", prefix+"/scripts/outline-undo-preview", u, 200)
	save("undo-preview", uraw)
	var up domain.StoryOutlineUndoPreview
	if e := json.Unmarshal(uraw, &up); e != nil {
		t.Fatal(e)
	}
	uc := textHTTPCommand(f, domain.StoryOutlineUndo, domain.Row{"plan": up.Plan}, up.CommandScope.EntityIDs, up.ExpectedRevisions)
	uc.CommandID = u.CommandID
	uc.Scope = up.CommandScope
	ui, _ := json.MarshalIndent(uc, "", "  ")
	save("undo-semantic-command", ui)
	upost := call("POST", prefix+"/commands", uc, 200)
	save("undo-post-result", upost)
	uget := call("GET", prefix+"/scripts/outline-commands/"+uc.CommandID+"?branchId="+f.project.BranchID, nil, 200)
	save("undo-get-receipt", uget)
	var undoAccepted data.StoryOutlineAcceptedReceipt
	json.Unmarshal(uget, &undoAccepted)
	var expected, actual domain.Row
	rb, _ := json.Marshal(undoAccepted.Result)
	json.Unmarshal(rb, &expected)
	json.Unmarshal(upost, &actual)
	if undoAccepted.State != "accepted" || undoAccepted.Request.CommandID != uc.CommandID || !reflect.DeepEqual(expected, actual) {
		t.Fatal("undo POST/GET differs")
	}
	final := call("GET", prefix+"/scripts/outline-commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, 200)
	save("apply-get-after-undo", final)
	json.Unmarshal(final, &accepted)
	if accepted.UndoneBy == nil || *accepted.UndoneBy != uc.CommandID || posts != 2 {
		t.Fatal("bad group linkage")
	}
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	call("GET", prefix+"/scripts/outline-commands/"+c.CommandID+"?branchId="+f.project.BranchID, nil, 200)
	call("POST", prefix+"/commands", c, 403)
}

func TestStoryOutlineHTTPStrictRequestAndFreshAuth(t *testing.T) {
	f, r := storyHTTPFixture(t)
	prefix := "/api/v1/projects/" + f.project.ID + "/scripts/outline-preview"
	raw, _ := json.Marshal(r)
	var body domain.Row
	json.Unmarshal(raw, &body)
	body["input"] = domain.Row{"idea": "browser invented source"}
	asRow(t, request(f.api, "POST", prefix, body, f.cookie, f.csrf), 400)
	resolver := f.api.StoryOutlineResolver
	f.api.StoryOutlineResolver = func(ctx context.Context, tx pgx.Tx, p data.Principal, project, branch string, ref data.StoryOutlineProposalRef) (data.StoryOutlineResolvedProposal, error) {
		out, e := resolver(ctx, tx, p, project, branch, ref)
		if e != nil {
			return out, e
		}
		_, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID)
		return out, e
	}
	w := request(f.api, "POST", prefix, r, f.cookie, f.csrf)
	if w.Code == 200 || bytes.Contains(w.Body.Bytes(), []byte(r.Draft.Suggestion.Synopsis)) {
		t.Fatal("revoked request leaked content", w.Code)
	}
}
