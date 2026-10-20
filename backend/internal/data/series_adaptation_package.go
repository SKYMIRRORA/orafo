package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Only the server that builds the original source archives may attach this
// context. HTTP input can describe a proof, never supply a trusted file row.
type SeriesPreparedPackageV1 struct {
	Plan  domain.SeriesPackagePlanV1
	Asset domain.Row
}
type SeriesPackageCurrentVerifier func(context.Context, pgx.Tx, Principal, string, domain.SeriesStepRequestV1) error
type SeriesPackageArchiveVerifier func(context.Context, Principal, domain.Row, domain.SeriesPackagePlanV1) error
type seriesPreparedPackageKey struct{}
type seriesCurrentPackageKey struct{}
type seriesPackageArchiveKey struct{}

func WithSeriesPreparedPackage(ctx context.Context, p SeriesPreparedPackageV1, current SeriesPackageCurrentVerifier, archive SeriesPackageArchiveVerifier) context.Context {
	var cp SeriesPreparedPackageV1
	_ = json.Unmarshal(marshalJSON(p), &cp)
	return context.WithValue(context.WithValue(context.WithValue(ctx, seriesPreparedPackageKey{}, cp), seriesCurrentPackageKey{}, current), seriesPackageArchiveKey{}, archive)
}
func seriesPackageCommand(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, r domain.SeriesStepRequestV1) (domain.Command, error) {
	c := domain.Command{SchemaVersion: 1, CommandID: domain.SeriesAdaptationDerivedIDV1(r.OperationID, "command", r.Kind), CorrelationID: r.OperationID, WorkspaceID: p.WorkspaceID, ProjectID: domain.String(project, "id"), BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: "asset.import", ExpectedRevisions: map[string]int64{}}
	staged, ok := ctx.Value(seriesPreparedPackageKey{}).(SeriesPreparedPackageV1)
	current, _ := ctx.Value(seriesCurrentPackageKey{}).(SeriesPackageCurrentVerifier)
	archive, _ := ctx.Value(seriesPackageArchiveKey{}).(SeriesPackageArchiveVerifier)
	if !ok || current == nil || archive == nil || r.Package == nil || r.Package.Validate() != nil {
		return c, domain.E("series_package_unavailable", "固定包实际核验尚未连接")
	}
	proof := r.Package
	if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "series-package:"+proof.Plan.Manifest.Request.PackageID); e != nil {
		return c, e
	}
	var occupied bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM series_adaptation_packages WHERE package_id=$1)`, proof.Plan.Manifest.Request.PackageID).Scan(&occupied); e != nil {
		return c, e
	}
	if occupied {
		return c, seriesStepConflict("原固定包身份已经发布，请核对原发布回执")
	}
	if staged.Plan.Manifest.Scope != seriesStepScope(p, c.ProjectID, c.BranchID) || !sameTextRevisionJSON(marshalJSON(proof.Plan), marshalJSON(staged.Plan)) || domain.String(staged.Asset, "sha256") != proof.ArchiveSHA256 || int64(domain.Number(staged.Asset, "size")) != proof.ArchiveSize || domain.String(staged.Asset, "mime_type") != "application/zip" {
		return c, seriesStepConflict("原多版包与本次发布内容不一致")
	}
	if e := current(ctx, tx, p, c.ProjectID, r); e != nil {
		return c, e
	}
	if e := archive(ctx, p, staged.Asset, staged.Plan); e != nil {
		return c, e
	}
	target := domain.SeriesAdaptationDerivedIDV1(r.InvocationID, "package-output", proof.Plan.Manifest.Request.PackageID)
	asset := domain.DecodeRow(staged.Asset)
	asset["id"] = domain.SeriesAdaptationDerivedIDV1(c.CommandID, "asset", "package")
	c.Scope = domain.Scope{EntityIDs: []string{target}}
	c.ExpectedRevisions[target] = 0
	c.Payload = marshalJSON(domain.Row{"entity": domain.Row{"id": target, "type": "reference", "title": "系列适配 · 固定多版包", "content": "包含已明确采用的各版成品、可导入编辑工程和人工决定。"}, "asset": asset, "take": domain.Row{"id": domain.SeriesAdaptationDerivedIDV1(c.CommandID, "take", "package"), "entity_id": target, "asset_id": asset["id"], "label": "已核对的固定多版包", "provenance": domain.Row{"kind": "series-editable-multiversion-package", "invocationId": r.InvocationID, "packageId": proof.Plan.Manifest.Request.PackageID, "planDigest": proof.Plan.Digest, "manifestSHA256": proof.Plan.ManifestSHA256}}})
	return c, nil
}

func validateSeriesPackageChanges(v domain.SeriesStepPlanV1) error {
	if v.Request.Package == nil || len(v.Changes) != 5 || len(v.RequiredEditLeases) != 0 {
		return seriesStepConflict("完整包发布变更组不完整")
	}
	c := v.Command
	r := v.Request
	var body domain.Row
	if json.Unmarshal(c.Payload, &body) != nil || len(body) != 3 {
		return seriesStepConflict("固定包发布内容无效")
	}
	target := domain.SeriesAdaptationDerivedIDV1(r.InvocationID, "package-output", r.Package.Plan.Manifest.Request.PackageID)
	asset := domain.DecodeRow(body["asset"])
	take := domain.DecodeRow(body["take"])
	entity := domain.DecodeRow(body["entity"])
	ids := map[string]string{"entity": target, "asset": domain.SeriesAdaptationDerivedIDV1(c.CommandID, "asset", "package"), "take": domain.SeriesAdaptationDerivedIDV1(c.CommandID, "take", "package"), "boardItem": domain.FilmDerivedID(c.CommandID, "series-package-publish", "boardItem/0"), "assetMetadata": domain.FilmDerivedID(c.CommandID, "series-package-publish", "assetMetadata/0")}
	if len(c.Scope.EntityIDs) != 1 || c.Scope.EntityIDs[0] != target || len(c.Scope.UsageIDs) != 0 || len(c.Scope.BoardItemIDs) != 0 || len(c.ExpectedRevisions) != len(ids) || domain.String(entity, "id") != target || domain.String(asset, "id") != ids["asset"] || domain.String(take, "id") != ids["take"] || domain.String(take, "entity_id") != target || domain.String(take, "asset_id") != ids["asset"] || domain.String(asset, "sha256") != r.Package.ArchiveSHA256 || int64(domain.Number(asset, "size")) != r.Package.ArchiveSize {
		return seriesStepConflict("固定包实际输出身份不一致")
	}
	for _, id := range ids {
		if revision, ok := c.ExpectedRevisions[id]; !ok || revision != 0 {
			return seriesStepConflict("固定包只允许完整新建自己的输出与素材资料")
		}
	}
	seen := map[string]bool{}
	for _, ch := range v.Changes {
		if seen[ch.ResourceType] || ids[ch.ResourceType] != ch.ResourceID || ch.Before != nil || ch.After == nil || domain.String(ch.After, "id") != ch.ResourceID {
			return seriesStepConflict("固定包不能修改原件或其他版本")
		}
		seen[ch.ResourceType] = true
		if domain.String(ch.After, "workspace_id") != c.WorkspaceID || domain.String(ch.After, "project_id") != c.ProjectID || (ch.ResourceType != "asset" && ch.ResourceType != "assetMetadata" && domain.String(ch.After, "branch_id") != c.BranchID) {
			return seriesStepConflict("固定包输出不属于原项目和分支")
		}
		switch ch.ResourceType {
		case "assetMetadata":
			if domain.String(ch.After, "asset_id") != ids["asset"] || domain.String(ch.After, "display_name") != domain.String(asset, "name") || domain.String(ch.After, "purpose") != "" || int64(domain.Number(ch.After, "revision")) != 1 || !sameTextRevisionJSON(marshalJSON(ch.After["tags"]), []byte(`[]`)) || !sameTextRevisionJSON(marshalJSON(ch.After["field_writes"]), []byte(`{}`)) {
				return seriesStepConflict("固定包必须包含自己的原始素材资料")
			}
		case "boardItem", "take":
			if domain.String(ch.After, "entity_id") != target {
				return seriesStepConflict("固定包候选和画布入口关联不一致")
			}
		}
	}
	return nil
}
