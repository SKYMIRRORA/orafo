package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Only a committed original step can claim this frozen ASR exception. Caller
// invokes this before its ordinary project/member lock; a client flag or a
// different current Take grants nothing. Old non-Series jobs return false.
func LockSeriesTranscriptionTx(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var parent string
	e := tx.QueryRow(ctx, `SELECT invocation_id FROM series_adaptation_generations WHERE transcription_job_id=$1`, id).Scan(&parent)
	if errors.Is(e, pgx.ErrNoRows) {
		var owned bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM series_adaptation_steps WHERE command_id=$1)`, id).Scan(&owned); e != nil {
			return false, e
		}
		if owned {
			return true, seriesStepConflict("原转录缺少完整方法归属")
		}
		return false, nil
	}
	if e != nil {
		return true, e
	}
	if e = lockSeriesStep(ctx, tx, parent); e != nil {
		return true, e
	}
	var workspace, project, branch, actor, control, productionControl, state, operation, item, digest string
	var planRaw, pinRaw, jobRaw []byte
	var generation int
	var enabled, within, allocated bool
	e = tx.QueryRow(ctx, `SELECT n.workspace_id::text,n.project_id::text,n.branch_id::text,n.actor_id::text,n.plan,n.control,p.control,g.state,g.operation_id::text,g.item_id::text,g.generation,g.source_digest,g.pin,j.source,
 EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.workspace_id=n.workspace_id::text AND s.project_id=n.project_id::text AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),
 now()<n.created_at+make_interval(secs=>(n.plan->'input'->'budget'->>'wallTimeSeconds')::integer),
 (n.spent->>'asrRequests')::integer>=1 AND (n.spent->>'asrRequests')::integer<=(n.plan->'input'->'budget'->>'maxASRRequests')::integer AND (n.spent->>'asrMilliseconds')::bigint>=((j.source->>'endTick')::bigint-(j.source->>'startTick')::bigint) AND (n.spent->>'asrMilliseconds')::bigint<=(n.plan->'input'->'budget'->>'maxASRMilliseconds')::bigint
 FROM series_adaptation_generations g JOIN series_adaptation_invocations n ON n.invocation_id=g.invocation_id JOIN production_plans p ON p.id=n.invocation_id JOIN series_adaptation_steps s ON s.invocation_id=n.invocation_id AND s.operation_id=g.operation_id AND s.command_id=g.transcription_job_id JOIN transcription_jobs j ON j.id=g.transcription_job_id AND j.workspace_id=n.workspace_id AND j.project_id=n.project_id AND j.branch_id=n.branch_id AND j.actor_id=n.actor_id
 WHERE g.invocation_id=$1 AND g.transcription_job_id=$2 AND g.kind='asr' AND p.workspace_id=n.workspace_id::text AND p.project_id=n.project_id::text AND p.branch_id=n.branch_id::text AND p.actor_id=n.actor_id::text AND p.spec#>>'{domainProfile,schemaVersion}'='1' AND p.spec#>>'{domainProfile,kind}'='series-adaptation-v1' AND p.spec#>>'{domainProfile,invocationId}'=n.invocation_id`, parent, id).Scan(&workspace, &project, &branch, &actor, &planRaw, &control, &productionControl, &state, &operation, &item, &generation, &digest, &pinRaw, &jobRaw, &enabled, &within, &allocated)
	if e != nil {
		return true, seriesStepConflict("原转录与父方法、范围或代次不一致")
	}
	p := Principal{WorkspaceID: workspace, UserID: actor}
	if _, e = storyStepProject(ctx, tx, p, project, branch); e != nil {
		return true, e
	}
	if !enabled || !within || !allocated || !in(state, "queued", "running") {
		return true, seriesStepConflict("固定安装、转录额度、状态或时限已变化")
	}
	var plan domain.SeriesAdaptationInitialPlanV1
	var pin domain.SeriesStepPlanV1
	if json.Unmarshal(planRaw, &plan) != nil || json.Unmarshal(pinRaw, &pin) != nil || validateSeriesStep(pin) != nil || pin.Digest != digest || pin.Scope != seriesStepScope(p, project, branch) || pin.Request.InvocationID != parent || pin.Request.OperationID != operation || pin.Request.Speech == nil || pin.Request.Speech.Kind != "transcribe" || pin.Request.Speech.Transcribe.Generation != generation || item != seriesASRItem(pin.Request) || pin.Command.CommandID != id {
		return true, seriesStepConflict("原转录的完整步骤证明不可核对")
	}
	compiled, e := domain.CompileSeriesAdaptationInitialPlanV1(parent, plan.Input, plan.Master, plan.MaxConcurrent)
	if e != nil || compiled.Digest != plan.Digest || plan.Master.Scope != pin.Scope {
		return true, seriesStepConflict("原转录来源计划证明不一致")
	}
	receipt, e := scanSeriesStepReceipt(tx.QueryRow(ctx, `SELECT `+seriesStepColumns+` FROM series_adaptation_actions WHERE operation_id=$1`, operation))
	if e != nil {
		return true, e
	}
	if receipt.State != "applied" || receipt.InvocationID != parent || receipt.Scope != pin.Scope || !sameTextRevisionJSON(marshalJSON(receipt.Request), pinRaw) || receipt.Result == nil || receipt.Result.CommandID != id {
		return true, seriesStepConflict("原转录尚无完整已应用回执")
	}
	source, e := seriesTranscriptionSource(pin)
	if e != nil {
		return true, e
	}
	if !sameTextRevisionJSON(marshalJSON(source), jobRaw) {
		return true, seriesStepConflict("原转录任务范围被改变")
	}
	a := pin.Request.Speech.Transcribe
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: pin.Command}
	candidate, e := x.seriesSpeechCandidateProof(pin.Request, seriesStepState{Plan: plan}, a.OperationID, a.SegmentID, a.TakeID, a.CandidateDigest)
	if e != nil {
		return true, e
	}
	if source.AssetID != candidate.AssetID || source.SHA256 != candidate.SHA256 || source.EndTick != candidate.Samples*1000/int64(candidate.SampleRate) {
		return true, seriesStepConflict("原句转录不是已固定的实际声音范围")
	}
	if control == "paused" && productionControl == "pause" {
		return true, domain.E("series_method_paused", "本次适配已暂停；原转录尚未派发，继续后核对同一任务")
	}
	if control != "" || productionControl != "" {
		return true, seriesStepConflict("原适配已停止派发")
	}
	var active int
	e = tx.QueryRow(ctx, `SELECT count(*) FROM series_adaptation_generations g LEFT JOIN transcription_jobs j ON j.id=g.transcription_job_id WHERE g.invocation_id=$1 AND g.transcription_job_id IS DISTINCT FROM $2 AND ((g.kind<>'asr' AND g.state IN('running','unknown')) OR (g.kind='asr' AND j.state IN('dispatching','receipt_saved','unknown_outcome')))`, parent, id).Scan(&active)
	if e != nil {
		return true, e
	}
	if active >= plan.MaxConcurrent {
		return true, domain.E("series_method_paused", "等待本次制作的原任务结束后，再核对同一转录任务；尚未发送音频")
	}
	return true, nil
}
