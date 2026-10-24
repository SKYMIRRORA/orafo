package harness

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/drama"
)

// Earlier delivered reports are explicit storage preconditions. The pending
// reviews below use real prepare/admit, durable read tools/final proposals and
// ProductionFinish. No provider is contacted and no pricing/quality is claimed.
func dramaSettlementPendingReview(t *testing.T, a *Activities, admitted DramaAdmissionReceipt, resolved []string, emitFinding bool) ProductionDispatch {
	t.Helper()
	ctx := context.Background()
	run, err := a.Repo.Get(ctx, admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := a.Repo.DramaContext(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	op := run.ID + "-synthetic-saved-receipt"
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'succeeded','{}','{}','{}')`, op, run.ID); err != nil {
		t.Fatal(err)
	}
	readIDs := []string{}
	var candidate dramaBlockRead
	for _, resource := range binding.Resources {
		if resource.Kind != "entity" && resource.Kind != "script" && resource.Kind != "candidate_script" {
			continue
		}
		call := canvasToolReply("read-"+resource.InputRefID, "drama_script_revision_read", map[string]any{"inputRefId": resource.InputRefID})
		reply, err := a.executeDramaAgentTool(ctx, run, 1, call)
		if err != nil {
			t.Fatal(err)
		}
		var read dramaBlockRead
		if err = json.Unmarshal([]byte(reply.Content), &read); err != nil {
			t.Fatal(err)
		}
		readIDs = append(readIDs, read.Coverage.ReadReceiptID)
		if resource.Kind == "candidate_script" {
			candidate = read
		}
	}
	if len(candidate.Blocks) == 0 {
		t.Fatal("missing actual candidate read")
	}
	ids := []string{}
	for _, block := range candidate.Blocks {
		ids = append(ids, block.BlockID)
	}
	findings := []any{}
	outcome := "supported"
	if emitFinding {
		outcome = "missing"
		findings = append(findings, map[string]any{"findingId": "late-audit-issue", "code": "EPISODE_UNFILMABLE_ACTION", "severity": "required", "classification": "semantic", "anchorIds": []string{ids[0]}, "evidenceIds": []string{candidate.Coverage.ReadReceiptID}, "expectedChange": "继续核对动作。", "ownerTaskType": "episode.revise", "recheckRule": "独立审阅固定候选。"})
	}
	payload := map[string]any{"reviewedRefId": "candidate-script", "reviewScope": map[string]any{"episodeIds": []string{"ep-1"}, "sceneIds": candidate.SceneIDs, "blockIds": ids}, "coverage": map[string]any{"readReceiptIds": readIDs, "omittedTargets": []string{}}, "criteria": []any{map[string]any{"criterion": "filmability", "outcome": outcome, "anchorIds": []string{ids[0]}, "explanation": "按固定候选的可见动作逐项复核。"}}, "findings": findings, "resolvedFindingIds": resolved, "unresolved": []string{}}
	report := json.RawMessage(dramaE2ERoleResult(binding.TaskType, binding.InputDigest, payload))
	if err = drama.ValidatePayload(binding.TaskType, report); err != nil {
		t.Fatal(err)
	}
	if err = a.Repo.ValidateDramaResultEvidence(ctx, run, marshal(payload)); err != nil {
		t.Fatal("pending report lacks real fixed read evidence", err)
	}
	if _, err = a.Repo.SaveDramaFinalResult(ctx, run, 1, report); err != nil {
		t.Fatal(err)
	}
	result := run.Result
	result.Text, result.Outcome, result.UsageCertainty = string(report), "succeeded", "reported"
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET state='succeeded',result=$2 WHERE id=$1`, run.ID, marshal(result)); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE runtime_attempts SET result=$2 WHERE operation_id=$1`, op, marshal(result)); err != nil {
		t.Fatal(err)
	}
	d := run.ProductionDomain
	return ProductionDispatch{TaskID: run.ProductionTaskID, RunID: run.ID, Generation: run.ProductionGeneration, ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: d.SchemaVersion, Kind: d.Kind, InvocationID: d.InvocationID, OperationID: d.OperationID, ItemID: d.ItemID}}
}

func TestDramaSettlementPGAuthorityAtArtifactAndFindingCommit(t *testing.T) {
	for _, mode := range []string{"authorized", "membership revoked", "project archived"} {
		t.Run(mode, func(t *testing.T) {
			a, _, principal, project, create := productionFixture(t)
			ctx := context.Background()
			target := create("完整原稿应保持不变。")
			scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
			writer := dramaGuardAdmit(t, a, scope, dramaE2EPrepare(target, "episode.draft"))
			first, _ := dramaMaterializeSeedReport(t, a, writer, dramaE2EDraftPayload())
			admitReview := func(kind, candidate string, findings []string) DramaAdmissionReceipt {
				plan, err := a.Repo.Production(ctx, writer.PlanID)
				if err != nil {
					t.Fatal(err)
				}
				req := dramaE2EPrepare(target, kind)
				req.PlanID, req.ExpectedPlanRevision, req.CandidateArtifactID, req.RecheckFindingIDs = plan.ID, plan.Revision, candidate, findings
				return dramaGuardAdmit(t, a, scope, req)
			}
			oldReview := admitReview("script.audit", first.ID, nil)
			oldPayload := map[string]any{"reviewedRefId": "candidate-script", "reviewScope": map[string]any{"episodeIds": []string{"ep-1"}, "sceneIds": []string{"scene-main"}, "blockIds": []string{"new-action"}}, "coverage": map[string]any{"readReceiptIds": []string{"synthetic-previous-read"}, "omittedTargets": []string{}}, "criteria": []any{map[string]any{"criterion": "filmability", "outcome": "missing", "anchorIds": []string{"new-action"}, "explanation": "原候选缺少动作。"}}, "findings": []any{map[string]any{"findingId": "original-issue", "code": "EPISODE_UNFILMABLE_ACTION", "severity": "required", "classification": "semantic", "anchorIds": []string{"new-action"}, "evidenceIds": []string{"synthetic-previous-read"}, "expectedChange": "补可见动作。", "ownerTaskType": "episode.revise", "recheckRule": "核对新候选。"}}, "resolvedFindingIds": []string{}, "unresolved": []string{}}
			_, findings := dramaMaterializeSeedReport(t, a, oldReview, oldPayload)
			plan, err := a.Repo.Production(ctx, writer.PlanID)
			if err != nil {
				t.Fatal(err)
			}
			task, err := a.Repo.ProductionTask(ctx, writer.TaskID)
			if err != nil {
				t.Fatal(err)
			}
			rework, err := a.Repo.PrepareDramaRework(ctx, scope, DramaReworkCommand{CommandID: uuid.NewString(), TargetTaskID: task.ID, Generation: task.Generation, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevision: task.Revision, InputDigest: writer.InputDigest, FindingIDs: findings, Reason: "修复原问题后独立复验"})
			if err != nil {
				t.Fatal(err)
			}
			revise := dramaE2EPrepare(target, "episode.revise")
			revise.PlanID, revise.ExpectedPlanRevision, revise.ReplaceTaskID, revise.ExpectedTaskRevision, revise.ReworkReceiptID = plan.ID, plan.Revision, task.ID, task.Revision, rework.ID
			revised := dramaGuardAdmit(t, a, scope, revise)
			patch, _ := dramaMaterializeSeedReport(t, a, revised, dramaE2EPatchPayload())
			recheck := admitReview("script.recheck", patch.ID, findings)
			lateAudit := admitReview("script.audit", patch.ID, nil)
			dispatches := []ProductionDispatch{dramaSettlementPendingReview(t, a, recheck, findings, false), dramaSettlementPendingReview(t, a, lateAudit, []string{}, true)}
			// Both original Runs have durable successful responses before the
			// authority change. Only production artifact/decision commit remains.
			var beforeRuns, beforeAttempts, beforeOutbox int
			if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_outbox)`).Scan(&beforeRuns, &beforeAttempts, &beforeOutbox); err != nil {
				t.Fatal(err)
			}
			beforeResults := map[string]string{}
			for _, d := range dispatches {
				r, err := a.Repo.Get(ctx, d.RunID)
				if err != nil {
					t.Fatal(err)
				}
				beforeResults[d.RunID] = string(marshal(r.Result))
			}
			switch mode {
			case "membership revoked":
				_, err = a.Repo.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID)
			case "project archived":
				_, err = a.Repo.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, project.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			a.Gateway = nil // Any accidental provider dispatch is a test failure.
			for _, d := range dispatches {
				if _, err = a.ProductionFinish(ctx, d); err != nil {
					t.Fatal("actual original ProductionFinish", err)
				}
				if _, err = a.ProductionFinish(ctx, d); err != nil {
					t.Fatal("original finish replay", err)
				}
				var disposition string
				if err = a.Repo.Pool.QueryRow(ctx, `SELECT disposition FROM production_artifacts WHERE task_id=$1 AND generation=$2`, d.TaskID, d.Generation).Scan(&disposition); err != nil {
					t.Fatal(err)
				}
				want := "delivered"
				if mode != "authorized" {
					want = "retained_previous_direction"
				}
				if disposition != want {
					t.Fatal("authority failed to gate artifact publication", disposition, want)
				}
				r, err := a.Repo.Get(ctx, d.RunID)
				if err != nil || r.State != Succeeded || string(marshal(r.Result)) != beforeResults[d.RunID] {
					t.Fatal("original successful provider result was lost or rewritten", r, err)
				}
				current, err := a.Repo.ProductionTask(ctx, d.TaskID)
				if err != nil {
					t.Fatal(err)
				}
				if mode != "authorized" && (current.State != "blocked" || (!strings.Contains(current.Reason, "AUTH_REVOKED") && !strings.Contains(current.Reason, "PROJECT_ARCHIVED"))) {
					t.Fatal("blocked authority reason missing", current)
				}
			}
			var reviews, allFindings, runs, attempts, outbox int
			var canonical string
			if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_agent_finding_reviews),(SELECT count(*) FROM drama_agent_findings),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_outbox),(SELECT content FROM creative_entities WHERE id=$1)`, target).Scan(&reviews, &allFindings, &runs, &attempts, &outbox, &canonical); err != nil {
				t.Fatal(err)
			}
			wantReviews, wantFindings := 0, 1
			if mode == "authorized" {
				wantReviews, wantFindings = 1, 2
			}
			if reviews != wantReviews || allFindings != wantFindings {
				t.Fatalf("authority domain writes mismatch: reviews=%d/%d findings=%d/%d", reviews, wantReviews, allFindings, wantFindings)
			}
			if runs != beforeRuns || attempts != beforeAttempts || outbox != beforeOutbox || canonical != "完整原稿应保持不变。" {
				t.Fatal("settlement created execution or changed canon", runs, attempts, outbox, canonical)
			}
		})
	}
}
