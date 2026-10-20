package data

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func collaborationResource(ctx context.Context, q querier, projectID, kind, id string) (domain.LeaseResource, error) {
	v := domain.LeaseResource{ResourceKind: kind, ResourceID: id}
	if !domain.ValidID(id) {
		return v, domain.E("invalid_argument", "编辑资源身份无效")
	}
	var e error
	switch kind {
	case "timeline":
		e = q.QueryRow(ctx, `SELECT branch_id,name FROM timelines WHERE id=$1 AND project_id=$2`, id, projectID).Scan(&v.BranchID, &v.Title)
	case "document":
		e = q.QueryRow(ctx, `SELECT branch_id,title FROM creative_entities WHERE id=$1 AND project_id=$2 AND type IN ('sequence','design','panel') AND properties ? 'comic'`, id, projectID).Scan(&v.BranchID, &v.Title)
	case "mask":
		e = q.QueryRow(ctx, `SELECT branch_id,title FROM creative_entities WHERE id=$1 AND project_id=$2 AND type IN ('image','video','shot','character','location','prop','reference','panel','product')`, id, projectID).Scan(&v.BranchID, &v.Title)
	default:
		return v, domain.E("invalid_argument", "仅支持 timeline、mask 或漫画 document 编辑租约")
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return v, domain.E("not_found", "编辑资源不存在或不属于此项目")
	}
	return v, e
}
func leaseRecord(ctx context.Context, q querier, projectID, kind, id string) (domain.Row, error) {
	var b []byte
	e := q.QueryRow(ctx, `SELECT to_jsonb(l) FROM edit_leases l WHERE project_id=$1 AND resource_kind=$2 AND resource_id=$3`, projectID, kind, id).Scan(&b)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.Row{"generation": float64(0)}, nil
	}
	if e != nil {
		return nil, e
	}
	r := domain.Row{}
	e = json.Unmarshal(b, &r)
	return r, e
}
func rowTime(row domain.Row, key string) *time.Time {
	str := domain.String(row, key)
	if str == "" {
		return nil
	}
	t, e := time.Parse(time.RFC3339Nano, str)
	if e != nil {
		return nil
	}
	return &t
}
func memberPerson(ctx context.Context, q querier, workspaceID, userID string) (*domain.CollaborationPerson, int64, bool, error) {
	if userID == "" {
		return nil, 0, false, nil
	}
	person := &domain.CollaborationPerson{ID: userID}
	var revision int64
	var enabled bool
	e := q.QueryRow(ctx, `SELECT u.name,COALESCE(m.role,''),COALESCE(m.revision,0),COALESCE(m.disabled_at IS NULL AND m.id IS NOT NULL,false) FROM users u LEFT JOIN memberships m ON m.user_id=u.id AND m.workspace_id=$2 WHERE u.id=$1`, userID, workspaceID).Scan(&person.Name, &person.Role, &revision, &enabled)
	if e != nil {
		return nil, 0, false, e
	}
	return person, revision, enabled, nil
}
func leaseView(ctx context.Context, q querier, workspaceID, projectID string, res domain.LeaseResource, row domain.Row, now time.Time) (domain.EditLease, error) {
	v := domain.EditLease{LeaseResource: res, Generation: int64(domain.Number(row, "generation")), Status: "available", Requests: []domain.TakeoverRequest{}}
	var e error
	var revision int64
	var enabled bool
	if user := domain.String(row, "holder_user_id"); user != "" {
		v.Holder, revision, enabled, e = memberPerson(ctx, q, workspaceID, user)
		if e != nil {
			return v, e
		}
		v.ClientID = domain.String(row, "holder_client_id")
		v.ExpiresAt = rowTime(row, "expires_at")
		v.Status = "expired"
		if enabled && editRole(v.Holder.Role) && revision == int64(domain.Number(row, "holder_membership_revision")) && v.ExpiresAt != nil && v.ExpiresAt.After(now) {
			v.Status = "held"
		}
	}
	if until := rowTime(row, "reserved_until"); until != nil && until.After(now) {
		person, _, active, err := memberPerson(ctx, q, workspaceID, domain.String(row, "reserved_user_id"))
		if err != nil {
			return v, err
		}
		if active && person != nil && editRole(person.Role) {
			v.Status = "reserved"
			v.ReservedFor = person
			v.ReservedClientID = domain.String(row, "reserved_client_id")
			v.ReservedUntil = until
		}
	}
	rows, e := q.Query(ctx, `SELECT r.id,r.requested_generation,u.id,u.name,m.role,r.requester_client_id,r.reason,r.status,r.created_at,r.expires_at,m.disabled_at IS NULL AND m.updated_at<=r.created_at FROM edit_takeover_requests r JOIN users u ON u.id=r.requester_user_id JOIN memberships m ON m.user_id=u.id AND m.workspace_id=r.workspace_id WHERE r.project_id=$1 AND r.resource_kind=$2 AND r.resource_id=$3 AND r.created_at>clock_timestamp()-interval '5 minutes' ORDER BY r.created_at,r.id LIMIT 100`, projectID, res.ResourceKind, res.ResourceID)
	if e != nil {
		return v, e
	}
	defer rows.Close()
	for rows.Next() {
		var request domain.TakeoverRequest
		var enabled bool
		if e = rows.Scan(&request.ID, &request.Generation, &request.Requester.ID, &request.Requester.Name, &request.Requester.Role, &request.ClientID, &request.Reason, &request.Status, &request.CreatedAt, &request.ExpiresAt, &enabled); e != nil {
			return v, e
		}
		if request.Status == "pending" || request.Status == "offered" {
			if !enabled || !editRole(request.Requester.Role) {
				request.Status = "revoked"
			} else if !request.ExpiresAt.After(now) {
				request.Status = "expired"
			} else if request.Status == "offered" && domain.String(row, "reserved_request_id") != request.ID {
				request.Status = "superseded"
			} else if request.Status == "pending" && request.Generation != v.Generation {
				request.Status = "superseded"
			}
		}
		v.Requests = append(v.Requests, request)
	}
	if v.Status == "reserved" {
		valid := false
		for _, request := range v.Requests {
			if request.ID == domain.String(row, "reserved_request_id") && request.Status == "offered" {
				valid = true
			}
		}
		if !valid {
			v.Status = "available"
			v.ReservedFor = nil
			v.ReservedClientID = ""
			v.ReservedUntil = nil
		}
	}
	return v, rows.Err()
}
func (s *Store) EditLease(ctx context.Context, p Principal, projectID, kind, id string) (domain.EditLease, error) {
	if _, e := collaborationAccess(ctx, s.Pool, p, projectID, false, false); e != nil {
		return domain.EditLease{}, e
	}
	res, e := collaborationResource(ctx, s.Pool, projectID, kind, id)
	if e != nil {
		return domain.EditLease{}, e
	}
	row, e := leaseRecord(ctx, s.Pool, projectID, kind, id)
	if e != nil {
		return domain.EditLease{}, e
	}
	now, e := collaborationNow(ctx, s.Pool)
	if e != nil {
		return domain.EditLease{}, e
	}
	return leaseView(ctx, s.Pool, p.WorkspaceID, projectID, res, row, now)
}
func leaseError(code, message string, v domain.EditLease) error {
	return &domain.Error{Code: code, Message: message, Details: domain.Row{"lease": v}}
}
func holderMatches(row domain.Row, p Principal, body domain.LeaseAction) bool {
	return domain.String(row, "holder_user_id") == p.UserID && domain.String(row, "holder_client_id") == body.ClientID && domain.String(row, "token_hash") == Hash(body.Token) && int64(domain.Number(row, "generation")) == body.ExpectedGeneration
}
func (s *Store) ApplyLeaseAction(ctx context.Context, p Principal, projectID, kind, id string, body domain.LeaseAction) (domain.LeaseReceipt, error) {
	zero := domain.LeaseReceipt{}
	if !domain.ValidID(body.OperationID) || body.ExpectedGeneration < 0 || len(body.Reason) > 1000 || body.RequestID != "" && !domain.ValidID(body.RequestID) {
		return zero, domain.E("invalid_argument", "租约 operationId、代次、请求或说明无效")
	}
	switch body.Action {
	case "acquire", "renew", "release", "requestTakeover", "deny", "requestWithdraw", "takeover":
	default:
		return zero, domain.E("invalid_argument", "未知租约动作")
	}
	if body.Action == "acquire" || body.Action == "renew" || body.Action == "release" || body.Action == "deny" || body.Action == "takeover" {
		if !collaborationToken.MatchString(body.Token) {
			return zero, domain.E("invalid_argument", "租约 token 需要独立的本机随机密钥")
		}
	}
	if (body.Action == "requestTakeover" || body.Action == "takeover") && strings.TrimSpace(body.Reason) == "" {
		return zero, domain.E("invalid_argument", "请说明申请或接管原因")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback(ctx)
	var locked string
	if e = tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, projectID, p.WorkspaceID).Scan(&locked); e != nil {
		return zero, domain.E("not_found", "项目不存在或无权访问")
	}
	member, e := collaborationAccess(ctx, tx, p, projectID, true, true)
	if e != nil {
		return zero, e
	}
	branch, e := liveCollaborationClient(ctx, tx, p, projectID, body.ClientID, body.ClientToken)
	if e != nil {
		return zero, e
	}
	res, e := collaborationResource(ctx, tx, projectID, kind, id)
	if e != nil {
		return zero, e
	}
	if branch != res.BranchID && body.Action != "release" && body.Action != "requestWithdraw" {
		return zero, domain.E("scope_mismatch", "编辑租约必须属于此窗口当前方案")
	}
	now, e := collaborationNow(ctx, tx)
	if e != nil {
		return zero, e
	}
	encoded, _ := json.Marshal(domain.Row{"projectId": projectID, "resourceKind": kind, "resourceId": id, "body": body})
	fingerprint := Hash(string(encoded))
	var previousHash, previousActor string
	var previous []byte
	e = tx.QueryRow(ctx, `SELECT request_hash,actor_id,receipt FROM edit_lease_operations WHERE id=$1`, body.OperationID).Scan(&previousHash, &previousActor, &previous)
	if e == nil {
		if previousHash != fingerprint || previousActor != p.UserID {
			return zero, domain.E("idempotency_conflict", "此 operationId 已用于其他租约动作")
		}
		var receipt domain.LeaseReceipt
		json.Unmarshal(previous, &receipt)
		row, err := leaseRecord(ctx, tx, projectID, kind, id)
		if err != nil {
			return zero, err
		}
		receipt.Lease, err = leaseView(ctx, tx, p.WorkspaceID, projectID, res, row, now)
		if err != nil {
			return zero, err
		}
		receipt.Replayed = true
		receipt.ServerTime = now
		if receipt.Lease.Status == "held" && holderMatches(row, p, domain.LeaseAction{ClientID: body.ClientID, Token: body.Token, ExpectedGeneration: receipt.Lease.Generation}) {
			receipt.Proof = &domain.EditLeaseProof{ResourceKind: kind, ResourceID: id, ClientID: body.ClientID, Token: body.Token, Generation: receipt.Lease.Generation}
		}
		return receipt, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return zero, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO edit_leases(workspace_id,project_id,branch_id,resource_kind,resource_id) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, p.WorkspaceID, projectID, res.BranchID, kind, id)
	if e != nil {
		return zero, e
	}
	row, e := leaseRecord(ctx, tx, projectID, kind, id)
	if e != nil {
		return zero, e
	}
	before, e := leaseView(ctx, tx, p.WorkspaceID, projectID, res, row, now)
	if e != nil {
		return zero, e
	}
	if before.Generation != body.ExpectedGeneration {
		return zero, leaseError("lease_conflict", "编辑控制已变化，请检查当前持有人和代次", before)
	}
	requestID := ""
	requestByID := func() (domain.TakeoverRequest, error) {
		for _, r := range before.Requests {
			if r.ID == body.RequestID {
				return r, nil
			}
		}
		return domain.TakeoverRequest{}, domain.E("not_found", "接管请求不存在或已过期")
	}
	switch body.Action {
	case "acquire", "takeover":
		if before.Status == "held" {
			if body.Action == "acquire" && holderMatches(row, p, body) {
				break
			}
			if body.Action != "takeover" || member.Role != "owner" {
				return zero, leaseError("lease_held", "其他窗口正在编辑；请申请接管或等待释放", before)
			}
		}
		if before.Status == "reserved" {
			reserved := body.Action == "takeover" && before.ReservedFor.ID == p.UserID && before.ReservedClientID == body.ClientID && body.RequestID == domain.String(row, "reserved_request_id")
			if !reserved && (body.Action != "takeover" || member.Role != "owner") {
				return zero, leaseError("lease_reserved", "已为指定申请窗口保留领取权", before)
			}
			if reserved {
				requestID = body.RequestID
				_, e = tx.Exec(ctx, `UPDATE edit_takeover_requests SET status='claimed',resolved_at=clock_timestamp() WHERE id=$1`, requestID)
				if e != nil {
					return zero, e
				}
			}
		}
		_, e = tx.Exec(ctx, `UPDATE edit_leases SET generation=generation+1,holder_user_id=$4,holder_client_id=$5,holder_membership_revision=$6,token_hash=$7,acquired_at=clock_timestamp(),renewed_at=clock_timestamp(),expires_at=clock_timestamp()+interval '60 seconds',reserved_user_id=NULL,reserved_client_id=NULL,reserved_request_id=NULL,reserved_until=NULL WHERE project_id=$1 AND resource_kind=$2 AND resource_id=$3`, projectID, kind, id, p.UserID, body.ClientID, member.Revision, Hash(body.Token))
	case "renew", "release", "deny":
		if !holderMatches(row, p, body) || before.Status != "held" {
			return zero, leaseError("lease_lost", "此窗口已失去编辑租约；保留草稿并重新核对版本", before)
		}
		if body.Action == "renew" {
			tag, err := tx.Exec(ctx, `UPDATE edit_leases SET renewed_at=clock_timestamp(),expires_at=clock_timestamp()+interval '60 seconds' WHERE project_id=$1 AND resource_kind=$2 AND resource_id=$3 AND expires_at>clock_timestamp()`, projectID, kind, id)
			if err != nil {
				return zero, err
			}
			if tag.RowsAffected() != 1 {
				return zero, leaseError("lease_lost", "续期前租约已到期，请重新取得编辑控制", before)
			}
			break
		}
		if body.Action == "deny" {
			request, err := requestByID()
			if err != nil {
				return zero, err
			}
			if request.Status != "pending" || request.Generation != before.Generation {
				return zero, domain.E("lease_conflict", "此请求已处理或不再对应当前租约")
			}
			requestID = request.ID
			_, e = tx.Exec(ctx, `UPDATE edit_takeover_requests SET status='declined',resolved_at=clock_timestamp() WHERE id=$1`, requestID)
			break
		}
		_, e = tx.Exec(ctx, `UPDATE edit_leases SET generation=generation+1,holder_user_id=NULL,holder_client_id=NULL,holder_membership_revision=NULL,token_hash=NULL,expires_at=NULL WHERE project_id=$1 AND resource_kind=$2 AND resource_id=$3`, projectID, kind, id)
		if e != nil {
			return zero, e
		}
		if body.RequestID != "" {
			request, err := requestByID()
			if err != nil {
				return zero, err
			}
			if request.Status != "pending" || request.Generation != before.Generation {
				return zero, domain.E("lease_conflict", "不能让出给已处理或失效的申请")
			}
			requestID = request.ID
			_, e = tx.Exec(ctx, `UPDATE edit_takeover_requests SET status='offered',expires_at=clock_timestamp()+interval '30 seconds',resolved_at=clock_timestamp() WHERE id=$1`, requestID)
			if e != nil {
				return zero, e
			}
			_, e = tx.Exec(ctx, `UPDATE edit_leases SET reserved_user_id=$4,reserved_client_id=$5,reserved_request_id=$6,reserved_until=clock_timestamp()+interval '30 seconds' WHERE project_id=$1 AND resource_kind=$2 AND resource_id=$3`, projectID, kind, id, request.Requester.ID, request.ClientID, requestID)
		}
	case "requestTakeover":
		if before.Status != "held" || before.Holder.ID == p.UserID && before.ClientID == body.ClientID {
			return zero, leaseError("lease_conflict", "当前资源无需向此窗口申请接管", before)
		}
		for _, request := range before.Requests {
			if request.ClientID == body.ClientID && request.Requester.ID == p.UserID && request.Status == "pending" {
				return zero, domain.E("lease_conflict", "此窗口已有待处理的接管申请")
			}
		}
		requestID = body.OperationID
		_, e = tx.Exec(ctx, `INSERT INTO edit_takeover_requests(id,workspace_id,project_id,branch_id,resource_kind,resource_id,requested_generation,requester_user_id,requester_client_id,reason,status,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'pending',clock_timestamp()+interval '2 minutes')`, requestID, p.WorkspaceID, projectID, res.BranchID, kind, id, before.Generation, p.UserID, body.ClientID, strings.TrimSpace(body.Reason))
	case "requestWithdraw":
		request, err := requestByID()
		if err != nil {
			return zero, err
		}
		if request.Requester.ID != p.UserID || request.ClientID != body.ClientID {
			return zero, domain.E("forbidden", "只能撤回自己此窗口的申请")
		}
		if request.Status != "pending" && request.Status != "offered" {
			return zero, domain.E("lease_conflict", "此请求已结束")
		}
		requestID = request.ID
		_, e = tx.Exec(ctx, `UPDATE edit_takeover_requests SET status='withdrawn',resolved_at=clock_timestamp() WHERE id=$1`, requestID)
		if e != nil {
			return zero, e
		}
		if domain.String(row, "reserved_request_id") == requestID {
			_, e = tx.Exec(ctx, `UPDATE edit_leases SET generation=generation+1,reserved_user_id=NULL,reserved_client_id=NULL,reserved_request_id=NULL,reserved_until=NULL WHERE project_id=$1 AND resource_kind=$2 AND resource_id=$3`, projectID, kind, id)
		}
	}
	if e != nil {
		return zero, e
	}
	afterRow, e := leaseRecord(ctx, tx, projectID, kind, id)
	if e != nil {
		return zero, e
	}
	after, e := leaseView(ctx, tx, p.WorkspaceID, projectID, res, afterRow, now)
	if e != nil {
		return zero, e
	}
	receipt := domain.LeaseReceipt{OperationID: body.OperationID, Action: body.Action, Lease: after, RequestID: requestID, ServerTime: now}
	stored, _ := json.Marshal(receipt)
	_, e = tx.Exec(ctx, `INSERT INTO edit_lease_operations(id,workspace_id,project_id,actor_id,action,request_hash,receipt) VALUES($1,$2,$3,$4,$5,$6,$7)`, body.OperationID, p.WorkspaceID, projectID, p.UserID, body.Action, fingerprint, stored)
	if e != nil {
		return zero, e
	}
	if body.Action != "renew" {
		bb, _ := json.Marshal(before)
		ab, _ := json.Marshal(after)
		_, e = tx.Exec(ctx, `INSERT INTO edit_lease_audit(workspace_id,project_id,branch_id,resource_kind,resource_id,operation_id,actor_id,action,reason,before_state,after_state) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, p.WorkspaceID, projectID, res.BranchID, kind, id, body.OperationID, p.UserID, body.Action, strings.TrimSpace(body.Reason), bb, ab)
		if e != nil {
			return zero, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return zero, e
	}
	if after.Status == "held" && holderMatches(afterRow, p, domain.LeaseAction{ClientID: body.ClientID, Token: body.Token, ExpectedGeneration: after.Generation}) {
		receipt.Proof = &domain.EditLeaseProof{ResourceKind: kind, ResourceID: id, ClientID: body.ClientID, Token: body.Token, Generation: after.Generation}
	}
	return receipt, nil
}
