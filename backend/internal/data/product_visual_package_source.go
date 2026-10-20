package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

// This is a declared fixed projection, never a replacement of the current
// project. Keep actual rows for the product, saved designs and their originals;
// unrelated entities, timeline edits and project review history never leave.
func ProductVisualSourceProjectTx(ctx context.Context, tx pgx.Tx, p Principal, record ProductVisualMethodRecordV1, outputs []domain.ProductVisualPackageOutputV1) (domain.Snapshot, domain.DeliverySourceSummary, domain.Row, error) {
	var empty domain.Snapshot
	var summary domain.DeliverySourceSummary
	if e := ProductVisualMethodAuthorityTx(ctx, tx, p, record.Source.Scope.ProjectID, record.Source.Scope.BranchID, false); e != nil {
		return empty, summary, nil, e
	}
	// Policy payload is loaded for only the retained original IDs below.
	all, e := snapshotWithUseRecords(ctx, tx, record.Source.Scope.ProjectID, false, record.Source.Scope.BranchID)
	if e != nil {
		return empty, summary, nil, e
	}
	keepEntities := map[string]bool{record.Source.Selection.Product.EntityID: true}
	keepTakes := map[string]bool{record.Source.Selection.Original.TakeID: true}
	if record.SelectedBackground == nil {
		return empty, summary, nil, productVisualMethodConflict("还未选择真实背景")
	}
	keepTakes[record.SelectedBackground.TakeID] = true
	for _, o := range outputs {
		keepEntities[o.Output.Design.EntityID] = true
		keepTakes[o.Output.PNG.TakeID] = true
	}
	keepDocs := map[string]bool{record.Source.Selection.Identity.DocumentID: true}
	if v := record.Source.Selection.Variant; v != nil {
		keepDocs[v.DocumentID] = true
	}
	filter := func(rows []domain.Row, key string, keep map[string]bool) []domain.Row {
		out := []domain.Row{}
		for _, r := range rows {
			if keep[domain.String(r, key)] {
				out = append(out, r)
			}
		}
		return out
	}
	out := domain.Snapshot{Project: all.Project, Brief: all.Brief, Timeline: all.Timeline, Entities: filter(all.Entities, "id", keepEntities), BoardItems: filter(all.BoardItems, "entityId", keepEntities), Assets: all.Assets, AssetUseRecords: []domain.AssetUseRecord{}, Relations: []domain.Row{}, Takes: []domain.Row{}, Tracks: []domain.Row{}, Clips: []domain.Row{}, Captions: []domain.Row{}, Comments: []domain.Row{}, History: []domain.Row{}, Checkpoints: []domain.Row{}, Reviews: []domain.Row{}, Constraints: []domain.Row{}}
	if len(out.Entities) != len(keepEntities) {
		return empty, summary, nil, productVisualMethodConflict("源工程对象缺失")
	}
	// General project prose and unrelated Brief requirements are not method
	// inputs. The complete frozen Source/Plan is retained in this archive's audit.
	out.Project.Description = ""
	out.Project.Tags = []string{}
	out.Brief = domain.DecodeRow(all.Brief)
	out.Brief["document"] = domain.BriefDocument{SchemaVersion: 1, Facts: []domain.BriefFact{}, Constraints: []domain.GoalConstraint{}, Questions: []domain.OpenQuestion{}, Deliverables: []domain.DeliverableRequirement{}}
	for _, key := range []string{"goal", "audience", "channel", "aspectRatio", "style"} {
		out.Brief[key] = ""
	}
	out.Brief["durationSeconds"] = 0
	out.Brief["deliverables"] = []any{}
	out.EntityDetailDocuments = filter(all.EntityDetailDocuments, "id", keepDocs)
	out.EntityDetailVersions = filter(all.EntityDetailVersions, "documentId", keepDocs)
	out.EntityDetailDecisions = filter(all.EntityDetailDecisions, "documentId", keepDocs)
	for _, v := range out.EntityDetailVersions {
		body, e := detailBody(v)
		if e != nil {
			return empty, summary, nil, e
		}
		if body.SourceTakeID != "" {
			keepTakes[body.SourceTakeID] = true
		}
	}
	out.Takes = filter(all.Takes, "id", keepTakes)
	if len(out.Takes) != len(keepTakes) {
		return empty, summary, nil, productVisualMethodConflict("源工程原件Take缺失")
	}
	for _, t := range out.Takes {
		if !keepEntities[domain.String(t, "entityId")] {
			return empty, summary, nil, productVisualMethodConflict("源工程依赖指向未选择对象")
		}
	}
	// Preserve only constraints belonging to actual retained objects/documents.
	for _, r := range all.Constraints {
		if keepEntities[domain.String(r, "entityId")] {
			if doc, _, ok := detailProtectedField(domain.String(r, "field")); !ok || keepDocs[doc] {
				out.Constraints = append(out.Constraints, r)
			}
		}
	}
	if b := record.Source.Brand; b != nil {
		found := false
		for _, row := range all.BrandKitPins {
			if domain.String(row, "id") != b.PinID {
				continue
			}
			pin, e := brandPin(row)
			if e != nil {
				return empty, summary, nil, e
			}
			for _, v := range pin.Versions {
				if v.RevisionID == b.RevisionID && v.Hash == b.RevisionHash && pin.KitID == b.KitID && reflect.DeepEqual(v.Body, b.Body) && reflect.DeepEqual(v.Assets, b.Assets) {
					projected := domain.DecodeRow(row)
					pin.CurrentRevisionID = v.RevisionID
					pin.Versions = []domain.BrandPinnedVersion{v}
					pin.SourceAudit = true
					projected["document"] = pin
					out.BrandKitPins = []domain.Row{projected}
					found = true
					break
				}
			}
		}
		if !found {
			return empty, summary, nil, productVisualMethodConflict("固定品牌版本的原件记录缺失")
		}
	}
	out, summary, e = DeliverySourceProject(out)
	if e != nil {
		return empty, summary, nil, e
	}
	wantedAssets := map[string]bool{}
	ids := []domain.AssetUseIdentity{}
	for _, a := range out.Assets {
		wantedAssets[domain.String(a, "id")] = true
		ids = append(ids, domain.AssetUseIdentity{AssetID: domain.String(a, "id"), SHA256: domain.String(a, "sha256"), Size: int64(domain.Number(a, "size"))})
	}
	out.AssetMetadata = filter(all.AssetMetadata, "assetId", wantedAssets)
	out.AssetUseRecords, e = LoadAssetUseRecords(ctx, tx, p, record.Source.Scope.ProjectID, ids, false)
	if e != nil {
		return empty, summary, nil, e
	}
	if _, e = ValidateArchiveGraph(out); e != nil {
		return empty, summary, nil, e
	}
	raw, e := json.Marshal(out)
	if e != nil {
		return empty, summary, nil, e
	}
	summary.SnapshotSHA256 = Hash(string(raw))
	summary.UseRecordsDigest = deliveryUseHash(out.AssetUseRecords)
	audit := domain.Row{"kind": "orafo-product-visual-fixed-projection", "schemaVersion": 1, "invocationId": record.InvocationID, "source": record.Source, "plan": record.Plan, "outputs": outputs, "snapshotSha256": summary.SnapshotSHA256, "projection": "Only the selected product, saved artboards, original assets and relevant detail history. Fixed Brand revision is the exported head, not the current project's head.", "omitted": "Unrelated objects and timeline, general project prose, unrelated Brief requirements and review history.", "approvalPolicy": "Historical human checks remain evidence; import establishes a new lineage and no new approval."}
	return out, summary, audit, nil
}
