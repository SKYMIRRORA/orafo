package harness

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"orafo/internal/drama"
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

func TestDramaCompletionDirectorReceiptUsesExactAtomicCandidateContract(t *testing.T) {
	for _, name := range []string{"valid", "wrong role", "wrong task", "wrong ref", "wrong kind", "duplicate candidate", "broken frozen hash", "wrong digest", "changed data", "incomplete", "wrong receipt"} {
		t.Run(name, func(t *testing.T) {
			binding, _ := directorCandidateFixture(t)
			raw, err := dramaDirectorInputRead(binding, marshal(map[string]any{"inputRefId": "candidate-source"}), "director-original-read")
			if err != nil {
				t.Fatal(err)
			}
			var read professionalRead
			if err = json.Unmarshal(raw, &read); err != nil {
				t.Fatal(err)
			}
			candidate := len(binding.Resources) - 1
			switch name {
			case "wrong role":
				binding.RoleID = "episode_writer"
			case "wrong task":
				binding.TaskType = "shot.plan"
			case "wrong ref":
				read.InputRefID = "script-source"
			case "wrong kind":
				binding.Resources[candidate].Kind = "candidate_script"
			case "duplicate candidate":
				binding.Resources = append(binding.Resources, binding.Resources[candidate])
			case "broken frozen hash":
				binding.Resources[candidate].Digest = strings.Repeat("0", 64)
			case "wrong digest":
				read.SourceDigest = strings.Repeat("0", 64)
			case "changed data":
				read.Data = json.RawMessage(`{"different":"candidate"}`)
			case "incomplete":
				read.Coverage.Complete = false
			case "wrong receipt":
				read.Coverage.ReadReceiptID = "another-original-call"
			}
			if got := dramaCompletionDirectorReceipt(binding, "director-original-read", marshal(read)); got != (name == "valid") {
				t.Fatal("director receipt proof", name, got)
			}
		})
	}
}

func TestDramaCompletionPGDirectorInputReadCurrentOriginalConsumer(t *testing.T) {
	a, store, principal, project, _ := productionFixture(t)
	ctx := context.Background()
	blocks, scenes := directorSourceTestBlocks()
	target, _, revision := directorSourceTestEntity(t, store, principal, project, "script", blocks, scenes)
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	request := dramaE2EPrepare(target, "shot.plan")
	request.ExpectedObjectRevision = revision
	producer := dramaGuardAdmit(t, a, scope, request)
	artifact := dramaGuardSeedDelivered(t, a, producer)
	producerTask, err := a.Repo.ProductionTask(ctx, producer.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := a.Repo.Production(ctx, producer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	request = dramaE2EPrepare(target, "shot.plan")
	request.ExpectedObjectRevision, request.PlanID, request.ExpectedPlanRevision = revision, plan.ID, plan.Revision
	request.Goal = "只核原导演候选读取证据，不派模型。"
	recipient := dramaGuardAdmit(t, a, scope, request)
	var raw []byte
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=1`, recipient.TaskID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var binding DramaTaskBinding
	if err = json.Unmarshal(raw, &binding); err != nil {
		t.Fatal(err)
	}
	// Explicit already-frozen candidate/receipt fixtures exercise real SQL
	// projection. They do not claim a produced director plan or provider result.
	candidate := DramaFrozenResource{InputRefID: "candidate-source", Kind: "production_artifact", ID: artifact.ID, Revision: int64(producerTask.Generation), Data: marshal(artifact.Report)}
	candidate.Digest = dramaHash(candidate.Data)
	binding.TaskType = "shot.revise"
	binding.Resources = append(binding.Resources, candidate)
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET task_type='shot.revise',binding=$1 WHERE task_id=$2 AND generation=1`, marshal(binding), recipient.TaskID); err != nil {
		t.Fatal(err)
	}
	readResult, err := dramaDirectorInputRead(binding, marshal(map[string]any{"inputRefId": "candidate-source"}), "director-original-read")
	if err != nil {
		t.Fatal(err)
	}
	op := recipient.RunID + "-step-0001"
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,1,'succeeded','{}','{}')`, op, recipient.RunID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO drama_agent_tool_calls(task_id,generation,call_id,operation_id,model_attempt_operation_id,args_digest,input_digest,request,status,result,completed_at) VALUES($1,1,'director-original-read',$2,$3,$4,$5,'{}','succeeded',$6,now())`, recipient.TaskID, drama.DirectorInputReadOperation, op, strings.Repeat("a", 64), binding.InputDigest, readResult); err != nil {
		t.Fatal(err)
	}
	read := func() []DramaCompletionConsumer {
		t.Helper()
		tx, e := a.Repo.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		consumers, e := dramaCompletionDirectorConsumersTx(ctx, tx, plan.ID, artifact.ID)
		if e != nil {
			t.Fatal(e)
		}
		return consumers
	}
	if got := read(); len(got) != 1 || got[0].TaskID != recipient.TaskID || got[0].ReceiptID != "director-original-read" || got[0].Kind != "read" {
		t.Fatal("actual director input read omitted", got)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_tool_calls SET input_digest=$1 WHERE task_id=$2`, strings.Repeat("c", 64), recipient.TaskID); err != nil {
		t.Fatal(err)
	}
	if got := read(); len(got) != 0 {
		t.Fatal("wrong original input digest accepted", got)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_tool_calls SET input_digest=$1,result=jsonb_set(result,'{coverage,complete}','false') WHERE task_id=$2`, binding.InputDigest, recipient.TaskID); err != nil {
		t.Fatal(err)
	}
	if got := read(); len(got) != 0 {
		t.Fatal("incomplete receipt accepted", got)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_tool_calls SET result=$1,operation_id='drama.script.revision.read' WHERE task_id=$2`, readResult, recipient.TaskID); err != nil {
		t.Fatal(err)
	}
	if got := read(); len(got) != 0 {
		t.Fatal("another operation borrowed director read schema", got)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_tool_calls SET operation_id=$1 WHERE task_id=$2`, drama.DirectorInputReadOperation, recipient.TaskID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE production_tasks SET generation=2 WHERE id=$1`, recipient.TaskID); err != nil {
		t.Fatal(err)
	}
	if got := read(); len(got) != 0 {
		t.Fatal("old director generation borrowed by new task", got)
	}
}
