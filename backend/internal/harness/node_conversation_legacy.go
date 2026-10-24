package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) CreateNodeConversationNotice(ctx context.Context, scope Scope, thread string, in NodeConversationNoticeRequest) (nodeConversationResult, error) {
	var out nodeConversationResult
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = nodeReadAuthority(ctx, tx, scope); err != nil {
		return out, err
	}
	// Preserve project/member -> thread lock ordering with ordinary admissions.
	if err = projectAuthoringAuthority(ctx, tx, scope); err != nil {
		return out, err
	}
	c, err := loadNodeConversation(ctx, tx, scope, thread, true)
	if err != nil {
		return out, err
	}
	canonical := in
	canonical.BaseHead = ""
	digest := nodeDigest(canonical)
	exists, err := nodeExistingTurn(ctx, tx, thread, in.ID, digest)
	if err != nil {
		return out, err
	}
	if !exists {
		if c.ProjectID != scope.ProjectID || c.BranchID != scope.BranchID || len(scope.ObjectIDs) != 1 || c.TargetObjectID != scope.ObjectIDs[0] {
			return out, nodeError("NODE_CONVERSATION_SCOPE_CONFLICT", "本地提示范围与原对话不一致")
		}
		if c.ReadOnly {
			return out, nodeError("NODE_CONVERSATION_TARGET_CONFLICT", "原节点已不可写，旧记录仍保留")
		}
		if err = validateBranch(ctx, tx, nodeScope(scope, c), true); err != nil {
			return out, err
		}
		if c.HeadOrder != in.BaseHead {
			return out, nodeError("NODE_CONVERSATION_HEAD_CONFLICT", "对话已更新，请保留草稿并重新读取")
		}
		var order int64
		if err = tx.QueryRow(ctx, `UPDATE node_conversations SET head_order=head_order+1,revision=revision+1,updated_at=now(),title=CASE WHEN title='' THEN $2 ELSE title END WHERE id=$1 RETURNING head_order`, thread, nodeTitle(in.Instruction, c.TargetTitle)).Scan(&order); err != nil {
			return out, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO node_conversation_turns(id,conversation_id,history_order,kind,instruction,creative_mode,section,task,notice,request_digest,finished) VALUES($1,$2,$3,'client_notice',$4,$5,$6,$7,$8,$9,true)`, in.ID, thread, order, in.Instruction, in.CreativeMode, in.Section, in.Task, marshal(in.Notice), digest)
		if err != nil {
			return out, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	out.Conversation, err = loadNodeConversation(ctx, r.Pool, scope, thread, false)
	if err != nil {
		return out, err
	}
	turn, err := r.nodeConversationTurn(ctx, scope, thread, in.ID, false)
	if err != nil {
		return out, err
	}
	out.Turn = &turn
	return out, nodeReadAuthority(ctx, r.Pool, scope)
}

func (r *Repository) ImportNodeConversation(ctx context.Context, scope Scope, in NodeConversationLegacyRequest) (nodeConversationResult, error) {
	var out nodeConversationResult
	key := nodeDigest(struct{ Workspace, Actor, Project, Branch, Target, Source, Topic string }{scope.WorkspaceID, scope.ActorID, in.ProjectID, in.BranchID, in.TargetObjectID, in.SourceEntityID, in.LegacyTopicID})
	thread := uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo/node-conversation/legacy/"+key)).String()
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = nodeReadAuthority(ctx, tx, scope); err != nil {
		return out, err
	}
	if err = projectAuthoringAuthority(ctx, tx, scope); err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,9616))`, key); err != nil {
		return out, err
	}
	c, err := loadNodeConversation(ctx, tx, scope, thread, false)
	if err == nil {
		out.AlreadyImported = true
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	} else {
		var content string
		var revision int64
		var oversized bool
		err = tx.QueryRow(ctx, `SELECT revision,CASE WHEN octet_length(content)<=4000000 THEN content ELSE '' END,octet_length(content)>4000000 FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 AND (type='script' OR properties->'tags' ? 'orafo:story') FOR SHARE`, in.SourceEntityID, scope.WorkspaceID, in.ProjectID, in.BranchID).Scan(&revision, &content, &oversized)
		if err != nil {
			return out, err
		}
		if revision != in.ExpectedSourceRevision {
			return out, nodeError("NODE_CONVERSATION_SOURCE_CONFLICT", "旧记录来源已更新，请重新读取真实版本")
		}
		if oversized {
			return out, nodeError("NODE_CONVERSATION_SOURCE_UNAVAILABLE", "旧版来源超过本次完整读取范围，未截断导入")
		}
		messages, err := nodeLegacyMessages(content, in)
		if err != nil {
			return out, err
		}
		c, err = createNodeConversationTx(ctx, tx, scope, thread, "legacy_partial", key)
		if err != nil {
			return out, err
		}
		legacy := NodeConversationLegacy{Messages: messages, Author: "unknown", SourceEntityID: in.SourceEntityID, SourceRevision: revision, LegacyTopicID: in.LegacyTopicID}
		turnID := uuid.NewSHA1(uuid.MustParse(thread), []byte("source-block")).String()
		_, err = tx.Exec(ctx, `INSERT INTO node_conversation_turns(id,conversation_id,history_order,kind,instruction,instruction_source,legacy,request_digest,finished) VALUES($1,$2,1,'legacy','','legacy',$3,$4,true)`, turnID, thread, marshal(legacy), nodeDigest(legacy))
		if err != nil {
			return out, err
		}
		_, err = tx.Exec(ctx, `UPDATE node_conversations SET head_order=1,title=$2,revision=revision+1 WHERE id=$1`, thread, nodeTitle(nodeLegacyTitle(messages), c.TargetTitle))
		if err != nil {
			return out, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	out.Conversation, err = loadNodeConversation(ctx, r.Pool, scope, thread, false)
	if err != nil {
		return out, err
	}
	return out, nodeReadAuthority(ctx, r.Pool, scope)
}
func nodeLegacyTitle(messages []CanvasConversationTurnV1) string {
	for _, m := range messages {
		if m.Role == "user" {
			return m.Text
		}
	}
	return ""
}

func nodeLegacyMessages(content string, in NodeConversationLegacyRequest) ([]CanvasConversationTurnV1, error) {
	var envelope struct {
		Format   string          `json:"format"`
		Messages json.RawMessage `json:"messages"`
		Studio   struct {
			Heads map[string]struct {
				ID string `json:"id"`
			} `json:"conversationHeads"`
			History []struct {
				ID       string          `json:"id"`
				CardID   string          `json:"cardId"`
				Messages json.RawMessage `json:"messages"`
			} `json:"conversationHistory"`
			Sessions map[string]struct {
				Messages json.RawMessage `json:"messages"`
			} `json:"nodeSessions"`
		} `json:"studio"`
	}
	if json.Unmarshal([]byte(content), &envelope) != nil || envelope.Format != "orafo-script-v1" {
		return nil, nodeError("NODE_CONVERSATION_SOURCE_UNAVAILABLE", "来源不是可核对的旧版会话")
	}
	var raw json.RawMessage
	for _, topic := range envelope.Studio.History {
		if topic.ID == in.LegacyTopicID && topic.CardID == in.TargetObjectID {
			raw = topic.Messages
			break
		}
	}
	if len(raw) == 0 {
		head := envelope.Studio.Heads[in.TargetObjectID].ID
		if (head != "" && head != in.LegacyTopicID) || (head == "" && in.LegacyTopicID != "current:"+in.TargetObjectID) {
			return nil, pgx.ErrNoRows
		}
		if in.TargetObjectID == in.SourceEntityID {
			raw = envelope.Messages
		} else {
			raw = envelope.Studio.Sessions[in.TargetObjectID].Messages
		}
	}
	var values []json.RawMessage
	if json.Unmarshal(raw, &values) != nil || len(values) == 0 {
		return nil, pgx.ErrNoRows
	}
	messages := make([]CanvasConversationTurnV1, 0, len(values))
	for index, v := range values {
		var m CanvasConversationTurnV1
		var old string
		if json.Unmarshal(v, &old) == nil {
			m = CanvasConversationTurnV1{Role: "user", Text: old}
		} else if json.Unmarshal(v, &m) != nil {
			return nil, nodeError("NODE_CONVERSATION_SOURCE_UNAVAILABLE", "旧消息格式无法完整核对："+strconv.Itoa(index))
		}
		if (m.Role != "user" && m.Role != "agent") || !nodeText(m.Text, 4000000) {
			return nil, nodeError("NODE_CONVERSATION_SOURCE_UNAVAILABLE", "旧消息包含无法完整保存的内容")
		}
		messages = append(messages, m)
	}
	return messages, nil
}
