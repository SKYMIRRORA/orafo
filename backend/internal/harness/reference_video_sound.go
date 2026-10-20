package harness

import (
	"context"
	"errors"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type ReferenceVideoSoundViewV1 struct {
	Kind            string                             `json:"kind"`
	SchemaVersion   int                                `json:"schemaVersion"`
	AnalysisID      string                             `json:"analysisId"`
	CurrentUseState string                             `json:"currentUseState"`
	Supported       bool                               `json:"supported"`
	Code            string                             `json:"code"`
	Message         string                             `json:"message"`
	SourceRange     *domain.ReferenceVideoSoundRangeV1 `json:"sourceRange"`
	Jobs            []data.ReferenceVideoSoundJobV1    `json:"jobs"`
}

func (s *ReferenceVideoLocal) SoundView(ctx context.Context, p data.Principal, scope Scope, id string) (ReferenceVideoSoundViewV1, error) {
	out := ReferenceVideoSoundViewV1{Kind: "reference-video-sound-view", SchemaVersion: 1, AnalysisID: id, Jobs: []data.ReferenceVideoSoundJobV1{}}
	view, e := s.View(ctx, scope, id)
	if e != nil {
		return out, e
	}
	if view.Result == nil || view.Admission.Request.Boundary != nil {
		return out, referenceVideoError("REFERENCE_VIDEO_NOT_READY", "请选择已完成的原分析")
	}
	out.CurrentUseState = view.CurrentUseState
	rangeValue, e := domain.ReferenceVideoSoundRange(view.Result.Request.Range, view.Result.Facts.OriginPTS, view.Result.Facts.AudioStreams)
	if e != nil {
		var de *domain.Error
		if !errors.As(e, &de) {
			return out, e
		}
		out.Code = de.Code
		out.Message = de.Message
	} else {
		out.Supported = true
		out.SourceRange = &rangeValue
	}
	if view.Result.Facts.AudioStreams == 0 {
		out.Code = "reference_video_no_audio"
		out.Message = "原视频没有音轨，可保存人工声音与节奏观察"
	}
	out.Jobs, e = s.Store.ReferenceVideoSoundJobs(ctx, p, scope.ProjectID, scope.BranchID, id)
	if e != nil {
		return out, e
	}
	return out, s.readAuthority(ctx, scope)
}
func (s *ReferenceVideoLocal) PreviewSound(ctx context.Context, p data.Principal, scope Scope, id string, r domain.ReferenceVideoSoundRequestV1) (domain.ReferenceVideoSoundPlanV1, error) {
	var out domain.ReferenceVideoSoundPlanV1
	if _, e := s.Review(ctx, scope, id); e != nil {
		return out, e
	}
	return s.Store.PreviewReferenceVideoSound(ctx, p, scope.ProjectID, id, r)
}
func (s *ReferenceVideoLocal) ApplySound(ctx context.Context, p data.Principal, scope Scope, id string, v domain.ReferenceVideoSoundSubmitV1) (data.ReferenceVideoSoundReceiptV1, error) {
	var out data.ReferenceVideoSoundReceiptV1
	if _, e := s.Review(ctx, scope, id); e != nil {
		return out, e
	}
	return s.Store.ApplyReferenceVideoSound(ctx, p, scope.ProjectID, id, v)
}
func (s *ReferenceVideoLocal) SoundReceipt(ctx context.Context, p data.Principal, scope Scope, id, command string) (data.ReferenceVideoSoundReceiptV1, error) {
	var out data.ReferenceVideoSoundReceiptV1
	if _, e := s.Review(ctx, scope, id); e != nil {
		return out, e
	}
	return s.Store.ReferenceVideoSoundReceipt(ctx, p, scope.ProjectID, scope.BranchID, id, command)
}
