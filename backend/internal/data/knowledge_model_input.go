package data

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/dramacontext"
)

// Permission is an explicit declaration for the current curated card, not an
// attestation that a remote page was fetched, or a transferable copyright grant.
type KnowledgeModelInputPermission struct {
	Status       string     `json:"status"`
	Revision     int64      `json:"revision"`
	Basis        string     `json:"basis,omitempty"`
	ValidUntil   *time.Time `json:"validUntil,omitempty"`
	GrantedBy    string     `json:"grantedBy,omitempty"`
	GrantedAt    *time.Time `json:"grantedAt,omitempty"`
	SourceDigest string     `json:"sourceDigest,omitempty"`
}

type KnowledgeModelInputCommand struct {
	CommandID                  string     `json:"commandId"`
	Action                     string     `json:"action"`
	ExpectedRevision           int64      `json:"expectedRevision"`
	ExpectedPermissionRevision int64      `json:"expectedPermissionRevision"`
	Basis                      string     `json:"basis,omitempty"`
	ValidUntil                 *time.Time `json:"validUntil,omitempty"`
}

type KnowledgeModelInputReceipt struct {
	CommandID          string    `json:"commandId"`
	KnowledgeID        string    `json:"knowledgeId"`
	Action             string    `json:"action"`
	SourceRevision     int64     `json:"sourceRevision"`
	PermissionRevision int64     `json:"permissionRevision"`
	Status             string    `json:"status"`
	SourceDigest       string    `json:"sourceDigest"`
	CreatedAt          time.Time `json:"createdAt"`
}

func validateKnowledgePermissionCommand(id string, in KnowledgeModelInputCommand) error {
	if !domain.ValidID(id) || !domain.ValidID(in.CommandID) || in.ExpectedRevision < 1 || in.ExpectedPermissionRevision < 0 || (in.Action != "grant" && in.Action != "withdraw") || !validMemeText(in.Basis, 1000) {
		return knowledgeInvalid("许可命令身份、修订或依据无效")
	}
	if in.Action == "grant" && (strings.TrimSpace(in.Basis) == "" || in.ValidUntil == nil) {
		return knowledgeInvalid("须明确模型输入许可依据与有效期")
	}
	if in.Action == "withdraw" && (in.Basis != "" || in.ValidUntil != nil) {
		return knowledgeInvalid("撤回命令不接受新的许可依据或有效期")
	}
	return nil
}

func (s *Store) KnowledgeModelInputCommand(ctx context.Context, p Principal, id string, in KnowledgeModelInputCommand) (KnowledgeModelInputReceipt, error) {
	var out KnowledgeModelInputReceipt
	if e := validateKnowledgePermissionCommand(id, in); e != nil {
		return out, e
	}
	if in.ValidUntil != nil {
		v := in.ValidUntil.UTC()
		in.ValidUntil = &v
	}
	request, _ := json.Marshal(struct {
		KnowledgeID string                     `json:"knowledgeId"`
		Command     KnowledgeModelInputCommand `json:"command"`
	}{id, in})
	hash := Hash(string(request))
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = knowledgeAccess(ctx, tx, p, true); e != nil {
		return out, e
	}
	if e = LockKnowledgeWorkspaceTx(ctx, tx, p.WorkspaceID); e != nil {
		return out, e
	}
	// A global command lock prevents another workspace/actor from acquiring the
	// same original ID. Only its hash and metadata receipt are persisted.
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,87712))`, in.CommandID); e != nil {
		return out, e
	}
	var ws, actor, source, oldHash string
	var raw json.RawMessage
	e = tx.QueryRow(ctx, `SELECT workspace_id,actor_id,knowledge_id,request_hash,result_meta FROM knowledge_model_input_commands WHERE command_id=$1`, in.CommandID).Scan(&ws, &actor, &source, &oldHash, &raw)
	if e == nil {
		if ws != p.WorkspaceID || actor != p.UserID || source != id || oldHash != hash {
			return out, domain.E("revision_conflict", "原命令编号已用于不同许可意图")
		}
		e = json.Unmarshal(raw, &out)
		return out, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	m, _, e := readKnowledgeMeme(ctx, tx, p.WorkspaceID, id, true)
	if e != nil {
		return out, e
	}
	permissionRevision := int64(0)
	if m.ModelInputPermission != nil {
		permissionRevision = m.ModelInputPermission.Revision
	}
	if m.Revision != in.ExpectedRevision || permissionRevision != in.ExpectedPermissionRevision {
		return out, &domain.Error{Code: "revision_conflict", Message: "知识或许可已变化，请重新核对原卡片", CurrentRevision: m.Revision}
	}
	now := time.Now().UTC()
	status := "revoked"
	permission := &KnowledgeModelInputPermission{Status: status, Revision: permissionRevision + 1, SourceDigest: KnowledgeMemeSourceDigest(m)}
	if in.Action == "grant" {
		expires, err := time.Parse(time.RFC3339Nano, m.ExpiresAt)
		if err != nil || m.Status != "verified" || m.VerifiedAt == "" || !now.Before(expires) || !in.ValidUntil.After(now) || in.ValidUntil.After(expires) {
			return out, knowledgeInvalid("仅可许可当前已核验、未过期卡片；许可有效期不得超过源有效期")
		}
		status = "allowed"
		permission.Status = status
		permission.Basis = in.Basis
		permission.ValidUntil = in.ValidUntil
		permission.GrantedBy = p.UserID
		permission.GrantedAt = &now
	}
	m.ModelInputPermission = permission
	m.Revision++
	raw, _ = json.Marshal(m)
	if _, e = tx.Exec(ctx, `UPDATE knowledge_memes SET document=$3,updated_at=now() WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, id, raw); e != nil {
		return out, e
	}
	// Every permission revision invalidates the prior fixed input. Revocation
	// also erases derivatives; a later grant cannot revive a previous payload.
	if e = dramacontext.InvalidateKnowledgeTx(ctx, tx, p.WorkspaceID, id, in.Action == "withdraw"); e != nil {
		return out, e
	}
	// Durable keyword/tsvector retrieve index: grant upserts allowed chunks; withdraw deletes.
	if in.Action == "grant" {
		chunks, _, e := BuildKnowledgeRetrieveChunks(m, now)
		if e != nil {
			return out, e
		}
		if e = ReplaceKnowledgeRetrieveChunksTx(ctx, tx, p.WorkspaceID, chunks); e != nil {
			return out, e
		}
	} else if e = DeleteKnowledgeRetrieveChunksTx(ctx, tx, p.WorkspaceID, id); e != nil {
		return out, e
	}
	out = KnowledgeModelInputReceipt{in.CommandID, id, in.Action, m.Revision, permission.Revision, status, permission.SourceDigest, now}
	raw, _ = json.Marshal(out)
	if _, e = tx.Exec(ctx, `INSERT INTO knowledge_model_input_commands(command_id,workspace_id,actor_id,knowledge_id,action,request_hash,result_meta) VALUES($1,$2,$3,$4,$5,$6,$7)`, in.CommandID, p.WorkspaceID, p.UserID, id, in.Action, hash, raw); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func (s *Store) KnowledgeModelInputCommandReceipt(ctx context.Context, p Principal, id, command string) (KnowledgeModelInputReceipt, error) {
	var out KnowledgeModelInputReceipt
	if !domain.ValidID(id) || !domain.ValidID(command) {
		return out, knowledgeInvalid("原许可命令身份无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = knowledgeAccess(ctx, tx, p, true); e != nil {
		return out, e
	}
	var raw json.RawMessage
	e = tx.QueryRow(ctx, `SELECT result_meta FROM knowledge_model_input_commands WHERE command_id=$1 AND workspace_id=$2 AND actor_id=$3 AND knowledge_id=$4`, command, p.WorkspaceID, p.UserID, id).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "原许可命令暂无回执；不据此重新提交")
	}
	if e == nil {
		e = json.Unmarshal(raw, &out)
	}
	return out, e
}

// Content/review mutations remove permission for the changed card. Existing
// IDs remain readable, but neither previous permission nor payload is revived.
func clearKnowledgePermission(m *KnowledgeMeme) {
	if m.ModelInputPermission != nil {
		m.ModelInputPermission = &KnowledgeModelInputPermission{Status: "unknown", Revision: m.ModelInputPermission.Revision + 1, SourceDigest: KnowledgeMemeSourceDigest(*m)}
	}
}
