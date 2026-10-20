package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Called under the original Production -> project/member authority lock order.
// All active includes must be accounted for, including unconfirmed/unsupported
// ones; choosing zero never silently degrades a referenced object to text-only.
func resolveStoryReferenceSetTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, target string, choice domain.StoryReferenceSelectionV1) (domain.StoryReferenceSetV1, error) {
	out := domain.StoryReferenceSetV1{SchemaVersion: 1, Images: []domain.StoryReferenceImageV1{}}
	if e := choice.Validate(); e != nil {
		return out, e
	}
	selected := map[string]bool{}
	for _, b := range choice.Bindings {
		selected[b.ID] = true
	}
	rows, e := tx.Query(ctx, `SELECT id::text FROM reference_bindings WHERE project_id=$1 AND branch_id=$2 AND spec->>'targetEntityId'=$3 AND spec->>'polarity'='include' AND spec->>'status' IN ('confirmed','proposed')`, project, branch, target)
	if e != nil {
		return out, e
	}
	active := map[string]bool{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return out, e
		}
		active[id] = true
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(active) != len(selected) {
		return out, domain.E("story_reference_invalid", "本次必须明确消费全部有效正向参考；请先处理未确认或超出三份的参考。")
	}
	for id := range active {
		if !selected[id] {
			return out, domain.E("story_reference_invalid", "当前对象还有未纳入本次顺序的有效参考。")
		}
	}
	sources := map[string]bool{}
	for i, b := range choice.Bindings {
		row, e := filmRow(ctx, tx, "reference_bindings", b.ID, project, branch)
		if e != nil {
			return out, e
		}
		if int64(domain.Number(row, "revision")) != b.Revision {
			return out, filmChanged("参考绑定版本已变化")
		}
		var spec domain.ReferenceSpec
		if e = strictValue(row["spec"], &spec); e != nil {
			return out, e
		}
		if spec.TargetEntityID != target || spec.VersionPolicy != "fixed" || spec.Status != "confirmed" || spec.Polarity != "include" || spec.Range.Kind != "whole" || spec.TakeID == "" || !in(spec.Role, "identity", "scene", "object") || sources[spec.SourceEntityID] {
			return out, domain.E("story_reference_invalid", "仅支持每个主体一份已确认固定整图，人物/场景/道具用途不能混用或重复。")
		}
		sources[spec.SourceEntityID] = true
		snapshot := asRow(row["source_snapshot"])
		asset := asRow(snapshot["asset"])
		x := domain.FrozenFilmImageV1{BindingID: b.ID, BindingRevision: b.Revision, Role: spec.Role, VersionPolicy: "fixed", SourceEntityID: spec.SourceEntityID, SourceEntityRevision: int64(domain.Number(snapshot, "entityRevision")), TakeID: spec.TakeID, TakeRevision: int64(domain.Number(snapshot, "takeRevision")), AssetID: domain.String(asset, "id"), SHA256: domain.String(asset, "sha256"), MIME: domain.String(asset, "mimeType"), Size: int64(domain.Number(asset, "size")), Width: int(domain.Number(asset, "width")), Height: int(domain.Number(asset, "height"))}
		var hash, mime, kind string
		var size int64
		var w, h int
		e = tx.QueryRow(ctx, `SELECT a.sha256,a.mime_type,a.size,a.width,a.height,e.type FROM assets a JOIN takes t ON t.asset_id=a.id JOIN creative_entities e ON e.id=t.entity_id WHERE a.id=$1 AND t.id=$2 AND e.id=$3 AND a.workspace_id=$4 AND a.project_id=$5 AND t.project_id=$5 AND e.project_id=$5 AND t.branch_id=$6 AND e.branch_id=$6`, x.AssetID, x.TakeID, x.SourceEntityID, p.WorkspaceID, project, branch).Scan(&hash, &mime, &size, &w, &h, &kind)
		if e != nil {
			return out, e
		}
		x.SourceEntityType = kind
		expected := map[string]string{"character": "identity", "location": "scene", "prop": "object"}[kind]
		if expected == "" || expected != x.Role || !in(mime, "image/png", "image/jpeg") || x.SHA256 != hash || x.MIME != mime || x.Size != size || x.Width != w || x.Height != h || x.SourceEntityRevision < 1 || x.TakeRevision < 1 || size < 1 || size > 10_000_000 || w <= 14 || h <= 14 || int64(w)*int64(h) > 36_000_000 {
			return out, filmChanged("固定参考的主体类型、原件或尺寸无法核对")
		}
		out.Images = append(out.Images, domain.StoryReferenceImageV1{Index: i + 1, Image: x, SubmittedSHA256: hash})
	}
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
