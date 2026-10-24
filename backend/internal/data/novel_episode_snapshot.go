package data

import (
	"context"
	"sort"

	"orafo/internal/domain"
)

// Foreign originals enter a child snapshot only through the server's verified
// per-Take origin projection. They retain their actual owning project and policy.
func appendNovelEpisodeSnapshot(ctx context.Context, q querier, snapshot *domain.Snapshot, branch string, includeUseRecords bool) error {
	projection, err := LoadNovelEpisodeProjection(ctx, q, snapshot.Project.WorkspaceID, snapshot.Project.ID, branch)
	if err != nil {
		return err
	}
	snapshot.NovelEpisodeLinks, snapshot.PropAssetReferences = projection.Links, projection.References
	seen := map[string]bool{}
	for _, asset := range snapshot.Assets {
		seen[domain.String(asset, "id")] = true
	}
	byProject := map[string][]domain.Row{}
	for _, asset := range projection.Assets {
		id, project := domain.String(asset, "id"), domain.String(asset, "projectId")
		if id == "" || project == "" || domain.String(asset, "workspaceId") != snapshot.Project.WorkspaceID {
			return domain.E("source_unavailable", "分集原件投影身份不完整")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		if len(seen) > 5000 {
			return domain.E("snapshot_limit", "分集原件超过快照5000条上限；未返回截断资料")
		}
		snapshot.Assets = append(snapshot.Assets, asset)
		byProject[project] = append(byProject[project], asset)
	}
	if !includeUseRecords {
		return nil
	}
	projects := make([]string, 0, len(byProject))
	for id := range byProject {
		projects = append(projects, id)
	}
	sort.Strings(projects)
	for _, project := range projects {
		records, err := LoadAssetUseRecords(ctx, q, Principal{WorkspaceID: snapshot.Project.WorkspaceID}, project, assetUseIdentities(byProject[project]), false)
		if err != nil {
			return err
		}
		snapshot.AssetUseRecords = append(snapshot.AssetUseRecords, records...)
		if len(marshalJSON(snapshot.AssetUseRecords)) > domain.AssetUseMaxBatchBytes {
			return domain.E("asset_use_limit", "分集原件使用记录超过8 MiB检查预算；未截断原著限制")
		}
	}
	return nil
}
