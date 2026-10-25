package data

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type StorageFilesInput struct {
	Limit                       int
	Cursor, Media, Query, Order string
}
type StorageFile struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	MIME          string    `json:"mimeType"`
	Size          int64     `json:"size"`
	CreatedAt     time.Time `json:"createdAt"`
	ProjectID     string    `json:"projectId"`
	ProjectName   string    `json:"projectName"`
	ProjectStatus string    `json:"projectStatus"`
}
type storageCursor struct {
	Scope     string    `json:"scope"`
	ID        string    `json:"id"`
	Size      int64     `json:"size"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

func storageInput(in StorageFilesInput) (StorageFilesInput, error) {
	if in.Limit == 0 {
		in.Limit = 50
	}
	if in.Media == "" {
		in.Media = "all"
	}
	if in.Order == "" {
		in.Order = "size"
	}
	in.Query = strings.TrimSpace(in.Query)
	if in.Limit < 1 || in.Limit > 100 || len(in.Query) > 256 || len(in.Cursor) > 8192 || strings.ContainsRune(in.Query, 0) || !utf8.ValidString(in.Query) {
		return in, domain.E("invalid_argument", "存储列表参数超出范围")
	}
	if !map[string]bool{"all": true, "image": true, "video": true, "audio": true, "text": true, "other": true}[in.Media] || !map[string]bool{"size": true, "name": true, "newest": true}[in.Order] {
		return in, domain.E("invalid_argument", "存储列表分类或排序无效")
	}
	return in, nil
}
func storageScope(p Principal, in StorageFilesInput) string {
	b, _ := json.Marshal([]string{p.WorkspaceID, p.UserID, in.Media, in.Query, in.Order})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func storageDecodeCursor(raw, scope string) (storageCursor, error) {
	var c storageCursor
	if raw == "" {
		return c, nil
	}
	b, e := base64.RawURLEncoding.DecodeString(raw)
	if e != nil || json.Unmarshal(b, &c) != nil || c.Scope != scope || !domain.ValidID(c.ID) || c.Size < 1 || c.CreatedAt.IsZero() || len(c.Name) > 4096 || strings.ContainsRune(c.Name, 0) {
		return c, domain.E("invalid_argument", "存储列表游标无效，请重新读取")
	}
	return c, nil
}

// StorageFiles lists registered workspace originals, not take projections or
// physical disk blocks. Its authorization matches Asset: active membership.
// A read-only repeatable-read snapshot makes totals and this page comparable.
func (s *Store) StorageFiles(ctx context.Context, p Principal, input StorageFilesInput) (domain.Row, error) {
	in, e := storageInput(input)
	if e != nil {
		return nil, e
	}
	scope := storageScope(p, in)
	c, e := storageDecodeCursor(in.Cursor, scope)
	if e != nil {
		return nil, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	var authorized bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL)`, p.WorkspaceID, p.UserID).Scan(&authorized); e != nil {
		return nil, e
	}
	if !authorized {
		return nil, domain.E("forbidden", "当前账户无权读取工作室存储")
	}
	capacity, e := capacityTx(ctx, tx, p.WorkspaceID)
	if e != nil {
		return nil, e
	}
	var used, reserved, count int64
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT COALESCE(sum(size),0),count(*),now(),COALESCE((SELECT sum(size) FROM upload_sessions WHERE workspace_id=$1 AND state IN ('uploading','checking') AND expires_at>now()),0) FROM assets WHERE workspace_id=$1`, p.WorkspaceID).Scan(&used, &count, &at, &reserved); e != nil {
		return nil, e
	}
	archiveReserved, e := archiveReservedTx(ctx, tx, p.WorkspaceID)
	if e != nil {
		return nil, e
	}
	reserved += archiveReserved
	// Author-only operation identifiers; other members see the aggregate hold.
	pending := []domain.Row{}
	pendingRows, e := tx.Query(ctx, `SELECT operation_key,name,state,reserved_bytes,updated_at FROM archive_import_operations WHERE workspace_id=$1 AND actor_id=$2 AND state<>'committed' ORDER BY updated_at DESC LIMIT 50`, p.WorkspaceID, p.UserID)
	if e != nil {
		return nil, e
	}
	for pendingRows.Next() {
		var operation, name, state string
		var size int64
		var updated time.Time
		if e = pendingRows.Scan(&operation, &name, &state, &size, &updated); e != nil {
			pendingRows.Close()
			return nil, e
		}
		pending = append(pending, domain.Row{"operationId": operation, "name": name, "state": state, "reservedBytes": size, "updatedAt": updated})
	}
	e = pendingRows.Err()
	pendingRows.Close()
	if e != nil {
		return nil, e
	}
	// Use literal substring search so percent/underscore in a filename are not
	// accidentally interpreted as SQL wildcard syntax.
	base := ` FROM assets a JOIN projects p ON p.id=a.project_id AND p.workspace_id=a.workspace_id WHERE a.workspace_id=$1 AND ($2='all' OR CASE WHEN a.mime_type LIKE 'image/%' THEN 'image' WHEN a.mime_type LIKE 'video/%' THEN 'video' WHEN a.mime_type LIKE 'audio/%' THEN 'audio' WHEN a.mime_type LIKE 'text/%' THEN 'text' ELSE 'other' END=$2) AND ($3='' OR strpos(lower(a.name),lower($3))>0)`
	args := []any{p.WorkspaceID, in.Media, in.Query}
	var filteredCount, filteredBytes int64
	if e = tx.QueryRow(ctx, `SELECT count(*),COALESCE(sum(a.size),0)`+base, args...).Scan(&filteredCount, &filteredBytes); e != nil {
		return nil, e
	}
	order := "a.size DESC,a.id DESC"
	if in.Order == "newest" {
		order = "a.created_at DESC,a.id DESC"
	}
	if in.Order == "name" {
		order = "a.name COLLATE \"C\" ASC,a.id ASC"
	}
	if in.Cursor != "" {
		args = append(args, c.ID)
		switch in.Order {
		case "size":
			args = append(args, c.Size)
			base += ` AND (a.size,a.id)<($5::bigint,$4::uuid)`
		case "newest":
			args = append(args, c.CreatedAt)
			base += ` AND (a.created_at,a.id)<($5::timestamptz,$4::uuid)`
		case "name":
			args = append(args, c.Name)
			base += ` AND (a.name COLLATE "C",a.id)>($5::text COLLATE "C",$4::uuid)`
		}
	}
	args = append(args, in.Limit+1)
	rows, e := tx.Query(ctx, `SELECT a.id::text,a.name,a.mime_type,a.size,a.created_at,p.id::text,p.name,p.status`+base+` ORDER BY `+order+fmt.Sprintf(" LIMIT $%d", len(args)), args...)
	if e != nil {
		return nil, e
	}
	items := make([]StorageFile, 0, in.Limit+1)
	for rows.Next() {
		var f StorageFile
		if e = rows.Scan(&f.ID, &f.Name, &f.MIME, &f.Size, &f.CreatedAt, &f.ProjectID, &f.ProjectName, &f.ProjectStatus); e != nil {
			rows.Close()
			return nil, e
		}
		items = append(items, f)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	next := ""
	if len(items) > in.Limit {
		items = items[:in.Limit]
		last := items[len(items)-1]
		b, _ := json.Marshal(storageCursor{Scope: scope, ID: last.ID, Size: last.Size, Name: last.Name, CreatedAt: last.CreatedAt})
		next = base64.RawURLEncoding.EncodeToString(b)
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return domain.Row{"items": items, "nextCursor": next, "archiveImports": pending, "archiveImportsCoverage": "current_author_latest_50", "scope": domain.Row{"workspaceId": p.WorkspaceID, "includesArchived": true, "kind": "registered_originals"}, "summary": domain.Row{"usedBytes": used, "reservedBytes": reserved, "archiveReservedBytes": archiveReserved, "limitBytes": capacity.StorageBytesEffective, "fileCount": count, "asOf": at}, "filtered": domain.Row{"count": filteredCount, "bytes": filteredBytes}, "coverage": domain.Row{"complete": next == "", "pageSnapshotOnly": true}}, nil
}
