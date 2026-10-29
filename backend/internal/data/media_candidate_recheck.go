package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
)

type MediaCandidateRecheckSource struct {
	Original           domain.MediaCandidateReviewUsePin  `json:"original"`
	OriginalReviewerID string                             `json:"originalReviewerId"`
	OriginalSnapshot   domain.MediaReviewOriginalSnapshot `json:"originalSnapshot"`
	CandidatePin       domain.MediaCandidateSourcePin     `json:"candidatePin"`
	CandidateDigest    string                             `json:"candidateDigest"`
	Independent        bool                               `json:"independent"`
}

func mediaCandidateRecheckRowTx(ctx context.Context, q PropOriginQuerier, p Principal, project, branch string, pin domain.MediaCandidateReviewUsePin, lock bool) (MediaCandidateReviewView, error) {
	if !domain.ValidProjectRecipeID(pin.ID) || pin.Revision < 1 || !domain.ValidSHA256(pin.Digest) {
		return MediaCandidateReviewView{}, domain.E("media_review_invalid", "原问题须固定人审ID、版本和摘要")
	}
	suffix := ""
	if lock {
		suffix = " FOR SHARE NOWAIT"
	}
	var raw []byte
	e := q.QueryRow(ctx, `SELECT to_jsonb(r) FROM media_candidate_reviews r WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`+suffix, pin.ID, p.WorkspaceID, project, branch).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return MediaCandidateReviewView{}, domain.E("media_review_source_changed", "固定原问题记录不存在或不属于本分支")
	}
	if e != nil {
		var pe *pgconn.PgError
		if errors.As(e, &pe) && pe.Code == "55P03" {
			return MediaCandidateReviewView{}, domain.E("media_review_source_busy", "原问题正在修订，本次复验没有沿旧版继续")
		}
		return MediaCandidateReviewView{}, e
	}
	var row domain.Row
	if e = json.Unmarshal(raw, &row); e != nil {
		return MediaCandidateReviewView{}, e
	}
	v, e := mediaReviewView(row)
	if e != nil {
		return v, e
	}
	if v.Revision != pin.Revision || v.Digest != pin.Digest {
		return v, domain.E("media_review_source_changed", "原问题人审已换版，请保留原复验稿并重新核对")
	}
	if v.Document.Recheck != nil || v.Document.Decision != "needs_changes" || len(v.Document.Issues) == 0 {
		return v, domain.E("media_review_invalid", "本批复验只引用原始人审的明确待改问题，不嵌套复验链")
	}
	return v, nil
}
func mediaCandidateRecheckSnapshot(v MediaCandidateReviewView) domain.MediaReviewOriginalSnapshot {
	return domain.MediaReviewOriginalSnapshot{Source: v.Document.Source, Window: v.Document.Window, Issues: domain.MediaReviewIssues(domain.MediaCandidateReviewUsePin{ID: v.ID, Revision: v.Revision, Digest: v.Digest}, v.Document.Issues)}
}

func (s *Store) MediaCandidateRecheckSource(ctx context.Context, p Principal, project, branch string, original domain.MediaCandidateReviewUsePin, takeID string) (MediaCandidateRecheckSource, error) {
	out := MediaCandidateRecheckSource{}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	v, e := mediaCandidateRecheckRowTx(ctx, tx, p, project, branch, original, false)
	if e != nil {
		return out, e
	}
	if takeID == v.Document.Source.TakeID {
		return out, domain.E("media_review_invalid", "请明确选择另一份修复候选，不能把原问题媒体当修复成果")
	}
	old, e := mediaCandidateSourceTx(ctx, tx, p, project, branch, v.Document.Source.UsageID, v.Document.Source.TakeID, s.MediaCandidateVerifier, false)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(old, v.Document.Source) {
		return out, domain.E("media_review_source_changed", "原问题媒体或使用位置已变化，历史问题保留但当前复验未放行")
	}
	candidate, e := mediaCandidateSourceTx(ctx, tx, p, project, branch, old.UsageID, takeID, s.MediaCandidateVerifier, false)
	if e != nil {
		return out, e
	}
	if !domain.MediaReviewSameUsage(old, candidate) || strings.SplitN(old.MimeType, "/", 2)[0] != strings.SplitN(candidate.MimeType, "/", 2)[0] {
		return out, domain.E("media_review_source_changed", "修复候选须属于同一固定实体、使用位置及媒体主类")
	}
	out = MediaCandidateRecheckSource{Original: original, OriginalReviewerID: v.ReviewerID, OriginalSnapshot: mediaCandidateRecheckSnapshot(v), CandidatePin: candidate, CandidateDigest: domain.MediaCandidateReviewDigest(candidate), Independent: v.ReviewerID != p.UserID}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return MediaCandidateRecheckSource{}, e
	}
	return out, nil
}

// Called inside the original save transaction after its current candidate byte
// gate. No new record type, command journal, approval or adoption is created.
func (x *commandTx) validateMediaCandidateRecheckSave(id string, d domain.MediaCandidateReview) error {
	var existing []byte
	e := x.tx.QueryRow(x.ctx, `SELECT document->'recheck' FROM media_candidate_reviews WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, id, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID).Scan(&existing)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if len(existing) > 0 && string(existing) != "null" {
		var old domain.MediaCandidateRecheck
		if json.Unmarshal(existing, &old) != nil || d.Recheck == nil || !reflect.DeepEqual(old.OriginalReview, d.Recheck.OriginalReview) || !reflect.DeepEqual(old.OriginalSnapshot, d.Recheck.OriginalSnapshot) {
			return domain.E("media_review_source_changed", "同一复验记录不得删除或更换其原问题来源，请另建明确复验")
		}
	} else if e == nil && d.Recheck != nil {
		return domain.E("media_review_invalid", "复验须新建记录，不能将旧普通人审改绑到另一组问题")
	}
	if d.Recheck == nil {
		return nil
	}
	if id == d.Recheck.OriginalReview.ID {
		return domain.E("media_review_invalid", "复验须新建记录，原问题人审不得被覆盖")
	}
	if e = domain.ValidateMediaCandidateRecheck(d, d.Recheck); e != nil {
		return e
	}
	v, e := mediaCandidateRecheckRowTx(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, d.Recheck.OriginalReview, true)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(mediaCandidateRecheckSnapshot(v), d.Recheck.OriginalSnapshot) {
		return domain.E("media_review_source_changed", "复验的原问题、范围或媒体快照与原固定人审不同")
	}
	pin, e := mediaCandidateSourceTx(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, v.Document.Source.UsageID, v.Document.Source.TakeID, x.mediaCandidateVerifier, true)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(pin, v.Document.Source) {
		return domain.E("media_review_source_changed", "原问题媒体、设计或使用位置已变化，未将历史结论当当前证据")
	}
	return nil
}

func mediaCandidateRecheckKnownSourceError(e error) bool {
	var de *domain.Error
	if errors.As(e, &de) {
		switch de.Code {
		case "media_review_source_changed", "media_review_source_unavailable", "media_review_source_too_large", "media_review_source_busy", "media_review_invalid", "not_found", "track_locked", "track_media_mismatch":
			return true
		}
	}
	return false
}
func mediaCandidateRecheckAssessmentTx(ctx context.Context, q PropOriginQuerier, p Principal, v MediaCandidateReviewView, verify func(context.Context, domain.Row) error, lock bool) (*domain.MediaCandidateRecheckAssessment, error) {
	d := v.Document
	if d.Recheck == nil {
		return nil, nil
	}
	out := &domain.MediaCandidateRecheckAssessment{Status: "unverified", CandidateCurrent: v.Current, BlockingCodes: []string{}}
	r := d.Recheck
	original, e := mediaCandidateRecheckRowTx(ctx, q, p, d.Source.ProjectID, d.Source.BranchID, r.OriginalReview, lock)
	if e != nil {
		if !mediaCandidateRecheckKnownSourceError(e) {
			return nil, e
		}
		out.Status = "source_changed"
		out.BlockingCodes = append(out.BlockingCodes, "ORIGINAL_REVIEW_CHANGED")
		return out, nil
	}
	out.Independent = original.ReviewerID != v.ReviewerID
	if !reflect.DeepEqual(mediaCandidateRecheckSnapshot(original), r.OriginalSnapshot) {
		out.Status = "source_changed"
		out.BlockingCodes = append(out.BlockingCodes, "ORIGINAL_SNAPSHOT_CHANGED")
		return out, nil
	}
	current, e := mediaCandidateSourceTx(ctx, q, p, d.Source.ProjectID, d.Source.BranchID, r.OriginalSnapshot.Source.UsageID, r.OriginalSnapshot.Source.TakeID, verify, lock)
	if e != nil && !mediaCandidateRecheckKnownSourceError(e) {
		return nil, e
	}
	out.OriginalCurrent = e == nil && reflect.DeepEqual(current, r.OriginalSnapshot.Source)
	if !out.OriginalCurrent || !out.CandidateCurrent {
		out.Status = "source_changed"
		out.BlockingCodes = append(out.BlockingCodes, "ORIGINAL_OR_CANDIDATE_SOURCE_CHANGED")
		return out, nil
	}
	unverified, needs := false, false
	for _, resolution := range r.Resolutions {
		unverified = unverified || resolution.State == "unverified"
		needs = needs || resolution.State == "needs_revision"
	}
	if needs || len(d.Issues) > 0 || d.Decision != "usable" {
		out.Status = "needs_revision"
		out.BlockingCodes = append(out.BlockingCodes, "ISSUES_REMAIN_OPEN")
		return out, nil
	}
	if unverified || !domain.MediaReviewFullyObserved(r.OriginalSnapshot.Source, r.OriginalSnapshot.Window, r.OriginalObservation) || !domain.MediaReviewFullyObserved(d.Source, d.Window, domain.MediaReviewObservationEvidence{Playback: d.Playback, Picture: d.Picture, Sound: d.Sound}) {
		out.Status = "unverified"
		out.BlockingCodes = append(out.BlockingCodes, "CURRENT_RECHECK_NOT_FULLY_OBSERVED")
		return out, nil
	}
	if !out.Independent {
		out.Status = "self_checked"
		out.BlockingCodes = append(out.BlockingCodes, "SELF_CHECK_IS_NOT_INDEPENDENT")
		return out, nil
	}
	out.Status = "independently_supported"
	return out, nil
}
func (x *commandTx) guardMediaCandidateRecheckUse(v MediaCandidateReviewView) error {
	if v.Document.Recheck == nil {
		return nil
	}
	v.Current = true // The caller has just matched this complete candidate pin.
	assessment, e := mediaCandidateRecheckAssessmentTx(x.ctx, x.tx, x.p, v, x.mediaCandidateVerifier, true)
	if e != nil {
		return e
	}
	if assessment == nil || assessment.Status != "independently_supported" {
		return domain.E("media_review_conflict", "原问题尚无完整当前独立复验；自检、未核对和新问题不能当作独立闭合采用")
	}
	return nil
}
