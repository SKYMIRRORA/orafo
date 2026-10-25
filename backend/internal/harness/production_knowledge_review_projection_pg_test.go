package harness

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
)

// Prior writer/audit artifacts are explicitly synthetic delivered storage
// preconditions. Rechecks use actual prepare/admit, original read-tool/final
// receipts and ProductionFinish. No model or professional quality is claimed.
func TestKnowledgePGReviewerOnlyNaturalExpiryDisablesOnlyItsReview(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("原稿保留，复验知识独立过期。")
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	writer := dramaGuardAdmit(t, a, scope, dramaE2EPrepare(target, "episode.draft"))
	first, _ := dramaMaterializeSeedReport(t, a, writer, dramaE2EDraftPayload())
	plan, err := a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	audit := dramaE2EPrepare(target, "script.audit")
	audit.PlanID, audit.ExpectedPlanRevision, audit.CandidateArtifactID = plan.ID, plan.Revision, first.ID
	reviewer := dramaGuardAdmit(t, a, scope, audit)
	oldPayload := map[string]any{"reviewedRefId": "candidate-script", "reviewScope": map[string]any{"episodeIds": []string{"ep-1"}, "sceneIds": []string{"scene-main"}, "blockIds": []string{"new-action"}}, "coverage": map[string]any{"readReceiptIds": []string{"synthetic-existing-read"}, "omittedTargets": []string{}}, "criteria": []any{map[string]any{"criterion": "filmability", "outcome": "missing", "anchorIds": []string{"new-action"}, "explanation": "须补可见动作。"}}, "findings": []any{map[string]any{"findingId": "original-review-issue", "code": "EPISODE_UNFILMABLE_ACTION", "severity": "required", "classification": "semantic", "anchorIds": []string{"new-action"}, "evidenceIds": []string{"synthetic-existing-read"}, "expectedChange": "用可见动作表达。", "ownerTaskType": "episode.revise", "recheckRule": "阅读新候选核对。"}}, "resolvedFindingIds": []string{}, "unresolved": []string{}}
	_, findings := dramaMaterializeSeedReport(t, a, reviewer, oldPayload)
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	task, err := a.Repo.ProductionTask(ctx, writer.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	rework, err := a.Repo.PrepareDramaRework(ctx, scope, DramaReworkCommand{CommandID: uuid.NewString(), TargetTaskID: task.ID, Generation: task.Generation, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevision: task.Revision, InputDigest: writer.InputDigest, FindingIDs: findings, Reason: "先修动作再独立复验"})
	if err != nil {
		t.Fatal(err)
	}
	revise := dramaE2EPrepare(target, "episode.revise")
	revise.PlanID, revise.ExpectedPlanRevision, revise.ReplaceTaskID, revise.ExpectedTaskRevision, revise.ReworkReceiptID = plan.ID, plan.Revision, task.ID, task.Revision, rework.ID
	revised := dramaGuardAdmit(t, a, scope, revise)
	patch, _ := dramaMaterializeSeedReport(t, a, revised, dramaE2EPatchPayload())
	definition := creativeTeamTestDefinition("script_reviewer", "独立复验可明确选用经许可知识，知识不是正文事实。")
	definition.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 3, MaxCharacters: 12000}
	creativeTeamTestPublish(t, store, p, definition, 0, 0)
	short := dramaKnowledgeGrant(t, store, p)
	until := time.Now().UTC().Add(8 * time.Second)
	_, err = store.KnowledgeModelInputCommand(ctx, p, short.ID, data.KnowledgeModelInputCommand{CommandID: uuid.NewString(), Action: "grant", ExpectedRevision: short.Revision, ExpectedPermissionRevision: short.ModelInputPermission.Revision, Basis: "原创隔离测试卡片，短时允许模型输入", ValidUntil: &until})
	if err != nil {
		t.Fatal(err)
	}
	short, err = store.KnowledgeMeme(ctx, p, short.ID)
	if err != nil {
		t.Fatal(err)
	}
	checks := []DramaAdmissionReceipt{}
	for _, m := range []data.KnowledgeMeme{short} {
		ref, err := data.KnowledgeReferenceForMeme(m, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		preview, err := a.Repo.DramaKnowledgePreview(ctx, scope, DramaKnowledgePreviewRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: "script.recheck", Goal: "核对原问题", Entries: []data.KnowledgeReference{ref}})
		if err != nil || !preview.Usable {
			t.Fatal(preview, err)
		}
		plan, err = a.Repo.Production(ctx, plan.ID)
		if err != nil {
			t.Fatal(err)
		}
		request := dramaE2EPrepare(target, "script.recheck")
		request.Goal = "核对原问题"
		request.PlanID, request.ExpectedPlanRevision, request.CandidateArtifactID, request.RecheckFindingIDs, request.KnowledgePreview = plan.ID, plan.Revision, patch.ID, findings, &preview.Selection.Pin
		admitted := dramaGuardAdmit(t, a, scope, request)
		checks = append(checks, admitted)
	}
	// The saved exact recheck receipt closes the original finding against this
	// candidate. A second independent closure of that finding is not fabricated.
	for _, admitted := range checks {
		dispatch := dramaSettlementPendingReview(t, a, admitted, findings, false)
		if _, err = a.ProductionFinish(ctx, dispatch); err != nil {
			t.Fatal(err)
		}
	}
	readReviews := func() ([]dramaCandidateReview, bool) {
		t.Helper()
		tx, err := store.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		current, err := lockProduction(ctx, tx, plan.ID)
		if err != nil {
			t.Fatal(err)
		}
		artifacts, err := dramaCandidateArtifactsTx(ctx, tx, plan.ID)
		if err != nil {
			t.Fatal(err)
		}
		current.Artifacts = artifacts
		candidate, err := a.Repo.MaterializeDramaCandidateTx(ctx, tx, current, patch.ID)
		if err != nil {
			t.Fatal(err)
		}
		views, _, err := a.Repo.dramaCandidateReviewsTx(ctx, tx, current, candidate)
		if err != nil {
			t.Fatal(err)
		}
		blocked, err := dramaKnowledgeCandidateBlockerTx(ctx, tx, map[string]any{"taskId": revised.TaskID, "generation": revised.Generation, "runId": revised.RunID})
		if err != nil {
			t.Fatal(err)
		}
		return views, blocked
	}
	before, blocked := readReviews()
	if blocked || len(before) != 1 || !before[0].Eligible {
		t.Fatal("positive independent rechecks were not eligible before expiry", before, blocked)
	}
	if wait := time.Until(until.Add(20 * time.Millisecond)); wait > 0 {
		time.Sleep(wait)
	}
	after, blocked := readReviews()
	if blocked || len(after) != 1 {
		t.Fatal("review-only expiry invalidated knowledge-free writer", after, blocked)
	}
	for _, view := range after {
		switch view.TaskID {
		case checks[0].TaskID:
			if view.Eligible || !strings.Contains(view.Reason, "知识") {
				t.Fatal("expired reviewer remained eligible", view)
			}
		default:
			t.Fatal("unexpected review", view)
		}
	}
	if string(marshal(after[0].Report)) != string(marshal(before[0].Report)) {
		t.Fatal("expiry projection rewrote original review report")
	}
	var flags int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_task_bindings WHERE COALESCE((binding->>'knowledgeInvalidated')::boolean,false) OR COALESCE((binding->>'knowledgePayloadDeleted')::boolean,false)`).Scan(&flags); err != nil || flags != 0 {
		t.Fatal("expiry test depended on mutated flags", flags, err)
	}
}
