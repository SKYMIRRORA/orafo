package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// NodeConversationFork is the receipt for POST .../forks (Batch Q thin slice).
// Zero new Run; prefix is referenced, not copied into the executable transcript.
type NodeConversationFork struct {
	RequestID            string `json:"requestId"`
	ConversationID       string `json:"conversationId"`
	SourceConversationID string `json:"sourceConversationId"`
	ForkThroughTurnID    string `json:"forkThroughTurnId"`
	ForkThroughSeq       int64  `json:"forkThroughSeq"`
	SourceDigest         string `json:"sourceDigest"`
}

type nodeForkPut struct {
	ID                   string `json:"id"`
	RequestID            string `json:"requestId"`
	ThroughTurnID        string `json:"throughTurnId"`
	ExpectedSourceDigest string `json:"expectedSourceDigest"`
}

// NodeConversationForkHonesty is the Batch Q honesty envelope for applied /
// empty / error / refuse residuals. Never upgrades DeletionMarker cron or
// async full-chain to done.
type NodeConversationForkHonesty struct {
	SyncFork        string `json:"syncFork"`
	DeletionMarker  string `json:"deletionMarker"`
	AsyncCleanup    string `json:"asyncCleanup"`
	ExportRevoke    string `json:"exportRevoke"`
	OutboxTombstone string `json:"outboxTombstone"`
	CronDispatch    string `json:"cronDispatch"`
	FullChain       string `json:"fullChain"`
	Note            string `json:"note"`
}

func nodeForkDigestHex(parts []string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

func nodeForkDigestValid(digest string) bool {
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

// NodeForkHonestyEnvelope returns fixed Batch Q residual honesty for a successful
// sync fork. Cron / DeletionMarker / full-chain stay not_ready.
func NodeForkHonestyEnvelope(sync string) NodeConversationForkHonesty {
	if sync == "" {
		sync = "applied"
	}
	return NodeConversationForkHonesty{
		SyncFork:        sync,
		DeletionMarker:  "not_ready",
		AsyncCleanup:    "not_ready",
		ExportRevoke:    "not_ready",
		OutboxTombstone: "not_ready",
		CronDispatch:    "not_ready",
		FullChain:       "not_ready",
		Note:            "Batch Q node sync fork thin slice only; DeletionMarker cron / async cleanup / export revoke / outbox / full-chain not claimed",
	}
}

// NodeForkHonestyEmpty is honest empty when no forkable source matched.
func NodeForkHonestyEmpty() NodeConversationForkHonesty {
	h := NodeForkHonestyEnvelope("empty")
	h.DeletionMarker = "empty"
	h.Note = "Batch Q: no node conversation fork target; DeletionMarker cron / full-chain not claimed"
	return h
}

// NodeForkHonestyError is honest error residual (no pretend-complete).
func NodeForkHonestyError() NodeConversationForkHonesty {
	h := NodeForkHonestyEnvelope("error")
	h.DeletionMarker = "error"
	h.AsyncCleanup = "error"
	h.FullChain = "refused"
	h.Note = "Batch Q: node fork error residual; refuse pretend DeletionMarker cron / full-chain complete"
	return h
}

// NodeForkHonestyRefuse is residual refuse for claiming full-chain product.
func NodeForkHonestyRefuse() NodeConversationForkHonesty {
	h := NodeForkHonestyEnvelope("refuse")
	h.DeletionMarker = "refused"
	h.AsyncCleanup = "refused"
	h.ExportRevoke = "refused"
	h.OutboxTombstone = "refused"
	h.CronDispatch = "refused"
	h.FullChain = "refused"
	h.Note = "Batch Q: refuse pretend node fork full-chain / DeletionMarker cron complete"
	return h
}

// ForkNodeConversation creates a new node thread that references a fixed
// completed-turn prefix on the source (sourceThreadId / forkThroughSeq).
func (r *Repository) ForkNodeConversation(ctx context.Context, owner Scope, sourceID string, in nodeForkPut) (NodeConversation, NodeConversationFork, bool, error) {
	outConv := NodeConversation{}
	outFork := NodeConversationFork{RequestID: in.RequestID, SourceConversationID: sourceID, ForkThroughTurnID: in.ThroughTurnID}
	if !personalID(sourceID) || !personalID(in.ID) || !personalID(in.RequestID) || !personalID(in.ThroughTurnID) {
		return outConv, outFork, false, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "请提供有效的对话、请求与完成轮身份")
	}
	if in.ID == sourceID {
		return outConv, outFork, false, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "分支对话不能与来源同一身份")
	}
	digest := strings.ToLower(strings.TrimSpace(in.ExpectedSourceDigest))
	if !nodeForkDigestValid(digest) {
		return outConv, outFork, false, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "expectedSourceDigest 必须是64位十六进制摘要")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return outConv, outFork, false, err
	}
	defer tx.Rollback(ctx)
	if err = nodeOwnerReadAuthority(ctx, tx, owner); err != nil {
		return outConv, outFork, false, err
	}

	var existingID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM node_conversations WHERE workspace_id=$1 AND actor_id=$2 AND fork_request_id=$3`, owner.WorkspaceID, owner.ActorID, in.RequestID).Scan(&existingID)
	if err == nil {
		v, e := loadNodeConversation(ctx, tx, owner, existingID, false)
		if e != nil {
			return outConv, outFork, false, e
		}
		if v.ID != in.ID || v.SourceConversationID != sourceID || v.ForkThroughTurnID != in.ThroughTurnID || !strings.EqualFold(v.ForkSourceDigest, digest) {
			return outConv, outFork, false, nodeError("IDEMPOTENCY_CONFLICT", "原分支请求已用于另一来源或目标")
		}
		outFork.ConversationID = v.ID
		outFork.ForkThroughSeq = v.ForkThroughSeq
		outFork.SourceDigest = v.ForkSourceDigest
		return v, outFork, false, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return outConv, outFork, false, err
	}

	source, err := loadNodeConversation(ctx, tx, owner, sourceID, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return outConv, outFork, false, err
	}
	if err != nil {
		return outConv, outFork, false, err
	}
	if source.Deleted {
		return outConv, outFork, false, nodeConversationDeletedErr()
	}
	scope := nodeScope(owner, source)
	if err = projectAuthoringAuthority(ctx, tx, scope); err != nil {
		return outConv, outFork, false, err
	}
	if err = validateBranch(ctx, tx, scope, true); err != nil {
		return outConv, outFork, false, err
	}

	var throughSeq int64
	var kind, runID, runState string
	err = tx.QueryRow(ctx, `SELECT t.history_order, t.kind, COALESCE(t.run_id,''), COALESCE(r.state,'') FROM node_conversation_turns t LEFT JOIN runtime_runs r ON r.id=t.run_id WHERE t.id=$1 AND t.conversation_id=$2`, in.ThroughTurnID, sourceID).Scan(&throughSeq, &kind, &runID, &runState)
	if errors.Is(err, pgx.ErrNoRows) {
		return outConv, outFork, false, nodeError("NODE_FORK_TURN_NOT_FOUND", "指定的完成轮不在来源对话中")
	}
	if err != nil {
		return outConv, outFork, false, err
	}
	if kind != "run" || runID == "" {
		return outConv, outFork, false, nodeError("NODE_FORK_BOUNDARY_CONFLICT", "只能从已结束的运行轮次分支")
	}
	switch runState {
	case "succeeded", "failed", "cancelled":
	default:
		return outConv, outFork, false, nodeError("NODE_FORK_BOUNDARY_CONFLICT", "只能从已结束的轮次分支，进行中的边界不可用")
	}

	rows, err := tx.Query(ctx, `SELECT t.history_order, t.id::text, t.kind, COALESCE(t.run_id,''), COALESCE(r.state,''), t.instruction FROM node_conversation_turns t LEFT JOIN runtime_runs r ON r.id=t.run_id WHERE t.conversation_id=$1 AND t.history_order<=$2 ORDER BY t.history_order, t.id`, sourceID, throughSeq)
	if err != nil {
		return outConv, outFork, false, err
	}
	parts := []string{"node_fork_prefix_v1", sourceID, fmt.Sprintf("%d", throughSeq)}
	var sawThrough bool
	for rows.Next() {
		var order int64
		var turnID, turnKind, turnRunID, state, instruction string
		if err = rows.Scan(&order, &turnID, &turnKind, &turnRunID, &state, &instruction); err != nil {
			rows.Close()
			return outConv, outFork, false, err
		}
		textSum := sha256.Sum256([]byte(instruction))
		parts = append(parts, fmt.Sprintf("%d|%s|%s|%s|%s|%s", order, turnID, turnKind, turnRunID, state, hex.EncodeToString(textSum[:])))
		if turnID == in.ThroughTurnID {
			sawThrough = true
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return outConv, outFork, false, err
	}
	if !sawThrough {
		return outConv, outFork, false, nodeError("NODE_FORK_TURN_NOT_FOUND", "指定的完成轮不在来源对话中")
	}
	actual := nodeForkDigestHex(parts)
	if actual != digest {
		return outConv, outFork, false, nodeError("NODE_FORK_DIGEST_CONFLICT", "来源前缀摘要已变化，请核对后再分支")
	}

	var clash string
	err = tx.QueryRow(ctx, `SELECT id::text FROM node_conversations WHERE id=$1`, in.ID).Scan(&clash)
	if err == nil {
		return outConv, outFork, false, nodeError("IDEMPOTENCY_CONFLICT", "目标对话身份已存在")
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return outConv, outFork, false, err
	}

	title := source.Title
	if strings.TrimSpace(title) == "" {
		title = source.TargetTitle
	}
	_, err = tx.Exec(ctx, `INSERT INTO node_conversations(id,workspace_id,actor_id,project_id,branch_id,target_object_id,target_title,target_kind,title,coverage,source_conversation_id,fork_through_turn_id,fork_through_seq,fork_source_digest,fork_request_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		in.ID, owner.WorkspaceID, owner.ActorID, source.ProjectID, source.BranchID, source.TargetObjectID, source.TargetTitle, source.TargetKind, title, source.Coverage, sourceID, in.ThroughTurnID, throughSeq, actual, in.RequestID)
	if err != nil {
		return outConv, outFork, false, err
	}
	v, err := loadNodeConversation(ctx, tx, owner, in.ID, false)
	if err != nil {
		return outConv, outFork, false, err
	}
	outFork.ConversationID = v.ID
	outFork.ForkThroughSeq = throughSeq
	outFork.SourceDigest = actual
	return v, outFork, true, tx.Commit(ctx)
}

// NodeForkSourceDigest computes the server digest for a completed prefix (tests/helpers).
func (r *Repository) NodeForkSourceDigest(ctx context.Context, owner Scope, sourceID, throughTurnID string) (digest string, throughSeq int64, err error) {
	if !personalID(sourceID) || !personalID(throughTurnID) {
		return "", 0, nodeError("NODE_CONVERSATION_REQUEST_INVALID", "请提供有效对话与完成轮身份")
	}
	if err = nodeOwnerReadAuthority(ctx, r.Pool, owner); err != nil {
		return "", 0, err
	}
	var kind, runState string
	err = r.Pool.QueryRow(ctx, `SELECT t.history_order, t.kind, COALESCE(r.state,'') FROM node_conversation_turns t LEFT JOIN runtime_runs r ON r.id=t.run_id JOIN node_conversations c ON c.id=t.conversation_id WHERE t.id=$1 AND t.conversation_id=$2 AND c.workspace_id=$3 AND c.actor_id=$4 AND c.deleted=false`, throughTurnID, sourceID, owner.WorkspaceID, owner.ActorID).Scan(&throughSeq, &kind, &runState)
	if err != nil {
		return "", 0, err
	}
	rows, err := r.Pool.Query(ctx, `SELECT t.history_order, t.id::text, t.kind, COALESCE(t.run_id,''), COALESCE(r.state,''), t.instruction FROM node_conversation_turns t LEFT JOIN runtime_runs r ON r.id=t.run_id WHERE t.conversation_id=$1 AND t.history_order<=$2 ORDER BY t.history_order, t.id`, sourceID, throughSeq)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()
	parts := []string{"node_fork_prefix_v1", sourceID, fmt.Sprintf("%d", throughSeq)}
	for rows.Next() {
		var order int64
		var turnID, turnKind, turnRunID, state, instruction string
		if err = rows.Scan(&order, &turnID, &turnKind, &turnRunID, &state, &instruction); err != nil {
			return "", 0, err
		}
		textSum := sha256.Sum256([]byte(instruction))
		parts = append(parts, fmt.Sprintf("%d|%s|%s|%s|%s|%s", order, turnID, turnKind, turnRunID, state, hex.EncodeToString(textSum[:])))
	}
	if err = rows.Err(); err != nil {
		return "", 0, err
	}
	return nodeForkDigestHex(parts), throughSeq, nil
}
