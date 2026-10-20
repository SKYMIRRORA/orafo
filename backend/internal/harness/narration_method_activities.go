package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

type narrationProductionAdapter struct{ a *Activities }

func (s narrationProductionAdapter) reconcile(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	return s.a.reconcileNarrationMethodTx(ctx, tx, p, in)
}
func (s narrationProductionAdapter) finish(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	return s.a.finishNarrationSound(ctx, in, false)
}
func (s narrationProductionAdapter) childFailed(ctx context.Context, in ProductionDispatch) error {
	_, e := s.a.finishNarrationSound(ctx, in, true)
	return e
}

// The original ASR worker owns its request, spool and transcript publication.
// Production only observes the original job and retains the actual result for
// review; it never calls ASR or synthesizes a transcript from the manuscript.
func (a *Activities) reconcileNarrationMethodTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if p.DomainProfile == nil || p.DomainProfile.SchemaVersion != 1 || p.DomainProfile.Kind != domain.NarrationMethodProfileV1 || p.DomainProfile.InvocationID != p.ID {
		return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原旁白父计划不一致")
	}
	if e := narrationSettlementAuthority(ctx, tx, p); e != nil {
		return out, e
	}
	var raw, draft []byte
	var revision int64
	var stage string
	e := tx.QueryRow(ctx, `SELECT plan,draft,revision,stage FROM narration_method_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5`, p.ID, p.Scope.WorkspaceID, p.Scope.ProjectID, p.Scope.BranchID, p.Scope.ActorID).Scan(&raw, &draft, &revision, &stage)
	if e != nil {
		return out, e
	}
	var plan domain.NarrationMethodInitialPlanV1
	var workspace NarrationMethodWorkspaceV1
	if json.Unmarshal(raw, &plan) != nil || json.Unmarshal(draft, &workspace) != nil {
		return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原旁白输入无法核对")
	}
	checked, e := domain.CompileNarrationMethodInitialPlanV1(p.ID, plan.Input, plan.Source, plan.Budget, plan.MaxConcurrent)
	if e != nil || checked.Digest != plan.Digest {
		return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原旁白输入摘要不一致")
	}
	if stage == "complete" {
		if e = productionRunState(ctx, tx, p.RunID, Succeeded, "音频与字幕固定结果包已明确确认"); e != nil {
			return out, e
		}
		out.Done = true
		out.Reason = "音频与字幕固定结果包已明确确认"
		return out, tx.Commit(ctx)
	}
	rows, e := tx.Query(ctx, `SELECT g.operation_id::text,g.transcription_job_id::text,g.item_id::text,g.state,j.state,j.source,COALESCE(j.error_code,''),COALESCE(j.error_message,'') FROM narration_method_generations g JOIN transcription_jobs j ON j.id=g.transcription_job_id WHERE g.invocation_id=$1 AND g.kind='asr' AND g.state IN('queued','running','unknown') ORDER BY g.created_at,g.operation_id`, p.ID)
	if e != nil {
		return out, e
	}
	type pending struct {
		operation, job, item, old, state string
		source                           []byte
		code, message                    string
	}
	list := []pending{}
	for rows.Next() {
		var v pending
		if e = rows.Scan(&v.operation, &v.job, &v.item, &v.old, &v.state, &v.source, &v.code, &v.message); e != nil {
			rows.Close()
			return out, e
		}
		list = append(list, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for _, v := range list {
		state, reason := v.old, v.code+": "+v.message
		var result any
		switch v.state {
		case "queued", "preparing":
			state = "queued"
		case "dispatching", "receipt_saved":
			state = "running"
		case "unknown_outcome":
			state = "unknown"
		case "failed":
			state = "failed"
		case "cancelled":
			state = "cancelled"
		case "ready":
			var source, doc []byte
			if e = tx.QueryRow(ctx, `SELECT source,original_document FROM transcripts WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, v.job, p.Scope.WorkspaceID, p.Scope.ProjectID, p.Scope.BranchID).Scan(&source, &doc); e != nil {
				return out, e
			}
			transcript := domain.NarrationMethodTranscriptSnapshotV1{ID: v.job, Revision: 1}
			var jobSource domain.TranscriptSource
			if json.Unmarshal(v.source, &jobSource) != nil || json.Unmarshal(source, &transcript.Source) != nil || json.Unmarshal(doc, &transcript.Document) != nil || !reflect.DeepEqual(transcript.Source, jobSource) {
				return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原转录来源或完整原始结果不一致")
			}
			if v.item == domain.NarrationMethodDerivedID(p.ID, "item", "source-transcript") {
				text, e := domain.NarrationInitialTextDraftV1(p.ID, plan.Source, &transcript)
				if e != nil {
					state, reason = "failed", e.Error()
					result = transcript
					break
				}
				if stage != "source" || workspace.Text != nil {
					return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原转录到达时已有另一份文字稿，未覆盖")
				}
				workspace.Text = &text
				workspace.OriginalTranscript = &transcript
				workspace.TextAcceptedDigest = ""

			} else {
				if workspace.Text == nil || transcript.Source.EntityID != plan.OutputEntityID {
					return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原句对齐与实际声音来源不一致")
				}
				sentence := ""
				for _, part := range workspace.Text.Sentences {
					if domain.NarrationMethodDerivedID(p.ID, "alignment", part.ID) == v.item {
						sentence = part.ID
					}
				}
				if sentence == "" {
					return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原句对齐身份不属于当前文稿")
				}
				for _, old := range workspace.Alignments {
					if old.Transcript.ID == transcript.ID {
						return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原转录结果重复登记")
					}
				}
				workspace.Alignments = append(workspace.Alignments, NarrationSentenceAlignmentV1{SentenceID: sentence, OperationID: v.operation, Transcript: transcript})
			}
			revision++
			if _, e = tx.Exec(ctx, `UPDATE narration_method_invocations SET draft=$2,revision=$3,updated_at=now() WHERE invocation_id=$1`, p.ID, marshal(workspace), revision); e != nil {
				return out, e
			}
			if _, e = tx.Exec(ctx, `INSERT INTO narration_method_revisions(invocation_id,revision,snapshot,actor_id,message_id) SELECT invocation_id,revision,to_jsonb(n),actor_id,$2 FROM narration_method_invocations n WHERE invocation_id=$1`, p.ID, v.operation); e != nil {
				return out, e
			}
			state, reason, result = "delivered", "原转录已读取，文字、说话人与时点尚待人核对", transcript
		default:
			return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原转录状态无法核对")
		}
		if result != nil {
			_, e = tx.Exec(ctx, `UPDATE narration_method_generations SET state=$2,reason=$3,result=$4,updated_at=now() WHERE operation_id=$1`, v.operation, state, reason, marshal(result))
		} else {
			_, e = tx.Exec(ctx, `UPDATE narration_method_generations SET state=$2,reason=$3,updated_at=now() WHERE operation_id=$1 AND (state<>$2 OR reason<>$3)`, v.operation, state, reason)
		}
		if e != nil {
			return out, e
		}
	}
	out.Dispatch, e = a.reconcileNarrationSoundsTx(ctx, tx, p, in)
	if e != nil {
		return out, e
	}
	var pendingJobs, unknown int
	if e = tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE state IN('queued','running')),count(*) FILTER(WHERE state='unknown') FROM narration_method_generations WHERE invocation_id=$1`, p.ID).Scan(&pendingJobs, &unknown); e != nil {
		return out, e
	}
	state, reason := WaitingInput, "等待原文、声音与字幕的明确操作"
	if pendingJobs > 0 {
		state, reason = Running, "原声音任务正在制作；不会重复派发"
	}
	if unknown > 0 {
		state, reason = WaitingExternal, "原外部结果待核对；不会另发同一段声音"
	}
	if p.Control == "pause" && unknown == 0 {
		state, reason = Paused, "本次制作已暂停；原任务与已有成果均已保留"
	}
	if p.Control == "cancel" {
		state, reason = WaitingExternal, "已停止派发，正在核对原在途任务；已有成果保留"
		var unresolved bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM narration_method_actions WHERE invocation_id=$1 AND state='received') OR EXISTS(SELECT 1 FROM narration_method_generations g JOIN runtime_attempts a ON a.run_id=g.run_id::text WHERE g.invocation_id=$1 AND a.status IN('dispatching','accepted_pending','unknown_outcome')) OR EXISTS(SELECT 1 FROM narration_method_generations g JOIN transcription_jobs j ON j.id=g.transcription_job_id WHERE g.invocation_id=$1 AND j.state IN('dispatching','receipt_saved','unknown_outcome'))`, p.ID).Scan(&unresolved)
		if e != nil {
			return out, e
		}
		if pendingJobs == 0 && unknown == 0 && len(in.ActiveRuns) == 0 && !unresolved {
			state, reason, out.Done = Cancelled, "本次制作已结束，已有成果与全部原记录均已保留", true
		}
	}
	if e = productionRunState(ctx, tx, p.RunID, state, reason); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, tx.Commit(ctx)
}
