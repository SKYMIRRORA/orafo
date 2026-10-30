package harness

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
)

// PersonalConversationReadState is the per-device read tip for a personal thread.
// Cross-device UI should hint tipLastReadSeq; it is not a hard scroll sync.
type PersonalConversationReadState struct {
	ConversationID string    `json:"conversationId"`
	DeviceID       string    `json:"deviceId"`
	AnchorItemID   string    `json:"anchorItemId"`
	RelativeOffset float64   `json:"relativeOffset"`
	LastReadSeq    int64     `json:"lastReadSeq"`
	Revision       int64     `json:"revision"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// PersonalConversationReadStateTip is the cross-device "上次读到" hint.
type PersonalConversationReadStateTip struct {
	LastReadSeq int64     `json:"lastReadSeq"`
	DeviceID    string    `json:"deviceId"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type personalReadStatePut struct {
	ExpectedRevision int64   `json:"expectedRevision"`
	DeviceID         string  `json:"deviceId"`
	AnchorItemID     string  `json:"anchorItemId"`
	LastReadSeq      int64   `json:"lastReadSeq"`
	RelativeOffset   float64 `json:"relativeOffset"`
}

func personalReadStateInputOK(in personalReadStatePut) error {
	if !personalID(in.DeviceID) {
		return personalError("PERSONAL_INPUT_INVALID", "请提供有效设备身份")
	}
	if in.ExpectedRevision < 0 {
		return personalError("PERSONAL_INPUT_INVALID", "期望修订不能为负")
	}
	if in.LastReadSeq < 0 {
		return personalError("PERSONAL_INPUT_INVALID", "阅读序号不能为负")
	}
	if in.AnchorItemID != "" && !personalID(in.AnchorItemID) {
		return personalError("PERSONAL_INPUT_INVALID", "锚点条目身份无效")
	}
	if math.IsNaN(in.RelativeOffset) || math.IsInf(in.RelativeOffset, 0) {
		return personalError("PERSONAL_INPUT_INVALID", "相对偏移无效")
	}
	return nil
}

// PutPersonalConversationReadState CAS-writes one device tip without touching
// the conversation row's updated_at (design: read-state must not bump lastTurnAt).
func (r *Repository) PutPersonalConversationReadState(ctx context.Context, scope Scope, conversationID string, in personalReadStatePut) (PersonalConversationReadState, error) {
	out := PersonalConversationReadState{ConversationID: conversationID, DeviceID: in.DeviceID}
	if !personalID(conversationID) {
		return out, personalError("PERSONAL_INPUT_INVALID", "请提供有效对话身份")
	}
	if err := personalReadStateInputOK(in); err != nil {
		return out, err
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = personalAuthority(ctx, tx, scope, true); err != nil {
		return out, err
	}
	var deleted bool
	err = tx.QueryRow(ctx, `SELECT deleted FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 FOR SHARE`, conversationID, scope.WorkspaceID, scope.ActorID).Scan(&deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if err != nil {
		return out, err
	}
	if deleted {
		return out, personalConversationDeletedErr()
	}
	var revision int64
	err = tx.QueryRow(ctx, `SELECT revision FROM personal_conversation_read_states WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND device_id=$4 FOR UPDATE`, scope.WorkspaceID, scope.ActorID, conversationID, in.DeviceID).Scan(&revision)
	if errors.Is(err, pgx.ErrNoRows) {
		if in.ExpectedRevision != 0 {
			return out, personalError("PERSONAL_READ_STATE_REVISION_CONFLICT", "阅读位置修订已变化，请核对后再写入")
		}
		err = tx.QueryRow(ctx, `INSERT INTO personal_conversation_read_states (workspace_id, actor_id, conversation_id, device_id, anchor_item_id, relative_offset, last_read_seq, revision, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,1,now()) RETURNING anchor_item_id, relative_offset, last_read_seq, revision, updated_at`,
			scope.WorkspaceID, scope.ActorID, conversationID, in.DeviceID, in.AnchorItemID, in.RelativeOffset, in.LastReadSeq,
		).Scan(&out.AnchorItemID, &out.RelativeOffset, &out.LastReadSeq, &out.Revision, &out.UpdatedAt)
		if err != nil {
			return out, err
		}
		return out, tx.Commit(ctx)
	}
	if err != nil {
		return out, err
	}
	if in.ExpectedRevision != revision {
		return out, personalError("PERSONAL_READ_STATE_REVISION_CONFLICT", "阅读位置修订已变化，请核对后再写入")
	}
	err = tx.QueryRow(ctx, `UPDATE personal_conversation_read_states SET anchor_item_id=$5, relative_offset=$6, last_read_seq=$7, revision=revision+1, updated_at=now() WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND device_id=$4 AND revision=$8 RETURNING anchor_item_id, relative_offset, last_read_seq, revision, updated_at`,
		scope.WorkspaceID, scope.ActorID, conversationID, in.DeviceID, in.AnchorItemID, in.RelativeOffset, in.LastReadSeq, revision,
	).Scan(&out.AnchorItemID, &out.RelativeOffset, &out.LastReadSeq, &out.Revision, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, personalError("PERSONAL_READ_STATE_REVISION_CONFLICT", "阅读位置修订已变化，请核对后再写入")
	}
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

// GetPersonalConversationReadState loads one device tip and the cross-device max tip.
func (r *Repository) GetPersonalConversationReadState(ctx context.Context, scope Scope, conversationID, deviceID string) (state *PersonalConversationReadState, tip *PersonalConversationReadStateTip, err error) {
	if !personalID(conversationID) || !personalID(deviceID) {
		return nil, nil, personalError("PERSONAL_INPUT_INVALID", "请提供有效对话与设备身份")
	}
	if err = personalAuthority(ctx, r.Pool, scope, false); err != nil {
		return nil, nil, err
	}
	var deleted bool
	err = r.Pool.QueryRow(ctx, `SELECT deleted FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3`, conversationID, scope.WorkspaceID, scope.ActorID).Scan(&deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, err
	}
	if err != nil {
		return nil, nil, err
	}
	if deleted {
		return nil, nil, personalConversationDeletedErr()
	}
	var row PersonalConversationReadState
	row.ConversationID = conversationID
	err = r.Pool.QueryRow(ctx, `SELECT device_id, anchor_item_id, relative_offset, last_read_seq, revision, updated_at FROM personal_conversation_read_states WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 AND device_id=$4`,
		scope.WorkspaceID, scope.ActorID, conversationID, deviceID,
	).Scan(&row.DeviceID, &row.AnchorItemID, &row.RelativeOffset, &row.LastReadSeq, &row.Revision, &row.UpdatedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, err
	}
	if err == nil {
		state = &row
	} else {
		err = nil
	}
	var tipRow PersonalConversationReadStateTip
	err = r.Pool.QueryRow(ctx, `SELECT last_read_seq, device_id, updated_at FROM personal_conversation_read_states WHERE workspace_id=$1 AND actor_id=$2 AND conversation_id=$3 ORDER BY last_read_seq DESC, updated_at DESC, device_id LIMIT 1`,
		scope.WorkspaceID, scope.ActorID, conversationID,
	).Scan(&tipRow.LastReadSeq, &tipRow.DeviceID, &tipRow.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return state, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return state, &tipRow, nil
}
