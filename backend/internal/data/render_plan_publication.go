package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"

	"github.com/jackc/pgx/v5"
)

// RenderPublication is a process-internal proof, never a command payload. The
// random attempt is checked inside the same transaction that imports the Asset.
type RenderPublication struct {
	ExportID, AttemptID, PlanDigest, SHA256 string
	Size                                    int64
	Report                                  json.RawMessage
}
type renderPublicationKey struct{}

func WithRenderPublication(ctx context.Context, proof RenderPublication) context.Context {
	proof.Report = append(json.RawMessage(nil), proof.Report...)
	return context.WithValue(ctx, renderPublicationKey{}, proof)
}

// ClaimRenderAttempt replaces only an unfinished attempt. It never changes a
// completed report or a terminal job. No lock is held while FFmpeg runs.
func (s *Store) ClaimRenderAttempt(ctx context.Context, id, attempt string) (bool, error) {
	if !domain.ValidID(id) || !domain.ValidID(attempt) {
		return false, domain.E("invalid_argument", "导出尝试身份无效")
	}
	tag, err := s.Pool.Exec(ctx, `UPDATE media_exports SET state='running',report=jsonb_build_object('executionAttempt',$2::text),error='',updated_at=now() WHERE id=$1 AND state IN ('queued','running') AND options->>'schemaVersion'='2'`, id, attempt)
	return err == nil && tag.RowsAffected() == 1, err
}

// Called under Execute's project/membership locks, after import or on an exact
// command replay. The export row lock serializes a later claim with publication.
// A superseded attempt cannot add domain objects, clear a newer report, or turn
// a cancelled/failed job into success. Legacy commands carry no proof.
func finishRenderPublication(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) (bool, error) {
	proof, exists := ctx.Value(renderPublicationKey{}).(RenderPublication)
	if !exists {
		return finishRenderPublicationV5(ctx, tx, p, c)
	}
	bad := func() (bool, error) {
		return false, domain.E("render_attempt_superseded", "导出尝试已失效，不能发布该次产物")
	}
	if c.Type != "asset.import" || !domain.ValidID(proof.ExportID) || !domain.ValidID(proof.AttemptID) || c.CorrelationID != "media-export:"+proof.ExportID || proof.Size <= 0 || len(proof.SHA256) != 64 || len(proof.Report) == 0 || len(proof.Report) > 4<<20 {
		return bad()
	}
	var report struct {
		RenderPlan struct {
			PlanDigest string `json:"planDigest"`
		} `json:"renderPlan"`
		Output struct {
			SHA256 string `json:"sha256"`
			Size   int64  `json:"size"`
		} `json:"output"`
	}
	if json.Unmarshal(proof.Report, &report) != nil || report.RenderPlan.PlanDigest != proof.PlanDigest || report.Output.SHA256 != proof.SHA256 || report.Output.Size != proof.Size {
		return bad()
	}
	var state, attempt, digest, branch, workspace, project, actor, schema string
	err := tx.QueryRow(ctx, `SELECT state,COALESCE(report->>'executionAttempt',''),options->'renderPlan'->>'planDigest',snapshot->'project'->>'branchId',workspace_id,project_id,actor_id,COALESCE(options->>'schemaVersion','') FROM media_exports WHERE id=$1 FOR UPDATE`, proof.ExportID).Scan(&state, &attempt, &digest, &branch, &workspace, &project, &actor, &schema)
	if err != nil {
		return false, err
	}
	if (schema != "2" && schema != "3" && schema != "4") || state != "running" || attempt != proof.AttemptID || digest != proof.PlanDigest || branch != c.BranchID || workspace != p.WorkspaceID || project != c.ProjectID || actor != p.UserID {
		return bad()
	}
	var body struct {
		Asset domain.Row `json:"asset"`
	}
	if json.Unmarshal(c.Payload, &body) != nil {
		return bad()
	}
	assetID := domain.String(body.Asset, "id")
	var valid bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM assets a JOIN projects p ON p.id=a.project_id WHERE a.id=$1 AND a.project_id=$2 AND a.workspace_id=$3 AND a.sha256=$4 AND a.size=$5 AND p.status<>'archived')`, assetID, project, workspace, proof.SHA256, proof.Size).Scan(&valid)
	if err != nil {
		return false, err
	}
	if !valid {
		return bad()
	}
	_, err = tx.Exec(ctx, `UPDATE media_exports SET state='succeeded',asset_id=$2,report=$3,error='',updated_at=now() WHERE id=$1`, proof.ExportID, assetID, proof.Report)
	return err == nil, err
}
