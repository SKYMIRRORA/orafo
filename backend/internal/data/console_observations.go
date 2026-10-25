package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"regexp"
	"time"

	"orafo/internal/domain"
)

const ConsoleHeartbeatStaleSeconds = 60

type ConsoleAttemptObservation struct {
	OperationID     string    `json:"operationId"`
	Step            int       `json:"step"`
	Status          string    `json:"status"`
	RecordedAt      time.Time `json:"recordedAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	FeeStatus       string    `json:"feeStatus"`
	ReservedCredits *string   `json:"reservedCredits"`
	SettledCredits  *string   `json:"settledCredits"`
	PriceVersion    *string   `json:"priceVersion"`
	SKU             *string   `json:"sku"`
}
type ConsoleRunObservation struct {
	RunID           string                      `json:"runId"`
	State           string                      `json:"state"`
	CreatedAt       time.Time                   `json:"createdAt"`
	FirstRunningAt  *time.Time                  `json:"firstRunningAt"`
	QueueWaitMillis *int64                      `json:"queueWaitMillis"`
	QueueKind       string                      `json:"queueKind"`
	Attempts        []ConsoleAttemptObservation `json:"attempts"`
}
type ConsoleWorkerObservation struct {
	InstanceID     string    `json:"instanceId"`
	Kind           string    `json:"kind"`
	Queues         []string  `json:"queues"`
	State          string    `json:"state"`
	StartedAt      time.Time `json:"startedAt"`
	LastObservedAt time.Time `json:"lastObservedAt"`
	Freshness      string    `json:"freshness"`
}
type ConsoleObservations struct {
	Coverage              string                     `json:"coverage"`
	ServerObservedAt      time.Time                  `json:"serverObservedAt"`
	HeartbeatStaleSeconds int                        `json:"heartbeatStaleSeconds"`
	RunLimit              int                        `json:"runLimit"`
	AttemptLimit          int                        `json:"attemptLimit"`
	Runs                  []ConsoleRunObservation    `json:"runs"`
	Workers               []ConsoleWorkerObservation `json:"workers"`
	BackupStatus          string                     `json:"backupStatus"`
	AssetVerifications    []AssetVerificationReceipt `json:"assetVerifications"`
}

// Internal process collection only: never exposed as a browser mutation.
func (s *Store) RecordConsoleWorkerHeartbeat(ctx context.Context, instance, state string, queues []string) error {
	if !domain.ValidID(instance) || len(queues) == 0 || len(queues) > 64 || (state != "starting" && state != "ready" && state != "startup_failed" && state != "stopped") {
		return domain.E("invalid_argument", "工作进程观测身份或状态无效")
	}
	for _, queue := range queues {
		if !consoleQueueName.MatchString(queue) {
			return domain.E("invalid_argument", "工作队列名称无效")
		}
	}
	raw, _ := json.Marshal(queues)
	tag, err := s.Pool.Exec(ctx, `INSERT INTO console_worker_heartbeats(instance_id,kind,queues,state) VALUES($1,'general',$2,$3) ON CONFLICT(instance_id) DO UPDATE SET state=excluded.state,observed_at=clock_timestamp() WHERE console_worker_heartbeats.queues=excluded.queues AND console_worker_heartbeats.state NOT IN ('stopped','startup_failed')`, instance, raw, state)
	if err == nil && tag.RowsAffected() != 1 {
		return domain.E("conflict", "原进程已终止或队列身份发生变化")
	}
	return err
}

var consoleQueueName = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,120}$`)

func (s *Store) ConsoleObservations(ctx context.Context, p Principal) (ConsoleObservations, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out := ConsoleObservations{Coverage: "bounded_sample", HeartbeatStaleSeconds: ConsoleHeartbeatStaleSeconds, RunLimit: 100, AttemptLimit: 1000, Runs: []ConsoleRunObservation{}, Workers: []ConsoleWorkerObservation{}, BackupStatus: "uncollected"}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	var role string
	if err = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, domain.E("forbidden", "当前工作室访问权限已失效")
		}
		return out, err
	}
	var active bool
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp(),EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL)`, p.WorkspaceID, p.UserID).Scan(&out.ServerObservedAt, &active); err != nil {
		return out, err
	}
	if !active || p.TokenScope != "" {
		return out, domain.E("forbidden", "当前工作室访问权限已失效")
	}
	// Only the current actor's IDs and original ledger metadata. No request,
	// render, result, provider ticket, source content or credential is selected.
	rows, err := tx.Query(ctx, `SELECT r.id,r.state,r.created_at,(SELECT min(e.occurred_at) FROM runtime_events e WHERE e.run_id=r.id AND e.event_type='run.state_changed' AND e.payload->>'to'='running') FROM runtime_runs r WHERE r.workspace_id=$1 AND r.actor_id=$2 AND EXISTS(SELECT 1 FROM memberships m WHERE m.workspace_id=$1::uuid AND m.user_id=$2::uuid AND m.disabled_at IS NULL) ORDER BY r.created_at DESC,r.id LIMIT 100`, p.WorkspaceID, p.UserID)
	if err != nil {
		return out, err
	}
	ids := []string{}
	index := map[string]int{}
	for rows.Next() {
		v := ConsoleRunObservation{QueueKind: "unknown", Attempts: []ConsoleAttemptObservation{}}
		if err = rows.Scan(&v.RunID, &v.State, &v.CreatedAt, &v.FirstRunningAt); err != nil {
			rows.Close()
			return out, err
		}
		if v.FirstRunningAt != nil && !v.FirstRunningAt.Before(v.CreatedAt) && !v.FirstRunningAt.After(out.ServerObservedAt) {
			ms := v.FirstRunningAt.Sub(v.CreatedAt).Milliseconds()
			v.QueueWaitMillis = &ms
			v.QueueKind = "first_running_event"
		} else if v.FirstRunningAt == nil && v.State == "queued" && !v.CreatedAt.After(out.ServerObservedAt) {
			ms := out.ServerObservedAt.Sub(v.CreatedAt).Milliseconds()
			v.QueueWaitMillis = &ms
			v.QueueKind = "still_queued"
		}
		index[v.RunID] = len(out.Runs)
		ids = append(ids, v.RunID)
		out.Runs = append(out.Runs, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(ids) > 0 {
		rows, err = tx.Query(ctx, `SELECT a.run_id,a.operation_id,a.step,a.status,a.created_at,a.updated_at,COALESCE(h.status,'unrecorded'),h.reserved_credits::text,h.settled_credits::text,h.price_version,h.sku FROM runtime_attempts a JOIN runtime_runs r ON r.id=a.run_id LEFT JOIN billing_holds h ON h.workspace_id::text=r.workspace_id AND h.operation_id=a.operation_id WHERE a.run_id=ANY($1::text[]) AND r.workspace_id=$2 AND r.actor_id=$3 AND EXISTS(SELECT 1 FROM memberships m WHERE m.workspace_id=$2::uuid AND m.user_id=$3::uuid AND m.disabled_at IS NULL) ORDER BY a.created_at DESC,a.operation_id LIMIT 1000`, ids, p.WorkspaceID, p.UserID)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var id string
			v := ConsoleAttemptObservation{}
			if err = rows.Scan(&id, &v.OperationID, &v.Step, &v.Status, &v.RecordedAt, &v.UpdatedAt, &v.FeeStatus, &v.ReservedCredits, &v.SettledCredits, &v.PriceVersion, &v.SKU); err != nil {
				rows.Close()
				return out, err
			}
			i := index[id]
			out.Runs[i].Attempts = append(out.Runs[i].Attempts, v)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
	}
	rows, err = tx.Query(ctx, `SELECT instance_id,kind,queues,state,started_at,observed_at FROM console_worker_heartbeats ORDER BY observed_at DESC,instance_id LIMIT 100`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		v := ConsoleWorkerObservation{Freshness: "unknown"}
		var raw []byte
		if err = rows.Scan(&v.InstanceID, &v.Kind, &raw, &v.State, &v.StartedAt, &v.LastObservedAt); err != nil {
			rows.Close()
			return out, err
		}
		if err = json.Unmarshal(raw, &v.Queues); err != nil {
			rows.Close()
			return out, err
		}
		age := out.ServerObservedAt.Sub(v.LastObservedAt)
		if age >= 0 && age <= ConsoleHeartbeatStaleSeconds*time.Second {
			v.Freshness = "fresh"
		} else if age > ConsoleHeartbeatStaleSeconds*time.Second {
			v.Freshness = "stale"
		}
		out.Workers = append(out.Workers, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	out.AssetVerifications, err = readConsoleAssetVerifications(ctx, tx, p.WorkspaceID)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
