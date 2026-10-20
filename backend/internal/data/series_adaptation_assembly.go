package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Read-only source resolution under the same Production -> project/member ->
// branch ordering as paid speech and the command bridge. All evidence is loaded
// from the original actions/jobs, never accepted from the preview request.
func ResolveSeriesAssemblySourceTx(ctx context.Context, tx pgx.Tx, p Principal, project string, in domain.SeriesAssemblyRequestV1) (out domain.SeriesAssemblySourceV1, e error) {
	return ResolveSeriesAssemblySourceModeTx(ctx, tx, p, project, in, false)
}

// continuation excludes only this already admitted local generation. The
// original request is retained in the source digest; current full speech,
// variant, actor, installation and selected transcript proofs remain required.
func ResolveSeriesAssemblySourceModeTx(ctx context.Context, tx pgx.Tx, p Principal, project string, in domain.SeriesAssemblyRequestV1, continuation bool) (out domain.SeriesAssemblySourceV1, e error) {
	return ResolveSeriesAssemblySourceUseTx(ctx, tx, p, project, in, continuation, in.OperationID)
}

func ResolveSeriesAssemblySourceUseTx(ctx context.Context, tx pgx.Tx, p Principal, project string, in domain.SeriesAssemblyRequestV1, continuation bool, ownOperation string) (out domain.SeriesAssemblySourceV1, e error) {
	if e = in.Validate(); e != nil {
		return out, e
	}
	if e = lockSeriesStep(ctx, tx, in.InvocationID); e != nil {
		return out, e
	}
	row, e := storyStepProject(ctx, tx, p, project, in.BranchID)
	if e != nil {
		return out, e
	}
	// This value selects the existing complete speech-state guard only. No
	// command is compiled or executed and there is no synthetic speech operation.
	r := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, OperationID: in.OperationID, BranchID: in.BranchID, ExpectedRevision: in.ExpectedRevision, VariantKey: in.VariantKey, ExpectedVariantRevision: in.ExpectedVariantRevision, ExpectedPlanDigest: in.ExpectedPlanDigest, Kind: "speech"}
	if continuation {
		r.OperationID = ownOperation
		if e = tx.QueryRow(ctx, `SELECT revision FROM series_adaptation_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&r.ExpectedRevision); e != nil {
			return out, e
		}
		if r.ExpectedRevision < in.ExpectedRevision {
			return out, seriesStepConflict("原本地任务的父修订回退，不能继续")
		}
	}
	s, e := seriesStepStateModeTx(ctx, tx, p, project, r, continuation)
	if e != nil {
		return out, e
	}
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: domain.Command{ProjectID: project, BranchID: in.BranchID}, project: row}
	docID := domain.SeriesSpeechDocumentIDV1(in.InvocationID, in.VariantKey)
	speechRow, e := x.load("speechDocument", docID, false)
	if e != nil {
		return out, e
	}
	doc, e := decodeSpeech(speechRow)
	if e != nil {
		return out, e
	}
	if domain.ValidateSpeechDocument(doc) != nil || int64(domain.Number(speechRow, "revision")) != in.DocumentRevision || len(doc.Segments) != len(in.Alignments) || len(doc.Segments) != len(s.Draft.TargetText) {
		return out, seriesStepConflict("当前完整声稿、修订或逐句转录选择已变化")
	}
	out = domain.SeriesAssemblySourceV1{SchemaVersion: 1, Scope: s.Plan.Master.Scope, Request: in, MasterDigest: s.Plan.MasterDigest, DocumentID: docID, VariantDurationMS: s.Spec.DurationMS, Parts: []domain.SeriesAssemblyPartV1{}}
	for i, part := range doc.Segments {
		a := in.Alignments[i]
		voice, ok := domain.SpeechVoice(doc, part.VoiceVersionID)
		if !ok || !domain.SpeechSelectionCurrent(part, voice) || a.SegmentID != part.ID || s.Draft.TargetText[i].ID != part.ID || s.Draft.TargetText[i].Text != part.Text {
			return out, seriesStepConflict("每一句必须明确采用与本版当前译稿和声线一致的音频，并选择对应转录")
		}
		var pin, jobSource []byte
		var state string
		e = tx.QueryRow(ctx, `SELECT g.pin,j.source,j.state FROM series_adaptation_generations g JOIN transcription_jobs j ON j.id=g.transcription_job_id JOIN series_adaptation_actions a ON a.invocation_id=g.invocation_id AND a.operation_id=g.operation_id AND a.state='applied' WHERE g.invocation_id=$1 AND g.variant_key=$2 AND g.transcription_job_id=$3 AND g.kind='asr' AND g.state='delivered' AND j.workspace_id=$4 AND j.project_id=$5 AND j.branch_id=$6 AND j.actor_id=$7`, in.InvocationID, in.VariantKey, a.JobID, p.WorkspaceID, project, in.BranchID, p.UserID).Scan(&pin, &jobSource, &state)
		if e != nil {
			return out, e
		}
		var proof domain.SeriesStepPlanV1
		if json.Unmarshal(pin, &proof) != nil || state != "ready" || proof.Request.InvocationID != in.InvocationID || proof.Request.VariantKey != in.VariantKey || proof.Command.CommandID != a.JobID || proof.Scope != s.Plan.Master.Scope {
			return out, seriesStepConflict("原转录不属于本版已完成的实际任务")
		}
		fixed, e := VerifySeriesTranscriptionPlanV1(proof)
		if e != nil || !sameTextRevisionJSON(jobSource, marshalJSON(fixed)) {
			return out, seriesStepConflict("原转录与固定音频范围不一致")
		}
		selection := proof.Request.Speech.Transcribe
		if selection.SegmentID != part.ID || selection.TakeID != part.SelectedTakeID {
			return out, seriesStepConflict("不能将其他句或旧采用的转录用于当前声音")
		}
		candidate, e := x.seriesSpeechCandidate(r, s, selection.OperationID, part.ID, part.SelectedTakeID, selection.CandidateDigest)
		if e != nil {
			return out, e
		}
		transcriptRow, e := x.load("transcript", a.JobID, false)
		if e != nil {
			return out, e
		}
		transcript, source, e := decodeTranscript(transcriptRow)
		if e != nil || source != fixed || int64(domain.Number(transcriptRow, "revision")) != a.TranscriptRevision {
			return out, seriesStepConflict("已选择的原转录修订或来源已经变化")
		}
		out.Parts = append(out.Parts, domain.SeriesAssemblyPartV1{SegmentID: part.ID, ContentRevision: part.ContentRevision, AudioDigest: domain.SpeechSegmentDigest(part, voice), SoundOperationID: selection.OperationID, Candidate: candidate, PauseAfterMS: part.PauseAfterMS, TranscriptID: a.JobID, TranscriptRevision: a.TranscriptRevision, Source: source, Transcript: transcript})
	}
	return out, out.Validate()
}

func (s *Store) PreviewSeriesAssemblySource(ctx context.Context, p Principal, project string, in domain.SeriesAssemblyRequestV1) (domain.SeriesAssemblySourceV1, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return domain.SeriesAssemblySourceV1{}, e
	}
	defer tx.Rollback(ctx)
	return ResolveSeriesAssemblySourceTx(ctx, tx, p, project, in)
}
