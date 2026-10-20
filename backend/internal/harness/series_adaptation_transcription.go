package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type SeriesTranscriptionV1 struct {
	OperationID string                             `json:"operationId"`
	VariantKey  string                             `json:"variantKey"`
	SegmentID   string                             `json:"segmentId"`
	Generation  int                                `json:"generation"`
	JobID       string                             `json:"jobId"`
	State       string                             `json:"state"`
	JobState    string                             `json:"jobState"`
	Reason      string                             `json:"reason"`
	Source      domain.TranscriptSource            `json:"source"`
	Transcript  *domain.SeriesTranscriptSnapshotV1 `json:"transcript"`
}
type seriesASRRecord struct {
	view      SeriesTranscriptionV1
	pin       domain.SeriesStepPlanV1
	requested bool
	receipt   bool
}

func seriesASRRecordsTx(ctx context.Context, tx pgx.Tx, v seriesInvocationRecord) (out []seriesASRRecord, e error) {
	out = []seriesASRRecord{}
	rows, e := tx.Query(ctx, `SELECT g.operation_id::text,g.variant_key::text,g.item_id::text,g.generation,g.transcription_job_id::text,g.state,g.source_digest,g.pin,j.state,COALESCE(j.error_message,''),j.source,j.request_started_at IS NOT NULL,j.receipt IS NOT NULL FROM series_adaptation_generations g LEFT JOIN transcription_jobs j ON j.id=g.transcription_job_id AND j.workspace_id=$2 AND j.project_id=$3 AND j.branch_id=$4 AND j.actor_id=$5 WHERE g.invocation_id=$1 AND g.kind='asr' ORDER BY g.created_at,g.operation_id`, v.Plan.InvocationID, v.Scope.WorkspaceID, v.Scope.ProjectID, v.Scope.BranchID, v.Scope.ActorID)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var r seriesASRRecord
		var item, digest string
		var raw, source []byte
		if e = rows.Scan(&r.view.OperationID, &r.view.VariantKey, &item, &r.view.Generation, &r.view.JobID, &r.view.State, &digest, &raw, &r.view.JobState, &r.view.Reason, &source, &r.requested, &r.receipt); e != nil {
			rows.Close()
			return out, e
		}
		if json.Unmarshal(raw, &r.pin) != nil || json.Unmarshal(source, &r.view.Source) != nil || r.pin.Scope != v.Plan.Master.Scope || r.pin.Request.InvocationID != v.Plan.InvocationID || r.pin.Request.OperationID != r.view.OperationID || r.pin.Request.VariantKey != r.view.VariantKey || r.pin.Command.CommandID != r.view.JobID || r.pin.Request.Speech == nil || r.pin.Request.Speech.Kind != "transcribe" || r.pin.Request.Speech.Transcribe == nil || r.pin.Digest != digest {
			rows.Close()
			return out, invocationError("SERIES_TRANSCRIPTION_UNVERIFIABLE", "原转录的范围或方法归属不一致")
		}
		a := r.pin.Request.Speech.Transcribe
		fixed, err := data.VerifySeriesTranscriptionPlanV1(r.pin)
		if err != nil || string(marshal(fixed)) != string(marshal(r.view.Source)) {
			rows.Close()
			return out, invocationError("SERIES_TRANSCRIPTION_UNVERIFIABLE", "原转录的完整命令和固定范围无法核对")
		}
		r.view.SegmentID = a.SegmentID
		if a.Generation != r.view.Generation || item != domain.SeriesAdaptationDerivedIDV1(v.Plan.InvocationID, "asr-item", r.view.VariantKey+":"+a.SegmentID) || r.view.Source.TakeID != a.TakeID || r.view.Source.EntityID != domain.SeriesSpeechEntityIDV1(v.Plan.InvocationID, r.view.VariantKey) {
			rows.Close()
			return out, invocationError("SERIES_TRANSCRIPTION_UNVERIFIABLE", "原句转录任务身份不一致")
		}
		out = append(out, r)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for i := range out {
		r := &out[i]
		if r.view.JobState != "ready" {
			continue
		}
		var raw, src []byte
		t := domain.SeriesTranscriptSnapshotV1{}
		if e = tx.QueryRow(ctx, `SELECT id::text,revision,source,document FROM transcripts WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, r.view.JobID, v.Scope.WorkspaceID, v.Scope.ProjectID, v.Scope.BranchID).Scan(&t.ID, &t.Revision, &src, &raw); e != nil {
			return out, e
		}
		if json.Unmarshal(src, &t.Source) != nil || json.Unmarshal(raw, &t.Document) != nil || string(marshal(t.Source)) != string(marshal(r.view.Source)) {
			return out, invocationError("SERIES_TRANSCRIPTION_UNVERIFIABLE", "实际转录没有对应原固定声音")
		}
		r.view.Transcript = &t
	}
	return out, nil
}

// These identifiers reserve scheduling capacity only; they are original ASR
// jobs, never fabricated Creative Runs. A paid unknown also keeps its slot.
func seriesClaimedASRJobsTx(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	rows, e := tx.Query(ctx, `SELECT j.id::text FROM series_adaptation_generations g JOIN transcription_jobs j ON j.id=g.transcription_job_id WHERE g.invocation_id=$1 AND g.kind='asr' AND j.state IN('dispatching','receipt_saved','unknown_outcome')`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			return nil, e
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
func seriesTranscriptionsTx(ctx context.Context, tx pgx.Tx, v seriesInvocationRecord) ([]SeriesTranscriptionV1, error) {
	rows, e := seriesASRRecordsTx(ctx, tx, v)
	if e != nil {
		return nil, e
	}
	out := []SeriesTranscriptionV1{}
	for _, r := range rows {
		out = append(out, r.view)
	}
	return out, nil
}
func reconcileSeriesASRTx(ctx context.Context, tx pgx.Tx, p ProductionPlan) (active int, e error) {
	v, e := seriesInvocationTx(ctx, tx, p.ID)
	if e != nil {
		return 0, e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.SeriesAdaptationProfileV1 || p.DomainProfile.InvocationID != p.ID || v.Scope != invocationIdentity(p.Scope) {
		return 0, invocationError("SERIES_TRANSCRIPTION_UNVERIFIABLE", "原父方法身份不一致")
	}
	rows, e := seriesASRRecordsTx(ctx, tx, v)
	if e != nil {
		return 0, e
	}
	for _, r := range rows {
		state, reason := r.view.State, r.view.Reason
		if p.Control == "cancel" && !r.requested && !r.receipt && (r.view.JobState == "queued" || r.view.JobState == "preparing") {
			tag, err := tx.Exec(ctx, `UPDATE transcription_jobs SET state='cancelled',error_code='SERIES_ENDED_BEFORE_DISPATCH',error_message='本次制作已结束，原转录尚未派发',updated_at=now() WHERE id=$1 AND request_started_at IS NULL AND receipt IS NULL AND state IN('queued','preparing')`, r.view.JobID)
			if err != nil {
				return active, err
			}
			if tag.RowsAffected() == 1 {
				r.view.JobState = "cancelled"
				reason = "本次制作已结束，原转录尚未派发"
			}
		}
		switch r.view.JobState {
		case "ready":
			state = "delivered"
			reason = "实际转录已保存，仍须逐句核对文字与时点"
		case "failed":
			state = "failed"
		case "cancelled":
			state = "cancelled"
		case "unknown_outcome":
			state = "unknown"
		case "queued", "preparing":
			state = "queued"
		case "dispatching", "receipt_saved":
			state = "running"
		default:
			return active, invocationError("SERIES_TRANSCRIPTION_UNVERIFIABLE", "原转录状态无法核对")
		}
		if r.view.State == "delivered" && state != "delivered" {
			return active, invocationError("SERIES_TRANSCRIPTION_UNVERIFIABLE", "已确认转录不能退回未明状态")
		}
		if state == "queued" || state == "running" {
			active++
		}
		if state != r.view.State {
			if _, e = tx.Exec(ctx, `UPDATE series_adaptation_generations SET state=$2,reason=$3,updated_at=now() WHERE invocation_id=$4 AND operation_id=$1`, r.view.OperationID, state, reason, p.ID); e != nil {
				return active, e
			}
		}
	}
	return active, nil
}
