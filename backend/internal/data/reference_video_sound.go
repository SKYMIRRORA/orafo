package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func referenceSoundPlanHash(v domain.ReferenceVideoSoundPlanV1) string {
	v.Digest = ""
	return referenceAdoptionHash(v)
}
func referenceSoundCommand(p Principal, project string, r domain.ReferenceVideoSoundRequestV1) domain.Command {
	return domain.Command{SchemaVersion: 1, CommandID: r.CommandID, Type: domain.ReferenceVideoSoundCommand, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, CorrelationID: r.CommandID, Payload: marshalJSON(r)}
}
func referenceSoundRangeTx(ctx context.Context, tx pgx.Tx, doc domain.ReferenceVideoReviewDocumentV1) (domain.ReferenceVideoSoundRangeV1, error) {
	var raw, hash string
	if e := tx.QueryRow(ctx, `SELECT canonical_result,result_hash FROM reference_video_results WHERE plan_id=$1`, doc.AnalysisID).Scan(&raw, &hash); e != nil {
		return domain.ReferenceVideoSoundRangeV1{}, e
	}
	var proof struct {
		Request domain.ReferenceVideoAnalysisRequestV1 `json:"request"`
		Facts   struct {
			OriginPTS    int64 `json:"originPTS"`
			AudioStreams int   `json:"audioStreams"`
		} `json:"facts"`
		Digest string `json:"digest"`
	}
	if Hash(raw) != hash || hash != doc.ResultHash || json.Unmarshal([]byte(raw), &proof) != nil || proof.Request.Source != doc.Source || proof.Request.Range != doc.Range || proof.Digest != doc.AnalysisDigest {
		return domain.ReferenceVideoSoundRangeV1{}, referenceReviewCorrupt()
	}
	return domain.ReferenceVideoSoundRange(doc.Range, proof.Facts.OriginPTS, proof.Facts.AudioStreams)
}
func compileReferenceSound(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, id string, r domain.ReferenceVideoSoundRequestV1) (out domain.ReferenceVideoSoundPlanV1, returned error) {
	if e := r.Validate(); e != nil {
		return out, e
	}
	if e := ReferenceVideoReviewAuthorityTx(ctx, tx, p, domain.String(project, "id"), r.BranchID, id, true); e != nil {
		return out, e
	}
	doc, e := ReferenceVideoReviewTx(ctx, tx, id)
	if e != nil {
		return out, e
	}
	if doc.Revision != r.ExpectedReviewRevision || doc.Digest != r.ExpectedReviewDigest {
		return out, domain.ReferenceVideoConflict("原分析版本已变化，声音预览已失效")
	}
	if e = ValidateReferenceVideoSourceTx(ctx, tx, p, doc.Source, true); e != nil {
		return out, e
	}
	sourceRange, e := referenceSoundRangeTx(ctx, tx, doc)
	if e != nil {
		return out, e
	}
	out = domain.ReferenceVideoSoundPlanV1{SchemaVersion: 1, Kind: "reference-video-sound-plan", AnalysisID: id, Request: r, Source: doc.Source, SourceRange: sourceRange, Changes: []domain.Change{}, VolatileFields: []string{"created_at", "updated_at"}}
	if r.Kind == "start" {
		out.ProviderRequests = 1
	}
	if _, e = tx.Exec(ctx, "SAVEPOINT reference_sound_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT reference_sound_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT reference_sound_preview")
	}()
	b := &referenceVideoSoundBridge{analysis: id, plan: out}
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: referenceSoundCommand(p, domain.String(project, "id"), r), project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution("reference-video-sound"), referenceVideoSound: b}
	if e = x.applyReferenceVideoSound(); e == nil {
		e = x.finishFilmPrimitive()
	}
	if e != nil {
		return out, e
	}
	out.Changes = referenceAdoptionSemantic(x.changes)
	out.CommandScope = normalizedFilmScope(x.c.Scope)
	out.ExpectedRevisions = x.c.ExpectedRevisions
	if out.RequiredEditLeases, e = x.requiredEditLeases(); e != nil {
		return out, e
	}
	out.Digest = referenceSoundPlanHash(out)
	return out, nil
}
func (x *commandTx) applyReferenceVideoSound() error {
	b := x.referenceVideoSound
	r := b.plan.Request
	s := b.plan.Source
	outer := x.c
	defer func() { outer.Scope = x.c.Scope; outer.ExpectedRevisions = x.c.ExpectedRevisions; x.c = outer }()
	x.c.Scope.EntityIDs = []string{s.EntityID}
	if r.Kind == "start" {
		x.c.Type = "transcript.start"
		x.c.Payload = marshalJSON(domain.Row{"entityId": s.EntityID, "takeId": s.TakeID, "startTick": b.plan.SourceRange.StartTick, "endTick": b.plan.SourceRange.EndTick, "language": r.Start.Language, "granularity": r.Start.Granularity})
		return x.apply()
	}
	row, e := x.load("transcript", r.Correct.TranscriptID, false)
	if e != nil {
		return e
	}
	_, source, e := decodeTranscript(row)
	if e != nil {
		return e
	}
	if int64(domain.Number(row, "revision")) != r.Correct.ExpectedRevision {
		return domain.ReferenceVideoConflict("原转录版本已变化，未覆盖后来校正")
	}
	if source.EntityID != s.EntityID || source.TakeID != s.TakeID || source.AssetID != s.AssetID || source.SHA256 != s.SHA256 || source.Timebase != 1000 || source.StartTick != b.plan.SourceRange.StartTick || source.EndTick != b.plan.SourceRange.EndTick {
		return domain.ReferenceVideoConflict("转录不属于本次固定原视频区间")
	}
	// The original request must have been accepted through this analysis adapter.
	var owns bool
	if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM reference_video_sounds c JOIN transcription_jobs j ON j.id=c.command_id JOIN transcripts t ON t.id=j.id WHERE c.plan_id=$1 AND c.state='accepted' AND t.id=$2)`, b.analysis, r.Correct.TranscriptID).Scan(&owns); e != nil {
		return e
	}
	if !owns {
		return domain.ReferenceVideoConflict("请选择本次分析明确创建的原转录")
	}
	x.c.Type = "transcript.correct"
	body := domain.Row{"id": r.Correct.TranscriptID, "reason": r.Reason}
	if r.Correct.Resegment != nil {
		body["resegment"] = r.Correct.Resegment
	} else {
		body["patches"] = r.Correct.Patches
	}
	x.c.Payload = marshalJSON(body)
	return x.apply()
}
func (s *Store) PreviewReferenceVideoSound(ctx context.Context, p Principal, project, id string, r domain.ReferenceVideoSoundRequestV1) (domain.ReferenceVideoSoundPlanV1, error) {
	var out domain.ReferenceVideoSoundPlanV1
	if !CanEdit(p) {
		return out, domain.E("forbidden", "需要编辑权限")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = LockReferenceVideoReviewTx(ctx, tx, id); e != nil {
		return out, e
	}
	row, e := storyStepProject(ctx, tx, p, project, r.BranchID)
	if e != nil {
		return out, e
	}
	return compileReferenceSound(ctx, tx, p, row, id, r)
}
func (s *Store) ApplyReferenceVideoSound(ctx context.Context, p Principal, project, id string, v domain.ReferenceVideoSoundSubmitV1) (ReferenceVideoSoundReceiptV1, error) {
	var out ReferenceVideoSoundReceiptV1
	if e := v.Validate(); e != nil {
		return out, e
	}
	out, e := s.ReferenceVideoSoundReceipt(ctx, p, project, v.Request.BranchID, id, v.Request.CommandID)
	if e != nil {
		return out, e
	}
	canonical := referenceSoundCanonical(referenceReviewScope(p, project, v.Request.BranchID), id, v)
	if out.State != "not_found" {
		if out.CanonicalRequest != canonical {
			return out, domain.E("idempotency_conflict", "同一声音命令不能更换原请求")
		}
		return out, nil
	}
	c := referenceSoundCommand(p, project, v.Request)
	semantic := v
	semantic.EditLeases = nil
	c.Payload = marshalJSON(semantic)
	c.EditLeases = v.EditLeases
	_, e = s.execute(ctx, p, c, &referenceVideoSoundBridge{analysis: id, submit: v})
	if e != nil && !permanentReferenceAdoptionError(e) {
		return out, e
	}
	out, readErr := s.ReferenceVideoSoundReceipt(ctx, p, project, v.Request.BranchID, id, v.Request.CommandID)
	if readErr != nil {
		return out, readErr
	}
	if out.State != "not_found" && out.CanonicalRequest != canonical {
		return out, domain.E("idempotency_conflict", "同一声音命令已有不同完整请求")
	}
	if out.State == "not_found" && e != nil {
		return out, e
	}
	return out, nil
}
