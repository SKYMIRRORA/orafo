package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

func (s *ReferenceVideoLocal) currentReferenceSource(ctx context.Context, scope Scope, b referenceVideoBinding) (string, error) {
	if e := s.readAuthority(ctx, scope); e != nil {
		return "", e
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return "", e
	}
	defer tx.Rollback(ctx)
	actual, e := data.ReferenceVideoSourceTx(ctx, tx, p, scope.ProjectID, scope.BranchID, b.Admission.Request.Source.EntityID, b.Admission.Request.Source.TakeID, false)
	if e != nil {
		return "", e
	}
	pin := b.Admission.Request.Source
	// Revision changes invalidate new use, but never rewrite the original result.
	// A removed/rebound asset is not permission to disclose historical frame bytes.
	if actual.AssetID != pin.AssetID || actual.SHA256 != pin.SHA256 || actual.Size != pin.Size || actual.MIMEType != pin.MIMEType {
		return "", referenceVideoError("REFERENCE_VIDEO_SOURCE_CHANGED", "原视频素材已不可核对")
	}
	if _, e = s.Assets.Resolve(ctx, p, pin.AssetID); e != nil {
		return "", e
	}
	state := "current"
	if actual.EntityRevision != pin.EntityRevision || actual.TakeRevision != pin.TakeRevision {
		state = "source_changed"
	}
	return state, nil
}
func readReferenceVideoResult(ctx context.Context, q branchQuery, id, run string, withBytes bool) (*media.ReferenceVideoAnalysisV1, string, error) {
	var canonical, hash, storedRun string
	var total int64
	e := q.QueryRow(ctx, `SELECT canonical_result,result_hash,run_id,total_bytes FROM reference_video_results WHERE plan_id=$1`, id).Scan(&canonical, &hash, &storedRun, &total)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, "", nil
	}
	if e != nil {
		return nil, "", e
	}
	var out media.ReferenceVideoAnalysisV1
	if storedRun != run || imageHash([]byte(canonical)) != hash || json.Unmarshal([]byte(canonical), &out) != nil || len(out.Segments) < 1 {
		return nil, "", referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原分析结果不可核验")
	}
	// Always verify all stored PNGs and total before exposing a result manifest.
	bytesTotal := int64(len(canonical))
	for i := range out.Segments {
		var png []byte
		var sha string
		var size int64
		if e = q.QueryRow(ctx, `SELECT sha256,size,png FROM reference_video_frames WHERE plan_id=$1 AND frame_index=$2`, id, i).Scan(&sha, &size, &png); e != nil {
			return nil, "", e
		}
		ev := &out.Segments[i].Evidence
		if size != ev.PNGBytes || sha != ev.PNGSHA256 || int64(len(png)) != size || imageHash(png) != sha {
			return nil, "", referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原关键帧字节不可核验")
		}
		ev.PNG = png
		bytesTotal += size
	}
	if bytesTotal != total {
		return nil, "", referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原分析总字节数不一致")
	}
	if e = media.ValidateReferenceVideoEvidence(out); e != nil {
		return nil, "", e
	}
	if !withBytes {
		for i := range out.Segments {
			out.Segments[i].Evidence.PNG = nil
		}
	}
	return &out, hash, nil
}
func (s *ReferenceVideoLocal) View(ctx context.Context, scope Scope, id string) (ReferenceVideoViewV1, error) {
	var out ReferenceVideoViewV1
	ad, e := s.Admission(ctx, scope, id)
	if e != nil {
		return out, e
	}
	if ad.State != "accepted" {
		return out, pgx.ErrNoRows
	}
	b, e := readReferenceVideoBinding(ctx, s.Repo.Pool, scope, id)
	if e != nil {
		return out, e
	}
	state, e := s.currentReferenceSource(ctx, scope, b)
	if e != nil {
		return out, e
	}
	p, e := s.Repo.Production(ctx, id)
	if e != nil {
		return out, e
	}
	run, e := s.Repo.Get(ctx, b.RunID)
	if e != nil {
		return out, e
	}
	result, hash, e := readReferenceVideoResult(ctx, s.Repo.Pool, id, b.RunID, false)
	if e != nil {
		return out, e
	}
	if result != nil && (string(marshal(result.Request)) != string(marshal(b.Admission.Request)) || result.Profile.Digest != b.Admission.ExpectedProfileDigest) {
		return out, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原结果和固定绑定不一致")
	}
	out = ReferenceVideoViewV1{Kind: "reference-video-analysis-view", SchemaVersion: 1, Admission: ad, Production: p, Run: run, Result: result, ResultHash: hash, CurrentUseState: state}
	if b.Admission.Boundary != nil {
		out.Selection, out.AppliedReview, e = readReferenceVideoBoundaryResult(ctx, s.Repo.Pool, b, false)
		if e != nil {
			return out, e
		}
	}
	_, e = s.currentReferenceSource(ctx, scope, b)
	return out, e
}
func (s *ReferenceVideoLocal) Frame(ctx context.Context, scope Scope, id string, index int) ([]byte, string, error) {
	if index < 0 || index >= 32 {
		return nil, "", domain.E("invalid_argument", "关键帧索引无效")
	}
	ad, e := s.Admission(ctx, scope, id)
	if e != nil {
		return nil, "", e
	}
	if ad.State != "accepted" {
		return nil, "", pgx.ErrNoRows
	}
	b, e := readReferenceVideoBinding(ctx, s.Repo.Pool, scope, id)
	if e != nil {
		return nil, "", e
	}
	if _, e = s.currentReferenceSource(ctx, scope, b); e != nil {
		return nil, "", e
	}
	if b.Admission.Boundary != nil {
		selection, _, e := readReferenceVideoBoundaryResult(ctx, s.Repo.Pool, b, true)
		if e != nil {
			return nil, "", e
		}
		if selection == nil || index >= len(selection.Segments) {
			return nil, "", pgx.ErrNoRows
		}
		if _, e = s.currentReferenceSource(ctx, scope, b); e != nil {
			return nil, "", e
		}
		return selection.Segments[index].Evidence.PNG, selection.Segments[index].Evidence.PNGSHA256, nil
	}
	out, _, e := readReferenceVideoResult(ctx, s.Repo.Pool, id, b.RunID, true)
	if e != nil {
		return nil, "", e
	}
	if out == nil || index >= len(out.Segments) {
		return nil, "", pgx.ErrNoRows
	}
	if e = referenceVideoOutput(*out, b); e != nil {
		return nil, "", e
	}
	if _, e = s.currentReferenceSource(ctx, scope, b); e != nil {
		return nil, "", e
	}
	return out.Segments[index].Evidence.PNG, out.Segments[index].Evidence.PNGSHA256, nil
}
func ReferenceVideoPublic(v any) any { return publicRuntimeValue(v) }
