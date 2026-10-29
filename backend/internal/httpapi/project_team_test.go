package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

type teamHTTPPerson struct {
	id, csrf string
	cookie   *http.Cookie
}

func teamHTTPSetup(t *testing.T) (*Server, *data.Store, domain.Project, domain.TeamRef, []teamHTTPPerson) {
	t.Helper()
	api, store := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "协作负责人", "password": "team-owner-local-test"}, nil, "")
	session := asRow(t, setup, 201)
	owner := teamHTTPPerson{domain.String(domain.DecodeRow(session["user"]), "id"), domain.String(session, "csrfToken"), setup.Result().Cookies()[0]}
	workspace := domain.String(domain.DecodeRow(session["workspace"]), "id")
	if e := store.GrantTier(context.Background(), workspace, "yuhua"); e != nil {
		t.Fatal(e)
	}
	projectRow := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "三人协作验收", "kind": "blank"}, owner.cookie, owner.csrf), 201)
	var project domain.Project
	raw, _ := json.Marshal(projectRow)
	if e := json.Unmarshal(raw, &project); e != nil {
		t.Fatal(e)
	}
	people := []teamHTTPPerson{owner}
	for i, role := range []string{"editor", "reviewer", "viewer"} {
		invite := asRow(t, request(api, "POST", "/api/v1/invitations", domain.Row{"role": role, "expiresInHours": 24}, owner.cookie, owner.csrf), 201)
		joinedW := request(api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "协作成员" + string(rune('甲'+i)), "password": "team-member-local-test"}, nil, "")
		joined := asRow(t, joinedW, 201)
		people = append(people, teamHTTPPerson{domain.String(domain.DecodeRow(joined["user"]), "id"), domain.String(joined, "csrfToken"), joinedW.Result().Cookies()[0]})
	}
	entityID := domain.ID()
	payload, _ := json.Marshal(domain.Row{"id": entityID, "type": "note", "title": "当前正式稿", "content": "原有文字与数据保持"})
	cmd := domain.Command{CommandID: domain.ID(), Type: "entity.create", SchemaVersion: 1, WorkspaceID: workspace, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: owner.id}, Payload: payload, CorrelationID: domain.ID()}
	asRow(t, request(api, "POST", "/api/v1/projects/"+project.ID+"/commands", cmd, owner.cookie, owner.csrf), 200)
	return api, store, project, domain.TeamRef{Kind: "entity", ID: entityID, Revision: 1}, people
}

func teamHTTPCommand(t *testing.T, api *Server, project string, who teamHTTPPerson, cmd domain.TeamCommand) domain.TeamReceipt {
	t.Helper()
	w := request(api, "POST", "/api/v1/projects/"+project+"/team/commands", cmd, who.cookie, who.csrf)
	if w.Code != 200 {
		t.Fatalf("team %s HTTP %d: %s", cmd.Action, w.Code, w.Body.String())
	}
	var receipt domain.TeamReceipt
	if e := json.Unmarshal(w.Body.Bytes(), &receipt); e != nil {
		t.Fatal(e)
	}
	return receipt
}

func TestHTTPProjectTeamThreePeopleFixedReviewAndOriginalReceipts(t *testing.T) {
	api, store, project, target, people := teamHTTPSetup(t)
	path := "/api/v1/projects/" + project.ID + "/team"
	input := domain.TeamCommand{CommandID: domain.ID(), BranchID: project.BranchID, Action: "create", Title: "固定稿审核", Goal: "核对当前稿，保留原文", AssigneeID: people[1].id, ReviewerIDs: []string{people[2].id}, Targets: []domain.TeamRef{target}, Completion: "reviewed"}
	created := teamHTTPCommand(t, api, project.ID, people[0], input)
	replayed := teamHTTPCommand(t, api, project.ID, people[0], input)
	if replayed.Item.ID != created.Item.ID || !replayed.Replayed || replayed.EventID != created.EventID {
		t.Fatal("replay created another responsibility", created, replayed)
	}
	changed := input
	changed.Title = "同身份不同意图"
	asRow(t, request(api, "POST", path+"/commands", changed, people[0].cookie, people[0].csrf), 409)
	recovery := asRow(t, request(api, "GET", path+"/commands/"+input.CommandID+"?branchId="+project.BranchID, nil, people[0].cookie, ""), 200)
	if recovery["commandId"] != input.CommandID || recovery["actorId"] != people[0].id {
		t.Fatal("wrong original receipt", recovery)
	}
	asRow(t, request(api, "GET", path+"/commands/"+input.CommandID+"?branchId="+project.BranchID, nil, people[1].cookie, ""), 404)
	accept := domain.TeamCommand{CommandID: domain.ID(), BranchID: project.BranchID, Action: "accept", ItemID: created.Item.ID, ExpectedRevision: created.Item.Revision}
	asRow(t, request(api, "POST", path+"/commands", accept, people[2].cookie, people[2].csrf), 403)
	accepted := teamHTTPCommand(t, api, project.ID, people[1], accept)
	submit := domain.TeamCommand{CommandID: domain.ID(), BranchID: project.BranchID, Action: "submit", ItemID: accepted.Item.ID, ExpectedRevision: accepted.Item.Revision, Submission: &domain.TeamSubmissionInput{Refs: []domain.TeamRef{target}, Note: "这是已保存的原稿固定版本"}}
	submitted := teamHTTPCommand(t, api, project.ID, people[1], submit)
	if submitted.Item.Submission == nil || submitted.Item.Submission.RoundID == "" {
		t.Fatal("missing fixed review", submitted)
	}
	decide := domain.TeamCommand{CommandID: domain.ID(), BranchID: project.BranchID, Action: "decide", ItemID: submitted.Item.ID, ExpectedRevision: submitted.Item.Revision, Decision: "approved", Note: "已读此固定版"}
	approved := teamHTTPCommand(t, api, project.ID, people[2], decide)
	if approved.Item.Submission == nil || approved.Item.Submission.ReviewStatus != "approved" {
		t.Fatal("assigned reviewer did not decide", approved)
	}
	var state domain.TeamSnapshot
	w := request(api, "GET", path+"?branchId="+project.BranchID, nil, people[3].cookie, "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil || len(state.Items) != 1 || state.Items[0].State != "completed" {
		t.Fatal("current team state", w.Code, w.Body.String())
	}
	// A local review does not become the project's formal currentReview or phase.
	var purpose string
	if e := store.Pool.QueryRow(context.Background(), `SELECT purpose FROM review_rounds WHERE id=$1`, approved.Item.Submission.RoundID).Scan(&purpose); e != nil || purpose != "assignment" {
		t.Fatal(purpose, e)
	}
	overview, e := store.ProjectOverview(context.Background(), data.Principal{UserID: people[0].id, WorkspaceID: approved.WorkspaceID, Role: "owner"}, project.ID, "")
	if e != nil || overview["phase"].(domain.ProjectPhase).Stage != "draft" {
		t.Fatal("assignment review polluted project lifecycle", overview, e)
	}
	var content string
	var runs int
	store.Pool.QueryRow(context.Background(), `SELECT content FROM creative_entities WHERE id=$1`, target.ID).Scan(&content)
	store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM runtime_runs`).Scan(&runs)
	if content != "原有文字与数据保持" || runs != 0 {
		t.Fatal("organization mutated work or dispatched a model", content, runs)
	}
}

func TestHTTPProjectTeamRejectsUnknownDuplicateAndCrossRoleWrites(t *testing.T) {
	api, _, project, _, people := teamHTTPSetup(t)
	base := "/api/v1/projects/" + project.ID + "/team"
	asRow(t, request(api, "GET", base+"?branchId="+project.BranchID, nil, nil, ""), 401)
	asRow(t, request(api, "GET", base+"?branchId="+project.BranchID+"&branchId="+project.BranchID, nil, people[0].cookie, ""), 400)
	asRow(t, request(api, "GET", base+"?branchId="+project.BranchID+"&producerActor="+people[1].id, nil, people[0].cookie, ""), 400)
	for _, body := range []string{`{"commandId":"` + domain.ID() + `","commandId":"` + domain.ID() + `","branchId":"` + project.BranchID + `","action":"create","expectedRevision":0}`, `{"commandId":"` + domain.ID() + `","branchId":"` + project.BranchID + `","action":"create","expectedRevision":0,"actorId":"` + people[1].id + `"}`, `null`, `{"title":"\ud800"}`} {
		r := httptest.NewRequest("POST", base+"/commands", strings.NewReader(body))
		r.AddCookie(people[0].cookie)
		r.Header.Set("X-CSRF-Token", people[0].csrf)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatal("malformed command accepted", w.Code, w.Body.String())
		}
	}
	asRow(t, request(api, "POST", base+"/commands", domain.TeamCommand{CommandID: domain.ID(), BranchID: project.BranchID, Action: "create"}, people[0].cookie, ""), 403)
	asRow(t, request(api, "POST", base+"/commands", domain.TeamCommand{CommandID: domain.ID(), BranchID: project.BranchID, Action: "create"}, people[3].cookie, people[3].csrf), 403)
}
