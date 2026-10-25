package harness

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"strings"
	"unicode/utf8"
)

func historySearchQuery(values ...string) (string, error) {
	if len(values) > 1 {
		return "", personalError("HISTORY_SEARCH_INVALID", "搜索只能提供一个q")
	}
	query := ""
	if len(values) == 1 {
		query = values[0]
	}
	if !utf8.ValidString(query) || strings.ContainsRune(query, 0) {
		return "", personalError("HISTORY_SEARCH_INVALID", "搜索文字须为有效Unicode，不能含NUL")
	}
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) > 200 {
		return "", personalError("HISTORY_SEARCH_INVALID", "搜索文字最多200字")
	}
	return query, nil
}
func historySearchFailure(err error, query string) error {
	if query == "" || err == nil {
		return err
	}
	var pg *pgconn.PgError
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || errors.As(err, &pg) && pg.Code == "57014" {
		return personalError("HISTORY_SEARCH_UNAVAILABLE", "历史搜索暂时无法完成，请稍后重试；已有列表和当前对话已保留")
	}
	return err
}

// The outer conversation scope is always author/workspace (plus node project,
// branch and optional target). Run reply joins separately prove the same full
// persisted binding before any private text participates in a match.
const nodeHistorySearchPredicate = `($7='' OR strpos(lower(COALESCE(NULLIF(c.title,''),c.target_title)),lower($7))>0 OR EXISTS(
 SELECT 1 FROM node_conversation_turns t WHERE t.conversation_id=c.id AND (
 (t.instruction_source='submitted' AND strpos(lower(t.instruction),lower($7))>0) OR strpos(lower(COALESCE(t.notice->>'text','')),lower($7))>0 OR
 EXISTS(SELECT 1 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(t.legacy->'messages')='array' THEN t.legacy->'messages' ELSE '[]'::jsonb END) m WHERE m->>'role' IN('user','agent') AND strpos(lower(COALESCE(m->>'text','')),lower($7))>0) OR
 EXISTS(SELECT 1 FROM runtime_runs r WHERE r.id=t.run_id AND r.workspace_id=c.workspace_id::text AND r.actor_id=c.actor_id::text AND r.project_id=c.project_id::text
 AND r.data#>>'{scope,workspaceId}'=c.workspace_id::text AND r.data#>>'{scope,actorId}'=c.actor_id::text AND r.data#>>'{scope,projectId}'=c.project_id::text AND r.data#>>'{scope,branchId}'=c.branch_id::text
 AND r.data#>'{scope,objectIds}'=jsonb_build_array(c.target_object_id::text) AND r.data#>>'{nodeConversation,threadId}'=c.id::text AND r.data#>>'{nodeConversation,turnId}'=t.id::text
 AND r.state='succeeded' AND strpos(lower(history_visible_node_reply(r.result->>'text')),lower($7))>0))))`
const personalHistorySearchPredicate = `($4='' OR strpos(lower(CASE WHEN c.title='新对话' THEN COALESCE((SELECT left(first_turn.text,30) FROM personal_agent_turns first_turn WHERE first_turn.conversation_id=c.id ORDER BY first_turn.created_at,first_turn.id LIMIT 1),c.title) ELSE c.title END),lower($4))>0 OR EXISTS(
 SELECT 1 FROM personal_agent_turns t WHERE t.conversation_id=c.id AND (strpos(lower(t.text),lower($4))>0 OR
 EXISTS(SELECT 1 FROM runtime_runs r WHERE r.id=t.run_id AND r.workspace_id=c.workspace_id AND r.actor_id=c.actor_id
 AND r.data#>>'{scope,workspaceId}'=c.workspace_id AND r.data#>>'{scope,actorId}'=c.actor_id
 AND (r.data->'personalAgent' IS NULL OR r.data->'personalAgent'='null'::jsonb OR (r.data#>>'{personalAgent,conversationId}'=c.id AND r.data#>>'{personalAgent,messageId}'=t.id))
 AND jsonb_typeof(r.result->'text')='string' AND strpos(lower(r.result->>'text'),lower($4))>0))))`
