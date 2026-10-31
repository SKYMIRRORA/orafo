package harness

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func nodeCursorInvalid() error {
	return nodeError("NODE_CONVERSATION_CURSOR_INVALID", "历史游标无效或不属于本账户、范围和对话，请重新读取")
}

// Lists freeze identities; turns freeze only an immutable per-thread head.
// Ordinary paging does not copy or scan old turn bodies. Explicit search scans
// this owner's visible projection under a bounded statement timeout.
func (r *Repository) nodeHistoryIDs(ctx context.Context, scope Scope, kind, thread, target, cursor string, limit int, archived bool, queries ...string) (page personalHistoryPage, err error) {
	page = personalHistoryPage{IDs: []string{}}
	search, err := historySearchQuery(queries...)
	if err != nil {
		return page, err
	}
	if kind != "list" && search != "" {
		return page, nodeCursorInvalid()
	}
	defer func() { err = historySearchFailure(err, search) }()
	if limit < 1 || limit > 100 {
		return page, nodeError("NODE_CONVERSATION_PAGE_INVALID", "limit必须为1到100")
	}
	if cursor != "" && !personalID(cursor) {
		return page, nodeCursorInvalid()
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return page, err
	}
	defer tx.Rollback(ctx)
	if search != "" {
		if _, err = tx.Exec(ctx, `SET LOCAL statement_timeout='3s'`); err != nil {
			return page, err
		}
	}
	if err = nodeReadAuthority(ctx, tx, scope); err != nil {
		return page, err
	}
	if kind == "turns" {
		c, e := loadNodeConversation(ctx, tx, scope, thread, false)
		if e != nil {
			return page, e
		}
		if c.ProjectID != scope.ProjectID || c.BranchID != scope.BranchID {
			return page, pgx.ErrNoRows
		}
	}
	var snapshot string
	var position, head int64
	if cursor != "" {
		var expired bool
		err = tx.QueryRow(ctx, `SELECT s.id::text,c.position,s.head_order,s.expires_at,s.expires_at<=now() FROM node_conversation_cursors c JOIN node_conversation_snapshots s ON s.id=c.snapshot_id WHERE c.token=$1 AND s.workspace_id=$2 AND s.actor_id=$3 AND s.project_id=$4 AND s.branch_id=$5 AND s.kind=$6 AND s.conversation_id=$7 AND s.target_id=$8 AND s.search_query=$9 AND s.archive_filter=$10`, cursor, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID, kind, thread, target, search, archived).Scan(&snapshot, &position, &head, &page.ExpiresAt, &expired)
		if errors.Is(err, pgx.ErrNoRows) {
			return page, nodeCursorInvalid()
		}
		if err != nil {
			return page, err
		}
		if expired {
			return page, nodeError("NODE_CONVERSATION_CURSOR_EXPIRED", "本次历史快照已过期，请重新读取；已显示内容不与新快照拼接")
		}
	} else {
		if _, err = tx.Exec(ctx, `DELETE FROM node_conversation_snapshot_items i USING node_conversation_snapshots s WHERE i.snapshot_id=s.id AND s.workspace_id=$1 AND s.actor_id=$2 AND s.expires_at<=now()`, scope.WorkspaceID, scope.ActorID); err != nil {
			return page, err
		}
		if _, err = tx.Exec(ctx, `DELETE FROM node_conversation_snapshots WHERE workspace_id=$1 AND actor_id=$2 AND expires_at<now()-interval '1 day'`, scope.WorkspaceID, scope.ActorID); err != nil {
			return page, err
		}
		snapshot, page.ExpiresAt, head, err = r.nodeHistorySnapshot(ctx, tx, scope, kind, thread, target, search, archived)
		if err != nil {
			return page, err
		}
	}
	query := `SELECT source_id::text,ordinal FROM node_conversation_snapshot_items WHERE snapshot_id=$1 AND ordinal>=$2 ORDER BY ordinal LIMIT $3`
	args := []any{snapshot, position, limit + 1}
	if kind == "turns" {
		query = `SELECT id::text,history_order FROM node_conversation_turns WHERE conversation_id=$1 AND history_order<=$2 ORDER BY history_order DESC LIMIT $3`
		args = []any{thread, head, limit + 1}
		if position > 0 {
			query = `SELECT id::text,history_order FROM node_conversation_turns WHERE conversation_id=$1 AND history_order<=$2 AND history_order<$3 ORDER BY history_order DESC LIMIT $4`
			args = []any{thread, head, position, limit + 1}
		}
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return page, err
	}
	var next, last int64
	for rows.Next() {
		var id string
		var n int64
		if err = rows.Scan(&id, &n); err != nil {
			rows.Close()
			return page, err
		}
		if len(page.IDs) == limit {
			next = n
			if kind == "turns" {
				next = last
			}
			break
		}
		page.IDs = append(page.IDs, id)
		last = n
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return page, err
	}
	if next > 0 {
		if err = tx.QueryRow(ctx, `INSERT INTO node_conversation_cursors(token,snapshot_id,position) VALUES($1,$2,$3) ON CONFLICT(snapshot_id,position) DO UPDATE SET position=EXCLUDED.position RETURNING token::text`, uuid.NewString(), snapshot, next).Scan(&page.Next); err != nil {
			return page, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return page, err
	}
	return page, nil
}
func (r *Repository) nodeHistorySnapshot(ctx context.Context, tx pgx.Tx, scope Scope, kind, thread, target, search string, archived bool) (string, time.Time, int64, error) {
	var version, head int64
	var err error
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,9617))`, scope.WorkspaceID+":"+scope.ActorID+":"+scope.ProjectID+":"+scope.BranchID+":"+kind+":"+thread+":"+target); err != nil {
		return "", time.Time{}, 0, err
	}
	if kind == "turns" {
		err = tx.QueryRow(ctx, `SELECT head_order FROM node_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3`, thread, scope.WorkspaceID, scope.ActorID).Scan(&head)
	} else if search == "" {
		err = tx.QueryRow(ctx, `SELECT revision FROM node_conversation_scope_versions WHERE workspace_id=$1 AND actor_id=$2 AND project_id=$3 AND branch_id=$4 FOR SHARE`, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		}
	}
	if err != nil {
		return "", time.Time{}, 0, err
	}
	var id string
	var expires time.Time
	err = tx.QueryRow(ctx, `SELECT id::text,expires_at FROM node_conversation_snapshots WHERE workspace_id=$1 AND actor_id=$2 AND project_id=$3 AND branch_id=$4 AND kind=$5 AND conversation_id=$6 AND target_id=$7 AND owner_version=$8 AND head_order=$9 AND search_query=$10 AND archive_filter=$11 AND $10='' AND expires_at>now()+interval '1 minute' ORDER BY created_at DESC LIMIT 1`, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID, kind, thread, target, version, head, search, archived).Scan(&id, &expires)
	if err == nil {
		return id, expires, head, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, 0, err
	}
	id = uuid.NewString()
	err = tx.QueryRow(ctx, `INSERT INTO node_conversation_snapshots(id,workspace_id,actor_id,project_id,branch_id,kind,conversation_id,target_id,owner_version,head_order,search_query,archive_filter) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING expires_at`, id, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID, kind, thread, target, version, head, search, archived).Scan(&expires)
	if err != nil {
		return "", expires, head, err
	}
	if kind == "list" {
		_, err = tx.Exec(ctx, `INSERT INTO node_conversation_snapshot_items(snapshot_id,ordinal,source_id,source_revision) SELECT $1,row_number() OVER(ORDER BY c.updated_at DESC,c.id)-1,c.id,c.revision FROM node_conversations c WHERE c.workspace_id=$2 AND c.actor_id=$3 AND c.project_id=$4 AND c.branch_id=$5 AND ($6='' OR c.target_object_id::text=$6) AND c.archived=$8 AND c.deleted=false AND `+nodeHistorySearchPredicate, id, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID, target, search, archived)
	}
	return id, expires, head, err
}

func (r *Repository) NodeConversationsPage(ctx context.Context, scope Scope, target, cursor string, limit int, queries ...string) (NodeConversationPage, error) {
	return r.NodeConversationsArchivePage(ctx, scope, target, cursor, limit, false, queries...)
}
func (r *Repository) NodeConversationsArchivePage(ctx context.Context, scope Scope, target, cursor string, limit int, archived bool, queries ...string) (NodeConversationPage, error) {
	out := NodeConversationPage{Conversations: []NodeConversation{}, Archived: archived}
	search, err := historySearchQuery(queries...)
	if err != nil {
		return out, err
	}
	out.Query = search
	page, err := r.nodeHistoryIDs(ctx, scope, "list", "", target, cursor, limit, archived, search)
	if err != nil {
		return out, err
	}
	out.NextCursor, out.SnapshotExpiresAt = page.Next, page.ExpiresAt
	for _, id := range page.IDs {
		c, e := loadNodeConversation(ctx, r.Pool, scope, id, false)
		if e != nil {
			return out, e
		}
		if c.ProjectID != scope.ProjectID || c.BranchID != scope.BranchID {
			return out, pgx.ErrNoRows
		}
		if c.Deleted {
			continue
		}
		out.Conversations = append(out.Conversations, c)
	}
	return out, nodeReadAuthority(ctx, r.Pool, scope)
}
func (r *Repository) NodeConversationDetail(ctx context.Context, scope Scope, thread, cursor string, limit int) (NodeConversationDetail, error) {
	out := NodeConversationDetail{Turns: []NodeConversationTurn{}}
	page, err := r.nodeHistoryIDs(ctx, scope, "turns", thread, "", cursor, limit, false)
	if err != nil {
		return out, err
	}
	out.OlderCursor, out.SnapshotExpiresAt = page.Next, page.ExpiresAt
	for i := len(page.IDs) - 1; i >= 0; i-- {
		turn, e := r.nodeConversationTurn(ctx, scope, thread, page.IDs[i], false)
		if e != nil {
			return out, e
		}
		out.Turns = append(out.Turns, turn)
	}
	out.Conversation, err = loadNodeConversation(ctx, r.Pool, scope, thread, false)
	if err != nil {
		return out, err
	}
	return out, nodeReadAuthority(ctx, r.Pool, scope)
}
