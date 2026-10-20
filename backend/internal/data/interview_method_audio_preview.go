package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"math/big"
	"orafo/internal/domain"
	"reflect"
)

type InterviewMethodSequenceV1 struct {
	SchemaVersion              int                            `json:"schemaVersion"`
	Kind                       string                         `json:"kind"`
	Scope                      InterviewMethodScopeV1         `json:"scope"`
	InvocationID               string                         `json:"invocationId"`
	MethodRevision             int64                          `json:"methodRevision"`
	Key                        string                         `json:"key"`
	BranchID                   string                         `json:"branchId"`
	TimelineID                 string                         `json:"timelineId"`
	SourceDigest               string                         `json:"sourceDigest"`
	DraftDigest                string                         `json:"draftDigest"`
	OriginalCommandID          string                         `json:"originalCommandId"`
	OriginalAdoptionMessageID  string                         `json:"originalAdoptionMessageId"`
	OriginalAdoptionDigest     string                         `json:"originalAdoptionDigest"`
	OriginalCommandRequestHash string                         `json:"originalCommandRequestHash"`
	Paper                      domain.PaperEditPlan           `json:"paper"`
	Source                     domain.InterviewMethodSourceV1 `json:"source"`
	Digest                     string                         `json:"digest"`
}

type InterviewMethodAudioPreviewRequestV1 struct {
	SchemaVersion int                  `json:"schemaVersion"`
	InvocationID  string               `json:"invocationId"`
	BranchID      string               `json:"branchId"`
	OperationID   string               `json:"operationId"`
	SequenceKey   string               `json:"sequenceKey"`
	Targets       AudioDeliveryTargets `json:"targets"`
}

func (v *InterviewMethodAudioPreviewRequestV1) UnmarshalJSON(b []byte) error {
	type p InterviewMethodAudioPreviewRequestV1
	return domain.StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "invocationId", "branchId", "operationId", "sequenceKey", "targets"})
}
func (v InterviewMethodAudioPreviewRequestV1) validate() error {
	if v.SchemaVersion != 1 || !domain.ValidProjectRecipeID(v.InvocationID) || !domain.ValidProjectRecipeID(v.BranchID) || !domain.ValidProjectRecipeID(v.OperationID) || (v.SequenceKey != "program" && v.SequenceKey != "e1" && v.SequenceKey != "e2" && v.SequenceKey != "e3") {
		return domain.E("interview_audio_invalid", "声音步骤需要固定原节目、片段和动作身份")
	}
	return ValidateAudioDeliveryTargets(v.Targets)
}

type InterviewMethodAudioPlanV1 struct {
	SchemaVersion   int                                  `json:"schemaVersion"`
	Kind            string                               `json:"kind"`
	Request         InterviewMethodAudioPreviewRequestV1 `json:"request"`
	Sequence        InterviewMethodSequenceV1            `json:"sequence"`
	Render          domain.AudioRenderPlanV1             `json:"render"`
	OriginalRequest AudioDeliveryRequest                 `json:"originalRequest"`
	Digest          string                               `json:"digest"`
}

func (v *InterviewMethodAudioPlanV1) UnmarshalJSON(b []byte) error {
	type p InterviewMethodAudioPlanV1
	return domain.StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "kind", "request", "sequence", "render", "originalRequest", "digest"})
}

type InterviewMethodAudioCompiler func(context.Context, Principal, string, string) (domain.Snapshot, domain.AudioRenderPlanV1, error)

// No caller-supplied branch becomes sequence authority. Every destination is
// selected from the verified original author adoption and current parent scope.
func (s *Store) InterviewMethodSequence(ctx context.Context, p Principal, project, branch, inv, key string, newWork bool) (InterviewMethodSequenceV1, error) {
	var out InterviewMethodSequenceV1
	if key != "program" && key != "e1" && key != "e2" && key != "e3" {
		return out, domain.E("interview_audio_invalid", "原节目片段身份无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out, e = InterviewMethodSequenceTx(ctx, tx, p, project, branch, inv, key, newWork)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

// The dedicated local cover/package workers use the same complete original
// adoption proof while already holding their transaction locks.
func InterviewMethodSequenceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, inv, key string, newWork bool) (InterviewMethodSequenceV1, error) {
	var out InterviewMethodSequenceV1
	if key != "program" && key != "e1" && key != "e2" && key != "e3" {
		return out, domain.E("interview_audio_invalid", "原节目片段身份无效")
	}
	record, frozen, e := interviewRecordTx(ctx, tx, p, project, branch, inv, newWork)
	if e != nil {
		return out, e
	}
	if record.AdoptedResult == nil || record.ProgramBranchID == "" || record.CommandID == "" {
		return out, domain.E("interview_review_required", "需要原作者稿已完整采用到独立节目")
	}
	if newWork {
		var complete bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM interview_method_packages WHERE invocation_id=$1)`, inv).Scan(&complete); e != nil {
			return out, e
		}
		if complete {
			return out, domain.E("interview_method_completed", "原制作已保存完整交付包；历史结果可继续读取")
		}
		if record.DeadlineReached || record.Control != "" {
			return out, domain.E("interview_method_stopped", "原制作已暂停、取消或到期，结果与回执保留")
		}
		if e = interviewLiveMethodTx(ctx, tx, frozen); e != nil {
			return out, e
		}
	}
	adopted, e := scanInterviewAction(tx.QueryRow(ctx, `SELECT `+interviewActionColumns+` FROM interview_method_actions WHERE invocation_id=$1 AND kind='adopt' AND state='applied'`, inv))
	if e != nil {
		return out, e
	}
	if adopted.Plan == nil || adopted.Result == nil || adopted.Command == nil || adopted.Scope != record.Scope || adopted.Command.CommandID != record.CommandID || adopted.Plan.Interview.ProgramBranchID != record.ProgramBranchID || !sameTextRevisionJSON(marshalJSON(adopted.Result), marshalJSON(record.AdoptedResult)) {
		return out, domain.E("interview_record_unverifiable", "原节目采用来源不同")
	}
	selection := domain.InterviewSequencePlanV1{Key: "program", BranchID: adopted.Plan.Interview.ProgramBranchID, TimelineID: adopted.Plan.Interview.ProgramTimelineID, Paper: adopted.Plan.Interview.Paper, CheckLinks: adopted.Plan.Interview.CheckLinks}
	if key != "program" {
		found := false
		for _, v := range adopted.Plan.Interview.Excerpts {
			if v.Key == key {
				selection = v
				found = true
			}
		}
		if !found {
			return out, domain.E("interview_audio_invalid", "作者没有选择这个节目片段")
		}
	}
	var canonical, hash string
	var result, changes []byte
	var undone *string
	if e = tx.QueryRow(ctx, `SELECT command_request_json,request_hash,result,changes,undone_by::text FROM commands WHERE id=$1 AND actor_id=$2 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5 AND type=$6 FOR SHARE`, record.CommandID, p.UserID, p.WorkspaceID, project, branch, domain.InterviewProgramCommandV1).Scan(&canonical, &hash, &result, &changes, &undone); e != nil {
		return out, e
	}
	if Hash(canonical) != hash || undone != nil || !sameTextRevisionJSON([]byte(canonical), marshalJSON(adopted.Command)) || !sameTextRevisionJSON(result, marshalJSON(adopted.Result)) || !sameTextRevisionJSON(changes, marshalJSON(adopted.Result.Changes)) {
		return out, domain.E("interview_record_unverifiable", "原采用命令完整来源无法核验")
	}
	out = InterviewMethodSequenceV1{SchemaVersion: 1, Kind: "interview-original-sequence", Scope: record.Scope, InvocationID: inv, MethodRevision: record.Revision, Key: key, BranchID: selection.BranchID, TimelineID: selection.TimelineID, SourceDigest: frozen.Source.Digest, DraftDigest: record.DraftDigest, OriginalCommandID: record.CommandID, OriginalAdoptionMessageID: adopted.MessageID, OriginalAdoptionDigest: adopted.Plan.Digest, OriginalCommandRequestHash: hash, Paper: selection.Paper, Source: frozen.Source}
	out.Digest = domain.InterviewMethodHash(out)
	return out, nil
}

func validateInterviewAudioCut(sequence InterviewMethodSequenceV1, plan domain.AudioRenderPlanV1) error {
	if domain.ValidateAudioRenderPlanV1(plan) != nil || plan.Scope.WorkspaceID != sequence.Scope.WorkspaceID || plan.Scope.ProjectID != sequence.Scope.ProjectID || plan.Scope.BranchID != sequence.BranchID || plan.Scope.TimelineID != sequence.TimelineID || plan.Output.ProgramDurationTick != sequence.Paper.EndTick || len(plan.Usages) != len(sequence.Paper.Clips) || len(plan.Exclusions) != 0 || len(plan.Sources) != 1 || plan.Sources[0].AssetID != sequence.Source.Media.AssetID || plan.Sources[0].SHA256 != sequence.Source.Media.SHA256 {
		return domain.E("interview_audio_changed", "实际声音计划与原审核剪辑区间不同，请回到原节目改稿步骤")
	}
	usages := map[string]domain.RenderUsage{}
	for _, v := range plan.Usages {
		usages[v.UsageID] = v
	}
	for _, clip := range sequence.Paper.Clips {
		usage, ok := usages[paperID(sequence.OriginalCommandID, "clip", clip.EntryID)]
		sameRange := func(v domain.RenderRational, tick int64) bool {
			return v.Denominator > 0 && big.NewRat(v.Numerator, v.Denominator).Cmp(big.NewRat(tick, 1)) == 0
		}
		prefix := ""
		if sequence.Key != "program" {
			prefix = "excerpt:" + sequence.Key + ":"
		}
		if !ok || usage.EntityID != domain.InterviewMethodID(sequence.InvocationID, prefix+"source-entity") || usage.TakeID != domain.InterviewMethodID(sequence.InvocationID, prefix+"source-take") || usage.AssetID != sequence.Source.Media.AssetID || usage.Program.Timebase != 1000 || usage.Program.StartTick != clip.StartTick || usage.Program.EndTick != clip.EndTick || usage.Source.Timebase != 1000 || !sameRange(usage.Source.Start, clip.SourceStartTick) || !sameRange(usage.Source.End, clip.SourceEndTick) || usage.PlaybackRate.Numerator != usage.PlaybackRate.Denominator || usage.GainLinear <= 0 {
			return domain.E("interview_audio_changed", "原声音句段被删改、替换、变速或完全静音，需重新核对章节与语境")
		}
	}
	if len(plan.Audio.Contributors) != len(sequence.Paper.Clips) {
		return domain.E("interview_audio_changed", "原保留句段的完整声音贡献缺失")
	}
	for _, contributor := range plan.Audio.Contributors {
		if contributor.Muted || contributor.GainLinear <= 0 {
			return domain.E("interview_audio_changed", "原保留句段不能被完全静音代替")
		}
	}
	return nil
}

func (s *Store) PreviewInterviewMethodAudio(ctx context.Context, p Principal, project string, in InterviewMethodAudioPreviewRequestV1, compiler InterviewMethodAudioCompiler) (InterviewMethodAudioPlanV1, error) {
	var out InterviewMethodAudioPlanV1
	if e := in.validate(); e != nil {
		return out, e
	}
	if compiler == nil {
		return out, domain.E("interview_audio_unavailable", "原声音编译器未配置")
	}
	sequence, e := s.InterviewMethodSequence(ctx, p, project, in.BranchID, in.InvocationID, in.SequenceKey, true)
	if e != nil {
		return out, e
	}
	_, render, e := compiler(ctx, p, project, sequence.BranchID)
	if e != nil {
		return out, e
	}
	if e = validateInterviewAudioCut(sequence, render); e != nil {
		return out, e
	}
	original := AudioDeliveryRequest{ID: domain.InterviewMethodID(in.InvocationID, "audio:"+in.OperationID), ActorID: p.UserID, WorkspaceID: p.WorkspaceID, BranchID: sequence.BranchID, ExpectedPlanDigest: render.PlanDigest, ExpectedProfileDigest: render.ExecutionProfile.Digest, ProjectRevision: render.Scope.ProjectRevision, BranchHeadRevision: render.Scope.BranchHeadRevision, TimelineRevision: render.Scope.TimelineRevision, Targets: in.Targets}
	if e = ValidateAudioDeliveryRequest(p, original); e != nil {
		return out, e
	}
	out = InterviewMethodAudioPlanV1{SchemaVersion: 1, Kind: "interview-original-audio-plan", Request: in, Sequence: sequence, Render: render, OriginalRequest: original}
	out.Digest = domain.InterviewMethodHash(out)
	return out, nil
}

// Atomically accepted bindings will compare this full value and separately
// verify the original complete command. A JSONB key order is never authority.
func sameInterviewAudioPlan(a, b InterviewMethodAudioPlanV1) bool { return reflect.DeepEqual(a, b) }
