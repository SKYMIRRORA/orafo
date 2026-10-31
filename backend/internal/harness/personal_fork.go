package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// PersonalConversationFork is the receipt for POST .../forks (design §10).
// Zero new Run; prefix is referenced, not copied into the executable queue.
type PersonalConversationFork struct {
	RequestID            string `json:"requestId"`
	ConversationID       string `json:"conversationId"`
	SourceConversationID string `json:"sourceConversationId"`
	ForkThroughTurnID    string `json:"forkThroughTurnId"`
	ForkThroughSeq       int64  `json:"forkThroughSeq"`
	SourceDigest         string `json:"sourceDigest"`
}

type personalForkPut struct {
	ID                   string `json:"id"`
	RequestID            string `json:"requestId"`
	ThroughTurnID        string `json:"throughTurnId"`
	ExpectedSourceDigest string `json:"expectedSourceDigest"`
}

func personalForkDigestHex(parts []string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

func personalForkDigestValid(digest string) bool {
	if len(digest) != 64 {
		return false
	}
	for _, c := range digest {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ForkPersonalConversation creates a new personal thread that references a
// fixed completed-turn prefix on the source (sourceThreadId / forkThroughSeq).
func (r *Repository) ForkPersonalConversation(ctx context.Context, scope Scope, sourceID string, in personalForkPut) (PersonalConversation, PersonalConversationFork, bool, error) {
	outConv := PersonalConversation{}
	outFork := PersonalConversationFork{RequestID: in.RequestID, SourceConversationID: sourceID, ForkThroughTurnID: in.ThroughTurnID}
	if !personalID(sourceID) || !personalID(in.ID) || !personalID(in.RequestID) || !personalID(in.ThroughTurnID) {
		return outConv, outFork, false, personalError("PERSONAL_INPUT_INVALID", "请提供有效的对话、请求与完成轮身份")
	}
	if in.ID == sourceID {
		return outConv, outFork, false, personalError("PERSONAL_INPUT_INVALID", "分支对话不能与来源同一身份")
	}
	digest := strings.ToLower(strings.TrimSpace(in.ExpectedSourceDigest))
	if !personalForkDigestValid(digest) {
		return outConv, outFork, false, personalError("PERSONAL_INPUT_INVALID", "expectedSourceDigest 必须是64位十六进制摘要")
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return outConv, outFork, false, err
	}
	defer tx.Rollback(ctx)
	if err = personalAuthority(ctx, tx, scope, true); err != nil {
		return outConv, outFork, false, err
	}

	var existingID string
	err = tx.QueryRow(ctx, `SELECT id FROM personal_agent_conversations WHERE workspace_id=$1 AND actor_id=$2 AND fork_request_id=$3`, scope.WorkspaceID, scope.ActorID, in.RequestID).Scan(&existingID)
	if err == nil {
		v, e := scanPersonalConversation(tx.QueryRow(ctx, `SELECT `+personalConversationColumns+` FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3`, existingID, scope.WorkspaceID, scope.ActorID))
		if e != nil {
			return outConv, outFork, false, e
		}
		if v.ID != in.ID || v.SourceConversationID != sourceID || v.ForkThroughTurnID != in.ThroughTurnID || !strings.EqualFold(v.ForkSourceDigest, digest) {
			return outConv, outFork, false, personalError("IDEMPOTENCY_CONFLICT", "原分支请求已用于另一来源或目标")
		}
		outFork.ConversationID = v.ID
		outFork.ForkThroughSeq = v.ForkThroughSeq
		outFork.SourceDigest = v.ForkSourceDigest
		return v, outFork, false, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return outConv, outFork, false, err
	}

	var deleted bool
	var persona, title string
	err = tx.QueryRow(ctx, `SELECT title,persona_id,deleted FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 FOR UPDATE`, sourceID, scope.WorkspaceID, scope.ActorID).Scan(&title, &persona, &deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return outConv, outFork, false, err
	}
	if err != nil {
		return outConv, outFork, false, err
	}
	if deleted {
		return outConv, outFork, false, personalConversationDeletedErr()
	}

	var throughSeq int64
	var runState string
	err = tx.QueryRow(ctx, `SELECT t.history_order, r.state FROM personal_agent_turns t JOIN runtime_runs r ON r.id=t.run_id WHERE t.id=$1 AND t.conversation_id=$2`, in.ThroughTurnID, sourceID).Scan(&throughSeq, &runState)
	if errors.Is(err, pgx.ErrNoRows) {
		return outConv, outFork, false, personalError("PERSONAL_FORK_TURN_NOT_FOUND", "指定的完成轮不在来源对话中")
	}
	if err != nil {
		return outConv, outFork, false, err
	}
	switch runState {
	case "succeeded", "failed", "cancelled":
	default:
		return outConv, outFork, false, personalError("PERSONAL_FORK_BOUNDARY_CONFLICT", "只能从已结束的轮次分支，进行中的边界不可用")
	}

	rows, err := tx.Query(ctx, `SELECT t.history_order, t.id, t.run_id, r.state, t.text FROM personal_agent_turns t JOIN runtime_runs r ON r.id=t.run_id WHERE t.conversation_id=$1 AND t.history_order<=$2 ORDER BY t.history_order, t.id`, sourceID, throughSeq)
	if err != nil {
		return outConv, outFork, false, err
	}
	parts := []string{"personal_fork_prefix_v1", sourceID, fmt.Sprintf("%d", throughSeq)}
	var sawThrough bool
	for rows.Next() {
		var order int64
		var turnID, runID, state, text string
		if err = rows.Scan(&order, &turnID, &runID, &state, &text); err != nil {
			rows.Close()
			return outConv, outFork, false, err
		}
		textSum := sha256.Sum256([]byte(text))
		parts = append(parts, fmt.Sprintf("%d|%s|%s|%s|%s", order, turnID, runID, state, hex.EncodeToString(textSum[:])))
		if turnID == in.ThroughTurnID {
			sawThrough = true
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return outConv, outFork, false, err
	}
	if !sawThrough {
		return outConv, outFork, false, personalError("PERSONAL_FORK_TURN_NOT_FOUND", "指定的完成轮不在来源对话中")
	}
	actual := personalForkDigestHex(parts)
	if actual != digest {
		return outConv, outFork, false, personalError("PERSONAL_FORK_DIGEST_CONFLICT", "来源前缀摘要已变化，请核对后再分支")
	}

	var clashTitle string
	err = tx.QueryRow(ctx, `SELECT title FROM personal_agent_conversations WHERE id=$1`, in.ID).Scan(&clashTitle)
	if err == nil {
		return outConv, outFork, false, personalError("IDEMPOTENCY_CONFLICT", "目标对话身份已存在")
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return outConv, outFork, false, err
	}

	_, err = tx.Exec(ctx, `INSERT INTO personal_agent_conversations (id, workspace_id, actor_id, title, persona_id, source_conversation_id, fork_through_turn_id, fork_through_seq, fork_source_digest, fork_request_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		in.ID, scope.WorkspaceID, scope.ActorID, title, persona, sourceID, in.ThroughTurnID, throughSeq, actual, in.RequestID)
	if err != nil {
		return outConv, outFork, false, err
	}
	v, err := scanPersonalConversation(tx.QueryRow(ctx, `SELECT `+personalConversationColumns+` FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3`, in.ID, scope.WorkspaceID, scope.ActorID))
	if err != nil {
		return outConv, outFork, false, err
	}
	outFork.ConversationID = v.ID
	outFork.ForkThroughSeq = throughSeq
	outFork.SourceDigest = actual
	return v, outFork, true, tx.Commit(ctx)
}

// PersonalForkSourceDigest computes the server digest for a completed prefix (tests/helpers).
func (r *Repository) PersonalForkSourceDigest(ctx context.Context, scope Scope, sourceID, throughTurnID string) (digest string, throughSeq int64, err error) {
	if !personalID(sourceID) || !personalID(throughTurnID) {
		return "", 0, personalError("PERSONAL_INPUT_INVALID", "请提供有效对话与完成轮身份")
	}
	if err = personalAuthority(ctx, r.Pool, scope, false); err != nil {
		return "", 0, err
	}
	var runState string
	err = r.Pool.QueryRow(ctx, `SELECT t.history_order, r.state FROM personal_agent_turns t JOIN runtime_runs r ON r.id=t.run_id JOIN personal_agent_conversations c ON c.id=t.conversation_id WHERE t.id=$1 AND t.conversation_id=$2 AND c.workspace_id=$3 AND c.actor_id=$4 AND c.deleted=false`, throughTurnID, sourceID, scope.WorkspaceID, scope.ActorID).Scan(&throughSeq, &runState)
	if err != nil {
		return "", 0, err
	}
	rows, err := r.Pool.Query(ctx, `SELECT t.history_order, t.id, t.run_id, r.state, t.text FROM personal_agent_turns t JOIN runtime_runs r ON r.id=t.run_id WHERE t.conversation_id=$1 AND t.history_order<=$2 ORDER BY t.history_order, t.id`, sourceID, throughSeq)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()
	parts := []string{"personal_fork_prefix_v1", sourceID, fmt.Sprintf("%d", throughSeq)}
	for rows.Next() {
		var order int64
		var turnID, runID, state, text string
		if err = rows.Scan(&order, &turnID, &runID, &state, &text); err != nil {
			return "", 0, err
		}
		textSum := sha256.Sum256([]byte(text))
		parts = append(parts, fmt.Sprintf("%d|%s|%s|%s|%s", order, turnID, runID, state, hex.EncodeToString(textSum[:])))
	}
	if err = rows.Err(); err != nil {
		return "", 0, err
	}
	return personalForkDigestHex(parts), throughSeq, nil
}
