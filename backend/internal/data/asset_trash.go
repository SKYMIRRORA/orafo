package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type AssetTrashInput struct {
	RequestID        string `json:"requestId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	Action           string `json:"action"`
}
type AssetTrashState struct {
	AssetID   string     `json:"assetId"`
	Trashed   bool       `json:"trashed"`
	Revision  int64      `json:"revision"`
	UpdatedAt *time.Time `json:"updatedAt"`
	RequestID string     `json:"requestId,omitempty"`
}

func (s *Store) AssetTrashState(ctx context.Context, p Principal, id string) (AssetTrashState, error) {
	out := AssetTrashState{AssetID: id}
	if !domain.ValidID(id) {
		return out, domain.E("invalid_argument", "原件身份无效")
	}
	e := s.Pool.QueryRow(ctx, `SELECT COALESCE(t.trashed,false),COALESCE(t.revision,0),t.updated_at FROM assets a JOIN memberships m ON m.workspace_id=a.workspace_id AND m.user_id=$3 AND m.disabled_at IS NULL LEFT JOIN asset_trash t ON t.asset_id=a.id WHERE a.id=$1 AND a.workspace_id=$2`, id, p.WorkspaceID, p.UserID).Scan(&out.Trashed, &out.Revision, &out.UpdatedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "原件不存在或无权访问")
	}
	return out, e
}
func (s *Store) AssetTrashReceipt(ctx context.Context, p Principal, request string) (AssetTrashState, error) {
	var out AssetTrashState
	var raw []byte
	if !domain.ValidID(request) {
		return out, domain.E("invalid_argument", "请求身份无效")
	}
	e := s.Pool.QueryRow(ctx, `SELECT r.result FROM asset_trash_requests r JOIN memberships m ON m.workspace_id=r.workspace_id AND m.user_id=r.user_id AND m.disabled_at IS NULL WHERE r.workspace_id=$1 AND r.user_id=$2 AND r.request_id=$3`, p.WorkspaceID, p.UserID, request).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "原请求尚无已确认回执")
	}
	if e != nil {
		return out, e
	}
	e = json.Unmarshal(raw, &out)
	return out, e
}

func (s *Store) AssetTrashList(ctx context.Context, p Principal, after string, limit int) (domain.Row, error) {
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 100 || (after != "" && !domain.ValidID(after)) {
		return nil, domain.E("invalid_argument", "回收站分页参数无效")
	}
	var member bool
	if e := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL)`, p.WorkspaceID, p.UserID).Scan(&member); e != nil {
		return nil, e
	}
	if !member {
		return nil, domain.E("forbidden", "当前账户无权查看工作室回收站")
	}
	rows, e := s.Pool.Query(ctx, `SELECT a.id::text,a.name,a.mime_type,a.size,a.project_id::text,p.name,p.status,t.revision,t.updated_at FROM asset_trash t JOIN assets a ON a.id=t.asset_id AND a.workspace_id=t.workspace_id JOIN projects p ON p.id=a.project_id AND p.workspace_id=a.workspace_id WHERE t.workspace_id=$1 AND t.trashed AND ($2='' OR a.id>NULLIF($2,'')::uuid) ORDER BY a.id LIMIT $3`, p.WorkspaceID, after, limit+1)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	items := []domain.Row{}
	for rows.Next() {
		var id, name, mime, project, projectName, status string
		var size, revision int64
		var at time.Time
		if e = rows.Scan(&id, &name, &mime, &size, &project, &projectName, &status, &revision, &at); e != nil {
			return nil, e
		}
		items = append(items, domain.Row{"assetId": id, "name": name, "mimeType": mime, "size": size, "projectId": project, "projectName": projectName, "projectStatus": status, "trashed": true, "revision": revision, "updatedAt": at})
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	next := ""
	if len(items) > limit {
		items = items[:limit]
		next = domain.String(items[len(items)-1], "assetId")
	}
	return domain.Row{"items": items, "nextCursor": next, "workspaceId": p.WorkspaceID, "retainsOriginals": true, "releasesQuota": false}, nil
}

// checkAssetTrashCurrentRefs is a conservative bound on current structured
// sources, not deletion eligibility. History and original bytes remain intact.
func checkAssetTrashCurrentRefs(ctx context.Context, tx pgx.Tx, p Principal, id, project string) error {
	var protected bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM takes t WHERE t.workspace_id=$1 AND t.asset_id=$2 AND (t.selected OR t.status='accepted')) OR EXISTS(SELECT 1 FROM clips c JOIN takes t ON t.id=c.take_id WHERE t.asset_id=$2 AND t.workspace_id=$1) OR EXISTS(SELECT 1 FROM runtime_runs r WHERE r.workspace_id=$1::text AND r.project_id=$3::text AND r.state NOT IN ('succeeded','failed','cancelled'))`, p.WorkspaceID, id, project).Scan(&protected)
	if e != nil {
		return e
	}
	if protected {
		return domain.E("resource_in_use", "原件已采用、进入时间线，或项目仍有活动/结果未知任务，不能移入回收站")
	}
	ids := []string{id}
	rows, e := tx.Query(ctx, `SELECT id::text FROM takes WHERE workspace_id=$1 AND asset_id=$2 LIMIT 2001`, p.WorkspaceID, id)
	if e != nil {
		return e
	}
	for rows.Next() {
		var tid string
		if e = rows.Scan(&tid); e != nil {
			rows.Close()
			return e
		}
		ids = append(ids, tid)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if len(ids) > 2001 {
		return domain.E("dependency_unavailable", "候选关联超出保护检查范围，未移入回收站")
	}
	// Discover actual structured FK pins instead of pretending that a small
	// hand-written usage projection covers every render/method/delivery table.
	rows, e = tx.Query(ctx, `SELECT n.nspname,c.relname,a.attname,cardinality(k.conkey) FROM pg_constraint k JOIN pg_class c ON c.oid=k.conrelid JOIN pg_namespace n ON n.oid=c.relnamespace JOIN pg_attribute a ON a.attrelid=c.oid AND a.attnum=k.conkey[1] WHERE k.contype='f' AND k.confrelid IN ('assets'::regclass,'takes'::regclass) AND n.nspname=current_schema() ORDER BY c.relname,a.attname LIMIT 201`)
	if e != nil {
		return e
	}
	type pin struct {
		schema, table, column string
		columns               int
	}
	pins := []pin{}
	for rows.Next() {
		var v pin
		if e = rows.Scan(&v.schema, &v.table, &v.column, &v.columns); e != nil {
			rows.Close()
			return e
		}
		pins = append(pins, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if len(pins) > 200 {
		return domain.E("dependency_unavailable", "结构化引用目录超出检查范围，未移入回收站")
	}
	for _, v := range pins {
		// Assets automatically own one use-record and metadata row. These rows
		// describe the original rather than consume it and remain unchanged;
		// treating their FK as external usage would reject every original.
		if v.table == "takes" || v.table == "asset_trash" || v.table == "asset_trash_requests" || v.table == "asset_metadata" || v.table == "asset_use_records" || v.table == "source_publication_generations" {
			continue
		}
		if v.columns != 1 {
			return domain.E("dependency_unavailable", "结构化引用存在未支持的复合绑定，未移入回收站")
		}
		query := fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s WHERE %s=ANY($1::uuid[]))`, pgx.Identifier{v.schema, v.table}.Sanitize(), pgx.Identifier{v.column}.Sanitize())
		if e = tx.QueryRow(ctx, query, ids).Scan(&protected); e != nil {
			return e
		}
		if protected {
			return domain.E("resource_in_use", "原件或候选仍有结构化引用，不能移入回收站")
		}
	}
	// Same-workspace current JSON sources can pin an asset/take from another
	// project. Bound records and bytes; partial scans always reject the action.
	sources := []struct{ table, expr, extra string }{{"creative_entities", "properties", ""}, {"clips", "graphic", ""}, {"reference_bindings", "jsonb_build_object('spec',spec,'source',source_snapshot)", ""}, {"transcripts", "source", ""}, {"delivery_drafts", "bindings", ""}, {"runtime_runs", "jsonb_build_object('data',data,'result',result)", " AND state NOT IN ('succeeded','failed','cancelled')"}}
	records, bytes := 0, 0
	for _, source := range sources {
		query := fmt.Sprintf(`SELECT CASE WHEN octet_length(COALESCE((%s)::text,'null'))>1048576 THEN NULL ELSE COALESCE((%s)::text,'null') END FROM %s WHERE workspace_id=$1%s ORDER BY id LIMIT 10001`, source.expr, source.expr, source.table, source.extra)
		rows, e := tx.Query(ctx, query, p.WorkspaceID)
		if e != nil {
			return e
		}
		for rows.Next() {
			var raw *string
			if e = rows.Scan(&raw); e != nil {
				rows.Close()
				return e
			}
			records++
			if raw == nil {
				rows.Close()
				return domain.E("dependency_unavailable", "引用记录过大，无法完整保护检查，未移入回收站")
			}
			bytes += len(*raw)
			if records > 10000 || bytes > 8<<20 {
				rows.Close()
				return domain.E("dependency_unavailable", "引用范围未完整检查，未移入回收站")
			}
			for _, key := range ids {
				if strings.Contains(*raw, key) {
					rows.Close()
					return domain.E("resource_in_use", "原件或候选仍被当前内容引用，不能移入回收站")
				}
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
	}
	return nil
}

func (s *Store) ChangeAssetTrash(ctx context.Context, p Principal, id string, in AssetTrashInput) (AssetTrashState, error) {
	var out AssetTrashState
	if !domain.ValidID(id) || !domain.ValidID(in.RequestID) || in.ExpectedRevision < 0 || (in.Action != "trash" && in.Action != "restore") {
		return out, domain.E("invalid_argument", "回收站请求身份、动作或版本无效")
	}
	if p.TokenScope != "" || (p.Role != "owner" && p.Role != "editor") {
		return out, domain.E("forbidden", "请由所有者或编辑本人登录后管理回收站")
	}
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, e := s.Pool.Begin(bounded)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(context.Background())
	if _, e = tx.Exec(bounded, `SET LOCAL lock_timeout='1500ms'`); e != nil {
		return out, e
	}
	// Serialize the same request across even different originals.
	if _, e = tx.Exec(bounded, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, p.WorkspaceID+":"+p.UserID+":"+in.RequestID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(bounded, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "orafo.upload:workspace:"+p.WorkspaceID); e != nil {
		return out, e
	}
	var project, status, role string
	e = tx.QueryRow(bounded, `SELECT p.id::text,p.status,m.role FROM assets a JOIN projects p ON p.id=a.project_id AND p.workspace_id=a.workspace_id JOIN memberships m ON m.workspace_id=a.workspace_id AND m.user_id=$3 AND m.disabled_at IS NULL WHERE a.id=$1 AND a.workspace_id=$2 FOR UPDATE OF p`, id, p.WorkspaceID, p.UserID).Scan(&project, &status, &role)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "原件不存在或无权访问")
	}
	if e != nil {
		return out, e
	}
	if role != "owner" && role != "editor" {
		return out, domain.E("forbidden", "当前角色不能管理回收站")
	}
	var previousID, action string
	var expected int64
	var receipt []byte
	e = tx.QueryRow(bounded, `SELECT asset_id::text,action,expected_revision,result FROM asset_trash_requests WHERE workspace_id=$1 AND user_id=$2 AND request_id=$3`, p.WorkspaceID, p.UserID, in.RequestID).Scan(&previousID, &action, &expected, &receipt)
	if e == nil {
		if previousID != id || action != in.Action || expected != in.ExpectedRevision {
			return out, domain.E("idempotency_conflict", "原请求身份已用于不同回收站操作")
		}
		e = json.Unmarshal(receipt, &out)
		return out, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if _, e = tx.Exec(bounded, `SELECT id FROM assets WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, id, p.WorkspaceID); e != nil {
		return out, e
	}
	out.AssetID = id
	out.RequestID = in.RequestID
	e = tx.QueryRow(bounded, `SELECT trashed,revision,updated_at FROM asset_trash WHERE asset_id=$1`, id).Scan(&out.Trashed, &out.Revision, &out.UpdatedAt)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if out.Revision != in.ExpectedRevision {
		return out, &domain.Error{Code: "revision_conflict", Message: "原件回收站状态已变化，请重新读取原记录", CurrentRevision: out.Revision}
	}
	if in.Action == "trash" {
		if status != "active" {
			return out, domain.E("project_archived", "请先回原项目核对归档状态")
		}
		if e = checkAssetTrashCurrentRefs(bounded, tx, p, id, project); e != nil {
			return out, e
		}
	}
	out.Trashed = in.Action == "trash"
	out.Revision++
	var at time.Time
	e = tx.QueryRow(bounded, `INSERT INTO asset_trash(asset_id,workspace_id,trashed,revision,updated_by) VALUES($1,$2,$3,$4,$5) ON CONFLICT(asset_id) DO UPDATE SET trashed=EXCLUDED.trashed,revision=EXCLUDED.revision,updated_by=EXCLUDED.updated_by,updated_at=now() RETURNING updated_at`, id, p.WorkspaceID, out.Trashed, out.Revision, p.UserID).Scan(&at)
	if e != nil {
		return out, e
	}
	out.UpdatedAt = &at
	receipt, _ = json.Marshal(out)
	if _, e = tx.Exec(bounded, `INSERT INTO asset_trash_requests(request_id,workspace_id,user_id,asset_id,action,expected_revision,result) VALUES($1,$2,$3,$4,$5,$6,$7)`, in.RequestID, p.WorkspaceID, p.UserID, id, in.Action, in.ExpectedRevision, receipt); e != nil {
		return out, e
	}
	if e = tx.Commit(bounded); e != nil {
		return out, e
	}
	return out, nil
}

// AssetTrashStatuses classifies only the requested originals, avoiding an entire
// workspace recycle-bin scan before opening a paged asset catalogue.
func (s *Store) AssetTrashStatuses(ctx context.Context, p Principal, ids []string) ([]AssetTrashState, error) {
	if len(ids) < 1 || len(ids) > 100 {
		return nil, domain.E("invalid_argument", "每批须核对1至100个原件")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !domain.ValidID(id) || seen[id] {
			return nil, domain.E("invalid_argument", "原件编号无效或重复")
		}
		seen[id] = true
	}
	rows, e := s.Pool.Query(ctx, `SELECT a.id::text,COALESCE(t.trashed,false),COALESCE(t.revision,0),t.updated_at FROM assets a JOIN memberships m ON m.workspace_id=a.workspace_id AND m.user_id=$2 AND m.disabled_at IS NULL LEFT JOIN asset_trash t ON t.asset_id=a.id AND t.workspace_id=a.workspace_id WHERE a.workspace_id=$1 AND a.id=ANY($3::uuid[]) ORDER BY a.id`, p.WorkspaceID, p.UserID, ids)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []AssetTrashState{}
	for rows.Next() {
		var state AssetTrashState
		if e = rows.Scan(&state.AssetID, &state.Trashed, &state.Revision, &state.UpdatedAt); e != nil {
			return nil, e
		}
		out = append(out, state)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if len(out) != len(ids) {
		return nil, domain.E("not_found", "部分原件不存在或当前无权访问，请重新读取项目")
	}
	return out, nil
}
