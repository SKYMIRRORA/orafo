package data

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// ComicRenderMaterial is a read-only projection of the original authoring
// objects. It is neither a new editable head nor a human approval.
type ComicRenderMaterial struct {
	Source   domain.ComicRenderSourceV1
	Snapshot domain.Snapshot
	Summary  domain.DeliverySourceSummary
	Audit    domain.Row
}

func comicSourceConflict(message string) error { return domain.E("comic_source_changed", message) }

// ResolveComicRenderMaterial reads one consistent original branch. The final
// CheckProject deliberately uses a fresh connection after the read transaction.
func (s *Store) ResolveComicRenderMaterial(ctx context.Context, p Principal, project, branch, page string) (ComicRenderMaterial, error) {
	var out ComicRenderMaterial
	if !domain.ValidID(project) || !domain.ValidID(branch) || !domain.ValidID(page) {
		return out, domain.E("invalid_argument", "漫画项目、分支或页面身份无效")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	// This existing authority helper is shared by other read-only domain profiles.
	if e = ProductVisualMethodAuthorityTx(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	all, e := snapshotWithUseRecords(ctx, tx, project, false, branch)
	if e != nil {
		return out, e
	}
	if out.Source, e = domain.CompileComicRenderSource(all, p.UserID, page); e != nil {
		return out, e
	}
	if out.Snapshot, e = comicBookProjection(all, out.Source.Book.EntityID); e != nil {
		return out, e
	}
	if out.Snapshot, out.Summary, e = DeliverySourceProject(out.Snapshot); e != nil {
		return out, e
	}
	ids := []domain.AssetUseIdentity{}
	wanted := map[string]bool{}
	for _, a := range out.Snapshot.Assets {
		id := domain.String(a, "id")
		wanted[id] = true
		ids = append(ids, domain.AssetUseIdentity{AssetID: id, SHA256: domain.String(a, "sha256"), Size: int64(domain.Number(a, "size"))})
	}
	out.Snapshot.AssetMetadata = comicFilterRows(all.AssetMetadata, "assetId", wanted)
	if out.Snapshot.AssetUseRecords, e = LoadAssetUseRecords(ctx, tx, p, project, ids, false); e != nil {
		return out, e
	}
	if _, e = ValidateArchiveGraph(out.Snapshot); e != nil {
		return out, e
	}
	b, e := json.Marshal(out.Snapshot)
	if e != nil {
		return out, e
	}
	out.Summary.SnapshotSHA256 = Hash(string(b))
	out.Summary.UseRecordsDigest = deliveryUseHash(out.Snapshot.AssetUseRecords)
	out.Audit = domain.Row{"schemaVersion": 1, "kind": "orafo-comic-fixed-projection", "source": out.Source, "snapshotSHA256": out.Summary.SnapshotSHA256, "projection": "The selected original Book, all its ordered Pages, shared Panels, declared anchors/Shot dependencies and exact source assets. The page selection only limits the rendered PNG outputs.", "omitted": "Unrelated project objects, timeline, general Brief prose, methods, memory and review history.", "approvalPolicy": "Source evidence and authored geometry are retained. This package declares no new human review or approval."}
	if e = tx.Commit(ctx); e != nil {
		return ComicRenderMaterial{}, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return ComicRenderMaterial{}, e
	}
	return out, nil
}

func comicFilterRows(rows []domain.Row, key string, keep map[string]bool) []domain.Row {
	out := []domain.Row{}
	for _, r := range rows {
		if keep[domain.String(r, key)] {
			out = append(out, r)
		}
	}
	return out
}

// Retain a typed dependency closure, not every item in the project. All source
// rows stay intact; unsupported/dangling graph dependencies fail archive checks.
func comicBookProjection(all domain.Snapshot, book string) (domain.Snapshot, error) {
	em := map[string]domain.Row{}
	tm := map[string]domain.Row{}
	for _, r := range all.Entities {
		em[domain.String(r, "id")] = r
	}
	for _, r := range all.Takes {
		tm[domain.String(r, "id")] = r
	}
	keep := map[string]bool{}
	takes := map[string]bool{}
	docs := map[string]bool{}
	queue := []string{book}
	addEntity := func(id string) {
		if id != "" && !keep[id] {
			queue = append(queue, id)
		}
	}
	addTake := func(id string) error {
		if id == "" {
			return nil
		}
		r := tm[id]
		if r == nil {
			return comicSourceConflict("漫画依赖的原Take缺失")
		}
		takes[id] = true
		addEntity(domain.String(r, "entityId"))
		return nil
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if keep[id] {
			continue
		}
		r := em[id]
		if r == nil {
			return domain.Snapshot{}, comicSourceConflict("漫画依赖对象缺失")
		}
		keep[id] = true
		if len(keep) > 1024 {
			return domain.Snapshot{}, domain.E("comic_source_limit", "漫画源工程超过1024个对象上限")
		}
		props, isComic, e := domain.ComicPropertiesFrom(r["properties"])
		if e != nil {
			return domain.Snapshot{}, e
		}
		if isComic {
			if b := props.Comic.Book; b != nil {
				if id != book {
					return domain.Snapshot{}, comicSourceConflict("漫画源工程引用了另一本作品")
				}
				for _, p := range b.PageOrder {
					addEntity(p)
				}
			}
			if p := props.Comic.Page; p != nil {
				if p.BookEntityID != book {
					return domain.Snapshot{}, comicSourceConflict("漫画页不属于所选作品")
				}
			}
			if p := props.Comic.Panel; p != nil {
				addEntity(p.ShotEntityID)
				for _, a := range p.Anchors {
					addEntity(a.SpeakerEntityID)
					if e = addTake(a.Source.TakeID); e != nil {
						return domain.Snapshot{}, e
					}
				}
			}
			for _, l := range props.Elements {
				if l.Placement != nil && !l.Placement.Empty {
					addEntity(l.Placement.SourceEntityID)
				}
				if l.ImageSource != nil {
					if e = addTake(l.ImageSource.TakeID); e != nil {
						return domain.Snapshot{}, e
					}
				}
			}
		} else {
			// Plain visual source owners use the original limited entity schema.
			// Other document families require an explicit closure adapter.
			kind := domain.String(r, "type")
			if kind != "character" && kind != "shot" && kind != "image" && kind != "location" && kind != "prop" && kind != "product" && kind != "reference" {
				return domain.Snapshot{}, domain.E("comic_source_unsupported", "漫画源工程包含尚不支持完整回开的外部文档")
			}
			recipe := domain.DecodeRow(domain.DecodeRow(r["properties"])["editRecipe"])
			if e = addTake(domain.String(recipe, "sourceTakeId")); e != nil {
				return domain.Snapshot{}, e
			}
		}
		if e = addTake(domain.String(r, "selectedTakeId")); e != nil {
			return domain.Snapshot{}, e
		}
		// Actual detail history belongs to the retained source object, not to
		// every character in the project. Its Take dependencies stay explicit.
		for _, d := range all.EntityDetailDocuments {
			if domain.String(d, "entityId") == id {
				docs[domain.String(d, "id")] = true
			}
		}
		for _, v := range all.EntityDetailVersions {
			if docs[domain.String(v, "documentId")] {
				b, e := detailBody(v)
				if e != nil {
					return domain.Snapshot{}, e
				}
				if e = addTake(b.SourceTakeID); e != nil {
					return domain.Snapshot{}, e
				}
			}
		}
	}
	out := domain.Snapshot{Project: all.Project, Brief: domain.DecodeRow(all.Brief), Timeline: all.Timeline, Entities: comicFilterRows(all.Entities, "id", keep), BoardItems: comicFilterRows(all.BoardItems, "entityId", keep), Takes: comicFilterRows(all.Takes, "id", takes), Assets: all.Assets, Relations: []domain.Row{}, Tracks: []domain.Row{}, Clips: []domain.Row{}, Captions: []domain.Row{}, History: []domain.Row{}, Reviews: []domain.Row{}, Comments: []domain.Row{}, Checkpoints: []domain.Row{}, Constraints: []domain.Row{}, AssetUseRecords: []domain.AssetUseRecord{}}
	out.Project.Description = ""
	out.Project.Tags = []string{}
	out.Brief["document"] = domain.BriefDocument{SchemaVersion: 1, Facts: []domain.BriefFact{}, Constraints: []domain.GoalConstraint{}, Questions: []domain.OpenQuestion{}, Deliverables: []domain.DeliverableRequirement{}}
	for _, k := range []string{"goal", "audience", "channel", "aspectRatio", "style"} {
		out.Brief[k] = ""
	}
	out.Brief["durationSeconds"] = 0
	out.Brief["deliverables"] = []any{}
	out.EntityDetailDocuments = comicFilterRows(all.EntityDetailDocuments, "id", docs)
	out.EntityDetailVersions = comicFilterRows(all.EntityDetailVersions, "documentId", docs)
	out.EntityDetailDecisions = comicFilterRows(all.EntityDetailDecisions, "documentId", docs)
	for _, r := range all.Constraints {
		if keep[domain.String(r, "entityId")] {
			if doc, _, detail := detailProtectedField(domain.String(r, "field")); detail && !docs[doc] {
				return domain.Snapshot{}, domain.E("comic_source_unsupported", "原对象的受保护资料缺少完整原件，不能丢弃保护后打包")
			}
			out.Constraints = append(out.Constraints, r)
		}
	}
	return out, nil
}
