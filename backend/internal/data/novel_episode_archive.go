package data

import (
	"context"
	"encoding/json"

	"orafo/internal/domain"
)

const foreignArchiveKey = "archiveForeignOrigin"

// This namespace is historical attribution, never a replacement for 119's
// server-side grants. Its IDs must remain in their original namespace.
type foreignArchiveOrigin struct {
	SchemaVersion       int                   `json:"schemaVersion"`
	Kind                string                `json:"kind"`
	SourceWorkspaceID   string                `json:"sourceWorkspaceId"`
	SourceProjectID     string                `json:"sourceProjectId"`
	SourceAssetID       string                `json:"sourceAssetId"`
	SourceSHA256        string                `json:"sourceSha256"`
	SourceSize          int64                 `json:"sourceSize"`
	FromProjectID       string                `json:"fromProjectId"`
	FromBranchID        string                `json:"fromBranchId"`
	References          []domain.Row          `json:"references"`
	NovelCanonSources   domain.Row            `json:"novelCanonSources"`
	AssetUseRecord      domain.AssetUseRecord `json:"assetUseRecord"`
	Imported            bool                  `json:"imported,omitempty"`
	ImportedWorkspaceID string                `json:"importedWorkspaceId,omitempty"`
	ImportedProjectID   string                `json:"importedProjectId,omitempty"`
	ImportedAssetID     string                `json:"importedAssetId,omitempty"`
}

func foreignArchiveError() error {
	return domain.E("invalid_archive", "外来源便携原件缺少准确出处或原许可，未丢弃或授予来源权限")
}

func archiveForeignOrigin(asset domain.Row) (*foreignArchiveOrigin, error) {
	raw, ok := domain.DecodeRow(asset["metadata"])[foreignArchiveKey]
	if !ok {
		return nil, nil
	}
	var o foreignArchiveOrigin
	if json.Unmarshal(marshalJSON(raw), &o) != nil || o.SchemaVersion != 1 || o.Kind != "novel_episode_foreign_archive" {
		return nil, foreignArchiveError()
	}
	for _, id := range []string{o.SourceWorkspaceID, o.SourceProjectID, o.SourceAssetID, o.FromProjectID, o.FromBranchID} {
		if !domain.ValidID(id) {
			return nil, foreignArchiveError()
		}
	}
	if o.SourceProjectID == o.FromProjectID || o.SourceSHA256 != domain.String(asset, "sha256") || o.SourceSize != int64(domain.Number(asset, "size")) || !domain.ValidSHA256(o.SourceSHA256) || validateStoredAssetUse(o.AssetUseRecord) != nil || o.AssetUseRecord.WorkspaceID != o.SourceWorkspaceID || o.AssetUseRecord.ProjectID != o.SourceProjectID || o.AssetUseRecord.AssetID != o.SourceAssetID || o.AssetUseRecord.SHA256 != o.SourceSHA256 || o.AssetUseRecord.Size != o.SourceSize {
		return nil, foreignArchiveError()
	}
	if !o.Imported && (o.SourceWorkspaceID != domain.String(asset, "workspaceId") || o.SourceAssetID != domain.String(asset, "id")) {
		return nil, foreignArchiveError()
	}
	if o.Imported && (o.ImportedWorkspaceID != domain.String(asset, "workspaceId") || o.ImportedProjectID != domain.String(asset, "projectId") || o.ImportedAssetID != domain.String(asset, "id")) {
		return nil, foreignArchiveError()
	}
	return &o, nil
}

// PortableArchiveSnapshot makes an editable, self-contained archive view. Live
// Assets and source grants are untouched. Import still establishes new local
// Asset IDs, quota and pending use records through the original import path.
func PortableArchiveSnapshot(source domain.Snapshot) (domain.Snapshot, error) {
	public, e := portablePrivateSnapshot(source)
	if e != nil {
		return domain.Snapshot{}, e
	}
	source = public
	foreign := map[string]domain.Row{}
	assetsByID := map[string]domain.Row{}
	takesByID := map[string]domain.Row{}
	for _, a := range source.Assets {
		assetsByID[domain.String(a, "id")] = a
		if domain.String(a, "projectId") != source.Project.ID {
			foreign[domain.String(a, "id")] = a
		}
	}
	for _, t := range source.Takes {
		takesByID[domain.String(t, "id")] = t
	}
	for _, ref := range source.PropAssetReferences {
		tid, aid := domain.String(ref, "takeId"), domain.String(ref, "assetId")
		take := takesByID[tid]
		if take == nil || domain.String(take, "assetId") != aid || assetsByID[aid] == nil {
			return domain.Snapshot{}, domain.E("source_unavailable", "登记的跨工程原件缺失或字节身份已变化；未导出残缺工程包")
		}
	}
	if len(foreign) == 0 {
		if len(source.NovelEpisodeLinks) > 0 || len(source.PropAssetReferences) > 0 {
			var copy domain.Snapshot
			if err := json.Unmarshal(marshalJSON(source), &copy); err != nil {
				return domain.Snapshot{}, err
			}
			copy.NovelEpisodeLinks = nil
			copy.PropAssetReferences = nil
			return copy, nil
		}
		return source, nil
	}
	var v domain.Snapshot
	if err := json.Unmarshal(marshalJSON(source), &v); err != nil {
		return domain.Snapshot{}, err
	}
	use := map[string]domain.AssetUseRecord{}
	for _, r := range v.AssetUseRecords {
		use[r.AssetID] = r
	}
	entities := map[string]domain.Row{}
	for _, e := range v.Entities {
		entities[domain.String(e, "id")] = e
	}
	foreignTakes := map[string]string{}
	takeEntities := map[string]string{}
	parentTakes := map[string]string{}
	foreignEntities := map[string][]string{}
	for _, t := range v.Takes {
		aid := domain.String(t, "assetId")
		if foreign[aid] != nil {
			foreignTakes[domain.String(t, "id")] = aid
			takeEntities[domain.String(t, "id")] = domain.String(t, "entityId")
			eid := domain.String(t, "entityId")
			foreignEntities[eid] = append(foreignEntities[eid], aid)
		}
	}
	origins := map[string]*foreignArchiveOrigin{}
	for id, a := range foreign {
		if domain.String(a, "workspaceId") != v.Project.WorkspaceID {
			return domain.Snapshot{}, foreignArchiveError()
		}
		r, ok := use[id]
		if !ok || r.ProjectID != domain.String(a, "projectId") || r.WorkspaceID != v.Project.WorkspaceID || r.SHA256 != domain.String(a, "sha256") || r.Size != int64(domain.Number(a, "size")) || validateStoredAssetUse(r) != nil {
			return domain.Snapshot{}, foreignArchiveError()
		}
		o := &foreignArchiveOrigin{SchemaVersion: 1, Kind: "novel_episode_foreign_archive", SourceWorkspaceID: v.Project.WorkspaceID, SourceProjectID: domain.String(a, "projectId"), SourceAssetID: id, SourceSHA256: domain.String(a, "sha256"), SourceSize: int64(domain.Number(a, "size")), FromProjectID: v.Project.ID, FromBranchID: v.Project.BranchID, References: []domain.Row{}, NovelCanonSources: domain.Row{}, AssetUseRecord: r}
		for _, ref := range v.PropAssetReferences {
			if domain.String(ref, "assetId") != id {
				continue
			}
			tid, eid := domain.String(ref, "takeId"), domain.String(ref, "entityId")
			origin := domain.DecodeRow(ref["origin"])
			if foreignTakes[tid] != id || takeEntities[tid] != eid || domain.String(entities[eid], "type") != "prop" || domain.String(origin, "sourceProjectId") != o.SourceProjectID || domain.String(origin, "sha256") != o.SourceSHA256 || !domain.ValidID(domain.String(ref, "linkId")) || !domain.ValidID(domain.String(origin, "sourceTakeId")) {
				return domain.Snapshot{}, foreignArchiveError()
			}
			o.References = append(o.References, ref)
			parentTakes[tid] = domain.String(origin, "sourceTakeId")
		}
		if len(o.References) == 0 {
			return domain.Snapshot{}, foreignArchiveError()
		}
		origins[id] = o
	}
	for _, e := range v.Entities {
		eid := domain.String(e, "id")
		assets := foreignEntities[eid]
		if len(assets) == 0 {
			continue
		}
		p := domain.DecodeRow(e["properties"])
		raw, ok := p["novelCanonSources"]
		if !ok {
			continue
		}
		all, err := domain.ParseNovelPropSources(raw)
		if err != nil {
			return domain.Snapshot{}, err
		}
		local := []domain.NovelPropSource{}
		historical := []domain.NovelPropSource{}
		for _, s := range all {
			if s.Scope.ProjectID == v.Project.ID && s.Scope.BranchID == v.Project.BranchID {
				local = append(local, s)
			} else {
				historical = append(historical, s)
			}
		}
		if len(historical) > 0 {
			for _, aid := range assets {
				origins[aid].NovelCanonSources[eid] = historical
			}
			if len(local) == 0 {
				delete(p, "novelCanonSources")
			} else {
				p["novelCanonSources"] = local
			}
			e["properties"] = p
		}
	}
	for _, a := range v.Assets {
		if o := origins[domain.String(a, "id")]; o != nil {
			meta := domain.DecodeRow(a["metadata"])
			if meta == nil {
				meta = domain.Row{}
			}
			meta[foreignArchiveKey] = domain.DecodeRow(o)
			a["metadata"] = meta
			a["projectId"] = v.Project.ID
		}
	}
	for i := range v.AssetUseRecords {
		if origins[v.AssetUseRecords[i].AssetID] != nil {
			v.AssetUseRecords[i].ProjectID = v.Project.ID
		}
	}
	for _, t := range v.Takes {
		if aid := foreignTakes[domain.String(t, "id")]; aid != "" {
			original := t["provenance"]
			t["selected"] = false
			if domain.String(t, "status") != "rejected" {
				t["status"] = "candidate"
			}
			t["provenance"] = domain.Row{"source": "portable_foreign_asset", "requiresManualReview": true, foreignArchiveKey: domain.Row{"sourceProjectId": origins[aid].SourceProjectID, "sourceAssetId": aid, "sourceTakeId": parentTakes[domain.String(t, "id")], "fromProjectId": v.Project.ID, "fromTakeId": t["id"], "original": original}}
		}
	}
	for _, binding := range v.ReferenceBindings {
		var spec domain.ReferenceSpec
		if json.Unmarshal(marshalJSON(binding["spec"]), &spec) != nil {
			return domain.Snapshot{}, foreignArchiveError()
		}
		frozen := domain.DecodeRow(binding["sourceSnapshot"])
		aid := foreignTakes[spec.TakeID]
		if aid == "" {
			aid = domain.String(domain.DecodeRow(frozen["asset"]), "id")
			if origins[aid] == nil {
				continue
			}
		}
		original := domain.DecodeRow(frozen)
		if frozen == nil {
			frozen = domain.Row{}
		}
		delete(frozen, "propAssetOrigin")
		delete(frozen, "propSourceDigest")
		frozen[foreignArchiveKey] = domain.Row{"sourceProjectId": origins[aid].SourceProjectID, "sourceAssetId": aid, "fromProjectId": v.Project.ID, "fromBindingId": binding["id"], "original": original}
		if ent := entities[spec.SourceEntityID]; ent != nil {
			frozen["properties"] = ent["properties"]
		}
		if asset := domain.DecodeRow(frozen["asset"]); len(asset) > 0 {
			asset["projectId"] = v.Project.ID
			frozen["asset"] = asset
		}
		if spec.Status != "removed" && spec.Status != "rejected" {
			spec.Status = "proposed"
			spec.Origin = "suggestion"
		}
		binding["spec"] = domain.DecodeRow(spec)
		binding["confirmedBy"] = nil
		binding["sourceSnapshot"] = frozen
	}
	v.NovelEpisodeLinks = nil
	v.PropAssetReferences = nil
	return v, nil
}

func validateForeignArchiveRecords(v domain.Snapshot) error {
	records := map[string]domain.AssetUseRecord{}
	for _, r := range v.AssetUseRecords {
		records[r.AssetID] = r
	}
	for _, a := range v.Assets {
		o, err := archiveForeignOrigin(a)
		if err != nil {
			return err
		}
		if o == nil || o.Imported {
			continue
		}
		r, ok := records[domain.String(a, "id")]
		original := o.AssetUseRecord
		if !ok || r.ID != original.ID || r.Revision != original.Revision || r.ProjectID != v.Project.ID || r.ValuesDigest != original.ValuesDigest || !sameTextRevisionJSON(marshalJSON(r.Values), marshalJSON(original.Values)) || r.RegisteredBy != original.RegisteredBy || r.RegisteredAt != original.RegisteredAt || !sameTextRevisionJSON(marshalJSON(r.SourceAudit), marshalJSON(original.SourceAudit)) {
			return foreignArchiveError()
		}
	}
	return nil
}

func rejectForeignAssetBranchCopy(ctx context.Context, q PropOriginQuerier, workspace, project, branch string) error {
	var found bool
	err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM project_asset_references g JOIN takes t ON t.id=g.take_id AND t.workspace_id=g.workspace_id AND t.project_id=g.project_id AND t.branch_id=g.branch_id AND t.asset_id=g.asset_id JOIN assets a ON a.id=g.asset_id AND a.workspace_id=g.workspace_id WHERE g.workspace_id=$1 AND g.project_id=$2 AND g.branch_id=$3 AND a.project_id<>g.project_id)`, workspace, project, branch).Scan(&found)
	if err != nil {
		return err
	}
	if found {
		return domain.E("source_unavailable", "当前方案含跨工程原件；请先导出并导入便携副本，再在副本中建立分支。原方案与原件未改动")
	}
	return nil
}
