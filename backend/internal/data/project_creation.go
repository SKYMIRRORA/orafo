package data

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type ProjectCreationRequest struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Description string `json:"description"`
}

type ProjectCreationReceipt struct {
	SchemaVersion int                    `json:"schemaVersion"`
	OperationID   string                 `json:"operationId"`
	Type          string                 `json:"type"`
	WorkspaceID   string                 `json:"workspaceId"`
	ActorID       string                 `json:"actorId"`
	CommandID     string                 `json:"commandId"`
	ProjectID     string                 `json:"projectId"`
	Request       ProjectCreationRequest `json:"request"`
	Project       domain.Project         `json:"project"`
}

// Legacy opaque ASCII keys remain supported; new clients use a random UUID.
// No normalization is allowed: the operation's byte identity is durable.
func ValidateProjectCreationOperation(operation string) error {
	if len(operation) < 1 || len(operation) > 128 {
		return domain.E("invalid_argument", "创建操作标识须为 1–128 个 ASCII 字符")
	}
	for i, c := range []byte(operation) {
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			continue
		}
		if i > 0 && (c == '.' || c == '_' || c == ':' || c == '-') {
			continue
		}
		return domain.E("invalid_argument", "创建操作标识格式无效")
	}
	return nil
}

func normalizeProjectCreation(name, kind, description string) (ProjectCreationRequest, error) {
	r := ProjectCreationRequest{strings.TrimSpace(name), kind, description}
	if !utf8.ValidString(name) || !utf8.ValidString(description) || strings.ContainsRune(name, 0) || strings.ContainsRune(description, 0) {
		return r, domain.E("invalid_argument", "项目名称和说明须为有效 UTF-8 且不能包含空字符")
	}
	if r.Name == "" || len(r.Name) > 300 || len(description) > 16000 {
		return r, domain.E("invalid_argument", "项目名称须为 1–300 字节，说明最多 16000 字节")
	}
	if kind != "blank" && kind != "visual" && kind != "narrative" && kind != "audio" {
		return r, domain.E("invalid_argument", "未知项目类型")
	}
	return r, nil
}

func projectCreationPrincipal(p Principal, write bool) error {
	if !domain.ValidID(p.WorkspaceID) || !domain.ValidID(p.UserID) || (p.TokenScope != "" && p.TokenScope != "read" && p.TokenScope != "write") || write && !CanEdit(p) {
		return domain.E("forbidden", "当前凭据没有项目创建权限")
	}
	return nil
}

func projectCreationCommandID(p Principal, operationID string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:project:"+p.WorkspaceID+":"+p.UserID+":"+operationID)).String()
}

func originalCreatedProject(row domain.Row) (domain.Project, error) {
	var out domain.Project
	if row == nil || domain.Number(row, "revision") != 1 || !domain.ValidID(domain.String(row, "branch_id")) {
		return out, domain.E("creation_receipt_invalid", "原创建回执不可用，请保留创建记录")
	}
	b, e := json.Marshal(API(row))
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(b, &out); e != nil {
		return out, e
	}
	out.DefaultBranchID = out.BranchID
	out.BranchHeadRevision = 1
	return out, nil
}

func decodeProjectCreationReceipt(p Principal, operationID, projectID, branchID, requestHash string, payload, changes []byte) (ProjectCreationReceipt, error) {
	out := ProjectCreationReceipt{SchemaVersion: 1, OperationID: operationID, Type: "project.create", WorkspaceID: p.WorkspaceID, ActorID: p.UserID, CommandID: projectCreationCommandID(p, operationID), ProjectID: projectID}
	invalid := func() (ProjectCreationReceipt, error) {
		return ProjectCreationReceipt{}, domain.E("creation_receipt_invalid", "原创建回执不可用，请保留创建记录")
	}
	if e := json.Unmarshal(payload, &out.Request); e != nil {
		return invalid()
	}
	requestBytes, _ := json.Marshal(domain.Row{"name": out.Request.Name, "kind": out.Request.Kind, "description": out.Request.Description})
	if Hash(string(requestBytes)) != requestHash {
		return invalid()
	}
	var cc []domain.Change
	if e := json.Unmarshal(changes, &cc); e != nil {
		return invalid()
	}
	found := 0
	for _, c := range cc {
		if c.ResourceType != "project" {
			continue
		}
		found++
		if c.ResourceID != projectID || c.Before != nil {
			return invalid()
		}
		var e error
		out.Project, e = originalCreatedProject(c.After)
		if e != nil {
			return invalid()
		}
	}
	if found != 1 || projectID != uuid.NewSHA1(uuid.NameSpaceURL, []byte(out.CommandID+":project")).String() || out.Project.ID != projectID || out.Project.WorkspaceID != p.WorkspaceID || out.Project.BranchID != branchID || out.Project.Name != out.Request.Name || out.Project.Kind != out.Request.Kind || out.Project.Description != out.Request.Description {
		return invalid()
	}
	return out, nil
}

// Reads only the original committed command. A missing row is not a claim that
// an in-flight create has failed. Membership is current even after role changes.
func (s *Store) ProjectCreationReceipt(ctx context.Context, p Principal, operationID string) (ProjectCreationReceipt, error) {
	if e := ValidateProjectCreationOperation(operationID); e != nil {
		return ProjectCreationReceipt{}, e
	}
	if e := projectCreationPrincipal(p, false); e != nil {
		return ProjectCreationReceipt{}, e
	}
	var member bool
	if e := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL)`, p.WorkspaceID, p.UserID).Scan(&member); e != nil {
		return ProjectCreationReceipt{}, e
	}
	if !member {
		return ProjectCreationReceipt{}, domain.E("forbidden", "当前工作区成员权限已失效")
	}
	var projectID, branchID, fingerprint string
	var payload, changes []byte
	e := s.Pool.QueryRow(ctx, `SELECT c.project_id,c.branch_id,c.request_hash,c.payload,c.changes FROM commands c JOIN memberships m ON m.workspace_id=c.workspace_id AND m.user_id=c.actor_id AND m.disabled_at IS NULL WHERE c.id=$1 AND c.workspace_id=$2 AND c.actor_id=$3 AND c.type='project.create' AND c.correlation_id=$4`, projectCreationCommandID(p, operationID), p.WorkspaceID, p.UserID, operationID).Scan(&projectID, &branchID, &fingerprint, &payload, &changes)
	if errors.Is(e, pgx.ErrNoRows) {
		return ProjectCreationReceipt{}, domain.E("not_found", "暂未找到此账户的原创建回执，请保留操作记录")
	}
	if e != nil {
		return ProjectCreationReceipt{}, e
	}
	return decodeProjectCreationReceipt(p, operationID, projectID, branchID, fingerprint, payload, changes)
}
