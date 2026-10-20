package harness

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func TestSandboxPGPersonalReportReadScopeStateSourceAndIntegrity(t *testing.T) {
	a, fixture, input, scope := sandboxDBFixture(t)
	ctx := context.Background()
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "owner"}
	conversation, parent := personalTestTurn(t, a, p, "检查当前项目素材的视频和配音", input.ProjectID, input.BranchID, "")
	parent, err := a.Repo.Transition(ctx, parent.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	inspect := gateway.ToolCall{ID: "report-inspect-original", Type: "function"}
	inspect.Function.Name, inspect.Function.Arguments = "sandbox_inspect", string(marshal(map[string]any{"assetIds": input.AssetIDs}))
	accepted, err := a.executePersonalTool(ctx, parent, inspect)
	if err != nil {
		t.Fatal(err)
	}
	var acceptedValue map[string]any
	if err = json.Unmarshal([]byte(accepted.Content), &acceptedValue); err != nil {
		t.Fatal(err)
	}
	if acceptedValue["reportReadRequired"] != true || acceptedValue["supportedMeasurements"] == nil || acceptedValue["unsupportedAnalyses"] == nil || acceptedValue["nextTool"].(map[string]any)["name"] != "sandbox_report_read" {
		t.Fatal("admission did not describe the measured-facts contract", acceptedValue)
	}
	child, err := a.Repo.Get(ctx, acceptedValue["runId"].(string))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("public-child-has-independent-session", func(t *testing.T) {
		if child.SessionID == parent.SessionID || child.SessionID == conversation.ID {
			t.Fatal("public inspection child exposes private conversation session identity")
		}
	})
	call := gateway.ToolCall{ID: "report-read-original", Type: "function"}
	call.Function.Name, call.Function.Arguments = "sandbox_report_read", string(marshal(map[string]any{"runId": child.ID}))
	read := func(run Run, tool gateway.ToolCall) (gateway.Message, map[string]any, error) {
		message, e := a.executePersonalTool(ctx, run, tool)
		value := map[string]any{}
		if e == nil {
			e = json.Unmarshal([]byte(message.Content), &value)
		}
		return message, value, e
	}
	t.Run("pending-is-not-report-and-read-does-not-dispatch", func(t *testing.T) {
		_, value, e := read(parent, call)
		if e != nil || value["ready"] != false || value["report"] != nil || value["resource"] != nil || fixture.starts != 0 || value["runId"] != child.ID {
			t.Fatal(value, fixture.starts, e)
		}
	})
	t.Run("strict-UUID-only-no-URL-or-file", func(t *testing.T) {
		for _, raw := range []string{`{}`, `{"runId":"not-a-uuid"}`, `{"runId":"00000000-0000-0000-0000-000000000000"}`, `{"runId":"` + child.ID + `","url":"http://127.0.0.1/private"}`, `{"runId":"` + child.ID + `","path":"/private/file"}`, `{"runId":"` + child.ID + `","runId":"` + child.ID + `"}`} {
			invalid := call
			invalid.Function.Arguments = raw
			if _, _, e := read(parent, invalid); e == nil {
				t.Fatal("unsafe report argument accepted", raw)
			}
		}
	})
	t.Run("cross-project-branch-workspace-and-non-sandbox-denied", func(t *testing.T) {
		for _, field := range []string{"project", "branch", "workspace"} {
			wrong, binding := parent, *parent.PersonalAgent
			wrong.PersonalAgent = &binding
			switch field {
			case "project":
				binding.ProjectID = uuid.NewString()
			case "branch":
				binding.BranchID = uuid.NewString()
			case "workspace":
				wrong.Scope.WorkspaceID = uuid.NewString()
			}
			if _, _, e := read(wrong, call); e == nil {
				t.Fatal("foreign report scope accepted", field)
			}
		}
		wrong := call
		wrong.Function.Arguments = string(marshal(map[string]any{"runId": parent.ID}))
		if _, _, e := read(parent, wrong); e == nil {
			t.Fatal("personal discussion treated as sandbox report")
		}
	})
	t.Run("another-authorized-actor-is-not-report-owner", func(t *testing.T) {
		peer := uuid.NewString()
		if _, e := a.Repo.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'report-peer','synthetic-unused')`, peer); e != nil {
			t.Fatal(e)
		}
		if _, e := a.Repo.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), scope.WorkspaceID, peer); e != nil {
			t.Fatal(e)
		}
		_, peerRun := personalTestTurn(t, a, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: peer, Role: "editor"}, "查看原检查报告", input.ProjectID, input.BranchID, "")
		peerRun, e := a.Repo.Transition(ctx, peerRun.ID, Running, "")
		if e != nil {
			t.Fatal(e)
		}
		if _, _, e = read(peerRun, call); e == nil || !strings.Contains(e.Error(), "TOOL_DENIED") {
			t.Fatal("peer read another actor's report", e)
		}
	})
	if _, err = a.Repo.Transition(ctx, child.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	if out, e := a.SandboxStep(ctx, child.ID); e != nil || out.Outcome != "completed" {
		t.Fatal(out, e)
	}
	if _, err = a.Repo.Transition(ctx, child.ID, Succeeded, ""); err != nil {
		t.Fatal(err)
	}
	message, measured, err := read(parent, call)
	if err != nil {
		t.Fatal(err)
	}
	op, err := fixture.Get(ctx, child.SandboxInspection.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("completed-report-is-the-actual-validated-artifact", func(t *testing.T) {
		var actual map[string]any
		if e := json.Unmarshal(op.Report, &actual); e != nil {
			t.Fatal(e)
		}
		resource := measured["resource"].(map[string]any)
		if measured["ready"] != true || measured["runId"] != child.ID || measured["operationId"] != child.SandboxInspection.OperationID || !reflect.DeepEqual(measured["report"], actual) || resource["sha256"] != op.ReportSHA256 {
			t.Fatal("report tool changed real facts", measured)
		}
		if strings.Contains(message.Content, parent.SessionID) || strings.Contains(message.Content, conversation.ID) {
			t.Fatal("report tool exposed private conversation identity")
		}
	})
	t.Run("stored-report-integrity-rechecked-on-read", func(t *testing.T) {
		if _, e := a.Repo.Pool.Exec(ctx, `UPDATE sandbox_artifacts SET data=set_byte(data,0,32) WHERE run_id=$1 AND output_slot='report'`, child.ID); e != nil {
			t.Fatal(e)
		}
		if _, _, e := read(parent, call); e == nil || !strings.Contains(e.Error(), "SANDBOX_OUTPUT_INVALID") {
			t.Fatal("changed stored bytes returned as measured facts", e)
		}
		if _, e := a.Repo.Pool.Exec(ctx, `UPDATE sandbox_artifacts SET data=$2 WHERE run_id=$1 AND output_slot='report'`, child.ID, []byte(op.Report)); e != nil {
			t.Fatal(e)
		}
	})
	t.Run("follow-up-can-read-original-report-without-inspect-permission", func(t *testing.T) {
		_, followup := personalTestTurn(t, a, p, "查看原检查的实际报告，不要新增检查", input.ProjectID, input.BranchID, "")
		followup, e := a.Repo.Transition(ctx, followup.ID, Running, "")
		if e != nil {
			t.Fatal(e)
		}
		if !followup.Scope.AllowsTool("sandbox_report_read") || followup.Scope.AllowsTool("sandbox_inspect") {
			t.Fatal("read requires new execution authorization", followup.Scope.AllowedTools)
		}
		if _, value, e := read(followup, call); e != nil || value["ready"] != true {
			t.Fatal(value, e)
		}
		_, noProject := personalTestTurn(t, a, p, "查看报告", "", "", "")
		if noProject.Scope.AllowsTool("sandbox_report_read") {
			t.Fatal("projectless discussion acquired report tool")
		}
	})
	// A persisted tool reply is re-authorized before the next model step.
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'succeeded','{}','{}',$3)`, parent.ID+"-step-0001", parent.ID, marshal(gateway.Result{ToolCalls: []gateway.ToolCall{call}, ToolMessages: []gateway.Message{message}})); err != nil {
		t.Fatal(err)
	}
	compiled, err := a.Repo.compilePersonal(ctx, parent)
	if err != nil || compiled.PersonalSandboxReports[child.ID] != op.ReportSHA256 {
		t.Fatal("current report could not enter model context", err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE asset_use_records SET revision=revision+1 WHERE asset_id=$1`, input.AssetIDs[0]); err != nil {
		t.Fatal(err)
	}
	t.Run("compiled-report-revoked-before-dispatch-commit-is-denied", func(t *testing.T) {
		stale := Attempt{RunID: parent.ID, Step: 2, OperationID: parent.ID + "-step-0002", Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: 4000}, Render: compiled}
		if committed, e := a.Repo.PrepareAttempt(ctx, parent, stale); e == nil || committed || !strings.Contains(e.Error(), "SANDBOX_SOURCE_REVOKED") {
			t.Fatal("stale compiled report committed provider dispatch", committed, e)
		}
		var attempts int
		if e := a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE operation_id=$1`, stale.OperationID).Scan(&attempts); e != nil || attempts != 0 {
			t.Fatal("withdrawn report saved new provider attempt", attempts, e)
		}
	})
	t.Run("source-withdrawal-denies-read-and-settled-context-replay", func(t *testing.T) {
		if _, _, e := read(parent, call); e == nil || !strings.Contains(e.Error(), "SANDBOX_SOURCE_REVOKED") {
			t.Fatal("withdrawn report readable", e)
		}
		if _, e := a.Repo.compilePersonal(ctx, parent); e == nil || !strings.Contains(e.Error(), "SANDBOX_SOURCE_REVOKED") {
			t.Fatal("withdrawn settled report sent to next model step", e)
		}
	})
	const stale = "REPORT_ONLY_OLD_ASSISTANT_FACTS"
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, parent.ID, marshal(gateway.Result{Text: stale})); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Transition(ctx, parent.ID, Succeeded, ""); err != nil {
		t.Fatal(err)
	}
	next, _, err := a.Repo.CreatePersonalTurn(ctx, Scope{WorkspaceID: scope.WorkspaceID, ActorID: scope.ActorID}, conversation.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "继续讨论原项目", ProjectID: input.ProjectID, BranchID: input.BranchID})
	if err != nil {
		t.Fatal(err)
	}
	if render, e := a.Repo.compilePersonal(ctx, next); e != nil || strings.Contains(string(marshal(render.Messages)), stale) {
		t.Fatal("withdrawn report-dependent old answer returned to model", e)
	}
	var inspections, dispatches, takes int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*),COALESCE(sum(dispatch_count),0) FROM sandbox_inspections`).Scan(&inspections, &dispatches); err != nil {
		t.Fatal(err)
	}
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM takes`).Scan(&takes); err != nil {
		t.Fatal(err)
	}
	if inspections != 1 || dispatches != 1 || fixture.starts != 1 || takes != 0 {
		t.Fatal("read tool changed execution or project effects", inspections, dispatches, fixture.starts, takes)
	}
}
