package harness

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestDramaCompletionPGNativeReadRequiresOriginalFullPageUnion(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("固定原正文。")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	writer := dramaGuardAdmit(t, a, scope, dramaE2EPrepare(target, "episode.draft"))
	payload := dramaE2EDraftPayload()
	payload["blocks"] = append(payload["blocks"].([]any), map[string]any{"blockId": "second-action", "kind": "action", "sceneId": "scene-main", "speakerId": nil, "text": "她把信移到灯下。"})
	artifact, _ := dramaMaterializeSeedReport(t, a, writer, payload)
	plan, err := a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	request := dramaE2EPrepare(target, "script.audit")
	request.PlanID = plan.ID
	request.ExpectedPlanRevision = plan.Revision
	request.CandidateArtifactID = artifact.ID
	reviewer := dramaGuardAdmit(t, a, scope, request)
	var raw []byte
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=1`, reviewer.TaskID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var binding DramaTaskBinding
	if err = json.Unmarshal(raw, &binding); err != nil {
		t.Fatal(err)
	}
	var resource DramaFrozenResource
	for _, r := range binding.Resources {
		if r.Kind == "candidate_script" {
			resource = r
		}
	}
	var view dramaBlockRead
	if err = json.Unmarshal(resource.Data, &view); err != nil || len(view.Blocks) != 2 {
		t.Fatal("expected two original blocks", view, err)
	}
	partial, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "candidate-script", BlockIDs: []string{view.Blocks[0].BlockID}}, "partial", nil)
	if err != nil || !partial.Coverage.Complete {
		t.Fatal("subset must demonstrate misleading complete=true", partial, err)
	}
	first, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "candidate-script", MaxBlocks: 1}, "page-one", nil)
	if err != nil || first.NextCursor == nil {
		t.Fatal(first, err)
	}
	second, err := dramaReadFrozen(binding, dramaReadArgs{InputRefID: "candidate-script", MaxBlocks: 1, Cursor: *first.NextCursor}, "page-two", []json.RawMessage{marshal(first)})
	if err != nil {
		t.Fatal(err)
	}
	if len(dramaCompletionNativeCoverage(resource, []json.RawMessage{marshal(partial)})) != 0 {
		t.Fatal("selected subset claimed full reading")
	}
	if len(dramaCompletionNativeCoverage(resource, []json.RawMessage{marshal(first), marshal(second)})) != 2 {
		t.Fatal("full original page union not recognized")
	}
	// Seed explicit original tool-receipt records, not a supplier response or a
	// completed model Run. These rows test the real SQL projection and corruption
	// refusals; the production Runtime read path has separate integration tests.
	op := reviewer.RunID + "-step-0001"
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,1,'succeeded','{}','{}')`, op, reviewer.RunID); err != nil {
		t.Fatal(err)
	}
	insert := func(call string, page dramaBlockRead, digest string) {
		t.Helper()
		_, e := a.Repo.Pool.Exec(ctx, `INSERT INTO drama_agent_tool_calls(task_id,generation,call_id,operation_id,model_attempt_operation_id,args_digest,input_digest,request,status,result,completed_at) VALUES($1,1,$2,'drama.script.revision.read',$3,$4,$5,'{}','succeeded',$6,now())`, reviewer.TaskID, call, op, strings.Repeat("a", 64), digest, marshal(page))
		if e != nil {
			t.Fatal(e)
		}
	}
	read := func() []DramaCompletionConsumer {
		t.Helper()
		tx, e := a.Repo.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		out, e := dramaCompletionNativeConsumersTx(ctx, tx, plan.ID, artifact.ID)
		if e != nil {
			t.Fatal(e)
		}
		return out
	}
	insert("partial", partial, binding.InputDigest)
	if out := read(); len(out) != 0 {
		t.Fatal("subset produced complete consumer", out)
	}
	insert("page-one", first, binding.InputDigest)
	insert("page-two", second, strings.Repeat("c", 64))
	if out := read(); len(out) != 0 {
		t.Fatal("wrong input digest completed coverage", out)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_tool_calls SET input_digest=$1 WHERE task_id=$2 AND call_id='page-two'`, binding.InputDigest, reviewer.TaskID); err != nil {
		t.Fatal(err)
	}
	if out := read(); len(out) != 3 {
		t.Fatal("original full page union missing", out)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_tool_calls SET result=jsonb_set(result,'{documentDigest}','"wrong"') WHERE task_id=$1 AND call_id='page-two'`, reviewer.TaskID); err != nil {
		t.Fatal(err)
	}
	if out := read(); len(out) != 0 {
		t.Fatal("wrong document digest accepted", out)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_tool_calls SET result=$1 WHERE task_id=$2 AND call_id='page-two'`, marshal(second), reviewer.TaskID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE production_tasks SET generation=2 WHERE id=$1`, reviewer.TaskID); err != nil {
		t.Fatal(err)
	}
	if out := read(); len(out) != 0 {
		t.Fatal("old generation reads borrowed by current task", out)
	}
}
