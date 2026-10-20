package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestCanvasAgentPGDispatchingSpoolRevalidatesFinalOutputBeforeSink(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("真实目标，读回复不得自动改稿")
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "canvas-spool-synthetic", APIKey: "synthetic-only", AllowHTTP: true}}
	var sinks atomic.Int32
	a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
		sinks.Add(1)
		return "", fmt.Errorf("canvas read-only recovery reached artifact sink")
	}
	validRunID := ""
	for _, test := range []struct {
		name   string
		result gateway.Result
		want   string
	}{
		{"invalid-json", gateway.Result{Text: "模型返回的非JSON文字"}, "failed"},
		{"unexpected-artifact", gateway.Result{Text: `{"reply":"只讨论。","proposal":null,"issues":[]}`, Artifacts: []gateway.Artifact{{Name: "must-not-register.png", MIME: "image/png", Data: []byte("synthetic fixture bytes")}}}, "failed"},
		{"valid-null-proposal", gateway.Result{Text: `{"reply":"已读取必要资料，只讨论，等待作者选择。","proposal":null,"issues":[]}`}, "completed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			id := uuid.NewString()
			run := Run{ID: id, SessionID: id, CanvasAgent: &CanvasAgentBindingV1{SchemaVersion: 1, Mode: "general"}, Scope: Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{target}, AllowedTools: canvasAgentToolNames()}, Goal: "只讨论当前节点", Modality: "text", Mode: "discuss", Budget: canvasAgentBudget(), TargetSnapshot: &TargetSnapshot{SchemaVersion: 1, EntityID: target, Revision: 1}}
			if err := a.Repo.Create(ctx, run); err != nil {
				t.Fatal(err)
			}
			var err error
			run, err = a.Repo.Transition(ctx, id, Running, "")
			if err != nil {
				t.Fatal(err)
			}
			render, err := a.Repo.compileCanvasAgent(ctx, run)
			if err != nil {
				t.Fatal(err)
			}
			op := id + "-step-0001"
			attempt := Attempt{OperationID: op, RunID: id, Step: 1, Status: "dispatching", Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: run.Budget.MaxOutputTokens, Messages: render.Messages, Tools: canvasAgentSchemas(run.Scope)}, Render: render}
			owned, err := a.Repo.PrepareAttempt(ctx, run, attempt)
			if err != nil || !owned {
				t.Fatal("could not reserve real original attempt", owned, err)
			}
			if err = a.saveSpool(op, test.result); err != nil {
				t.Fatal(err)
			}
			for replay := 0; replay < 2; replay++ {
				step, err := a.ExecuteStep(ctx, StepInput{RunID: id, Step: 1})
				if err != nil || step.Outcome != test.want {
					t.Fatalf("replay=%d outcome=%s want=%s error=%v reason=%s", replay, step.Outcome, test.want, err, step.Reason)
				}
			}
			settled, err := a.Repo.Attempt(ctx, op)
			if err != nil {
				t.Fatal(err)
			}
			if test.want == "failed" && (settled.Status != "failed" || settled.Error == nil || settled.Error.Code != "CANVAS_AGENT_REPLY_INVALID") {
				t.Fatal("invalid original spool not permanently rejected", settled.Status, settled.Error)
			}
			if test.want == "completed" && (settled.Status != "succeeded" || !strings.Contains(settled.Result.Text, `"proposal":null`)) {
				t.Fatal("valid nullable proposal was lost", settled.Status, settled.Result.Text)
			}
			if test.want == "completed" {
				validRunID = id
			}
			var count int
			if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, id).Scan(&count); err != nil || count != 1 {
				t.Fatal("recovery created a replacement execution", count, err)
			}
		})
	}
	t.Run("ended-original-remains-readable-after-target-deletion", func(t *testing.T) {
		if validRunID == "" {
			t.Fatal("completed original fixture was not created")
		}
		if _, err := a.Repo.Transition(ctx, validRunID, Succeeded, ""); err != nil {
			t.Fatal(err)
		}
		_, err := store.Execute(ctx, principal, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.delete", SchemaVersion: 1, WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: principal.UserID}, Scope: domain.Scope{EntityIDs: []string{target}}, ExpectedRevisions: map[string]int64{target: 1}, Payload: marshal(map[string]any{"id": target})})
		if err != nil {
			t.Fatal("real target deletion failed", err)
		}
		server := httptest.NewServer(personalTestService(t, a, principal).Handler())
		defer server.Close()
		status, raw := canvasHTTPCall(t, server, "GET", "/runs/"+validRunID, nil, "")
		if status != 200 {
			t.Fatalf("ended original task became unreadable after deleting its target: %d %s", status, raw)
		}
		var recovered Run
		if err = json.Unmarshal(raw, &recovered); err != nil || recovered.ID != validRunID || recovered.State != Succeeded || recovered.CanvasToolProgress == nil || !strings.Contains(recovered.Result.Text, `"proposal":null`) {
			t.Fatalf("original result identity or safe progress was lost: error=%v body=%s", err, raw)
		}
	})
	if sinks.Load() != 0 {
		t.Fatal("canvas result reached sink", sinks.Load())
	}
	var assets, takes int
	if err := a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM assets),(SELECT count(*) FROM takes)`).Scan(&assets, &takes); err != nil || assets != 0 || takes != 0 {
		t.Fatal("canvas recovery published a candidate", assets, takes, err)
	}
}

func TestCanvasAgentPGPersonalCurrentRunsKeepsOtherActorsCanvasPrivate(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("共享节点资料与私人Canvas对话分开")
	peer := uuid.NewString()
	if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'canvas-personal-peer','synthetic-unused')`, peer); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), principal.WorkspaceID, peer); err != nil {
		t.Fatal(err)
	}
	ownerCanvas, peerCanvas, ordinary := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, record := range []struct {
		id, actor string
		canvas    bool
	}{{ownerCanvas, principal.UserID, true}, {peerCanvas, peer, true}, {ordinary, principal.UserID, false}} {
		run := Run{ID: record.id, SessionID: record.id, Scope: Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: record.actor}, Modality: "text", Mode: "discuss", Goal: "私有正文不得透过个人任务工具泄露"}
		if record.canvas {
			run.CanvasAgent = &CanvasAgentBindingV1{SchemaVersion: 1, Mode: "general"}
		}
		if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,'queued',$6)`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID, run.SessionID, marshal(run)); err != nil {
			t.Fatal(err)
		}
	}
	peerPrincipal := data.Principal{WorkspaceID: principal.WorkspaceID, UserID: peer, Role: "editor"}
	_, personal := personalTestTurn(t, a, peerPrincipal, "查看当前项目原任务的状态", project.ID, project.BranchID, target)
	call := canvasToolTestCall("current_runs_read", map[string]any{})
	message, err := a.executePersonalTool(ctx, personal, call)
	if err != nil {
		t.Fatal(err)
	}
	var value struct {
		Runs []struct {
			ID string `json:"id"`
		} `json:"runs"`
	}
	if err = json.Unmarshal([]byte(message.Content), &value); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, run := range value.Runs {
		seen[run.ID] = true
	}
	if seen[ownerCanvas] || !seen[peerCanvas] || !seen[ordinary] {
		t.Fatal("personal current_runs_read leaked another actor's Canvas task or hid authorized runs", seen)
	}
	if strings.Contains(message.Content, "私有正文") {
		t.Fatal("personal status projection leaked Canvas source text")
	}
}
