package harness

import (
	"context"
	"encoding/base64"
	"fmt"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"time"
)

type ReferenceVideoHistoryEntryV1 struct {
	Admission          ReferenceVideoAdmissionV1 `json:"admission"`
	CalculationState   string                    `json:"calculationState"`
	CalculationControl string                    `json:"calculationControl"`
	ReviewRevision     int64                     `json:"reviewRevision"`
	SegmentCount       int                       `json:"segmentCount"`
	SavedObservations  int                       `json:"savedObservations"`
	SavedShotDrafts    int                       `json:"savedShotDrafts"`
}
type ReferenceVideoHistoryV1 struct {
	Kind          string                         `json:"kind"`
	SchemaVersion int                            `json:"schemaVersion"`
	Scope         ReferenceVideoScopeV1          `json:"scope"`
	Entries       []ReferenceVideoHistoryEntryV1 `json:"entries"`
	NextCursor    string                         `json:"nextCursor"`
}
type ReferenceVideoOperationEntryV1 struct {
	Kind              string    `json:"kind"`
	ReceiptAnalysisID string    `json:"receiptAnalysisId"`
	OperationID       string    `json:"operationId"`
	State             string    `json:"state"`
	RequestHash       string    `json:"requestHash"`
	RecordedAt        time.Time `json:"recordedAt"`
}
type ReferenceVideoOperationsV1 struct {
	Kind          string                           `json:"kind"`
	SchemaVersion int                              `json:"schemaVersion"`
	Scope         ReferenceVideoScopeV1            `json:"scope"`
	AnalysisID    string                           `json:"analysisId"`
	Entries       []ReferenceVideoOperationEntryV1 `json:"entries"`
	NextCursor    string                           `json:"nextCursor"`
}
type referenceVideoCursor struct {
	At time.Time `json:"at"`
	ID string    `json:"id"`
}

func referenceCursor(raw string) (referenceVideoCursor, error) {
	if raw == "" {
		return referenceVideoCursor{At: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), ID: "ffffffff-ffff-ffff-ffff-ffffffffffff"}, nil
	}
	b, e := base64.RawURLEncoding.DecodeString(raw)
	var v referenceVideoCursor
	if e != nil || len(b) > 256 || domain.StrictFilmJSON(b, &v, []string{"at", "id"}) != nil || !domain.ValidID(v.ID) || v.At.IsZero() {
		return v, referenceVideoError("REFERENCE_VIDEO_INVALID", "历史游标不可解析")
	}
	return v, nil
}
func referenceCursorString(at time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString(marshal(referenceVideoCursor{at.UTC(), id}))
}
func (s *ReferenceVideoLocal) History(ctx context.Context, scope Scope, cursor string, limit int) (ReferenceVideoHistoryV1, error) {
	out := ReferenceVideoHistoryV1{Kind: "reference-video-history", SchemaVersion: 1, Scope: referenceVideoScope(scope), Entries: []ReferenceVideoHistoryEntryV1{}}
	if limit < 1 || limit > 20 {
		return out, referenceVideoError("REFERENCE_VIDEO_INVALID", "每页历史为1至20项")
	}
	at, e := referenceCursor(cursor)
	if e != nil {
		return out, e
	}
	if e = s.readAuthority(ctx, scope); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	rows, e := tx.Query(ctx, `SELECT operation_id::text,created_at FROM reference_video_admissions WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND actor_id=$4 AND state='accepted' AND NOT(receipt->'request' ? 'boundary') AND (created_at,operation_id)<($5,$6::text) ORDER BY created_at DESC,operation_id DESC LIMIT $7`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, at.At, at.ID, limit+1)
	if e != nil {
		return out, e
	}
	type key struct {
		id string
		at time.Time
	}
	keys := []key{}
	for rows.Next() {
		var k key
		if e = rows.Scan(&k.id, &k.at); e != nil {
			rows.Close()
			return out, e
		}
		keys = append(keys, k)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(keys) > limit {
		out.NextCursor = referenceCursorString(keys[limit-1].at, keys[limit-1].id)
		keys = keys[:limit]
	}
	for _, k := range keys {
		ad, e := readReferenceVideoAdmission(ctx, tx, scope, k.id)
		if e != nil {
			return out, e
		}
		entry := ReferenceVideoHistoryEntryV1{Admission: ad}
		if e = tx.QueryRow(ctx, `SELECT state,control FROM runtime_runs WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, ad.RunID, scope.WorkspaceID, scope.ProjectID).Scan(&entry.CalculationState, &entry.CalculationControl); e != nil {
			return out, e
		}
		var result bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reference_video_results WHERE plan_id=$1)`, k.id).Scan(&result); e != nil {
			return out, e
		}
		if result {
			doc, e := data.ReferenceVideoReviewTx(ctx, tx, k.id)
			if e != nil {
				return out, e
			}
			entry.ReviewRevision = doc.Revision
			entry.SegmentCount = len(doc.Segments)
			for _, seg := range doc.Segments {
				if seg.Observation != nil {
					entry.SavedObservations++
				}
				if seg.Draft != nil {
					entry.SavedShotDrafts++
				}
			}
		}
		out.Entries = append(out.Entries, entry)
	}
	if e = s.readAuthority(ctx, scope); e != nil {
		return ReferenceVideoHistoryV1{}, e
	}
	return out, nil
}
func (s *ReferenceVideoLocal) Operations(ctx context.Context, scope Scope, id, cursor string, limit int) (ReferenceVideoOperationsV1, error) {
	out := ReferenceVideoOperationsV1{Kind: "reference-video-operations", SchemaVersion: 1, Scope: referenceVideoScope(scope), AnalysisID: id, Entries: []ReferenceVideoOperationEntryV1{}}
	if limit < 1 || limit > 50 {
		return out, referenceVideoError("REFERENCE_VIDEO_INVALID", "每页操作为1至50项")
	}
	at, e := referenceCursor(cursor)
	if e != nil {
		return out, e
	}
	ad, e := s.Admission(ctx, scope, id)
	if e != nil {
		return out, e
	}
	if ad.State != "accepted" || ad.Request.Boundary != nil {
		return out, referenceVideoError("REFERENCE_VIDEO_INVALID", "请读取原根分析的操作历史")
	}
	rows, e := s.Repo.Pool.Query(ctx, `WITH operations AS (
 SELECT 'analysis' AS kind,operation_id::text AS id,operation_id::text AS receipt_analysis_id,state,request_hash,created_at FROM reference_video_admissions WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND actor_id=$4 AND receipt#>>'{request,boundary,analysisId}'=$5
 UNION ALL SELECT 'review',operation_id::text,plan_id,state,request_hash,created_at FROM reference_video_review_operations WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND actor_id=$4 AND plan_id=$5
 UNION ALL SELECT 'adoption',command_id::text,plan_id,state,request_hash,created_at FROM reference_video_adoptions WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND actor_id=$4 AND plan_id=$5
 UNION ALL SELECT 'sound',command_id::text,plan_id,state,request_hash,created_at FROM reference_video_sounds WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND actor_id=$4 AND plan_id=$5
 UNION ALL SELECT 'control',c.message_id::text,c.plan_id,'accepted',c.request_hash,c.created_at FROM reference_video_controls c JOIN reference_video_bindings b ON b.plan_id=c.plan_id WHERE c.actor_id=$4 AND (c.plan_id=$5 OR b.binding#>>'{admission,boundary,analysisId}'=$5) AND b.binding#>>'{scope,workspaceId}'=$1::text AND b.binding#>>'{scope,projectId}'=$2::text AND b.binding#>>'{scope,branchId}'=$3::text
 ) SELECT kind,id::text,receipt_analysis_id,state,request_hash,created_at FROM operations WHERE (created_at,id)<($6,$7::text) ORDER BY created_at DESC,id DESC LIMIT $8`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, id, at.At, at.ID, limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var item ReferenceVideoOperationEntryV1
		if e = rows.Scan(&item.Kind, &item.OperationID, &item.ReceiptAnalysisID, &item.State, &item.RequestHash, &item.RecordedAt); e != nil {
			return out, e
		}
		if !domain.ValidID(item.OperationID) || !domain.ValidID(item.ReceiptAnalysisID) || !domain.ValidSHA256(item.RequestHash) {
			return out, fmt.Errorf("reference operation history corrupted")
		}
		item.RecordedAt = item.RecordedAt.UTC()
		out.Entries = append(out.Entries, item)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	rows.Close()
	if len(out.Entries) > limit {
		last := out.Entries[limit-1]
		out.NextCursor = referenceCursorString(last.RecordedAt, last.OperationID)
		out.Entries = out.Entries[:limit]
	}
	if e = s.readAuthority(ctx, scope); e != nil {
		return ReferenceVideoOperationsV1{}, e
	}
	return out, nil
}
