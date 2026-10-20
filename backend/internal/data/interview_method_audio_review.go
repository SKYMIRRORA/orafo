package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type InterviewAudioReviewPreviewRequestV1 struct {
	SchemaVersion    int    `json:"schemaVersion"`
	InvocationID     string `json:"invocationId"`
	BranchID         string `json:"branchId"`
	OperationID      string `json:"operationId"`
	AudioOperationID string `json:"audioOperationId"`
}

func (v *InterviewAudioReviewPreviewRequestV1) UnmarshalJSON(raw []byte) error {
	type p InterviewAudioReviewPreviewRequestV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "invocationId", "branchId", "operationId", "audioOperationId"})
}
func (v InterviewAudioReviewPreviewRequestV1) validate() error {
	if v.SchemaVersion != 1 {
		return domain.E("interview_audio_invalid", "声音核对版本无效")
	}
	for _, id := range []string{v.InvocationID, v.BranchID, v.OperationID, v.AudioOperationID} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("interview_audio_invalid", "声音核对需要完整原身份")
		}
	}
	return nil
}

type InterviewAudioReviewCheckV1 struct {
	ID              string `json:"id"`
	Kind            string `json:"kind"`
	Message         string `json:"message"`
	Text            string `json:"text"`
	SourceStartTick int64  `json:"sourceStartTick"`
	SourceEndTick   int64  `json:"sourceEndTick"`
	StartTick       int64  `json:"startTick"`
	EndTick         int64  `json:"endTick"`
}
type InterviewAudioReviewPlanV1 struct {
	SchemaVersion          int                                  `json:"schemaVersion"`
	Kind                   string                               `json:"kind"`
	Request                InterviewAudioReviewPreviewRequestV1 `json:"request"`
	Scope                  InterviewMethodScopeV1               `json:"scope"`
	MethodRevision         int64                                `json:"methodRevision"`
	SequenceKey            string                               `json:"sequenceKey"`
	SequenceBranchID       string                               `json:"sequenceBranchId"`
	SequenceBranchRevision int64                                `json:"sequenceBranchRevision"`
	AudioJobID             string                               `json:"audioJobId"`
	AudioPlanDigest        string                               `json:"audioPlanDigest"`
	SourceDigest           string                               `json:"sourceDigest"`
	SourceMapDigest        string                               `json:"sourceMapDigest"`
	AssetID                string                               `json:"assetId"`
	SHA256                 string                               `json:"sha256"`
	Bytes                  int64                                `json:"bytes"`
	DurationTick           int64                                `json:"durationTick"`
	ReportDigest           string                               `json:"reportDigest"`
	Checks                 []InterviewAudioReviewCheckV1        `json:"checks"`
	ChecksDigest           string                               `json:"checksDigest"`
	Digest                 string                               `json:"digest"`
}

func (v *InterviewAudioReviewPlanV1) UnmarshalJSON(raw []byte) error {
	type p InterviewAudioReviewPlanV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "kind", "request", "scope", "methodRevision", "sequenceKey", "sequenceBranchId", "sequenceBranchRevision", "audioJobId", "audioPlanDigest", "sourceDigest", "sourceMapDigest", "assetId", "sha256", "bytes", "durationTick", "reportDigest", "checks", "checksDigest", "digest"})
}

type InterviewAudioReviewRequestV1 struct {
	Plan                 InterviewAudioReviewPlanV1 `json:"plan"`
	HeardEntireAudio     bool                       `json:"heardEntireAudio"`
	AcknowledgedCheckIDs []string                   `json:"acknowledgedCheckIds"`
}

func (v *InterviewAudioReviewRequestV1) UnmarshalJSON(raw []byte) error {
	type p InterviewAudioReviewRequestV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"plan", "heardEntireAudio", "acknowledgedCheckIds"})
}

type InterviewAudioReviewReceiptV1 struct {
	SchemaVersion    int                            `json:"schemaVersion"`
	Kind             string                         `json:"kind"`
	State            string                         `json:"state"`
	Scope            InterviewMethodScopeV1         `json:"scope"`
	InvocationID     string                         `json:"invocationId"`
	OperationID      string                         `json:"operationId"`
	Request          *InterviewAudioReviewRequestV1 `json:"request,omitempty"`
	CanonicalRequest string                         `json:"canonicalRequest"`
	RequestHash      string                         `json:"requestHash"`
	Revision         int64                          `json:"revision"`
	Code             string                         `json:"code"`
	Message          string                         `json:"message"`
	RecordedAt       *time.Time                     `json:"recordedAt,omitempty"`
}

func interviewAudioReviewPlanDigest(v InterviewAudioReviewPlanV1) string {
	v.Digest = ""
	return domain.InterviewMethodHash(v)
}
func validateInterviewAudioReview(v InterviewAudioReviewRequestV1) error {
	p := v.Plan
	if p.SchemaVersion != 1 || p.Kind != "interview-audio-review-preview" || p.Request.validate() != nil || p.Digest != interviewAudioReviewPlanDigest(p) || p.ChecksDigest != domain.InterviewMethodHash(p.Checks) || p.MethodRevision < 1 || p.SequenceBranchRevision < 1 || p.Bytes < 1 || p.DurationTick < 1 || !v.HeardEntireAudio || len(v.AcknowledgedCheckIDs) != len(p.Checks) || len(p.Checks) < 2 {
		return domain.E("interview_review_required", "请独立试听完整实际音频并核对每一处原句切口")
	}
	for _, digest := range []string{p.SHA256, p.SourceDigest, p.SourceMapDigest, p.ReportDigest, p.AudioPlanDigest} {
		if !domain.ValidSHA256(digest) {
			return domain.E("interview_audio_invalid", "声音审核的实际文件或来源摘要无效")
		}
	}
	seen := map[string]bool{}
	for _, id := range v.AcknowledgedCheckIDs {
		if seen[id] {
			return domain.E("interview_review_required", "声音核对项目不能重复")
		}
		seen[id] = true
	}
	for _, check := range p.Checks {
		if !seen[check.ID] {
			return domain.E("interview_review_required", "仍有原句或切口未独立核对")
		}
	}
	return nil
}
func interviewAudioReviewCanonical(v InterviewAudioReviewRequestV1) (string, string) {
	raw := marshalJSON(v)
	return string(raw), Hash(string(raw))
}

const interviewAudioReviewColumns = `operation_id::text,invocation_id,actor_id::text,canonical_request,request_hash,receipt,recorded_at`

func scanInterviewAudioReview(row pgx.Row) (InterviewAudioReviewReceiptV1, error) {
	var out InterviewAudioReviewReceiptV1
	var operation, inv, actor, c, h string
	var raw []byte
	var at time.Time
	if e := row.Scan(&operation, &inv, &actor, &c, &h, &raw, &at); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "interview-audio-review-receipt" || out.State != "applied" || out.OperationID != operation || out.InvocationID != inv || out.Scope.ActorID != actor || out.Request == nil || validateInterviewAudioReview(*out.Request) != nil || out.Request.Plan.Scope != out.Scope || out.Request.Plan.Request.OperationID != operation || out.Request.Plan.Request.InvocationID != inv || out.CanonicalRequest != c || out.RequestHash != h || out.Revision != out.Request.Plan.MethodRevision+1 || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return out, domain.E("interview_record_unverifiable", "原声音独立审核回执无法核验")
	}
	cc, hh := interviewAudioReviewCanonical(*out.Request)
	if cc != c || hh != h {
		return out, domain.E("interview_record_unverifiable", "原声音独立审核完整请求不同")
	}
	return out, nil
}

func (s *Store) PreviewInterviewAudioReview(ctx context.Context, p Principal, project string, in InterviewAudioReviewPreviewRequestV1, compiler InterviewMethodAudioCompiler) (InterviewAudioReviewPlanV1, error) {
	var out InterviewAudioReviewPlanV1
	if e := in.validate(); e != nil {
		return out, e
	}
	audio, e := s.InterviewMethodAudio(ctx, p, project, in.BranchID, in.InvocationID, in.AudioOperationID)
	if e != nil {
		return out, e
	}
	if audio.State != "accepted" || audio.Plan == nil || audio.Audio == nil || audio.Audio.Status != "succeeded" || (audio.Audio.TargetCheck.Overall != "pass" && audio.Audio.TargetCheck.Overall != "not-configured") {
		return out, domain.E("interview_review_required", "需要原声音任务真实完成，且已设置的响度与峰值目标通过")
	}
	sequence, e := s.InterviewMethodSequence(ctx, p, project, in.BranchID, in.InvocationID, audio.SequenceKey, true)
	if e != nil {
		return out, e
	}
	a, e := s.Asset(ctx, p, audio.Audio.AssetID)
	if e != nil {
		return out, e
	}
	sha, size := domain.String(a, "sha256"), int64(domain.Number(a, "size"))
	if domain.String(a, "project_id") != project || domain.String(a, "workspace_id") != p.WorkspaceID || domain.String(a, "mime_type") != "audio/wav" || int64(domain.Number(a, "duration_ms")) != audio.Plan.Render.Output.ProgramDurationTick || sequence.SourceDigest != audio.Plan.Sequence.SourceDigest || sequence.DraftDigest != audio.Plan.Sequence.DraftDigest {
		return out, domain.E("interview_audio_changed", "实际声音或已审核原稿已经变化")
	}
	duration := audio.Plan.Render.Output.ProgramDurationTick
	// The same server-only verifier hashes/probes the actual completed WAV. No
	// browser URL, filesystem path or caller asset metadata is trusted here.
	if e = VerifyInterviewMethodMedia(ctx, p, project, domain.InterviewMethodSourceV1{Media: domain.TranscriptSource{AssetID: audio.Audio.AssetID, SHA256: sha, MIME: "audio/wav", Timebase: 1000, StartTick: 0, EndTick: duration, DurationTick: duration}}); e != nil {
		return out, e
	}
	if compiler == nil {
		return out, domain.E("interview_audio_unavailable", "需要原声音编译器核对当前节目")
	}
	_, current, e := compiler(ctx, p, project, sequence.BranchID)
	if e != nil {
		return out, e
	}
	if e = validateInterviewAudioCut(sequence, current); e != nil {
		return out, e
	}
	originalIntent, currentIntent := audio.Plan.Render, current
	originalIntent.Scope = domain.RenderScope{}
	currentIntent.Scope = domain.RenderScope{}
	originalIntent.PlanDigest = ""
	currentIntent.PlanDigest = ""
	if !reflect.DeepEqual(originalIntent, currentIntent) {
		return out, domain.E("interview_audio_changed", "节目声音区间、音量或执行环境已被编辑，请制作当前声音再核对")
	}
	branchRevision := current.Scope.BranchHeadRevision
	checks := []InterviewAudioReviewCheckV1{{ID: "full-audio", Kind: "full-audio", Message: "完整试听，确认没有爆音、漏字或截断开头结尾", StartTick: 0, EndTick: duration}, {ID: "original-context", Kind: "context", Message: "对照原文确认保留限定条件，章节和片段没有改变原意", StartTick: 0, EndTick: duration}}
	texts := map[string]string{}
	for _, segment := range sequence.Source.Document.Segments {
		texts[segment.ID] = segment.Text
	}
	for i, clip := range sequence.Paper.Clips {
		text, ok := texts[clip.SegmentID]
		if !ok {
			return out, domain.E("interview_record_unverifiable", "原声音句段的逐句文本缺失")
		}
		checks = append(checks, InterviewAudioReviewCheckV1{ID: "source:" + clip.EntryID, Kind: "source-cut", Message: fmt.Sprintf("对照原录音核对第 %d 句及其前后切口", i+1), Text: text, SourceStartTick: clip.SourceStartTick, SourceEndTick: clip.SourceEndTick, StartTick: clip.StartTick, EndTick: clip.EndTick})
	}
	out = InterviewAudioReviewPlanV1{SchemaVersion: 1, Kind: "interview-audio-review-preview", Request: in, Scope: sequence.Scope, MethodRevision: sequence.MethodRevision, SequenceKey: sequence.Key, SequenceBranchID: sequence.BranchID, SequenceBranchRevision: branchRevision, AudioJobID: audio.JobID, AudioPlanDigest: audio.Plan.Render.PlanDigest, SourceDigest: sequence.SourceDigest, SourceMapDigest: domain.InterviewMethodHash(sequence.Paper), AssetID: audio.Audio.AssetID, SHA256: sha, Bytes: size, DurationTick: duration, ReportDigest: domain.InterviewMethodHash(audio.Audio.Report), Checks: checks, ChecksDigest: domain.InterviewMethodHash(checks)}
	out.Digest = interviewAudioReviewPlanDigest(out)
	return out, s.CheckProject(ctx, p, project)
}
func (s *Store) InterviewAudioReview(ctx context.Context, p Principal, project, branch, inv, operation string) (InterviewAudioReviewReceiptV1, error) {
	out := InterviewAudioReviewReceiptV1{SchemaVersion: 1, Kind: "interview-audio-review-receipt", State: "not_found", Scope: interviewScope(p, project, branch), InvocationID: inv, OperationID: operation, Code: "interview_review_unavailable", Message: "暂未读到原声音核对，请保留原身份"}
	if !domain.ValidProjectRecipeID(operation) {
		return out, domain.E("interview_audio_invalid", "核对身份无效")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, _, e = interviewRecordTx(ctx, tx, p, project, branch, inv, false); e != nil {
		return out, e
	}
	old, e := scanInterviewAudioReview(tx.QueryRow(ctx, `SELECT `+interviewAudioReviewColumns+` FROM interview_method_audio_reviews WHERE operation_id=$1`, operation))
	if errors.Is(e, pgx.ErrNoRows) {
		old, e = scanInterviewAudioReviewRejection(tx.QueryRow(ctx, `SELECT `+interviewAudioReviewColumns+` FROM interview_method_audio_review_rejections WHERE operation_id=$1`, operation))
	}
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if old.Scope != out.Scope || old.InvocationID != inv {
			return out, pgx.ErrNoRows
		}
		out = old
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return out, s.CheckProject(ctx, p, project)
}
func (s *Store) reviewInterviewAudio(ctx context.Context, p Principal, project string, in InterviewAudioReviewRequestV1, compiler InterviewMethodAudioCompiler) (InterviewAudioReviewReceiptV1, error) {
	var out InterviewAudioReviewReceiptV1
	if e := validateInterviewAudioReview(in); e != nil {
		return out, e
	}
	plan, q := in.Plan, in.Plan.Request
	if plan.Scope != interviewScope(p, project, q.BranchID) {
		return out, domain.E("scope_mismatch", "声音核对不属于当前原作者和项目")
	}
	c, h := interviewAudioReviewCanonical(in)
	old, e := s.InterviewAudioReview(ctx, p, project, q.BranchID, q.InvocationID, q.OperationID)
	if e != nil {
		return out, e
	}
	if old.State != "not_found" {
		if old.CanonicalRequest != c || old.RequestHash != h {
			return out, domain.E("idempotency_conflict", "同一核对身份的原声音或声明不同")
		}
		return old, nil
	}
	fresh, e := s.PreviewInterviewAudioReview(ctx, p, project, q, compiler)
	if e != nil || !reflect.DeepEqual(fresh, plan) {
		recovered, re := s.InterviewAudioReview(ctx, p, project, q.BranchID, q.InvocationID, q.OperationID)
		if re == nil && recovered.State == "applied" && recovered.CanonicalRequest == c && recovered.RequestHash == h {
			return recovered, nil
		}
		if e != nil {
			return out, e
		}
		return out, domain.E("interview_audio_changed", "声音核对预览后，实际文件或当前制作修订已经变化")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = interviewParentLock(ctx, tx, q.InvocationID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "interview-review:"+q.OperationID); e != nil {
		return out, e
	}
	r, f, e := interviewRecordTx(ctx, tx, p, project, q.BranchID, q.InvocationID, false)
	if e != nil {
		return out, e
	}
	// Recover the original accepted review before freshness checks.
	prior, e := scanInterviewAudioReview(tx.QueryRow(ctx, `SELECT `+interviewAudioReviewColumns+` FROM interview_method_audio_reviews WHERE operation_id=$1`, q.OperationID))
	if errors.Is(e, pgx.ErrNoRows) {
		prior, e = scanInterviewAudioReviewRejection(tx.QueryRow(ctx, `SELECT `+interviewAudioReviewColumns+` FROM interview_method_audio_review_rejections WHERE operation_id=$1`, q.OperationID))
	}
	if e == nil {
		if prior.CanonicalRequest != c || prior.RequestHash != h {
			return out, domain.E("idempotency_conflict", "原核对身份已有其他完整请求")
		}
		return prior, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	// Historical recovery above remains readable after control/source changes.
	// A new declaration must still hold current authoring authority and the
	// complete frozen original transcript/media, inside the publication tx.
	r, f, e = interviewRecordTx(ctx, tx, p, project, q.BranchID, q.InvocationID, true)
	if e != nil {
		return out, e
	}
	if r.Revision != plan.MethodRevision || r.DeadlineReached || r.Control != "" || f.Source.Digest != plan.SourceDigest {
		return out, domain.E("interview_audio_changed", "原制作修订、时限或声音来源已经变化")
	}
	if e = interviewLiveMethodTx(ctx, tx, f); e != nil {
		return out, e
	}
	var revision int64
	if e = tx.QueryRow(ctx, `SELECT revision FROM branches WHERE id=$1 AND project_id=$2 FOR SHARE`, plan.SequenceBranchID, project).Scan(&revision); e != nil {
		return out, e
	}
	if revision != plan.SequenceBranchRevision {
		return out, domain.E("interview_audio_changed", "原声音对应节目已被编辑")
	}
	admission, e := scanInterviewAudio(tx.QueryRow(ctx, `SELECT `+interviewAudioColumns+` FROM interview_method_audio_actions WHERE operation_id=$1`, q.AudioOperationID))
	if e != nil {
		return out, e
	}
	audio, e := readAudioDelivery(ctx, tx, p, project, plan.AudioJobID, false)
	if e != nil {
		return out, e
	}
	if admission.Scope != plan.Scope || admission.InvocationID != q.InvocationID || admission.SequenceKey != plan.SequenceKey || admission.JobID != plan.AudioJobID || admission.Plan == nil || domain.InterviewMethodHash(admission.Plan.Sequence.Paper) != plan.SourceMapDigest || audio == nil || !interviewAudioMatches(admission, *audio) || audio.Status != "succeeded" || audio.AssetID != plan.AssetID || audio.PlanDigest != plan.AudioPlanDigest || domain.InterviewMethodHash(audio.Report) != plan.ReportDigest || (audio.TargetCheck.Overall != "pass" && audio.TargetCheck.Overall != "not-configured") {
		return out, domain.E("interview_audio_changed", "原完成声音、测量或来源映射不同")
	}
	var sha string
	var size int64
	if e = tx.QueryRow(ctx, `SELECT sha256,size FROM assets WHERE id=$1 AND project_id=$2 AND workspace_id=$3 FOR SHARE`, plan.AssetID, project, p.WorkspaceID).Scan(&sha, &size); e != nil {
		return out, e
	}
	if sha != plan.SHA256 || size != plan.Bytes {
		return out, domain.E("interview_audio_changed", "实际完成声音文件已经变化")
	}
	at, e := interviewActionTime(ctx, tx)
	if e != nil {
		return out, e
	}
	out = InterviewAudioReviewReceiptV1{SchemaVersion: 1, Kind: "interview-audio-review-receipt", State: "applied", Scope: plan.Scope, InvocationID: q.InvocationID, OperationID: q.OperationID, Request: &in, CanonicalRequest: c, RequestHash: h, Revision: r.Revision + 1, Code: "interview_audio_reviewed", Message: "已记录原作者对这份完整实际音频与切口的独立核对", RecordedAt: at}
	if _, e = tx.Exec(ctx, `INSERT INTO interview_method_audio_reviews(operation_id,invocation_id,actor_id,audio_operation_id,canonical_request,request_hash,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, q.OperationID, q.InvocationID, p.UserID, q.AudioOperationID, c, h, marshalJSON(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE interview_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, q.InvocationID); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
