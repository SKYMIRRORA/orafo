package data

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

const (
	botNameMax         = 40
	botSummaryMax      = 500
	botInstructionsMax = 2000
	botListLimit       = 200
)

// Bot is a creator-private registry row for #bot / #bot-admin (Option A).
// It is not personal_agents, members, or persona_id. local-assistant is out-of-band.
type Bot struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Summary      string    `json:"summary,omitempty"`
	Instructions string    `json:"instructions,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// BotList is the GET /bots response. Empty lists use items:[] (never null).
type BotList struct {
	Items []Bot `json:"items"`
}

// CreateBotInput is the POST /bots body. Name required; summary/instructions optional.
// ClientRequestID is optional idempotency key unique per owner.
type CreateBotInput struct {
	Name            string `json:"name"`
	Summary         string `json:"summary"`
	Instructions    string `json:"instructions"`
	ClientRequestID string `json:"clientRequestId"`
}

func normalizeBotCreate(in CreateBotInput) (CreateBotInput, error) {
	out := CreateBotInput{
		Name:            strings.TrimSpace(in.Name),
		Summary:         strings.TrimSpace(in.Summary),
		Instructions:    strings.TrimSpace(in.Instructions),
		ClientRequestID: strings.TrimSpace(in.ClientRequestID),
	}
	if out.Name == "" || utf8.RuneCountInString(out.Name) > botNameMax {
		return out, domain.E("invalid_argument", "助手名称无效")
	}
	if utf8.RuneCountInString(out.Summary) > botSummaryMax {
		return out, domain.E("invalid_argument", "助手简介过长")
	}
	if utf8.RuneCountInString(out.Instructions) > botInstructionsMax {
		return out, domain.E("invalid_argument", "助手说明过长")
	}
	if out.ClientRequestID != "" && !domain.ValidID(out.ClientRequestID) {
		return out, domain.E("invalid_argument", "clientRequestId 无效")
	}
	return out, nil
}

func assertBotMembership(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, p Principal) error {
	var active bool
	err := q.QueryRow(ctx, `SELECT true FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, p.WorkspaceID, p.UserID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.E("forbidden", "当前成员已被停用")
	}
	return err
}

func botNotFound() error {
	// Creator-private: missing and not-owned collapse to the same 404 (list never shows foreign rows).
	return domain.E("not_found", "助手不存在或无权访问")
}

// ListBots returns the current user's bots in this workspace (creator-private).
// Empty registry returns items:[] with 200 at the HTTP layer.
func (s *Store) ListBots(ctx context.Context, p Principal) (BotList, error) {
	out := BotList{Items: []Bot{}}
	if err := assertBotMembership(ctx, s.Pool, p); err != nil {
		return out, err
	}
	rows, err := s.Pool.Query(ctx, `
SELECT id::text, name, COALESCE(summary, ''), COALESCE(instructions, ''), created_at
FROM bots
WHERE workspace_id=$1 AND owner_user_id=$2
ORDER BY created_at DESC, id DESC
LIMIT $3`, p.WorkspaceID, p.UserID, botListLimit)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var b Bot
		if err = rows.Scan(&b.ID, &b.Name, &b.Summary, &b.Instructions, &b.CreatedAt); err != nil {
			return BotList{Items: []Bot{}}, err
		}
		out.Items = append(out.Items, b)
	}
	return out, rows.Err()
}

// GetBot returns one creator-private bot by id for the current user.
// Unowned / missing / invalid id → not_found (404). Membership denial → forbidden (403).
func (s *Store) GetBot(ctx context.Context, p Principal, id string) (Bot, error) {
	out := Bot{}
	if !domain.ValidID(id) {
		return out, botNotFound()
	}
	if err := assertBotMembership(ctx, s.Pool, p); err != nil {
		return out, err
	}
	err := s.Pool.QueryRow(ctx, `
SELECT id::text, name, COALESCE(summary, ''), COALESCE(instructions, ''), created_at
FROM bots
WHERE workspace_id=$1 AND owner_user_id=$2 AND id=$3`,
		p.WorkspaceID, p.UserID, id,
	).Scan(&out.ID, &out.Name, &out.Summary, &out.Instructions, &out.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Bot{}, botNotFound()
	}
	if err != nil {
		return Bot{}, err
	}
	return out, nil
}

// CreateBot persists a new bot owned by the current user. Server mints UUID.
// When ClientRequestID is set, replay returns the original row (idempotent).
func (s *Store) CreateBot(ctx context.Context, p Principal, in CreateBotInput) (Bot, error) {
	out := Bot{}
	if p.TokenScope == "read" {
		return out, domain.E("forbidden", "只读身份不能创建助手")
	}
	norm, err := normalizeBotCreate(in)
	if err != nil {
		return out, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = assertBotMembership(ctx, tx, p); err != nil {
		return out, err
	}
	if norm.ClientRequestID != "" {
		var existing Bot
		e := tx.QueryRow(ctx, `
SELECT id::text, name, COALESCE(summary, ''), COALESCE(instructions, ''), created_at
FROM bots
WHERE workspace_id=$1 AND owner_user_id=$2 AND client_request_id=$3`,
			p.WorkspaceID, p.UserID, norm.ClientRequestID,
		).Scan(&existing.ID, &existing.Name, &existing.Summary, &existing.Instructions, &existing.CreatedAt)
		if e == nil {
			same := existing.Name == norm.Name && existing.Summary == norm.Summary && existing.Instructions == norm.Instructions
			if !same {
				return out, domain.E("conflict", "clientRequestId 已使用，原助手未改变")
			}
			return existing, tx.Commit(ctx)
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
	}
	id := domain.ID()
	var summary any
	if norm.Summary != "" {
		summary = norm.Summary
	}
	var instructions any
	if norm.Instructions != "" {
		instructions = norm.Instructions
	}
	var clientReq any
	if norm.ClientRequestID != "" {
		clientReq = norm.ClientRequestID
	}
	err = tx.QueryRow(ctx, `
INSERT INTO bots(id, workspace_id, owner_user_id, name, summary, instructions, client_request_id)
VALUES($1,$2,$3,$4,$5,$6,$7)
RETURNING id::text, name, COALESCE(summary, ''), COALESCE(instructions, ''), created_at`,
		id, p.WorkspaceID, p.UserID, norm.Name, summary, instructions, clientReq,
	).Scan(&out.ID, &out.Name, &out.Summary, &out.Instructions, &out.CreatedAt)
	if err != nil {
		return Bot{}, err
	}
	return out, tx.Commit(ctx)
}

// PatchBotInput is the PATCH /bots/{id} body. All fields optional; at least one required.
// Omitted fields are left unchanged. Present empty summary/instructions clear those columns.
type PatchBotInput struct {
	Name         *string `json:"name,omitempty"`
	Summary      *string `json:"summary,omitempty"`
	Instructions *string `json:"instructions,omitempty"`
}

func normalizeBotPatch(in PatchBotInput) (PatchBotInput, error) {
	out := PatchBotInput{}
	if in.Name == nil && in.Summary == nil && in.Instructions == nil {
		return out, domain.E("invalid_argument", "请求体缺少可更新字段")
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > botNameMax {
			return out, domain.E("invalid_argument", "助手名称无效")
		}
		out.Name = &name
	}
	if in.Summary != nil {
		summary := strings.TrimSpace(*in.Summary)
		if utf8.RuneCountInString(summary) > botSummaryMax {
			return out, domain.E("invalid_argument", "助手简介过长")
		}
		out.Summary = &summary
	}
	if in.Instructions != nil {
		instructions := strings.TrimSpace(*in.Instructions)
		if utf8.RuneCountInString(instructions) > botInstructionsMax {
			return out, domain.E("invalid_argument", "助手说明过长")
		}
		out.Instructions = &instructions
	}
	return out, nil
}

// UpdateBot partially updates open fields (name/summary/instructions) on an owned bot.
// Missing / unowned / invalid id → not_found (404). Membership denial → forbidden (403).
// Read-only token → forbidden. Empty patch body → invalid_argument.
func (s *Store) UpdateBot(ctx context.Context, p Principal, id string, in PatchBotInput) (Bot, error) {
	out := Bot{}
	if p.TokenScope == "read" {
		return out, domain.E("forbidden", "只读身份不能修改助手")
	}
	if !domain.ValidID(id) {
		return out, botNotFound()
	}
	norm, err := normalizeBotPatch(in)
	if err != nil {
		return out, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = assertBotMembership(ctx, tx, p); err != nil {
		return out, err
	}
	var cur Bot
	err = tx.QueryRow(ctx, `
SELECT id::text, name, COALESCE(summary, ''), COALESCE(instructions, ''), created_at
FROM bots
WHERE workspace_id=$1 AND owner_user_id=$2 AND id=$3
FOR UPDATE`,
		p.WorkspaceID, p.UserID, id,
	).Scan(&cur.ID, &cur.Name, &cur.Summary, &cur.Instructions, &cur.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Bot{}, botNotFound()
	}
	if err != nil {
		return Bot{}, err
	}
	name := cur.Name
	if norm.Name != nil {
		name = *norm.Name
	}
	summary := cur.Summary
	if norm.Summary != nil {
		summary = *norm.Summary
	}
	instructions := cur.Instructions
	if norm.Instructions != nil {
		instructions = *norm.Instructions
	}
	var summaryVal any
	if summary != "" {
		summaryVal = summary
	}
	var instructionsVal any
	if instructions != "" {
		instructionsVal = instructions
	}
	err = tx.QueryRow(ctx, `
UPDATE bots
SET name=$4, summary=$5, instructions=$6
WHERE workspace_id=$1 AND owner_user_id=$2 AND id=$3
RETURNING id::text, name, COALESCE(summary, ''), COALESCE(instructions, ''), created_at`,
		p.WorkspaceID, p.UserID, id, name, summaryVal, instructionsVal,
	).Scan(&out.ID, &out.Name, &out.Summary, &out.Instructions, &out.CreatedAt)
	if err != nil {
		return Bot{}, err
	}
	return out, tx.Commit(ctx)
}
