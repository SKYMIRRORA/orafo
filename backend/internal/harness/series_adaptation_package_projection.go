package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type SeriesPackageProjectionV1 struct {
	PackageID      string                         `json:"packageId"`
	Revision       int64                          `json:"revision"`
	Manifest       domain.SeriesPackageManifestV1 `json:"manifest"`
	ManifestSHA256 string                         `json:"manifestSHA256"`
	State          string                         `json:"state"`
	AcceptedBy     string                         `json:"acceptedBy"`
	AcceptedAt     time.Time                      `json:"acceptedAt"`
	AssetID        string                         `json:"assetId"`
	TakeID         string                         `json:"takeId"`
	CommandID      string                         `json:"commandId"`
	SHA256         string                         `json:"sha256"`
	Size           int64                          `json:"size"`
	UndoneBy       *string                        `json:"undoneBy"`
}

func seriesPackagesTx(ctx context.Context, tx pgx.Tx, v seriesInvocationRecord) ([]SeriesPackageProjectionV1, error) {
	out := []SeriesPackageProjectionV1{}
	rows, e := tx.Query(ctx, `SELECT p.package_id::text,p.revision,p.manifest,p.manifest_sha256,p.state,p.accepted_by::text,p.accepted_at,p.asset_id::text,p.take_id::text,p.command_id::text,p.sha256,p.size,c.undone_by::text FROM series_adaptation_packages p JOIN commands c ON c.id=p.command_id WHERE p.invocation_id=$1 ORDER BY p.revision`, v.Plan.InvocationID)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var p SeriesPackageProjectionV1
		var raw []byte
		if e = rows.Scan(&p.PackageID, &p.Revision, &raw, &p.ManifestSHA256, &p.State, &p.AcceptedBy, &p.AcceptedAt, &p.AssetID, &p.TakeID, &p.CommandID, &p.SHA256, &p.Size, &p.UndoneBy); e != nil {
			return out, e
		}
		if json.Unmarshal(raw, &p.Manifest) != nil || p.Manifest.Request.InvocationID != v.Plan.InvocationID || p.Manifest.Request.PackageID != p.PackageID || p.Manifest.Scope.WorkspaceID != v.Scope.WorkspaceID || p.Manifest.Scope.ProjectID != v.Scope.ProjectID || p.Manifest.Scope.BranchID != v.Scope.BranchID {
			return out, invocationError("SERIES_PACKAGE_UNVERIFIABLE", "原固定包范围无法核验")
		}
		bytes, e := json.MarshalIndent(p.Manifest, "", "  ")
		if e != nil || imageHash(append(bytes, '\n')) != p.ManifestSHA256 {
			return out, invocationError("SERIES_PACKAGE_UNVERIFIABLE", "原固定包清单摘要不一致")
		}
		p.AcceptedAt = p.AcceptedAt.UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}
