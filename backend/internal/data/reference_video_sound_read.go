package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type ReferenceVideoSoundJobV1 struct {
	ID               string                     `json:"id"`
	State            string                     `json:"state"`
	Revision         int64                      `json:"revision"`
	Source           domain.TranscriptSource    `json:"source"`
	ErrorCode        string                     `json:"errorCode"`
	ErrorMessage     string                     `json:"errorMessage"`
	Document         *domain.TranscriptDocument `json:"document"`
	OriginalDocument *domain.TranscriptDocument `json:"originalDocument"`
	DocumentRevision int64                      `json:"documentRevision"`
}

func (s *Store) ReferenceVideoSoundJobs(ctx context.Context, p Principal, project, branch, id string) ([]ReferenceVideoSoundJobV1, error) {
	out := []ReferenceVideoSoundJobV1{}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = ReferenceVideoReviewAuthorityTx(ctx, tx, p, project, branch, id, false); e != nil {
		return out, e
	}
	rs, e := tx.Query(ctx, `SELECT j.id::text,j.state,j.revision,j.source,j.error_code,j.error_message FROM transcription_jobs j JOIN reference_video_sounds c ON c.command_id=j.id WHERE c.plan_id=$1 AND c.workspace_id=$2 AND c.project_id=$3 AND c.branch_id=$4 AND c.actor_id=$5 AND c.state='accepted' ORDER BY j.created_at,j.id`, id, p.WorkspaceID, project, branch, p.UserID)
	if e != nil {
		return out, e
	}
	for rs.Next() {
		var v ReferenceVideoSoundJobV1
		var src []byte
		if e = rs.Scan(&v.ID, &v.State, &v.Revision, &src, &v.ErrorCode, &v.ErrorMessage); e != nil {
			rs.Close()
			return out, e
		}
		if json.Unmarshal(src, &v.Source) != nil {
			rs.Close()
			return out, referenceReviewCorrupt()
		}
		out = append(out, v)
	}
	e = rs.Err()
	rs.Close()
	if e != nil {
		return out, e
	}
	for i := range out {
		rec, e := readReferenceSoundReceipt(ctx, tx, referenceReviewScope(p, project, branch), id, out[i].ID)
		if e != nil {
			return out, e
		}
		if rec.State != "accepted" || rec.Request.Request.Kind != "start" {
			return out, referenceReviewCorrupt()
		}
		var raw, original []byte
		e = tx.QueryRow(ctx, `SELECT document,original_document,revision FROM transcripts WHERE id=$1 AND project_id=$2 AND branch_id=$3`, out[i].ID, project, branch).Scan(&raw, &original, &out[i].DocumentRevision)
		if errors.Is(e, pgx.ErrNoRows) {
			if out[i].State == "ready" {
				return out, referenceReviewCorrupt()
			}
			continue
		}
		if e != nil {
			return out, e
		}
		var d domain.TranscriptDocument
		if json.Unmarshal(raw, &d) != nil || validateTranscript(d, out[i].Source) != nil {
			return out, referenceReviewCorrupt()
		}
		out[i].Document = &d
		var first domain.TranscriptDocument
		if json.Unmarshal(original, &first) != nil || validateTranscript(first, out[i].Source) != nil {
			return out, referenceReviewCorrupt()
		}
		out[i].OriginalDocument = &first
	}
	return out, s.CheckProject(ctx, p, project)
}
