package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Admission is immutable. Audio is a separately read original worker receipt.
type InterviewMethodAudioReceiptV1 struct {
	SchemaVersion    int                         `json:"schemaVersion"`
	Kind             string                      `json:"kind"`
	State            string                      `json:"state"`
	Scope            InterviewMethodScopeV1      `json:"scope"`
	InvocationID     string                      `json:"invocationId"`
	OperationID      string                      `json:"operationId"`
	SequenceKey      string                      `json:"sequenceKey"`
	Plan             *InterviewMethodAudioPlanV1 `json:"plan,omitempty"`
	CanonicalRequest string                      `json:"canonicalRequest"`
	RequestHash      string                      `json:"requestHash"`
	Revision         int64                       `json:"revision"`
	JobID            string                      `json:"jobId"`
	Code             string                      `json:"code"`
	Message          string                      `json:"message"`
	RecordedAt       *time.Time                  `json:"recordedAt,omitempty"`
	Audio            *AudioDeliveryReceipt       `json:"audio,omitempty"`
}

func interviewAudioCanonical(plan InterviewMethodAudioPlanV1) (string, string) {
	raw := marshalJSON(plan)
	return string(raw), Hash(string(raw))
}
func validateInterviewAudioPlan(plan InterviewMethodAudioPlanV1) error {
	copy := plan
	copy.Digest = ""
	sequence := plan.Sequence
	sequence.Digest = ""
	request := plan.OriginalRequest
	if plan.SchemaVersion != 1 || plan.Kind != "interview-original-audio-plan" || plan.Request.validate() != nil || plan.Digest != domain.InterviewMethodHash(copy) || plan.Sequence.Digest != domain.InterviewMethodHash(sequence) || plan.Sequence.SchemaVersion != 1 || plan.Sequence.Kind != "interview-original-sequence" || plan.Request.InvocationID != plan.Sequence.InvocationID || plan.Request.BranchID != plan.Sequence.Scope.BranchID || plan.Request.SequenceKey != plan.Sequence.Key || plan.Sequence.MethodRevision < 1 || request.ID != domain.InterviewMethodID(plan.Request.InvocationID, "audio:"+plan.Request.OperationID) || request.ActorID != plan.Sequence.Scope.ActorID || request.WorkspaceID != plan.Sequence.Scope.WorkspaceID || request.BranchID != plan.Sequence.BranchID || request.ExpectedPlanDigest != plan.Render.PlanDigest || request.ExpectedProfileDigest != plan.Render.ExecutionProfile.Digest || request.ProjectRevision != plan.Render.Scope.ProjectRevision || request.BranchHeadRevision != plan.Render.Scope.BranchHeadRevision || request.TimelineRevision != plan.Render.Scope.TimelineRevision || !reflect.DeepEqual(request.Targets, plan.Request.Targets) || request.TargetSource != nil || ValidateAudioDeliveryRequest(Principal{UserID: request.ActorID, WorkspaceID: request.WorkspaceID}, request) != nil {
		return domain.E("interview_audio_changed", "声音制作需完整的原计划与固定动作身份")
	}
	return validateInterviewAudioCut(plan.Sequence, plan.Render)
}

const interviewAudioColumns = `operation_id::text,invocation_id,actor_id::text,sequence_key,canonical_request,request_hash,state,COALESCE(job_id::text,''),receipt,recorded_at`

func scanInterviewAudio(row pgx.Row) (InterviewMethodAudioReceiptV1, error) {
	var out InterviewMethodAudioReceiptV1
	var op, inv, actor, key, canonical, hash, state, job string
	var raw []byte
	var at time.Time
	if e := row.Scan(&op, &inv, &actor, &key, &canonical, &hash, &state, &job, &raw, &at); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "interview-audio-admission" || out.OperationID != op || out.InvocationID != inv || out.Scope.ActorID != actor || out.SequenceKey != key || out.State != state || out.JobID != job || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.Audio != nil || out.Plan == nil || validateInterviewAudioPlan(*out.Plan) != nil || out.Plan.Sequence.Scope != out.Scope || out.Plan.Request.OperationID != op || out.Plan.Request.InvocationID != inv || out.Plan.Request.SequenceKey != key {
		return out, domain.E("interview_record_unverifiable", "原声音受理回执无法完整核验")
	}
	c, h := interviewAudioCanonical(*out.Plan)
	if c != canonical || h != hash || state == "accepted" && (job != out.Plan.OriginalRequest.ID || out.Revision != out.Plan.Sequence.MethodRevision+1) || state == "rejected" && job != "" {
		return out, domain.E("interview_record_unverifiable", "原声音受理计划或任务身份不同")
	}
	return out, nil
}
func interviewAudioMatches(out InterviewMethodAudioReceiptV1, a AudioDeliveryReceipt) bool {
	p := out.Plan
	return p != nil && a.ID == out.JobID && a.ActorID == out.Scope.ActorID && a.WorkspaceID == out.Scope.WorkspaceID && a.ProjectID == out.Scope.ProjectID && a.BranchID == p.Sequence.BranchID && reflect.DeepEqual(a.Request, p.OriginalRequest) && a.PlanDigest == p.Render.PlanDigest && a.ProfileDigest == p.Render.ExecutionProfile.Digest && a.SnapshotDigest == p.Render.Scope.SnapshotDigest && reflect.DeepEqual(a.Output, p.Render.Output)
}
func writeInterviewAudio(ctx context.Context, tx pgx.Tx, out InterviewMethodAudioReceiptV1) error {
	var job any
	if out.JobID != "" {
		job = out.JobID
	}
	_, e := tx.Exec(ctx, `INSERT INTO interview_method_audio_actions(operation_id,invocation_id,actor_id,sequence_key,canonical_request,request_hash,state,job_id,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, out.OperationID, out.InvocationID, out.Scope.ActorID, out.SequenceKey, out.CanonicalRequest, out.RequestHash, out.State, job, marshalJSON(out), out.RecordedAt)
	return e
}
func (s *Store) InterviewMethodAudio(ctx context.Context, p Principal, project, branch, inv, operation string) (InterviewMethodAudioReceiptV1, error) {
	out := InterviewMethodAudioReceiptV1{SchemaVersion: 1, Kind: "interview-audio-admission", State: "not_found", Scope: interviewScope(p, project, branch), InvocationID: inv, OperationID: operation, Code: "interview_audio_unavailable", Message: "暂未读到原声音受理，请保留原动作身份"}
	if !domain.ValidProjectRecipeID(operation) {
		return out, domain.E("interview_audio_invalid", "原声音动作身份无效")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, _, e = interviewRecordTx(ctx, tx, p, project, branch, inv, false); e != nil {
		return out, e
	}
	old, e := scanInterviewAudio(tx.QueryRow(ctx, `SELECT `+interviewAudioColumns+` FROM interview_method_audio_actions WHERE operation_id=$1`, operation))
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if old.Scope != out.Scope || old.InvocationID != inv {
			return out, pgx.ErrNoRows
		}
		out = old
		if out.State == "accepted" {
			a, e := readAudioDelivery(ctx, tx, p, project, out.JobID, false)
			if e != nil {
				return out, e
			}
			if a == nil || !interviewAudioMatches(out, *a) {
				return out, domain.E("interview_record_unverifiable", "原声音任务与方法绑定不一致")
			}
			out.Audio = a
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return out, s.CheckProject(ctx, p, project)
}

type interviewAudioBridge struct{ plan InterviewMethodAudioPlanV1 }

func (b *interviewAudioBridge) lock(ctx context.Context, tx pgx.Tx, p Principal, project string) error {
	q := b.plan.Request
	if e := interviewParentLock(ctx, tx, q.InvocationID); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "interview-audio:"+q.OperationID); e != nil {
		return e
	}
	_, _, e := interviewRecordTx(ctx, tx, p, project, q.BranchID, q.InvocationID, false)
	return e
}
func (b *interviewAudioBridge) verifyReplay(ctx context.Context, tx pgx.Tx, a AudioDeliveryReceipt) error {
	old, e := scanInterviewAudio(tx.QueryRow(ctx, `SELECT `+interviewAudioColumns+` FROM interview_method_audio_actions WHERE operation_id=$1`, b.plan.Request.OperationID))
	if e != nil {
		return domain.E("idempotency_conflict", "已存在的音频任务不属于本次原方法动作")
	}
	c, h := interviewAudioCanonical(b.plan)
	if old.State != "accepted" || old.CanonicalRequest != c || old.RequestHash != h || !interviewAudioMatches(old, a) {
		return domain.E("idempotency_conflict", "原声音动作已绑定其他完整请求")
	}
	return nil
}
func (b *interviewAudioBridge) bind(ctx context.Context, tx pgx.Tx, p Principal, project string) error {
	plan, q := b.plan, b.plan.Request
	old, e := scanInterviewAudio(tx.QueryRow(ctx, `SELECT `+interviewAudioColumns+` FROM interview_method_audio_actions WHERE operation_id=$1`, q.OperationID))
	if e == nil {
		_ = old
		return domain.E("idempotency_conflict", "原声音动作已有固定回执")
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	r, f, e := interviewRecordTx(ctx, tx, p, project, q.BranchID, q.InvocationID, true)
	if e != nil {
		return e
	}
	if r.DeadlineReached || r.Control != "" {
		return domain.E("interview_method_stopped", "本次制作已暂停、取消或到期，原成果保留")
	}
	if e = interviewLiveMethodTx(ctx, tx, f); e != nil {
		return e
	}
	seq := plan.Sequence
	if r.Revision != seq.MethodRevision || r.CommandID != seq.OriginalCommandID || r.DraftDigest != seq.DraftDigest || r.Scope != seq.Scope || r.AdoptedResult == nil || !reflect.DeepEqual(f.Source, seq.Source) || f.Source.Digest != seq.SourceDigest {
		return domain.E("interview_audio_changed", "原节目、作者稿或声音步骤修订已经变化")
	}
	adopted, e := scanInterviewAction(tx.QueryRow(ctx, `SELECT `+interviewActionColumns+` FROM interview_method_actions WHERE message_id=$1`, seq.OriginalAdoptionMessageID))
	if e != nil {
		return e
	}
	if adopted.State != "applied" || adopted.InvocationID != q.InvocationID || adopted.Scope != r.Scope || adopted.Plan == nil || adopted.Plan.Digest != seq.OriginalAdoptionDigest || adopted.Command == nil || adopted.Result == nil || !sameTextRevisionJSON(marshalJSON(adopted.Result), marshalJSON(r.AdoptedResult)) {
		return domain.E("interview_record_unverifiable", "声音步骤缺少本次原完整采用回执")
	}
	selected := domain.InterviewSequencePlanV1{Key: "program", BranchID: adopted.Plan.Interview.ProgramBranchID, TimelineID: adopted.Plan.Interview.ProgramTimelineID, Paper: adopted.Plan.Interview.Paper}
	if q.SequenceKey != "program" {
		selected = domain.InterviewSequencePlanV1{}
		for _, v := range adopted.Plan.Interview.Excerpts {
			if v.Key == q.SequenceKey {
				selected = v
			}
		}
	}
	if selected.Key != seq.Key || selected.BranchID != seq.BranchID || selected.TimelineID != seq.TimelineID || !reflect.DeepEqual(selected.Paper, seq.Paper) {
		return domain.E("interview_audio_changed", "实际声音不属于本次审核节目或选定片段")
	}
	var canonical, hash string
	var result, changes []byte
	var undone *string
	if e = tx.QueryRow(ctx, `SELECT command_request_json,request_hash,result,changes,undone_by::text FROM commands WHERE id=$1 AND actor_id=$2 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5 AND type=$6 FOR SHARE`, r.CommandID, p.UserID, p.WorkspaceID, project, q.BranchID, domain.InterviewProgramCommandV1).Scan(&canonical, &hash, &result, &changes, &undone); e != nil {
		return e
	}
	if hash != seq.OriginalCommandRequestHash || Hash(canonical) != hash || undone != nil || !sameTextRevisionJSON([]byte(canonical), marshalJSON(adopted.Command)) || !sameTextRevisionJSON(result, marshalJSON(adopted.Result)) || !sameTextRevisionJSON(changes, marshalJSON(adopted.Result.Changes)) {
		return domain.E("interview_record_unverifiable", "声音步骤的原命令完整来源无法核验")
	}
	at, e := interviewActionTime(ctx, tx)
	if e != nil {
		return e
	}
	c, h := interviewAudioCanonical(plan)
	out := InterviewMethodAudioReceiptV1{SchemaVersion: 1, Kind: "interview-audio-admission", State: "accepted", Scope: r.Scope, InvocationID: q.InvocationID, OperationID: q.OperationID, SequenceKey: q.SequenceKey, Plan: &plan, CanonicalRequest: c, RequestHash: h, Revision: r.Revision + 1, JobID: plan.OriginalRequest.ID, Code: "interview_audio_accepted", Message: "原声音任务已受理，实际制作和独立试听尚待完成", RecordedAt: at}
	if e = writeInterviewAudio(ctx, tx, out); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE interview_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, q.InvocationID)
	return e
}

func permanentInterviewAudio(e error) bool {
	var de *domain.Error
	if !errors.As(e, &de) {
		return false
	}
	switch de.Code {
	case "interview_audio_changed", "interview_audio_invalid", "interview_source_changed", "interview_source_invalid", "interview_source_unconfirmed", "interview_method_changed", "interview_method_stopped", "interview_review_required", "audio_render_changed", "idempotency_conflict":
		return true
	}
	return false
}
func (s *Store) rejectInterviewAudio(ctx context.Context, p Principal, project string, plan InterviewMethodAudioPlanV1, cause error) (InterviewMethodAudioReceiptV1, error) {
	var out InterviewMethodAudioReceiptV1
	if !permanentInterviewAudio(cause) {
		return out, cause
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	b := interviewAudioBridge{plan}
	if e = b.lock(ctx, tx, p, project); e != nil {
		return out, e
	}
	old, e := scanInterviewAudio(tx.QueryRow(ctx, `SELECT `+interviewAudioColumns+` FROM interview_method_audio_actions WHERE operation_id=$1`, plan.Request.OperationID))
	c, h := interviewAudioCanonical(plan)
	if e == nil {
		if old.CanonicalRequest != c || old.RequestHash != h {
			return out, domain.E("idempotency_conflict", "原声音动作不能更换请求")
		}
		tx.Rollback(ctx)
		return s.InterviewMethodAudio(ctx, p, project, plan.Request.BranchID, plan.Request.InvocationID, plan.Request.OperationID)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	at, e := interviewActionTime(ctx, tx)
	if e != nil {
		return out, e
	}
	var de *domain.Error
	errors.As(cause, &de)
	out = InterviewMethodAudioReceiptV1{SchemaVersion: 1, Kind: "interview-audio-admission", State: "rejected", Scope: plan.Sequence.Scope, InvocationID: plan.Request.InvocationID, OperationID: plan.Request.OperationID, SequenceKey: plan.Request.SequenceKey, Plan: &plan, CanonicalRequest: c, RequestHash: h, Code: de.Code, Message: de.Message, RecordedAt: at}
	if e = writeInterviewAudio(ctx, tx, out); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (s *Store) AcceptInterviewMethodAudio(ctx context.Context, p Principal, project string, plan InterviewMethodAudioPlanV1, compiler InterviewMethodAudioCompiler) (InterviewMethodAudioReceiptV1, error) {
	var out InterviewMethodAudioReceiptV1
	if e := validateInterviewAudioPlan(plan); e != nil {
		return out, e
	}
	if plan.Sequence.Scope != interviewScope(p, project, plan.Request.BranchID) {
		return out, domain.E("scope_mismatch", "原声音计划不属于当前账户、项目或来源分支")
	}
	old, e := s.InterviewMethodAudio(ctx, p, project, plan.Request.BranchID, plan.Request.InvocationID, plan.Request.OperationID)
	if e != nil {
		return out, e
	}
	c, h := interviewAudioCanonical(plan)
	if old.State != "not_found" {
		if old.CanonicalRequest != c || old.RequestHash != h {
			return out, domain.E("idempotency_conflict", "原声音动作不能更换完整请求")
		}
		return old, nil
	}
	fresh, e := s.PreviewInterviewMethodAudio(ctx, p, project, plan.Request, compiler)
	if e != nil {
		return s.rejectInterviewAudio(ctx, p, project, plan, e)
	}
	if !sameInterviewAudioPlan(fresh, plan) {
		return s.rejectInterviewAudio(ctx, p, project, plan, domain.E("interview_audio_changed", "节目或完整声音计划已经变化，请重新预览"))
	}
	snap, render, e := compiler(ctx, p, project, plan.Sequence.BranchID)
	if e != nil {
		return s.rejectInterviewAudio(ctx, p, project, plan, e)
	}
	if !reflect.DeepEqual(render, plan.Render) {
		return s.rejectInterviewAudio(ctx, p, project, plan, domain.E("interview_audio_changed", "预览后的节目或声音环境已经变化"))
	}
	if _, e = s.acceptAudioDelivery(ctx, p, snap, render, plan.OriginalRequest, &interviewAudioBridge{plan}); e != nil {
		return s.rejectInterviewAudio(ctx, p, project, plan, e)
	}
	return s.InterviewMethodAudio(ctx, p, project, plan.Request.BranchID, plan.Request.InvocationID, plan.Request.OperationID)
}
