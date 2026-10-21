package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestDramaHTTPPGAdmissionPrivacyAndControls(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("林青把信封放到桌上，发现封口已经破损。")
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "explicit-drama-http-fixture", APIKey: "local-fixture-never-dispatched", AllowHTTP: true}}
	a.Repo.LoadBrief = func(context.Context, Scope) (domain.BriefInputSnapshot, error) {
		return domain.BriefInputSnapshot{BriefID: "fixture-ready-brief", Revision: 9, Ready: true, Text: "现有可用需求", Revisions: map[string]int64{"brief": 9}}, nil
	}
	server := httptest.NewServer(personalTestService(t, a, principal).Handler())
	defer server.Close()
	status, raw := canvasHTTPCall(t, server, "GET", "/drama-agents/v1/catalog", nil, "")
	if status != 200 {
		t.Fatalf("catalog=%d %s", status, raw)
	}
	request := dramaE2EPrepare(target, "episode.draft")
	prepareBody := dramaPrepareHTTP{ProjectID: project.ID, BranchID: project.BranchID, DramaPrepareRequest: request}
	status, raw = canvasHTTPCall(t, server, "POST", "/drama-agents/v1/plans/prepare", prepareBody, "")
	var prepared DramaPrepared
	if status != 200 || json.Unmarshal(raw, &prepared) != nil || prepared.InputDigest == "" {
		t.Fatalf("prepare=%d %s", status, raw)
	}
	admitBody := dramaAdmitHTTP{ProjectID: project.ID, BranchID: project.BranchID, DramaAdmitRequest: DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: request.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: request.Budget.MaxSteps, ApproveOutputTokensPerCall: request.Budget.MaxOutputTokens}}
	status, raw = canvasHTTPCall(t, server, "POST", "/drama-agents/v1/plans", admitBody, "")
	var receipt DramaAdmissionReceipt
	if status != 202 || json.Unmarshal(raw, &receipt) != nil {
		t.Fatalf("admit=%d %s", status, raw)
	}
	original, err := a.Repo.Production(ctx, receipt.PlanID)
	if err != nil || len(original.Tasks) != 1 {
		t.Fatalf("plan=%+v %v", original, err)
	}
	child := original.Tasks[0]
	status, raw = canvasHTTPCall(t, server, "POST", "/drama-agents/v1/plans", admitBody, "")
	var replay DramaAdmissionReceipt
	if status != 202 || json.Unmarshal(raw, &replay) != nil || replay.RunID != receipt.RunID || replay.TaskID != receipt.TaskID {
		t.Fatalf("replay=%d %s", status, raw)
	}
	preparePath := "/drama-agents/v1/prepares/" + request.CommandID + "?projectId=" + project.ID + "&branchId=" + project.BranchID
	for _, path := range []string{preparePath, "/drama-agents/v1/plans/" + original.ID, "/plans/" + original.ID, "/runs/" + child.RunID, "/runs/" + original.RunID} {
		status, raw = canvasHTTPCall(t, server, "GET", path, nil, "")
		if status != 200 {
			t.Fatalf("owner %s=%d %s", path, status, raw)
		}
	}
	peer := uuid.NewString()
	if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'drama-http-authorized-peer','unused-fixture')`, peer); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), principal.WorkspaceID, peer); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{preparePath, "/drama-agents/v1/plans/" + original.ID, "/plans/" + original.ID, "/runs/" + child.RunID, "/runs/" + original.RunID} {
		status, raw = canvasHTTPCall(t, server, "GET", path, nil, peer)
		if status != 404 {
			t.Fatalf("peer %s=%d %s", path, status, raw)
		}
	}
	for _, path := range []string{"/plans?projectId=" + project.ID + "&branchId=" + project.BranchID, "/runs?projectId=" + project.ID + "&branchId=" + project.BranchID} {
		status, raw = canvasHTTPCall(t, server, "GET", path, nil, peer)
		if status != 200 || bytes.Contains(raw, []byte(original.ID)) || bytes.Contains(raw, []byte(child.RunID)) || bytes.Contains(raw, []byte(original.RunID)) {
			t.Fatalf("peer list leaked private identity: %s=%d %s", path, status, raw)
		}
	}
	bad, err := http.NewRequest("POST", server.URL+"/drama-agents/v1/plans/prepare", bytes.NewBufferString(`{"projectId":"a","projectId":"b"}`))
	if err != nil {
		t.Fatal(err)
	}
	bad.Header.Set("Content-Type", "application/json")
	response, err := server.Client().Do(bad)
	if err != nil {
		t.Fatal(err)
	}
	badRaw, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != 400 || !bytes.Contains(badRaw, []byte("DRAMA_JSON_INVALID")) {
		t.Fatalf("duplicate=%d %s", response.StatusCode, badRaw)
	}
	for _, kind := range []string{"pause", "resume"} {
		current, err := a.Repo.Production(ctx, original.ID)
		if err != nil {
			t.Fatal(err)
		}
		command := dramaControlHTTP{MessageID: uuid.NewString(), Kind: kind, TaskIDs: []string{child.ID}, ExpectedPlanRevision: current.Revision, ExpectedTaskRevisions: map[string]int64{child.ID: current.Tasks[0].Revision}}
		status, raw = canvasHTTPCall(t, server, "POST", "/drama-agents/v1/plans/"+original.ID+"/inputs", command, "")
		if status != 202 {
			t.Fatalf("%s=%d %s", kind, status, raw)
		}
		tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: original.ID})
		if err != nil {
			t.Fatalf("%s apply failed with ready Brief: %v", kind, err)
		}
		updated, err := a.Repo.Production(ctx, original.ID)
		if err != nil || updated.Tasks[0].RunID != child.RunID || updated.Tasks[0].Generation != child.Generation {
			t.Fatalf("%s changed original identity: %+v %v", kind, updated, err)
		}
		if kind == "pause" && (updated.Tasks[0].State != "paused" || len(tick.Dispatch) != 0) {
			t.Fatalf("pause not applied: %+v %+v", updated.Tasks, tick)
		}
		if kind == "resume" && len(tick.Dispatch) != 1 {
			t.Fatalf("resume blocked or duplicated: %+v %+v", updated.Tasks, tick)
		}
	}
	var attempts int
	if err := a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, child.RunID).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatalf("HTTP control unexpectedly dispatched model: %d %v", attempts, err)
	}
}
