package harness

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type personalHistoryPage struct {
	IDs       []string
	Next      string
	ExpiresAt time.Time
}

func personalHistoryQuery(r *http.Request, defaultLimit int, searchAllowed ...bool) (string, int, error) {
	invalid := func() (string, int, error) {
		return "", 0, personalError("PERSONAL_HISTORY_PAGE_INVALID", "历史页只接受单一limit/cursor；列表另可提供单一q，limit须为1到100的整数")
	}
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return invalid()
	}
	for key, value := range values {
		if (key != "limit" && key != "cursor" && !((key == "q" || key == "personaId") && len(searchAllowed) > 0 && searchAllowed[0])) || len(value) != 1 {
			return invalid()
		}
	}
	if raw, exists := values["personaId"]; exists && (len(raw) != 1 || !memberPersonaValid(raw[0])) {
		return invalid()
	}
	if _, err = historySearchQuery(values.Get("q")); err != nil {
		return "", 0, err
	}
	limit := defaultLimit
	if raw, exists := values["limit"]; exists {
		limit, err = strconv.Atoi(raw[0])
		if err != nil || limit < 1 || limit > 100 {
			return invalid()
		}
	}
	cursor := values.Get("cursor")
	if cursor != "" && !personalID(cursor) {
		return "", 0, personalHistoryCursorInvalid()
	}
	return cursor, limit, nil
}

func personalHistoryCursorInvalid() error {
	return personalError("PERSONAL_HISTORY_CURSOR_INVALID", "历史游标无效或不属于当前账户、列表及对话，请重新读取")
}

// A bookmark is a random server-generated identity, not a client supplied
// offset, scope, timestamp or serialized query. The snapshot stores only source
// identities and revisions; each page hydrates current authorized source data.
func (r *Repository) personalHistoryIDs(ctx context.Context, scope Scope, kind, conversation, cursor string, limit int, queries ...string) (page personalHistoryPage, err error) {
	page = personalHistoryPage{IDs: []string{}}
	search, err := historySearchQuery(queries...)
	if err != nil {
		return page, err
	}
	if kind != "conversations" && search != "" {
		return page, personalHistoryCursorInvalid()
	}
	defer func() { err = historySearchFailure(err, search) }()
	if limit < 1 || limit > 100 {
		return page, personalError("PERSONAL_HISTORY_PAGE_INVALID", "历史页limit须为1到100的整数")
	}
	if cursor != "" && !personalID(cursor) {
		return page, personalHistoryCursorInvalid()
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
	if err = personalAuthority(ctx, tx, scope, false); err != nil {
		return page, err
	}
	if kind == "turns" {
		var found string
		if err = tx.QueryRow(ctx, `SELECT id FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 AND deleted=false`, conversation, scope.WorkspaceID, scope.ActorID).Scan(&found); err != nil {
			return page, err
		}
	}
	var snapshot string
	var position, headOrder int64
	if cursor != "" {
		var expired bool
		err = tx.QueryRow(ctx, `SELECT s.id,c.position,s.head_order,s.expires_at,s.expires_at<=now()
		 FROM personal_history_cursors c JOIN personal_history_snapshots s ON s.id=c.snapshot_id
		 WHERE c.token=$1 AND s.workspace_id=$2 AND s.actor_id=$3 AND s.kind=$4 AND s.conversation_id=$5 AND s.search_query=$6 AND s.persona_id=$7`, cursor, scope.WorkspaceID, scope.ActorID, kind, conversation, search, scope.conversationPersonaID).Scan(&snapshot, &position, &headOrder, &page.ExpiresAt, &expired)
		if errors.Is(err, pgx.ErrNoRows) {
			return page, personalHistoryCursorInvalid()
		}
		if err != nil {
			return page, err
		}
		if expired {
			return page, personalError("PERSONAL_HISTORY_CURSOR_EXPIRED", "这次历史读取已过期，已显示内容仍保留；请重新读取建立新的历史快照")
		}
	} else {
		if _, err = tx.Exec(ctx, `DELETE FROM personal_history_snapshot_items i USING personal_history_snapshots s WHERE i.snapshot_id=s.id AND s.workspace_id=$1 AND s.actor_id=$2 AND s.expires_at<=now()`, scope.WorkspaceID, scope.ActorID); err != nil {
			return page, err
		}
		// Keep recently expired bookmarks long enough to explain expiry. Cleanup
		// touches this owner's derived snapshot rows only, never source history.
		if _, err = tx.Exec(ctx, `DELETE FROM personal_history_snapshots WHERE workspace_id=$1 AND actor_id=$2 AND expires_at<now()-interval '1 day'`, scope.WorkspaceID, scope.ActorID); err != nil {
			return page, err
		}
		snapshot, page.ExpiresAt, headOrder, err = r.personalHistorySnapshot(ctx, tx, scope, kind, conversation, search)
		if err != nil {
			return page, err
		}
	}
	query := `SELECT source_id,ordinal FROM personal_history_snapshot_items WHERE snapshot_id=$1 AND ordinal>=$2 ORDER BY ordinal LIMIT $3`
	args := []any{snapshot, position, limit + 1}
	if kind == "turns" {
		query = `SELECT id,history_order FROM personal_agent_turns WHERE conversation_id=$1 AND history_order<=$2 ORDER BY history_order DESC LIMIT $3`
		args = []any{conversation, headOrder, limit + 1}
		if position > 0 {
			query = `SELECT id,history_order FROM personal_agent_turns WHERE conversation_id=$1 AND history_order<=$2 AND history_order<$3 ORDER BY history_order DESC LIMIT $4`
			args = []any{conversation, headOrder, position, limit + 1}
		}
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return page, err
	}
	var nextPosition, lastPosition int64
	for rows.Next() {
		var id string
		var ordinal int64
		if err = rows.Scan(&id, &ordinal); err != nil {
			rows.Close()
			return page, err
		}
		if len(page.IDs) == limit {
			nextPosition = ordinal
			if kind == "turns" {
				nextPosition = lastPosition
			}
			break
		}
		page.IDs = append(page.IDs, id)
		lastPosition = ordinal
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return page, err
	}
	if nextPosition > 0 {
		if err = tx.QueryRow(ctx, `INSERT INTO personal_history_cursors(token,snapshot_id,position) VALUES($1,$2,$3)
		 ON CONFLICT(snapshot_id,position) DO UPDATE SET position=EXCLUDED.position RETURNING token`, uuid.NewString(), snapshot, nextPosition).Scan(&page.Next); err != nil {
			return page, err
		}
	}
	// Do not hydrate Runs or proposals while a cursor or transaction holds the
	// pool's only connection. Business execution is never started by history.
	if err = tx.Commit(ctx); err != nil {
		return page, err
	}
	return page, nil
}

func (r *Repository) personalHistorySnapshot(ctx context.Context, tx pgx.Tx, scope Scope, kind, conversation, search string) (string, time.Time, int64, error) {
	// Polling needs only the owner counter or indexed immutable turn head. It
	// never rescans/hashes all old turns. Run results are still read fresh.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,837216))`, scope.WorkspaceID+":"+scope.ActorID+":"+kind+":"+conversation); err != nil {
		return "", time.Time{}, 0, err
	}
	var version, head int64
	var err error
	if kind == "turns" {
		err = tx.QueryRow(ctx, `SELECT history_tail FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 AND deleted=false`, conversation, scope.WorkspaceID, scope.ActorID).Scan(&head)
	} else if search == "" {
		// Writers bump this row in their conversation transaction; this lock
		// keeps a newly frozen identity set consistent with its owner version.
		err = tx.QueryRow(ctx, `SELECT revision FROM personal_history_owner_versions WHERE workspace_id=$1 AND actor_id=$2 FOR SHARE`, scope.WorkspaceID, scope.ActorID).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		}
	}
	if err != nil {
		return "", time.Time{}, 0, err
	}
	var id string
	var expires time.Time
	err = tx.QueryRow(ctx, `SELECT id,expires_at FROM personal_history_snapshots WHERE workspace_id=$1 AND actor_id=$2 AND kind=$3 AND conversation_id=$4 AND owner_version=$5 AND head_order=$6 AND search_query=$7 AND $7='' AND persona_id=$8 AND expires_at>now()+interval '1 minute' ORDER BY created_at DESC LIMIT 1`, scope.WorkspaceID, scope.ActorID, kind, conversation, version, head, search, scope.conversationPersonaID).Scan(&id, &expires)
	if err == nil {
		return id, expires, head, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, 0, err
	}
	id = uuid.NewString()
	if err = tx.QueryRow(ctx, `INSERT INTO personal_history_snapshots(id,workspace_id,actor_id,kind,conversation_id,owner_version,head_order,search_query,persona_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING expires_at`, id, scope.WorkspaceID, scope.ActorID, kind, conversation, version, head, search, scope.conversationPersonaID).Scan(&expires); err != nil {
		return "", time.Time{}, 0, err
	}
	if kind == "conversations" {
		_, err = tx.Exec(ctx, `INSERT INTO personal_history_snapshot_items(snapshot_id,ordinal,source_id,source_revision) SELECT $1,row_number() OVER(ORDER BY c.updated_at DESC,c.id)-1,c.id,c.revision FROM personal_agent_conversations c WHERE c.workspace_id=$2 AND c.actor_id=$3 AND c.persona_id=$5 AND c.deleted=false AND `+personalHistorySearchPredicate, id, scope.WorkspaceID, scope.ActorID, search, scope.conversationPersonaID)
	}
	return id, expires, head, err
}

func (r *Repository) PersonalConversationsPage(ctx context.Context, scope Scope, cursor string, limit int, queries ...string) (PersonalConversationPage, error) {
	out := PersonalConversationPage{Conversations: []PersonalConversation{}}
	if scope.conversationPersonaID != "" {
		out.PersonaID = scope.conversationPersonaID
		out.MemberConversationsVersion = 1
	}
	search, err := historySearchQuery(queries...)
	if err != nil {
		return out, err
	}
	out.Query = search
	page, err := r.personalHistoryIDs(ctx, scope, "conversations", "", cursor, limit, search)
	if err != nil {
		return out, err
	}
	out.NextCursor, out.SnapshotExpiresAt = page.Next, page.ExpiresAt
	for _, id := range page.IDs {
		item, err := r.PersonalConversation(ctx, scope, id)
		if errors.Is(err, pgx.ErrNoRows) {
			out.UnavailableCount++
			continue
		}
		if err != nil {
			return PersonalConversationPage{}, err
		}
		out.Conversations = append(out.Conversations, item)
	}
	if err = personalAuthority(ctx, r.Pool, scope, false); err != nil {
		return PersonalConversationPage{}, err
	}
	return out, nil
}

func (r *Repository) PersonalTurnsPage(ctx context.Context, scope Scope, conversation, cursor string, limit int) (PersonalTurnPage, error) {
	out := PersonalTurnPage{Turns: []PersonalTurn{}}
	page, err := r.personalHistoryIDs(ctx, scope, "turns", conversation, cursor, limit)
	if err != nil {
		return out, err
	}
	out.OlderCursor, out.SnapshotExpiresAt = page.Next, page.ExpiresAt
	out.Conversation, err = r.PersonalConversation(ctx, scope, conversation)
	if err != nil {
		return out, err
	}
	rows, err := r.Pool.Query(ctx, `SELECT t.id,t.text,t.run_id,t.created_at,t.history_order::text
	 FROM personal_agent_turns t JOIN personal_agent_conversations c ON c.id=t.conversation_id
	 WHERE t.id=ANY($1::text[]) AND t.conversation_id=$2 AND c.workspace_id=$3 AND c.actor_id=$4
	 ORDER BY t.history_order`, page.IDs, conversation, scope.WorkspaceID, scope.ActorID)
	if err != nil {
		return out, err
	}
	ids := []string{}
	for rows.Next() {
		var turn PersonalTurn
		var runID string
		if err = rows.Scan(&turn.ID, &turn.Text, &runID, &turn.CreatedAt, &turn.HistoryOrder); err != nil {
			rows.Close()
			return out, err
		}
		out.Turns = append(out.Turns, turn)
		ids = append(ids, runID)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	out.UnavailableCount = len(page.IDs) - len(out.Turns)
	for i, id := range ids {
		out.Turns[i].Run, err = r.Get(ctx, id)
		if err != nil {
			return PersonalTurnPage{}, err
		}
		if err = r.personalRunOwner(ctx, scope, out.Turns[i].Run); err != nil {
			return PersonalTurnPage{}, err
		}
		out.Turns[i].Proposals, err = r.personalProposals(ctx, id)
		if err != nil {
			return PersonalTurnPage{}, err
		}
	}
	if err = personalAuthority(ctx, r.Pool, scope, false); err != nil {
		return PersonalTurnPage{}, err
	}
	return out, nil
}

func (r *Repository) PersonalHistoryTurn(ctx context.Context, scope Scope, conversation, turnID string) (PersonalTurn, error) {
	return r.personalHistoryTurn(ctx, scope, conversation, turnID, false)
}

func (r *Repository) PersonalHistoryTurnByRun(ctx context.Context, scope Scope, conversation, runID string) (PersonalTurn, error) {
	return r.personalHistoryTurn(ctx, scope, conversation, runID, true)
}

// A retained submission/control pointer may be older than the first page. It
// is resolved through the original private turn, never treated as a new Run.
func (r *Repository) personalHistoryTurn(ctx context.Context, scope Scope, conversation, identity string, byRun bool) (PersonalTurn, error) {
	out := PersonalTurn{}
	if _, err := r.PersonalConversation(ctx, scope, conversation); err != nil {
		return out, err
	}
	if !personalID(identity) {
		return out, pgx.ErrNoRows
	}
	predicate := `t.id=$4`
	if byRun {
		predicate = `(t.run_id=$4 OR EXISTS(SELECT 1 FROM personal_agent_proposals p WHERE p.run_id=t.run_id AND p.conversation_id=t.conversation_id AND p.child_run_id=$4))`
	}
	var runID string
	err := r.Pool.QueryRow(ctx, `SELECT t.id,t.text,t.run_id,t.created_at,t.history_order::text FROM personal_agent_turns t JOIN personal_agent_conversations c ON c.id=t.conversation_id WHERE t.conversation_id=$1 AND c.workspace_id=$2 AND c.actor_id=$3 AND `+predicate+` LIMIT 1`, conversation, scope.WorkspaceID, scope.ActorID, identity).Scan(&out.ID, &out.Text, &runID, &out.CreatedAt, &out.HistoryOrder)
	if err != nil {
		return out, err
	}
	out.Run, err = r.Get(ctx, runID)
	if err != nil {
		return out, err
	}
	if err = r.personalRunOwner(ctx, scope, out.Run); err != nil {
		return out, err
	}
	out.Proposals, err = r.personalProposals(ctx, runID)
	if err != nil {
		return out, err
	}
	if err = personalAuthority(ctx, r.Pool, scope, false); err != nil {
		return PersonalTurn{}, err
	}
	return out, nil
}
