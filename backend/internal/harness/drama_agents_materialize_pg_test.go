package harness

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/drama"
)

// These are explicit synthetic already-delivered reports. The test exercises
// real admissions, frozen resources, rework provenance and SQL receipts without
// invoking a model or claiming any professional content-quality validation.
func dramaMaterializeSeedReport(t *testing.T, a *Activities, admitted DramaAdmissionReceipt, payload any) (ProductionArtifact, []string) {
	t.Helper()
	ctx := context.Background()
	task, err := a.Repo.ProductionTask(ctx, admitted.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, task.ID, task.Generation).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var binding DramaTaskBinding
	if err = json.Unmarshal(raw, &binding); err != nil {
		t.Fatal(err)
	}
	report := json.RawMessage(dramaE2ERoleResult(binding.TaskType, binding.InputDigest, payload))
	if err = drama.ValidatePayload(binding.TaskType, report); err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	_ = json.Unmarshal(report, &value)
	artifact := ProductionArtifact{ID: uuid.NewString(), TaskID: task.ID, Generation: task.Generation, RunID: task.RunID, Kind: "drama.role.result", Report: value, ContractPassed: true, SourceRevision: task.Frozen.ObjectRevision, Disposition: "delivered"}
	tx, err := a.Repo.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = insertProductionArtifact(ctx, tx, task, artifact); err != nil {
		t.Fatal(err)
	}
	findings, err := a.Repo.RecordDramaFindingsTx(ctx, tx, binding, artifact.ID, report)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE production_tasks SET state='delivered',revision=revision+1 WHERE id=$1`, task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE runtime_runs SET state='succeeded' WHERE id=$1`, task.RunID); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return artifact, findings
}

func TestDramaMaterializePGOriginalGenerationReviewAndRecheck(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("原文保持，等待作者审阅。")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	writer := dramaGuardAdmit(t, a, scope, dramaE2EPrepare(target, "episode.draft"))
	oldArtifact, _ := dramaMaterializeSeedReport(t, a, writer, dramaE2EDraftPayload())
	plan, err := a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	audit := dramaE2EPrepare(target, "script.audit")
	audit.PlanID, audit.ExpectedPlanRevision, audit.CandidateArtifactID = plan.ID, plan.Revision, oldArtifact.ID
	reviewer := dramaGuardAdmit(t, a, scope, audit)
	review := map[string]any{"reviewedRefId": "candidate-script", "reviewScope": map[string]any{"episodeIds": []string{"ep-1"}, "sceneIds": []string{"scene-main"}, "blockIds": []string{"new-action"}}, "coverage": map[string]any{"readReceiptIds": []string{"synthetic-existing-read"}, "omittedTargets": []string{}}, "criteria": []any{map[string]any{"criterion": "filmability", "outcome": "missing", "anchorIds": []string{"new-action"}, "explanation": "心理变化缺少可见动作。"}}, "findings": []any{map[string]any{"findingId": "original-issue", "code": "EPISODE_UNFILMABLE_ACTION", "severity": "required", "classification": "semantic", "anchorIds": []string{"new-action"}, "evidenceIds": []string{"synthetic-existing-read"}, "expectedChange": "使用可见动作。", "ownerTaskType": "episode.revise", "recheckRule": "阅读新候选确认动作可拍。"}}, "resolvedFindingIds": []string{}, "unresolved": []string{}}
	secondFinding := map[string]any{}
	for key, value := range review["findings"].([]any)[0].(map[string]any) {
		secondFinding[key] = value
	}
	secondFinding["findingId"] = "second-original-issue"
	review["findings"] = append(review["findings"].([]any), secondFinding)
	_, findings := dramaMaterializeSeedReport(t, a, reviewer, review)
	if len(findings) != 2 {
		t.Fatal(findings)
	}
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	task, err := a.Repo.ProductionTask(ctx, writer.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	rework, err := a.Repo.PrepareDramaRework(ctx, scope, DramaReworkCommand{CommandID: uuid.NewString(), TargetTaskID: task.ID, Generation: task.Generation, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevision: task.Revision, InputDigest: writer.InputDigest, FindingIDs: findings, Reason: "修复原审阅指出的问题"})
	if err != nil {
		t.Fatal(err)
	}
	revise := dramaE2EPrepare(target, "episode.revise")
	revise.PlanID, revise.ExpectedPlanRevision, revise.ReplaceTaskID, revise.ExpectedTaskRevision, revise.ReworkReceiptID = plan.ID, plan.Revision, task.ID, task.Revision, rework.ID
	revision := dramaGuardAdmit(t, a, scope, revise)
	patchArtifact, _ := dramaMaterializeSeedReport(t, a, revision, dramaE2EPatchPayload())
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	patchBefore := string(marshal(patchArtifact.Report))
	recheck := dramaE2EPrepare(target, "script.recheck")
	recheck.PlanID, recheck.ExpectedPlanRevision, recheck.CandidateArtifactID, recheck.RecheckFindingIDs = plan.ID, plan.Revision, patchArtifact.ID, findings
	prepared, err := a.Repo.PrepareDrama(ctx, scope, recheck, dramaGuardConfiguration)
	if err != nil {
		t.Fatal(err)
	}
	var candidateResource DramaFrozenResource
	for _, resource := range prepared.Resources {
		if resource.Kind == "candidate_script" {
			candidateResource = resource
		}
	}
	var view dramaBlockRead
	if json.Unmarshal(candidateResource.Data, &view) != nil || len(view.Blocks) != 1 || !strings.Contains(view.Blocks[0].Text, "破损的封口") {
		t.Fatal("patch not connected to review prose", string(candidateResource.Data))
	}
	if view.DocumentDigest != dramaStoreDigest(patchArtifact.Report) || candidateResource.Revision != 2 {
		t.Fatal("candidate lost original artifact/generation", view, candidateResource)
	}
	read, err := dramaReadFrozen(DramaTaskBinding{TaskID: "recheck", Generation: 1, InputDigest: prepared.InputDigest, Resources: prepared.Resources}, dramaReadArgs{InputRefID: "candidate-script"}, "read-new-patch", nil)
	if err != nil || len(read.Blocks) != 1 || read.Blocks[0].Text != view.Blocks[0].Text {
		t.Fatal("review did not read materialized candidate", read, err)
	}
	if !dramaFindResource(DramaTaskBinding{Resources: prepared.Resources}, "drama_finding", findings[0], dramaStoreDigest(json.RawMessage(mustDramaFinding(t, a, findings[0])))) {
		t.Fatal("original finding not frozen")
	}
	replay, err := a.Repo.PrepareDrama(ctx, scope, recheck, dramaGuardConfiguration)
	if err != nil || !dramaJSONEqual(marshal(prepared), marshal(replay)) {
		t.Fatal("prepare replay changed materialization", err)
	}
	t.Run("unrelated finding refused", func(t *testing.T) {
		bad := recheck
		bad.CommandID = uuid.NewString()
		bad.RecheckFindingIDs = []string{uuid.NewString()}
		if _, err := a.Repo.PrepareDrama(ctx, scope, bad, dramaGuardConfiguration); err == nil {
			t.Fatal("unrelated finding accepted")
		}
	})
	t.Run("partial finding set refused", func(t *testing.T) {
		bad := recheck
		bad.CommandID = uuid.NewString()
		bad.RecheckFindingIDs = findings[:1]
		if _, err := a.Repo.PrepareDrama(ctx, scope, bad, dramaGuardConfiguration); err == nil {
			t.Fatal("partial closure could permanently strand the other original finding")
		}
	})
	// Old finding anchor 'new-action' is absent in the new patch view. Its
	// producer-bound finding and original review ancestry are the authority.
	if view.Blocks[0].BlockID == "new-action" {
		t.Fatal("test did not remove the old finding anchor")
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, dramaGuardConfiguration)
	if admitted.TaskID == writer.TaskID || revision.TaskID != writer.TaskID || revision.Generation != 2 {
		t.Fatal("writer identity or independent recheck lost", admitted, revision)
	}
	var raw []byte
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT report FROM production_artifacts WHERE id=$1`, patchArtifact.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !dramaJSONEqual(raw, []byte(patchBefore)) {
		t.Fatal("review preparation rewrote original patch")
	}
	var attempts, closed int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM drama_agent_finding_reviews)`).Scan(&attempts, &closed); err != nil {
		t.Fatal(err)
	}
	if attempts != 0 || closed != 0 {
		t.Fatal("read/prepare invoked model or closed finding", attempts, closed)
	}
}

func mustDramaFinding(t *testing.T, a *Activities, id string) []byte {
	t.Helper()
	var raw []byte
	if err := a.Repo.Pool.QueryRow(context.Background(), `SELECT finding FROM drama_agent_findings WHERE id=$1`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return raw
}
