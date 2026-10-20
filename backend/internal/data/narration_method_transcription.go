package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Only a committed domain command/generation can opt into fixed-version ASR.
// This runs before the ordinary ASR project lock. No client flag or job note
// grants the exception, and ordinary jobs keep their original revision guard.
func LockNarrationTranscriptionTx(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var parent string
	e := tx.QueryRow(ctx, `SELECT invocation_id FROM narration_method_generations WHERE transcription_job_id=$1`, id).Scan(&parent)
	if errors.Is(e, pgx.ErrNoRows) {
		var reserved bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM narration_method_steps WHERE command_id=$1)`, id).Scan(&reserved); e != nil {
			return false, e
		}
		if reserved {
			return true, narrationStepConflict("原旁白转录缺少完整归属证明")
		}
		return false, nil
	}
	if e != nil {
		return true, e
	}
	if e = lockNarrationStep(ctx, tx, parent); e != nil {
		return true, e
	}
	var workspace, project, branch, actor, control, state, sourceDigest, message string
	var planRaw, pinRaw, jobRaw []byte
	var generation int
	var item string
	var enabled, within, allocated bool
	e = tx.QueryRow(ctx, `SELECT n.workspace_id::text,n.project_id::text,n.branch_id::text,n.actor_id::text,n.plan,p.control,g.state,g.source_digest,g.operation_id::text,g.pin,g.generation,g.item_id::text,j.source,
 EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.workspace_id=n.workspace_id::text AND s.project_id=n.project_id::text AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),
 now()<n.created_at+make_interval(secs=>(n.plan->'budget'->>'maxDurationSeconds')::integer),
 n.asr_spent>=1 AND n.asr_spent<=(n.plan->'budget'->>'maxASROperations')::integer AND n.asr_milliseconds_spent>=((j.source->>'endTick')::bigint-(j.source->>'startTick')::bigint) AND n.asr_milliseconds_spent<=(n.plan->'budget'->>'maxASRMilliseconds')::bigint
 FROM narration_method_generations g JOIN narration_method_invocations n ON n.invocation_id=g.invocation_id JOIN production_plans p ON p.id=n.invocation_id JOIN narration_method_steps s ON s.message_id=g.operation_id AND s.invocation_id=n.invocation_id AND s.command_id=g.transcription_job_id JOIN transcription_jobs j ON j.id=g.transcription_job_id AND j.workspace_id=n.workspace_id AND j.project_id=n.project_id AND j.branch_id=n.branch_id AND j.actor_id=n.actor_id WHERE g.transcription_job_id=$1 AND g.invocation_id=$2 AND g.kind='asr' AND p.workspace_id=n.workspace_id::text AND p.project_id=n.project_id::text AND p.branch_id=n.branch_id::text AND p.actor_id=n.actor_id::text AND p.spec#>>'{domainProfile,schemaVersion}'='1' AND p.spec#>>'{domainProfile,kind}'='narration-caption-v1' AND p.spec#>>'{domainProfile,invocationId}'=n.invocation_id`, id, parent).Scan(&workspace, &project, &branch, &actor, &planRaw, &control, &state, &sourceDigest, &message, &pinRaw, &generation, &item, &jobRaw, &enabled, &within, &allocated)
	if e != nil {
		return true, narrationStepConflict("原转录任务与方法归属不一致")
	}
	p := Principal{WorkspaceID: workspace, UserID: actor}
	if _, e = storyStepProject(ctx, tx, p, project, branch); e != nil {
		return true, e
	}
	if control == "pause" && in(state, "queued", "running") && enabled && within && allocated && generation >= 1 {
		return true, domain.E("narration_method_paused", "本次旁白已暂停，原转录尚未派发；继续后核对同一任务")
	}
	if control != "" || !in(state, "queued", "running") || !enabled || !within || !allocated || generation < 1 {
		return true, narrationStepConflict("原方法已停止、安装失效、转录额度或时限已变化")
	}
	var plan domain.NarrationMethodInitialPlanV1
	var source, pin domain.TranscriptSource
	if json.Unmarshal(planRaw, &plan) != nil || json.Unmarshal(jobRaw, &source) != nil || json.Unmarshal(pinRaw, &pin) != nil || !sameTextRevisionJSON(jobRaw, pinRaw) {
		return true, narrationStepConflict("原转录固定输入不可核对")
	}
	compiled, e := domain.CompileNarrationMethodInitialPlanV1(parent, plan.Input, plan.Source, plan.Budget, plan.MaxConcurrent)
	if e != nil || compiled.Digest != plan.Digest || plan.Source.Scope != narrationStepScope(p, project, branch) || plan.SourceDigest != sourceDigest {
		return true, narrationStepConflict("原转录计划证明不一致")
	}
	receipt, e := scanNarrationStepReceipt(tx.QueryRow(ctx, `SELECT `+narrationStepColumns+` FROM narration_method_actions WHERE message_id=$1`, message))
	if e != nil {
		return true, e
	}
	if receipt.State != "applied" || receipt.Scope != plan.Source.Scope || receipt.InvocationID != parent || receipt.Result.CommandID != id || receipt.Request.Request.SourceDigest != sourceDigest {
		return true, narrationStepConflict("缺少原转录的完整已应用命令证明")
	}
	var expectedAsset, expectedSHA string
	var expectedSize int64
	request := receipt.Request.Request
	switch request.Operation.Kind {
	case "source-transcribe":
		original := plan.Source.Media
		if !plan.InitialASRRequired || original == nil || item != domain.NarrationMethodDerivedID(parent, "item", "source-transcript") || source.EntityID != original.EntityID || source.TakeID != original.TakeID || source.AssetID != original.AssetID || source.SHA256 != original.SHA256 || source.StartTick != original.StartMS || source.EndTick != original.EndMS || source.Timebase != 1000 {
			return true, narrationStepConflict("原转录范围或固定原件与已核对内容不一致")
		}
		expectedAsset, expectedSHA, expectedSize = original.AssetID, original.SHA256, original.Size
	case "sentence-transcribe":
		a := request.Operation.Alignment
		if a == nil || item != domain.NarrationMethodDerivedID(parent, "alignment", a.SegmentID) {
			return true, narrationStepConflict("原句对齐与实际任务归属不一致")
		}
		x := &commandTx{ctx: ctx, tx: tx, p: p, c: receipt.Request.Command}
		candidate, err := narrationOwnedSoundCandidate(x, request, narrationStepState{Plan: plan}, a.OperationID, a.SegmentID, a.TakeID, a.CandidateDigest)
		if err != nil {
			return true, err
		}
		if source.EntityID != plan.OutputEntityID || source.TakeID != a.TakeID || source.AssetID != candidate.AssetID || source.SHA256 != candidate.SHA256 || source.StartTick != 0 || source.EndTick != candidate.Samples*1000/int64(candidate.SampleRate) || source.EndTick < 1 || source.EndTick > 500000 || source.Timebase != 1000 {
			return true, narrationStepConflict("原句声音与固定转录范围不一致")
		}
		expectedAsset, expectedSHA, expectedSize = candidate.AssetID, candidate.SHA256, candidate.Bytes
	default:
		return true, narrationStepConflict("此任务不属于已实现的原件或本句对齐")
	}
	matched := false
	for _, change := range receipt.Result.Changes {
		if change.ResourceType == "transcriptionJob" && change.ResourceID == id && change.Before == nil && sameTextRevisionJSON(marshalJSON(change.After["source"]), jobRaw) {
			matched = true
		}
	}
	if !matched {
		return true, narrationStepConflict("原转录完整变更没有这个任务")
	}
	var asset, hash string
	var size int64
	e = tx.QueryRow(ctx, `SELECT a.id::text,a.sha256,a.size FROM takes t JOIN creative_entities e ON e.id=t.entity_id JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.workspace_id=$3 AND t.project_id=$4 AND t.branch_id=$5 AND e.workspace_id=$3 AND e.project_id=$4 AND e.branch_id=$5 AND a.workspace_id=$3 AND a.project_id=$4`, source.TakeID, source.EntityID, workspace, project, branch).Scan(&asset, &hash, &size)
	if e != nil || asset != expectedAsset || hash != expectedSHA || size != expectedSize {
		return true, domain.E("source_changed", "固定原件缺失、不可访问或内容已变化")
	}
	// The original worker has already hashed and decoded the actual file before
	// this claim. Retitling or choosing another current Take does not alter it.
	return true, nil
}
