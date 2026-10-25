package data

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// PersonalAgentCommand is an immutable applied-operation pointer, not a
// response replay or a copy of old/current private authoring content.
type PersonalAgentCommand struct {
	SchemaVersion int    `json:"schemaVersion"`
	WorkspaceID   string `json:"workspaceId"`
	ActorID       string `json:"actorId"`
	MessageID     string `json:"messageId"`
	Kind          string `json:"kind"`
	TargetID      string `json:"targetId,omitempty"`
	RequestDigest string `json:"requestDigest"`
	AppliedAt     string `json:"appliedAt"`
}

func personalCommandMetadataValid(command PersonalAgentCommand) bool {
	if command.SchemaVersion != 1 || !personalAgentID(command.WorkspaceID) || !personalAgentID(command.ActorID) || !personalAgentID(command.MessageID) || !domain.ValidSHA256(command.RequestDigest) {
		return false
	}
	if _, err := time.Parse(time.RFC3339Nano, command.AppliedAt); err != nil {
		return false
	}
	switch command.Kind {
	case "profile":
		return command.TargetID == ""
	case "memory.create", "memory.patch", "memory.delete":
		return personalAgentID(command.TargetID)
	default:
		return false
	}
}

func (s *Store) PersonalAgentCommand(ctx context.Context, p Principal, messageID string) (PersonalAgentCommand, error) {
	var command PersonalAgentCommand
	if !personalAgentID(messageID) {
		return command, personalInvalid()
	}
	if p.TokenScope != "" {
		return command, domain.E("forbidden", "个人资料操作仅供浏览器登录会话读取")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return command, err
	}
	defer tx.Rollback(ctx)
	if err = personalAccess(ctx, tx, p, false); err != nil {
		return command, err
	}
	var applied time.Time
	err = tx.QueryRow(ctx, `SELECT workspace_id::text,user_id::text,message_id::text,kind,COALESCE(target_id::text,''),request_digest,created_at FROM personal_agent_mutations WHERE workspace_id=$1 AND user_id=$2 AND message_id=$3`, p.WorkspaceID, p.UserID, messageID).Scan(&command.WorkspaceID, &command.ActorID, &command.MessageID, &command.Kind, &command.TargetID, &command.RequestDigest, &applied)
	if errors.Is(err, pgx.ErrNoRows) {
		return PersonalAgentCommand{}, domain.E("not_found", "原个人资料操作不存在或无权读取")
	}
	if err != nil {
		return PersonalAgentCommand{}, err
	}
	command.SchemaVersion = 1
	command.AppliedAt = applied.UTC().Format(time.RFC3339Nano)
	if !personalCommandMetadataValid(command) {
		return PersonalAgentCommand{}, domain.E("not_found", "原个人资料操作暂时无法核对")
	}
	return command, nil
}
