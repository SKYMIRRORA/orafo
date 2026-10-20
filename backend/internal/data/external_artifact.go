package data

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"orafo/internal/domain"
	"time"
)

func ValidExternalID(id string) bool { v, e := uuid.Parse(id); return e == nil && v.String() == id }

// Reuses the project's existing current-membership guard and branch lookup.
func (s *Store) CheckExternalReadScope(ctx context.Context, p Principal, project, branch string) error {
	if !ValidExternalID(project) || !ValidExternalID(branch) {
		return domain.E("invalid_argument", "需要明确的规范项目与方案 ID")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return e
	}
	_, e := branchRow(ctx, s.Pool, project, branch)
	return e
}

func (s *Store) ExternalArtifact(ctx context.Context, p Principal, project, branch, assetID string) (domain.ArtifactRef, error) {
	var zero domain.ArtifactRef
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if !ValidExternalID(assetID) {
		return zero, domain.E("invalid_argument", "素材 ID 无效")
	}
	if e := s.CheckExternalReadScope(ctx, p, project, branch); e != nil {
		return zero, e
	}
	a, e := s.Asset(ctx, p, assetID)
	if e != nil {
		return zero, e
	}
	if domain.String(a, "project_id") != project {
		return zero, domain.E("not_found", "素材不属于指定项目")
	}
	if !domain.ValidSHA256(domain.String(a, "sha256")) || domain.Number(a, "size") <= 0 {
		return zero, domain.E("artifact_unavailable", "素材注册身份不完整")
	}
	// Only stored current references and fixed successful export outputs are
	// represented here. Do not infer branch ownership from workspace membership.
	rows, e := s.Pool.Query(ctx, `SELECT reference FROM (
	 SELECT jsonb_build_object('kind','take','id',t.id,'revision',t.revision,'basis','current','entityId',t.entity_id,'takeId',t.id) reference
	 FROM takes t JOIN creative_entities e ON e.id=t.entity_id AND e.project_id=t.project_id AND e.branch_id=t.branch_id
	 WHERE t.asset_id=$1 AND t.project_id=$2 AND t.branch_id=$3 AND t.workspace_id=$4
	 UNION ALL
	 SELECT jsonb_build_object('kind','clip','id',c.id,'revision',c.revision,'basis','current','entityId',c.entity_id,'takeId',t.id,'timelineId',c.timeline_id)
	 FROM clips c JOIN takes t ON t.id=c.take_id AND t.entity_id=c.entity_id AND t.project_id=c.project_id AND t.branch_id=c.branch_id
	 WHERE t.asset_id=$1 AND c.project_id=$2 AND c.branch_id=$3 AND c.workspace_id=$4 AND t.workspace_id=$4
	 UNION ALL
	 SELECT jsonb_build_object('kind','export','id',m.id,'revision',(m.snapshot->'project'->>'revision')::bigint,'basis','fixed-export','planDigest',m.options->'renderPlan'->>'planDigest','snapshotDigest',m.options->'renderPlan'->'scope'->>'snapshotDigest')
	 FROM media_exports m WHERE m.asset_id=$1 AND m.project_id=$2 AND m.workspace_id=$4 AND m.state='succeeded' AND m.snapshot->'project'->>'branchId'=$3::text
	) r ORDER BY reference->>'kind',reference->>'id' LIMIT 101`, assetID, project, branch, p.WorkspaceID)
	if e != nil {
		return zero, e
	}
	defer rows.Close()
	refs := []domain.ArtifactReference{}
	for rows.Next() {
		var raw []byte
		var ref domain.ArtifactReference
		if e = rows.Scan(&raw); e != nil {
			return zero, e
		}
		if e = json.Unmarshal(raw, &ref); e != nil {
			return zero, e
		}
		if !ValidExternalID(ref.ID) || ref.Revision < 1 {
			return zero, domain.E("artifact_unavailable", "成果引用身份不完整")
		}
		if ref.Kind == "export" && (!domain.ValidSHA256(ref.PlanDigest) || !domain.ValidSHA256(ref.SnapshotDigest)) {
			return zero, domain.E("artifact_unavailable", "固定成果缺少可核对的计划身份")
		}
		refs = append(refs, ref)
	}
	if e = rows.Err(); e != nil {
		return zero, e
	}
	rows.Close()
	if len(refs) == 0 {
		return zero, domain.E("not_found", "此素材没有指定方案内可核验的当前引用或固定导出引用")
	}
	complete := len(refs) <= 100
	if !complete {
		refs = refs[:100]
	}
	if e = s.CheckExternalReadScope(ctx, p, project, branch); e != nil {
		return zero, e
	}
	return domain.ArtifactRef{SchemaVersion: 1, Kind: "asset", ProjectID: project, BranchID: branch, AssetID: assetID, Name: domain.String(a, "name"), MIMEType: domain.String(a, "mime_type"), Version: domain.ArtifactVersion{SHA256: domain.String(a, "sha256"), Size: int64(domain.Number(a, "size"))}, References: refs, ReferencesComplete: complete, Checks: domain.ArtifactChecks{Identity: "registered-sha256-and-media-metadata", ContentCheckedNow: false, CheckedAt: Now(), ReferencesScanned: []string{"current-takes", "current-clips", "fixed-successful-export-outputs"}}, Access: domain.ArtifactAccess{Href: "/api/v1/assets/" + assetID + "/file", Method: "GET", Authorization: "current-session-or-bearer", Public: false, ExpiresAt: nil, Validity: "requires-current-credentials-and-permission-on-every-request"}, Location: domain.ArtifactLocation{ProjectPath: "/project/" + project + "?branch=" + branch}}, nil
}
