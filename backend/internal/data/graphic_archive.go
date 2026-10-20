package data

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"orafo/internal/domain"
	"strings"
)

// Archives preserve unresolved anchors verbatim. Only a resolved anchor is
// eligible for V6 rendering; importing never guesses a replacement usage.
func validateArchiveGraphics(snap domain.Snapshot) error {
	for _, row := range snap.Clips {
		if domain.String(row, "kind") != "graphic" {
			if row["graphic"] != nil {
				return domain.E("invalid_archive", "普通片段不能附带动态包装")
			}
			continue
		}
		if e := validateGraphicSnapshot(snap, row, false); e != nil {
			return e
		}
	}
	return nil
}

func graphicArchiveDocument(v any) (domain.DesignDocumentV1, error) {
	var d domain.DesignDocumentV1
	b, e := json.Marshal(v)
	if e == nil {
		e = json.Unmarshal(b, &d)
	}
	return d, e
}

// Original entity heads are imported unchanged. When the clip pins a different
// historical document, materialize that exact document as a separate editable
// design. Its new local revision 1 is truthful and does not impersonate the head.
// The original IDs/revisions/document remain in project_imports.source_snapshot.
func (x *commandTx) importGraphicClips(snap domain.Snapshot, ids map[string]string, warnings *[]string) error {
	materialized := map[string]string{}
	for _, row := range snap.Clips {
		if domain.String(row, "kind") != "graphic" {
			continue
		}
		original, e := domain.GraphicClipFrom(row["graphic"])
		if e != nil || original == nil {
			return domain.E("invalid_archive", "包装文档无效")
		}
		g := *original
		doc, e := graphicArchiveDocument(remapArchive(graphicRow(g.Design.Document), ids))
		if e != nil {
			return e
		}
		entityID := ids[g.Design.EntityID]
		var head domain.Row
		for _, r := range snap.Entities {
			if domain.String(r, "id") == g.Design.EntityID {
				head = r
				break
			}
		}
		headDoc, headError := graphicArchiveDocument(head["properties"])
		historical := headError != nil || domain.RenderDigest(headDoc) != original.Design.DocumentDigest
		if historical {
			key := original.Design.EntityID + ":" + fmt.Sprint(original.Design.Revision) + ":" + original.Design.DocumentDigest
			entityID = materialized[key]
			if entityID == "" {
				entityID = uuid.NewSHA1(uuid.MustParse(x.c.CommandID), []byte("graphic-frozen-design:"+key)).String()
				properties := graphicRow(doc)
				if e = domain.ValidateEntityProperties("design", properties); e != nil {
					return e
				}
				content := fmt.Sprintf("源工程固定包装：原设计 %s，第 %d 版，原文档摘要 %s。原设计当前版本已独立保留。", original.Design.EntityID, original.Design.Revision, original.Design.DocumentDigest)
				if e = x.insert("entity", domain.Row{"id": entityID, "type": "design", "title": domain.String(head, "title") + " · 包装固定版", "content": content, "properties": properties}); e != nil {
					return e
				}
				x.c.Scope.EntityIDs = append(x.c.Scope.EntityIDs, entityID)
				if e = x.propertyRefs(entityID, properties); e != nil {
					return e
				}
				boardID := uuid.NewSHA1(uuid.MustParse(x.c.CommandID), []byte("graphic-frozen-board:"+key)).String()
				if e = x.insert("boardItem", domain.Row{"id": boardID, "board_id": x.project["board_id"], "entity_id": entityID, "x": 0, "y": 0}); e != nil {
					return e
				}
				materialized[key] = entityID
				*warnings = append(*warnings, "动态包装固定的历史设计已保留为独立可编辑设计；原设计当前版本也已保留。")
			}
		}
		g.Design = domain.GraphicDesignReferenceV1{EntityID: entityID, Revision: 1, Document: doc, DocumentDigest: domain.RenderDigest(doc)}
		// Only active bindings receive local identity/revision mapping. A previous
		// source on an explicit absolute anchor is historical evidence, not a target.
		if g.Anchor.Source != nil {
			raw := remapArchive(graphicRow(*g.Anchor.Source), ids)
			var anchor domain.GraphicSourceAnchorV1
			if e = json.Unmarshal(marshalJSON(raw), &anchor); e != nil {
				return e
			}
			if ids[original.Anchor.Source.TranscriptID] != "" {
				anchor.TranscriptRevision = 1
			}
			if ids[original.Anchor.Source.UsageID] != "" {
				anchor.UsageRevision = 1
			}
			g.Anchor = domain.GraphicAnchorV1{Source: &anchor}
			source, usage, e := x.graphicSource(g.Anchor)
			if e != nil {
				return e
			}
			resolved := domain.ResolveGraphicAnchorV1(g.Anchor, source, usage)
			if original.Resolution.State == "resolved" {
				if resolved.State != "resolved" || resolved.StartTick != original.Resolution.StartTick {
					return domain.E("invalid_archive", "已核对包装的对白使用位置无法原样回开")
				}
				g.Resolution = resolved
			}
		}
		if e = g.Validate(); e != nil {
			return e
		}
		out := archiveSQL(domain.DecodeRow(remapArchive(archivePick(row, "id", "timelineId", "trackId", "startTick", "durationTick"), ids)))
		out["entity_id"], out["take_id"], out["kind"], out["source_in_tick"], out["source_timebase"], out["timebase"], out["playback_rate"], out["volume"] = entityID, nil, "graphic", 0, 1000, 1000, domain.Row{"numerator": 1, "denominator": 1}, 0
		out["visual"], out["picture_motion"], out["audio_fades"], out["graphic"] = nil, nil, nil, graphicRow(g)
		if e = x.insert("clip", out); e != nil {
			return e
		}
	}
	return x.guardBrandLayers()
}

func graphicArchiveImageReferences(snap domain.Snapshot, g *domain.GraphicClipV1) error {
	for _, l := range g.Design.Document.Elements {
		if l.AssetID == nil {
			continue
		}
		found := false
		for _, a := range snap.Assets {
			if domain.String(a, "id") == *l.AssetID {
				found = strings.HasPrefix(domain.String(a, "mimeType"), "image/") && domain.String(a, "projectId") == snap.Project.ID
				break
			}
		}
		if !found {
			return domain.E("invalid_archive", "包装固定图层引用的图片原件缺失或不属于此源工程")
		}
	}
	return nil
}
