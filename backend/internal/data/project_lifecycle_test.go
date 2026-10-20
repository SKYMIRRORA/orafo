package data

import (
	"context"
	"orafo/internal/domain"
	"testing"
	"time"
)

func lifecycleCommand(t *testing.T, s *Store, p Principal, pr domain.Project, kind string, body domain.Row) domain.Command {
	t.Helper()
	var rev int64
	if e := s.Pool.QueryRow(context.Background(), `SELECT revision FROM projects WHERE id=$1`, pr.ID).Scan(&rev); e != nil {
		t.Fatal(e)
	}
	return envelope(p, pr, "project.lifecycle."+kind, body, nil, map[string]int64{pr.ID: rev})
}
func lifecycleView(t *testing.T, s *Store, p Principal, pr domain.Project) domain.Row {
	t.Helper()
	v, e := s.ProjectOverview(context.Background(), p, pr.ID, "")
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func lifecycleExec(t *testing.T, s *Store, p Principal, pr domain.Project, kind string, body domain.Row) domain.Result {
	t.Helper()
	v, e := s.Execute(context.Background(), p, lifecycleCommand(t, s, p, pr, kind, body))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestLifecycleArrangementPauseCASAndHistory(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	if e := s.CheckProjectProductionAllowed(ctx, p, pr.ID); e != nil {
		t.Fatalf("legacy project unexpectedly gated: %v", e)
	}
	v := lifecycleView(t, s, p, pr)
	if v["phase"].(domain.ProjectPhase).Stage != "draft" {
		t.Fatal(v)
	}
	if _, e := s.Execute(ctx, p, lifecycleCommand(t, s, p, pr, "begin", domain.Row{"reason": "开始"})); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	arrange := lifecycleCommand(t, s, p, pr, "arrange", domain.Row{"leadUserId": p.UserID, "dueDate": "2026-12-01", "reason": "负责人确认安排"})
	a, e := s.Execute(ctx, p, arrange)
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Execute(ctx, p, arrange)
	if e != nil || !b.Replayed || a.EventID != b.EventID {
		t.Fatal("idempotency", e)
	}
	stale := arrange
	stale.CommandID = domain.ID()
	if _, e = s.Execute(ctx, p, stale); errorCode(e) != "revision_conflict" {
		t.Fatal("CAS", e)
	}
	lifecycleExec(t, s, p, pr, "begin", domain.Row{"reason": "开始本阶段制作"})
	lifecycleExec(t, s, p, pr, "pause", domain.Row{"reason": "等待真实素材授权"})
	if e = s.CheckProjectProductionAllowed(ctx, p, pr.ID); errorCode(e) != "project_production_paused" {
		t.Fatal("pause admission", e)
	}
	// Read and editable human work remain accessible while new production is paused.
	createEntity(t, s, p, pr)
	v = lifecycleView(t, s, p, pr)
	phase := v["phase"].(domain.ProjectPhase)
	if !phase.Paused || phase.Stage != "production" || phase.ProductionAllowed {
		t.Fatal(phase)
	}
	resume := lifecycleCommand(t, s, p, pr, "resume", domain.Row{"reason": "已重新核对素材与安排"})
	if _, e = s.Execute(ctx, p, resume); e != nil {
		t.Fatal(e)
	}
	if e = s.CheckProjectProductionAllowed(ctx, p, pr.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "command.undo", domain.Row{"commandId": resume.CommandID}, nil, nil)); errorCode(e) != "not_undoable" {
		t.Fatal("append only undo", e)
	}
	// GET is allowed to a current viewer and cannot run the original command.
	_, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := s.ProjectLifecycleCommandReceipt(ctx, p, pr.ID, pr.BranchID, resume.CommandID)
	if e != nil || receipt["commandId"] != resume.CommandID {
		t.Fatal(receipt, e)
	}
	if _, e = s.ProjectLifecycleCommandReceipt(ctx, p, pr.ID, domain.ID(), resume.CommandID); errorCode(e) != "not_found" {
		t.Fatal(e)
	}
	if _, e = s.Execute(ctx, p, lifecycleCommand(t, s, p, pr, "pause", domain.Row{"reason": "无权修改"})); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	_, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ProjectLifecycleCommandReceipt(ctx, p, pr.ID, pr.BranchID, resume.CommandID); errorCode(e) != "not_found" {
		t.Fatal(e)
	}
}

func TestLifecycleProvidedRecordIsScopedImmutableAndStale(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	f.save(t, false)
	d := f.freeze(t)
	v := lifecycleView(t, f.s, f.p, f.pr)
	if v["phase"].(domain.ProjectPhase).Stage == "delivered" {
		t.Fatal("freezing completed project")
	}
	round := domain.String(d, "round_id")
	if _, e := f.s.Execute(ctx, f.p, envelope(f.p, f.pr, "review.decide", domain.Row{"roundId": round, "decision": "approved", "note": "真实领域固定文件夹具"}, nil, map[string]int64{round: 1})); e != nil {
		t.Fatal(e)
	}
	proof := map[string]domain.Row{}
	for _, file := range deliveryFiles(d["files"]) {
		proof["asset:"+file.AssetID] = domain.Row{"sha256": file.SHA256, "size": file.Size}
	}
	seal := envelope(f.p, f.pr, "delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": d["id"]}, nil, map[string]int64{domain.String(d, "id"): 1, round: 2})
	if _, e := f.s.ExecuteDelivery(ctx, f.p, seal, proof); e != nil {
		t.Fatal(e)
	}
	v = lifecycleView(t, f.s, f.p, f.pr)
	if v["phase"].(domain.ProjectPhase).Stage == "delivered" {
		t.Fatal("sealed completed project")
	}
	fixed := domain.DecodeRow(v["currentDelivery"])
	pack := domain.DecodeRow(fixed["package"])
	info := domain.Row{"recipient": "测试接收人", "method": "provided_elsewhere", "providedAt": time.Now().Add(-time.Minute).UTC().Format(time.RFC3339), "evidence": "实际领域测试的人工作证，无外部发送", "confirmed": true}
	provide := lifecycleCommand(t, f.s, f.p, f.pr, "provide", domain.Row{"baseDigest": v["basisDigest"], "deliveryRevisionId": d["id"], "manifestSha256": pack["manifestSha256"], "information": info})
	if _, e := f.s.Execute(ctx, f.p, provide); errorCode(e) != "delivery_preparation_required" {
		t.Fatalf("physical bypass: %v", e)
	}
	result, e := f.s.ExecuteDelivery(ctx, f.p, provide, proof)
	if e != nil {
		t.Fatal(e)
	}
	var event string
	for _, ch := range result.Changes {
		if ch.ResourceType == "projectLifecycleEvent" {
			event = ch.ResourceID
		}
	}
	v = lifecycleView(t, f.s, f.p, f.pr)
	if v["phase"].(domain.ProjectPhase).Stage != "delivered" {
		t.Fatal(v["phase"])
	}
	// Schedule changes and immutable review decisions don't change work basis.
	lifecycleExec(t, f.s, f.p, f.pr, "arrange", domain.Row{"dueDate": "2026-12-15", "reason": "仅调整安排"})
	if lifecycleView(t, f.s, f.p, f.pr)["phase"].(domain.ProjectPhase).Stage != "delivered" {
		t.Fatal("schedule invalidated provision")
	}
	info["recipient"] = "更正后的测试接收人"
	lifecycleExec(t, f.s, f.p, f.pr, "correctProvision", domain.Row{"eventId": event, "mode": "correct", "information": info, "reason": "姓名笔误更正，固定文件不变"})
	if _, e = f.s.Execute(ctx, f.p, lifecycleCommand(t, f.s, f.p, f.pr, "correctProvision", domain.Row{"eventId": event, "mode": "void", "reason": "旧链不能覆盖新更正"})); errorCode(e) != "revision_conflict" {
		t.Fatal(e)
	}
	f.doc.Goal = "新的制作目标"
	saveBriefTest(t, f.s, f.p, f.pr, f.doc)
	v = lifecycleView(t, f.s, f.p, f.pr)
	if v["phase"].(domain.ProjectPhase).Stage != "revision" {
		t.Fatal("new Brief inherited old completion", v["phase"])
	}
	var oldHash string
	if e = f.s.Pool.QueryRow(ctx, `SELECT manifest_sha256 FROM delivery_packages WHERE delivery_revision_id=$1`, d["id"]).Scan(&oldHash); e != nil || oldHash != pack["manifestSha256"] {
		t.Fatal("old package mutated", e)
	}
	lifecycleExec(t, f.s, f.p, f.pr, "reopen", domain.Row{"reason": "开始新一轮明确修改"})
	v = lifecycleView(t, f.s, f.p, f.pr)
	if v["currentProvision"] != nil || v["management"].(domain.ProjectLifecycle).Cycle != 2 {
		t.Fatal("old assertion entered new cycle")
	}
}

func TestLifecycleTrackedBranchPreviewCASAndArchivePause(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	createEntity(t, s, p, pr)
	fork, _ := forkFixture(t, s, p, pr)
	before := lifecycleView(t, s, p, pr)
	preview, e := s.ProjectOverview(ctx, p, pr.ID, fork.Project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if lifecycleView(t, s, p, pr)["management"].(domain.ProjectLifecycle).TrackedBranchID != pr.BranchID {
		t.Fatal("preview changed project anchor")
	}
	if preview["projectRevision"] != before["projectRevision"] {
		t.Fatal("preview wrote")
	}
	cmd := lifecycleCommand(t, s, p, pr, "trackBranch", domain.Row{"branchId": fork.Project.BranchID, "targetBasisDigest": preview["basisDigest"], "confirmed": true, "reason": "明确采用备选方案作为项目阶段依据"})
	entity := fork.Entities[0]
	if _, e = s.Execute(ctx, p, envelope(p, fork.Project, "entity.update", domain.Row{"id": entity["id"], "title": "目标在预览后变化"}, []string{domain.String(entity, "id")}, map[string]int64{domain.String(entity, "id"): 1})); e != nil {
		t.Fatal(e)
	}
	var rev int64
	s.Pool.QueryRow(ctx, `SELECT revision FROM projects WHERE id=$1`, pr.ID).Scan(&rev)
	cmd.ExpectedRevisions[pr.ID] = rev
	if _, e = s.Execute(ctx, p, cmd); errorCode(e) != "revision_conflict" {
		t.Fatal("target digest stale bypass", e)
	}
	preview, e = s.ProjectOverview(ctx, p, pr.ID, fork.Project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	lifecycleExec(t, s, p, pr, "trackBranch", domain.Row{"branchId": fork.Project.BranchID, "targetBasisDigest": preview["basisDigest"], "confirmed": true, "reason": "已重新核对目标变化"})
	v := lifecycleView(t, s, p, pr)
	m := v["management"].(domain.ProjectLifecycle)
	if m.TrackedBranchID != fork.Project.BranchID || m.Cycle != 2 {
		t.Fatal(m)
	}
	if _, e = s.Execute(ctx, p, lifecycleCommand(t, s, p, pr, "pause", domain.Row{"reason": "不能从旧锚发起动作"})); errorCode(e) != "scope_mismatch" {
		t.Fatal(e)
	}
	tracked := pr
	tracked.BranchID = fork.Project.BranchID
	lifecycleExec(t, s, p, tracked, "pause", domain.Row{"reason": "归档恢复后仍须保留此暂停"})
	for _, archived := range []bool{true, false} {
		s.Pool.QueryRow(ctx, `SELECT revision FROM projects WHERE id=$1`, pr.ID).Scan(&rev)
		if _, e = s.Execute(ctx, p, envelope(p, tracked, "project.archive", domain.Row{"archived": archived}, nil, map[string]int64{pr.ID: rev})); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.CheckProjectProductionAllowed(ctx, p, pr.ID); errorCode(e) != "project_production_paused" {
		t.Fatal("archive restoration resumed production", e)
	}
}

func TestLifecyclePausedTranscriptionStopsOnlyNewStart(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	lifecycleExec(t, f.store, f.actor, f.project, "pause", domain.Row{"reason": "转录尚未派发"})
	cmd := envelope(f.actor, f.project, "transcript.start", domain.Row{"entityId": f.entity, "takeId": f.take, "startTick": 1000, "endTick": 5000, "language": "zh", "granularity": "sentence"}, []string{f.entity}, map[string]int64{f.entity: 1, f.take: 1})
	if _, e := f.store.Execute(ctx, f.actor, cmd); errorCode(e) != "project_production_paused" {
		t.Fatal(e)
	}
	var n int
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM transcription_jobs`).Scan(&n)
	if n != 0 {
		t.Fatal("paused created ASR job")
	}
	lifecycleExec(t, f.store, f.actor, f.project, "resume", domain.Row{"reason": "明确核对恢复"})
	if _, e := f.store.Execute(ctx, f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	lifecycleExec(t, f.store, f.actor, f.project, "pause", domain.Row{"reason": "再次暂停"})
	if result, e := f.store.Execute(ctx, f.actor, cmd); e != nil || !result.Replayed {
		t.Fatal("old committed receipt unavailable", e)
	}
}
