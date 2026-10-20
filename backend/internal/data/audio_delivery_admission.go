package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type AudioDeliveryAdmissionRejection struct {
	Kind          string               `json:"kind"`
	SchemaVersion int                  `json:"schemaVersion"`
	State         string               `json:"state"`
	ProjectID     string               `json:"projectId"`
	Request       AudioDeliveryRequest `json:"request"`
	Code          string               `json:"code"`
	Message       string               `json:"message"`
	RecordedAt    string               `json:"recordedAt"`
}

func audioDeliveryRejectable(err error) (*domain.Error, bool) {
	var reason *domain.Error
	if !errors.As(err, &reason) {
		return nil, false
	}
	switch reason.Code {
	case "audio_render_changed", "audio_render_unsupported", "invalid_argument":
		return reason, true
	default:
		return nil, false
	}
}

func readAudioDeliveryRejection(ctx context.Context, q ProjectProductionQuery, p Principal, project, id string, request *AudioDeliveryRequest, conflict bool) error {
	var actor, workspace, storedProject, hash, code, message, state string
	var raw []byte
	var created time.Time
	err := q.QueryRow(ctx, `SELECT actor_id::text,workspace_id::text,project_id::text,request_hash,request,state,code,message,created_at FROM audio_delivery_admissions WHERE id=$1`, id).Scan(&actor, &workspace, &storedProject, &hash, &raw, &state, &code, &message, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if actor != p.UserID || workspace != p.WorkspaceID || storedProject != project {
		if conflict {
			return domain.E("idempotency_conflict", "音频请求身份已用于另一份原请求")
		}
		return domain.E("not_found", "未找到此账户的音频请求记录")
	}
	var original AudioDeliveryRequest
	if json.Unmarshal(raw, &original) != nil || original.ID != id || original.ActorID != actor || original.WorkspaceID != workspace || ValidateAudioDeliveryRequest(p, original) != nil || hash != audioDeliveryRequestHash(original) || state != "rejected" {
		return domain.E("audio_render_unavailable", "原音频拒绝记录无法完整核验")
	}
	if _, ok := audioDeliveryRejectable(domain.E(code, message)); !ok {
		return domain.E("audio_render_unavailable", "原音频拒绝理由无法完整核验")
	}
	if request != nil && hash != audioDeliveryRequestHash(*request) {
		return domain.E("idempotency_conflict", "同一音频请求身份的原请求不同")
	}
	decision := AudioDeliveryAdmissionRejection{Kind: domain.AudioRenderKindV1, SchemaVersion: 1, State: "rejected", ProjectID: project, Request: original, Code: code, Message: message, RecordedAt: created.UTC().Format(time.RFC3339Nano)}
	out := domain.E("audio_render_rejected", "此原请求已明确拒绝，可以重新预检并创建新的请求")
	out.Details = domain.Row{"audioAdmission": decision}
	return out
}

// Rejection is committed under the same global audio-id lock as acceptance.
// If another request already committed, return its receipt instead. Unknown
// errors and uncertain commits are never described as definitive rejection.
func (s *Store) RejectAudioDelivery(ctx context.Context, p Principal, project string, request AudioDeliveryRequest, cause error) (*AudioDeliveryReceipt, error) {
	reason, ok := audioDeliveryRejectable(cause)
	if !ok {
		return nil, cause
	}
	if e := audioDeliveryPrincipal(p, true); e != nil {
		return nil, e
	}
	if e := ValidateAudioDeliveryRequest(p, request); e != nil {
		return nil, e
	}
	if !ValidAudioDeliveryID(project) {
		return nil, domain.E("invalid_argument", "音频项目身份无效")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	lockKey, e := audioDeliveryLockKey(request.ID)
	if e != nil {
		return nil, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, lockKey); e != nil {
		return nil, e
	}
	var role string
	e = tx.QueryRow(ctx, `SELECT m.role FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL FOR SHARE OF m`, project, p.WorkspaceID, p.UserID).Scan(&role)
	if e != nil || !editRole(role) {
		return nil, domain.E("forbidden", "记录音频接纳结果前当前编辑权限已失效")
	}
	prior, e := readAudioDelivery(ctx, tx, p, project, request.ID, true)
	if e != nil {
		return nil, e
	}
	if prior != nil {
		if audioDeliveryRequestHash(prior.Request) != audioDeliveryRequestHash(request) {
			return nil, domain.E("idempotency_conflict", "同一音频请求身份的原请求不同")
		}
		return prior, nil
	}
	if e = readAudioDeliveryRejection(ctx, tx, p, project, request.ID, &request, true); e != nil {
		return nil, e
	}
	raw, e := json.Marshal(request)
	if e != nil {
		return nil, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO audio_delivery_admissions(id,workspace_id,project_id,actor_id,request_hash,request,code,message) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, request.ID, p.WorkspaceID, project, p.UserID, audioDeliveryRequestHash(request), raw, reason.Code, reason.Message); e != nil {
		return nil, e
	}
	result := readAudioDeliveryRejection(ctx, tx, p, project, request.ID, &request, true)
	var de *domain.Error
	if !errors.As(result, &de) || de.Code != "audio_render_rejected" {
		return nil, domain.E("audio_render_unavailable", "拒绝记录尚无法完整核验")
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return nil, result
}
