package data

import (
	"context"
	"orafo/internal/domain"
	"strings"
	"unicode/utf8"
)

type scriptFileProofKey struct{}

// Bytes are supplied only by the authenticated asset-resolving HTTP adapter.
// Every normal Execute path, including tools and generic commands, lacks proof.
func (s *Store) ExecuteScriptImport(ctx context.Context, p Principal, c domain.Command, body []byte) (domain.Result, error) {
	return s.Execute(context.WithValue(ctx, scriptFileProofKey{}, body), p, c)
}

func (x *commandTx) importScriptFile() error {
	r, e := payload(x.c, "id", "entityId", "sourceAssetId", "mode", "title", "confirmed", "sourceSha256")
	if e != nil {
		return e
	}
	body, ok := x.ctx.Value(scriptFileProofKey{}).([]byte)
	if !ok {
		return domain.E("file_verification_required", "请从文稿文件导入入口校验原件后提交")
	}
	id, entityID := domain.String(r, "id"), domain.String(r, "entityId")
	if !domain.ValidID(id) || !domain.ValidID(entityID) || r["confirmed"] != true {
		return domain.E("invalid_argument", "需明确确认预览、保存位置和新稿身份")
	}
	if e = x.scoped(entityID); e != nil {
		return e
	}
	asset, e := x.load("asset", domain.String(r, "sourceAssetId"), false)
	if e != nil {
		return e
	}
	if domain.String(asset, "sha256") != domain.ScriptHash(string(body)) || domain.Number(asset, "size") != float64(len(body)) || domain.String(r, "sourceSha256") != domain.String(asset, "sha256") {
		return domain.E("checksum_mismatch", "原文件校验值与已核对的文件不一致")
	}
	preview, e := domain.DecodeScriptFile(body, domain.String(asset, "name"), id)
	if e != nil {
		return e
	}
	preview.Source.AssetID = domain.String(asset, "id")
	mode := domain.String(r, "mode")
	var entity domain.Row
	if mode == "initialize" {
		entity, e = x.load("entity", entityID, true)
		if e != nil {
			return e
		}
		if entity["type"] != "script" || domain.String(entity, "content") != "" || asRow(entity["properties"])["richText"] != nil {
			return domain.E("script_not_empty", "当前稿已有正文或原富文本。保留原件与预览，请新建独立剧本")
		}
		var exists bool
		if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM script_documents WHERE entity_id=$1)`, entityID).Scan(&exists); e != nil {
			return e
		}
		if exists {
			return domain.E("already_exists", "当前稿已有结构化修订，请新建独立剧本")
		}
	} else if mode == "new" {
		if base, ok := x.c.ExpectedRevisions[entityID]; !ok || base != 0 {
			return domain.E("revision_required", "新文稿需明确预期不存在")
		}
		title := strings.TrimSpace(domain.String(r, "title"))
		if title == "" || utf8.RuneCountInString(title) > 200 {
			return domain.E("invalid_argument", "新剧本名称需为1至200字")
		}
		var exists bool
		if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1)`, entityID).Scan(&exists); e != nil {
			return e
		}
		if exists {
			return domain.E("already_exists", "此新稿身份已存在，不能覆盖")
		}
		if e = x.insert("entity", domain.Row{"id": entityID, "type": "script", "title": title, "content": domain.ScriptText(preview.Document)}); e != nil {
			return e
		}
		if e = x.placeImportedEntity(entityID); e != nil {
			return e
		}
		entity = domain.Row{"id": entityID, "revision": 1}
	} else {
		return domain.E("invalid_argument", "导入只能初始化空稿或新建独立剧本")
	}
	original := domain.ScriptOriginal{EntityRevision: int64(domain.Number(entity, "revision")), Content: preview.Text, SHA256: domain.ScriptHash(preview.Text), Source: &preview.Source}
	if e = x.insert("scriptDocument", domain.Row{"id": id, "entity_id": entityID, "original_document": asRow(original), "document": asRow(preview.Document)}); e != nil {
		return e
	}
	if mode == "initialize" {
		return x.update("entity", entity, domain.Row{"content": domain.ScriptText(preview.Document)})
	}
	return nil
}
