package data

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Capacity is the workspace production limit for one membership tier.
// StorageBytes is the catalog quota. StorageBytesEffective is the smaller of
// that quota and the deployment ceiling.
type Capacity struct {
	Tier                    string `json:"tier"`
	Name                    string `json:"name"`
	GenerationConcurrent    int    `json:"generationConcurrent"`
	GenerationPer10Min      int    `json:"generationPer10Min"`
	DictationConcurrent     int    `json:"dictationConcurrent"`
	DictationPer10Min       int    `json:"dictationPer10Min"`
	TranscriptionConcurrent int    `json:"transcriptionConcurrent"`
	TranscriptionPer10Min   int    `json:"transcriptionPer10Min"`
	StorageBytes            int64  `json:"storageBytes"`
	StorageBytesEffective   int64  `json:"storageBytesEffective"`
	Members                 int    `json:"members"`
	Editors                 int    `json:"editors"`
	Tokens                  int    `json:"tokens"`
	TokenWrite              bool   `json:"tokenWrite"`
	InspectConcurrent       int    `json:"inspectConcurrent"`
}

// CapacityUsage is the signed-in workspace: the active tier plus current occupancy.
type CapacityUsage struct {
	Capacity
	MemberCount          int   `json:"memberCount"`
	EditorCount          int   `json:"editorCount"`
	PendingInvites       int   `json:"pendingInvites"`
	TokenCount           int   `json:"tokenCount"`
	StorageUsedBytes     int64 `json:"storageUsedBytes"`
	StorageReservedBytes int64 `json:"storageReservedBytes"`
	InspectInFlight      int   `json:"inspectInFlight"`
	GenerationInFlight   int   `json:"generationInFlight"`
	// Slot identities and count are one database observation. Clients can union
	// admitted operations with their own queued original Runs without guessing
	// which project owns an aggregate count. No provider credentials are exposed.
	GenerationInFlightSlots []string `json:"generationInFlightSlots"`
}

var capacityCatalog = []Capacity{
	{Tier: "unsubscribed", Name: "未订阅", GenerationConcurrent: 1, GenerationPer10Min: 10, DictationConcurrent: 1, DictationPer10Min: 10, TranscriptionConcurrent: 1, TranscriptionPer10Min: 10, StorageBytes: 5 << 30, Members: 1, Editors: 0, Tokens: 0, TokenWrite: false, InspectConcurrent: 0},
	{Tier: "chenghuai", Name: "澄怀", GenerationConcurrent: 2, GenerationPer10Min: 20, DictationConcurrent: 2, DictationPer10Min: 30, TranscriptionConcurrent: 2, TranscriptionPer10Min: 20, StorageBytes: 20 << 30, Members: 1, Editors: 0, Tokens: 1, TokenWrite: false, InspectConcurrent: 1},
	{Tier: "yishi", Name: "遗世", GenerationConcurrent: 2, GenerationPer10Min: 30, DictationConcurrent: 2, DictationPer10Min: 30, TranscriptionConcurrent: 2, TranscriptionPer10Min: 20, StorageBytes: 20 << 30, Members: 2, Editors: 0, Tokens: 2, TokenWrite: false, InspectConcurrent: 1},
	{Tier: "yufeng", Name: "御风", GenerationConcurrent: 4, GenerationPer10Min: 40, DictationConcurrent: 2, DictationPer10Min: 30, TranscriptionConcurrent: 2, TranscriptionPer10Min: 20, StorageBytes: 50 << 30, Members: 3, Editors: 1, Tokens: 4, TokenWrite: true, InspectConcurrent: 1},
	{Tier: "lingxu", Name: "凌虚", GenerationConcurrent: 4, GenerationPer10Min: 60, DictationConcurrent: 2, DictationPer10Min: 30, TranscriptionConcurrent: 2, TranscriptionPer10Min: 20, StorageBytes: 80 << 30, Members: 6, Editors: 2, Tokens: 8, TokenWrite: true, InspectConcurrent: 2},
	{Tier: "yuhua", Name: "羽化", GenerationConcurrent: 6, GenerationPer10Min: 60, DictationConcurrent: 2, DictationPer10Min: 30, TranscriptionConcurrent: 2, TranscriptionPer10Min: 20, StorageBytes: 100 << 30, Members: 9, Editors: 3, Tokens: 12, TokenWrite: true, InspectConcurrent: 2},
}

func uploadCeiling() int64 {
	v, err := strconv.ParseInt(os.Getenv("ORAFO_UPLOAD_WORKSPACE_BYTES"), 10, 64)
	if err != nil || v <= 0 {
		return 100 << 30
	}
	return v
}

func presentCapacity(c Capacity) Capacity {
	c.StorageBytesEffective = c.StorageBytes
	if ceiling := uploadCeiling(); ceiling < c.StorageBytesEffective {
		c.StorageBytesEffective = ceiling
	}
	return c
}

func capacityByTier(tier string) (Capacity, bool) {
	for _, c := range capacityCatalog {
		if c.Tier == tier {
			return presentCapacity(c), true
		}
	}
	return Capacity{}, false
}

// CapacityCatalog is the five paid tiers with the current deployment storage ceiling applied.
func CapacityCatalog() []Capacity {
	out := make([]Capacity, 0, 5)
	for _, c := range capacityCatalog {
		if c.Tier == "unsubscribed" {
			continue
		}
		out = append(out, presentCapacity(c))
	}
	return out
}

// UnsubscribedCapacity is the limit used when no subscription is active.
func UnsubscribedCapacity() Capacity {
	c, _ := capacityByTier("unsubscribed")
	return c
}

func capacityTx(ctx context.Context, tx pgx.Tx, workspace string) (Capacity, error) {
	var tier string
	err := tx.QueryRow(ctx, `SELECT tier FROM billing_subscriptions WHERE workspace_id=$1 AND ends_at>now()`, workspace).Scan(&tier)
	if errors.Is(err, pgx.ErrNoRows) {
		return UnsubscribedCapacity(), nil
	}
	if err != nil {
		return Capacity{}, err
	}
	c, ok := capacityByTier(tier)
	if !ok {
		return Capacity{}, domain.E("membership_capacity", "会员档位无法识别")
	}
	return c, nil
}

func (s *Store) StorageLimit(ctx context.Context, workspace string) (int64, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	c, err := capacityTx(ctx, tx, workspace)
	if err != nil {
		return 0, err
	}
	return c.StorageBytesEffective, tx.Commit(ctx)
}

func (s *Store) CapacityUsage(ctx context.Context, workspace string) (CapacityUsage, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return CapacityUsage{}, err
	}
	defer tx.Rollback(ctx)
	usage, err := capacityUsageTx(ctx, tx, workspace)
	if err != nil {
		return CapacityUsage{}, err
	}
	return usage, tx.Commit(ctx)
}

func capacityUsageTx(ctx context.Context, tx pgx.Tx, workspace string) (CapacityUsage, error) {
	c, err := capacityTx(ctx, tx, workspace)
	if err != nil {
		return CapacityUsage{}, err
	}
	usage := CapacityUsage{Capacity: c}
	if err = tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE disabled_at IS NULL), count(*) FILTER (WHERE disabled_at IS NULL AND role='editor') FROM memberships WHERE workspace_id=$1`, workspace).Scan(&usage.MemberCount, &usage.EditorCount); err != nil {
		return CapacityUsage{}, err
	}
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM workspace_invitations WHERE workspace_id=$1 AND revoked_at IS NULL AND accepted_at IS NULL AND expires_at>now()`, workspace).Scan(&usage.PendingInvites); err != nil {
		return CapacityUsage{}, err
	}
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM access_tokens WHERE workspace_id=$1 AND revoked_at IS NULL AND expires_at>now()`, workspace).Scan(&usage.TokenCount); err != nil {
		return CapacityUsage{}, err
	}
	if err = tx.QueryRow(ctx, `SELECT COALESCE((SELECT sum(size) FROM assets WHERE workspace_id=$1),0), COALESCE((SELECT sum(size) FROM upload_sessions WHERE workspace_id=$1 AND state IN ('uploading','checking') AND expires_at>now()),0)`, workspace).Scan(&usage.StorageUsedBytes, &usage.StorageReservedBytes); err != nil {
		return CapacityUsage{}, err
	}
	archiveReserved, err := archiveReservedTx(ctx, tx, workspace)
	if err != nil {
		return CapacityUsage{}, err
	}
	usage.StorageReservedBytes += archiveReserved
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM sandbox_inspections i JOIN runtime_runs r ON r.id=i.run_id WHERE r.workspace_id::text=$1 AND i.state IN ('prepared','committed','running','unknown')`, workspace).Scan(&usage.InspectInFlight); err != nil {
		return CapacityUsage{}, err
	}
	if err = tx.QueryRow(ctx, `SELECT COALESCE(array_agg(slot ORDER BY slot),ARRAY[]::text[]) FROM billing_inflight b WHERE workspace_id=$1 AND action='generation' AND (started_at >= now() - interval '20 minutes' OR EXISTS(SELECT 1 FROM runtime_image_batch_items i WHERE i.operation_id=b.slot))`, workspace).Scan(&usage.GenerationInFlightSlots); err != nil {
		return CapacityUsage{}, err
	}
	usage.GenerationInFlight = len(usage.GenerationInFlightSlots)
	return usage, nil
}

type seatCounts struct {
	members, editors, pending, pendingEditors int
}

func loadSeats(ctx context.Context, tx pgx.Tx, workspace string) (seatCounts, error) {
	var seats seatCounts
	err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE disabled_at IS NULL), count(*) FILTER (WHERE disabled_at IS NULL AND role='editor') FROM memberships WHERE workspace_id=$1`, workspace).Scan(&seats.members, &seats.editors)
	if err != nil {
		return seats, err
	}
	err = tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE role='editor') FROM workspace_invitations WHERE workspace_id=$1 AND revoked_at IS NULL AND accepted_at IS NULL AND expires_at>now()`, workspace).Scan(&seats.pending, &seats.pendingEditors)
	return seats, err
}

func assertInviteSeat(ctx context.Context, tx pgx.Tx, workspace, role string) error {
	cap, err := capacityTx(ctx, tx, workspace)
	if err != nil {
		return err
	}
	seats, err := loadSeats(ctx, tx, workspace)
	if err != nil {
		return err
	}
	if role == "editor" && seats.editors+seats.pendingEditors+1 > cap.Editors {
		if cap.Editors == 0 {
			return domain.E("membership_capacity", "这一档不能邀请编辑")
		}
		return domain.E("membership_capacity", fmt.Sprintf("这一档最多 %d 名编辑，当前已有 %d 名", cap.Editors, seats.editors+seats.pendingEditors))
	}
	if seats.members+seats.pending+1 > cap.Members {
		if cap.Members <= 1 {
			return domain.E("membership_capacity", "这一档只有所有者，不能邀请成员")
		}
		return domain.E("membership_capacity", fmt.Sprintf("这一档最多 %d 名成员（含所有者），当前已有 %d 名", cap.Members, seats.members+seats.pending))
	}
	return nil
}

func assertAcceptSeat(ctx context.Context, tx pgx.Tx, workspace, role string) error {
	cap, err := capacityTx(ctx, tx, workspace)
	if err != nil {
		return err
	}
	seats, err := loadSeats(ctx, tx, workspace)
	if err != nil {
		return err
	}
	if role == "editor" && seats.editors+1 > cap.Editors {
		if cap.Editors == 0 {
			return domain.E("membership_capacity", "这一档不能再加入编辑")
		}
		return domain.E("membership_capacity", fmt.Sprintf("这一档最多 %d 名编辑，当前已有 %d 名", cap.Editors, seats.editors))
	}
	if seats.members+1 > cap.Members {
		return domain.E("membership_capacity", fmt.Sprintf("这一档最多 %d 名成员（含所有者），当前已有 %d 名", cap.Members, seats.members))
	}
	return nil
}

func assertSeatChange(ctx context.Context, tx pgx.Tx, workspace string, prev, next seatCounts) error {
	cap, err := capacityTx(ctx, tx, workspace)
	if err != nil {
		return err
	}
	if next.editors > cap.Editors && next.editors > prev.editors {
		if cap.Editors == 0 {
			return domain.E("membership_capacity", "这一档不能设置编辑")
		}
		return domain.E("membership_capacity", fmt.Sprintf("这一档最多 %d 名编辑，当前调整后会有 %d 名", cap.Editors, next.editors))
	}
	if next.members > cap.Members && next.members > prev.members {
		return domain.E("membership_capacity", fmt.Sprintf("这一档最多 %d 名成员（含所有者），当前调整后会有 %d 名", cap.Members, next.members))
	}
	return nil
}

func assertTokenSeat(ctx context.Context, tx pgx.Tx, workspace, scope string) error {
	cap, err := capacityTx(ctx, tx, workspace)
	if err != nil {
		return err
	}
	if cap.Tokens == 0 {
		return domain.E("membership_capacity", "这一档不能签发密钥")
	}
	if scope == "write" && !cap.TokenWrite {
		return domain.E("membership_capacity", "这一档的密钥只能只读")
	}
	var n int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM access_tokens WHERE workspace_id=$1 AND revoked_at IS NULL AND expires_at>now()`, workspace).Scan(&n); err != nil {
		return err
	}
	if n >= cap.Tokens {
		return domain.E("membership_capacity", fmt.Sprintf("这一档最多 %d 把未过期密钥，当前已有 %d 把", cap.Tokens, n))
	}
	return nil
}

// AdmitInspection rejects a new technical inspection when the workspace is at its concurrent limit.
// stopping, succeeded, failed, cancelled and quarantined do not occupy a slot: stopping is already
// in the stop collector, and the other four are finished.
func AdmitInspection(ctx context.Context, tx pgx.Tx, workspace string) error {
	cap, err := capacityTx(ctx, tx, workspace)
	if err != nil {
		return err
	}
	if cap.InspectConcurrent == 0 {
		return domain.E("membership_capacity", "这一档不能新建素材检查")
	}
	var n int
	if err = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM sandbox_inspections i JOIN runtime_runs r ON r.id=i.run_id WHERE r.workspace_id::text=$1 AND i.state IN ('prepared','committed','running','unknown')) + (SELECT count(*) FROM sandbox_web_reads w JOIN runtime_runs r ON r.id=w.run_id WHERE r.workspace_id::text=$1 AND (w.state IN ('queued','prepared','committed','running','unknown','stopping') OR w.dispatch_count>0 AND NOT w.termination_proven))`, workspace).Scan(&n); err != nil {
		return err
	}
	if n >= cap.InspectConcurrent {
		return domain.E("membership_capacity", fmt.Sprintf("这一档同时最多 %d 项素材检查，请等当前检查结束", cap.InspectConcurrent))
	}
	return nil
}

func admitNumbers(c Capacity, action string) (concurrent, hits int, label string, ok bool) {
	switch action {
	case "generation":
		return c.GenerationConcurrent, c.GenerationPer10Min, "生成", true
	case "dictation":
		return c.DictationConcurrent, c.DictationPer10Min, "听写", true
	case "transcription":
		return c.TranscriptionConcurrent, c.TranscriptionPer10Min, "转写", true
	default:
		return 0, 0, "", false
	}
}

// GrantTier records a developer-source subscription for tests and local fixtures.
// It does not issue credit grants and is not an HTTP action.
func (s *Store) GrantTier(ctx context.Context, workspace, tier string) error {
	if _, ok := capacityByTier(tier); !ok || tier == "unsubscribed" {
		return domain.E("invalid_argument", "请选择有效的会员档位")
	}
	var credits int64
	for _, plan := range BillingPlans {
		if plan.ID == tier {
			credits = plan.Credits
		}
	}
	if credits < 1 {
		return domain.E("invalid_argument", "请选择有效的会员档位")
	}
	now := time.Now().UTC()
	_, err := s.Pool.Exec(ctx, `INSERT INTO billing_subscriptions(workspace_id,tier,cycle,monthly_credits,starts_at,ends_at,source) VALUES($1,$2,'month',$3,$4,$5,'developer') ON CONFLICT(workspace_id) DO UPDATE SET tier=excluded.tier,cycle='month',monthly_credits=excluded.monthly_credits,starts_at=excluded.starts_at,ends_at=excluded.ends_at,source='developer'`, workspace, tier, credits, now, now.Add(31*24*time.Hour))
	return err
}
