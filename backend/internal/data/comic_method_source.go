package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
)

// The same resolver is used by preview, admission, Attempt fencing and adoption.
func ResolveComicMethodSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, in domain.ComicMethodSourceSelectionV1) (domain.ComicMethodSourceV1, error) {
	out := domain.ComicMethodSourceV1{Selection: in, Blocks: []domain.ScriptBlock{}}
	if e := in.Validate(); e != nil {
		return out, e
	}
	if e := comicMethodAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	row, e := one(ctx, tx, "creative_entities", in.EntityID, project, false)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("comic_source_changed", "原故事文稿已经移除或范围发生变化")
	}
	if e != nil {
		return out, e
	}
	if domain.String(row, "workspace_id") != p.WorkspaceID || domain.String(row, "branch_id") != branch {
		return out, domain.E("scope_mismatch", "原文稿不在当前分支")
	}
	out.Title = domain.String(row, "title")
	out.EntityRevision = int64(domain.Number(row, "revision"))
	if in.Kind == "entity-content" {
		if domain.String(row, "type") != "note" && domain.String(row, "type") != "text" && domain.String(row, "type") != "script" {
			return out, domain.E("comic_source_invalid", "此对象不是普通故事文稿")
		}
		var structured bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM script_documents WHERE entity_id=$1)`, in.EntityID).Scan(&structured); e != nil {
			return out, e
		}
		if structured || asRow(row["properties"])["richText"] != nil || out.EntityRevision != in.Revision {
			return out, domain.E("comic_source_changed", "请使用实际结构化剧本原件或当前文稿修订")
		}
		out.Text = domain.String(row, "content")
		if domain.ScriptHash(out.Text) != in.ContentSHA256 {
			return out, domain.E("comic_source_changed", "原故事正文已变化")
		}
	} else {
		docRow, e := one(ctx, tx, "script_documents", in.ResourceID, project, false)
		if errors.Is(e, pgx.ErrNoRows) {
			return out, domain.E("comic_source_changed", "原剧本文档已经移除或范围发生变化")
		}
		if e != nil {
			return out, e
		}
		if domain.String(docRow, "branch_id") != branch || domain.String(docRow, "entity_id") != in.EntityID || int64(domain.Number(docRow, "revision")) != in.Revision {
			return out, domain.E("comic_source_changed", "原剧本身份或修订已变化")
		}
		doc, e := decodeScript(docRow)
		if e != nil {
			return out, e
		}
		raw, _ := json.Marshal(doc)
		if domain.ScriptHash(string(raw)) != in.ContentSHA256 {
			return out, domain.E("comic_source_changed", "原剧本文档摘要不同")
		}
		out.Blocks = doc.Blocks
		parts := []string{}
		for _, b := range doc.Blocks {
			parts = append(parts, b.Text)
		}
		out.Text = strings.Join(parts, "\n")
	}
	if strings.TrimSpace(out.Text) == "" || len([]rune(out.Text)) > 16000 {
		return out, domain.E("comic_source_invalid", "故事正文需为1至16000个Unicode字符；未截断原稿")
	}
	out.Digest = domain.ComicMethodHash(out)
	return out, nil
}

func comicMethodAccess(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, write bool) error {
	for _, id := range []string{p.UserID, p.WorkspaceID, project, branch} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("comic_source_invalid", "原故事范围无效")
		}
	}
	if _, e := collaborationAccess(ctx, tx, p, project, write, write); e != nil {
		return e
	}
	_, e := branchRow(ctx, tx, project, branch)
	return e
}

func (s *Store) PreviewComicMethodSource(ctx context.Context, p Principal, project string, in domain.ComicMethodSourcePreviewRequestV1) (domain.ComicMethodSourceV1, error) {
	var out domain.ComicMethodSourceV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = comicMethodAccess(ctx, tx, p, project, in.BranchID, false); e != nil {
		return out, e
	}
	selection := domain.ComicMethodSourceSelectionV1{Kind: in.Kind, EntityID: in.EntityID, ResourceID: in.ResourceID}
	if in.Kind == "entity-content" {
		row, e := one(ctx, tx, "creative_entities", in.EntityID, project, false)
		if errors.Is(e, pgx.ErrNoRows) {
			return out, domain.E("comic_source_changed", "当前项目没有此原文稿")
		}
		if e != nil {
			return out, e
		}
		selection.Revision = int64(domain.Number(row, "revision"))
		selection.ContentSHA256 = domain.ScriptHash(domain.String(row, "content"))
	} else {
		row, e := one(ctx, tx, "script_documents", in.ResourceID, project, false)
		if errors.Is(e, pgx.ErrNoRows) {
			return out, domain.E("comic_source_changed", "当前项目没有此原剧本文档")
		}
		if e != nil {
			return out, e
		}
		doc, e := decodeScript(row)
		if e != nil {
			return out, e
		}
		raw, e := json.Marshal(doc)
		if e != nil {
			return out, e
		}
		selection.Revision = int64(domain.Number(row, "revision"))
		selection.ContentSHA256 = domain.ScriptHash(string(raw))
	}
	out, e = ResolveComicMethodSourceTx(ctx, tx, p, project, in.BranchID, selection)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return domain.ComicMethodSourceV1{}, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return domain.ComicMethodSourceV1{}, e
	}
	return out, nil
}
