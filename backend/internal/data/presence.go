package data

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

const PresenceTTL = 45 * time.Second
const EditLeaseTTL = 60 * time.Second

var collaborationToken = regexp.MustCompile(`^[A-Za-z0-9_-]{32,128}$`)

type collaborationMember struct {
	Role     string
	Revision int64
	Archived bool
}

func collaborationAccess(ctx context.Context, q querier, p Principal, projectID string, edit, lock bool) (collaborationMember, error) {
	m := collaborationMember{}
	if !domain.ValidID(projectID) {
		return m, domain.E("invalid_argument", "项目身份必须为 UUID")
	}
	sql := `SELECT m.role,m.revision,p.status='archived' FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL`
	if lock {
		sql += ` FOR SHARE OF m`
	}
	if e := q.QueryRow(ctx, sql, projectID, p.WorkspaceID, p.UserID).Scan(&m.Role, &m.Revision, &m.Archived); e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return m, domain.E("not_found", "项目不存在或成员访问权限已撤销")
		}
		return m, e
	}
	if edit && (!editRole(m.Role) || p.TokenScope == "read") {
		return m, domain.E("forbidden", "此成员只能浏览，不能占用或接管编辑")
	}
	if edit && m.Archived {
		return m, domain.E("project_archived", "项目已归档，恢复后才能编辑")
	}
	return m, nil
}
func presenceStateValid(state domain.PresenceState) error {
	switch state.Surface {
	case "canvas", "storyboard", "timeline", "overview", "brief", "mask", "text", "design":
	default:
		return domain.E("invalid_argument", "未知协作编辑表面")
	}
	if state.Activity != "viewing" && state.Activity != "editing" {
		return domain.E("invalid_argument", "activity 仅支持 viewing 或 editing")
	}
	if state.ObjectID != "" && !domain.ValidID(state.ObjectID) || state.FollowingClientID != "" && !domain.ValidID(state.FollowingClientID) || len(state.Selection) > 30 {
		return domain.E("invalid_argument", "协作对象或选区无效")
	}
	for _, id := range state.Selection {
		if !domain.ValidID(id) {
			return domain.E("invalid_argument", "选区身份必须为 UUID")
		}
	}
	finite := func(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) && math.Abs(n) <= 1e9 }
	if (state.Camera != nil || state.Cursor != nil) && state.Surface != "canvas" {
		return domain.E("invalid_argument", "camera/cursor 使用画布坐标，仅在 canvas 表面发送")
	}
	if c := state.Camera; c != nil && (!finite(c.X) || !finite(c.Y) || !finite(c.Zoom) || c.Zoom < .01 || c.Zoom > 20) {
		return domain.E("invalid_argument", "画布视口无效")
	}
	if c := state.Cursor; c != nil && (!finite(c.X) || !finite(c.Y)) {
		return domain.E("invalid_argument", "光标坐标无效")
	}
	return nil
}
func validatePresenceReferences(ctx context.Context, q querier, projectID, branchID, clientID string, state domain.PresenceState) error {
	ids := append([]string{}, state.Selection...)
	if state.ObjectID != "" {
		ids = append(ids, state.ObjectID)
	}
	for _, id := range ids {
		var found bool
		if e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1 AND project_id=$2 AND branch_id=$3)`, id, projectID, branchID).Scan(&found); e != nil {
			return e
		}
		if !found {
			return domain.E("scope_mismatch", "协作对象必须属于当前项目方案")
		}
	}
	seen := map[string]bool{clientID: true}
	target := state.FollowingClientID
	for target != "" {
		if seen[target] || len(seen) > 32 {
			return domain.E("invalid_argument", "不能循环跟随视图")
		}
		seen[target] = true
		var next string
		e := q.QueryRow(ctx, `SELECT COALESCE(c.state->>'followingClientId','') FROM collaboration_clients c JOIN memberships m ON m.user_id=c.user_id AND m.workspace_id=c.workspace_id WHERE c.id=$1 AND c.project_id=$2 AND c.branch_id=$3 AND c.expires_at>clock_timestamp() AND m.disabled_at IS NULL`, target, projectID, branchID).Scan(&next)
		if errors.Is(e, pgx.ErrNoRows) {
			return domain.E("presence_unavailable", "被跟随窗口已离线或不在当前方案")
		}
		if e != nil {
			return e
		}
		target = next
	}
	return nil
}
func participant(ctx context.Context, q querier, clientID string) (domain.Participant, error) {
	v := domain.Participant{}
	var state []byte
	e := q.QueryRow(ctx, `SELECT c.id,c.branch_id,u.id,u.name,m.role,c.sequence,c.state,c.updated_at,c.expires_at FROM collaboration_clients c JOIN users u ON u.id=c.user_id JOIN memberships m ON m.user_id=c.user_id AND m.workspace_id=c.workspace_id WHERE c.id=$1 AND m.disabled_at IS NULL`, clientID).Scan(&v.ClientID, &v.BranchID, &v.User.ID, &v.User.Name, &v.User.Role, &v.Sequence, &state, &v.UpdatedAt, &v.ExpiresAt)
	if e == nil {
		e = json.Unmarshal(state, &v.State)
	}
	return v, e
}
func (s *Store) HeartbeatPresence(ctx context.Context, p Principal, projectID, clientID string, body domain.PresenceHeartbeat) (domain.Participant, error) {
	var zero domain.Participant
	if !domain.ValidID(clientID) || !domain.ValidID(body.BranchID) || !collaborationToken.MatchString(body.ClientToken) || body.Sequence < 1 || body.Sequence > 9007199254740991 {
		return zero, domain.E("invalid_argument", "clientId、clientToken、branchId 或 sequence 无效")
	}
	if p.TokenScope == "read" {
		return zero, domain.E("forbidden", "只读 API token 不能发布协作状态")
	}
	if e := presenceStateValid(body.State); e != nil {
		return zero, e
	}
	if body.State.Selection == nil {
		body.State.Selection = []string{}
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback(ctx)
	// Serialize client admission/follow changes with this project's command and lease lock.
	// This prevents two simultaneous follow updates from admitting a cycle.
	var locked string
	if e = tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, projectID, p.WorkspaceID).Scan(&locked); e != nil {
		return zero, domain.E("not_found", "项目不存在或无权访问")
	}
	member, e := collaborationAccess(ctx, tx, p, projectID, false, true)
	if e != nil {
		return zero, e
	}
	if _, e = branchRow(ctx, tx, projectID, body.BranchID); e != nil {
		return zero, e
	}
	if body.State.Activity == "editing" && (!editRole(member.Role) || member.Archived) {
		return zero, domain.E("forbidden", "当前成员或项目不能报告正在编辑")
	}
	if e = validatePresenceReferences(ctx, tx, projectID, body.BranchID, clientID, body.State); e != nil {
		return zero, e
	}
	if body.State.Activity == "editing" && (body.State.Surface == "timeline" || body.State.Surface == "mask") {
		kind, id := "mask", body.State.ObjectID
		if body.State.Surface == "timeline" {
			kind = "timeline"
			if e = tx.QueryRow(ctx, `SELECT timeline_id FROM branches WHERE id=$1`, body.BranchID).Scan(&id); e != nil {
				return zero, e
			}
		}
		var holds bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM edit_leases WHERE project_id=$1 AND branch_id=$2 AND resource_kind=$3 AND resource_id::text=$4 AND holder_user_id=$5 AND holder_client_id=$6 AND holder_membership_revision=$7 AND expires_at>clock_timestamp())`, projectID, body.BranchID, kind, id, p.UserID, clientID, member.Revision).Scan(&holds)
		if e != nil {
			return zero, e
		}
		if !holds {
			body.State.Activity = "viewing"
		}
	}
	var owner, project, token, branch string
	var sequence int64
	var oldState []byte
	e = tx.QueryRow(ctx, `SELECT user_id,project_id,token_hash,branch_id,sequence,state FROM collaboration_clients WHERE id=$1 FOR UPDATE`, clientID).Scan(&owner, &project, &token, &branch, &sequence, &oldState)
	state, _ := json.Marshal(body.State)
	if e == nil {
		if owner != p.UserID || project != projectID || token != Hash(body.ClientToken) {
			return zero, domain.E("forbidden", "此窗口身份不属于当前连接")
		}
		if body.Sequence < sequence {
			return zero, &domain.Error{Code: "presence_conflict", Message: "旧心跳不能覆盖较新的视图", Details: domain.Row{"currentSequence": sequence}}
		}
		if body.Sequence == sequence {
			var old domain.PresenceState
			json.Unmarshal(oldState, &old)
			if branch != body.BranchID || !reflect.DeepEqual(old, body.State) {
				return zero, domain.E("idempotency_conflict", "同一心跳序号不能用于不同视图")
			}
			return participant(ctx, tx, clientID)
		}
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return zero, e
	} else {
		var count int
		e = tx.QueryRow(ctx, `SELECT count(*) FROM collaboration_clients WHERE project_id=$1 AND expires_at>clock_timestamp()`, projectID).Scan(&count)
		if e != nil {
			return zero, e
		}
		if count >= 128 {
			return zero, domain.E("rate_limited", "此项目在线窗口过多，请关闭未使用窗口")
		}
	}
	tag, e := tx.Exec(ctx, `INSERT INTO collaboration_clients(id,workspace_id,project_id,branch_id,user_id,token_hash,sequence,state,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,clock_timestamp()+interval '45 seconds') ON CONFLICT(id) DO UPDATE SET branch_id=EXCLUDED.branch_id,sequence=EXCLUDED.sequence,state=EXCLUDED.state,updated_at=clock_timestamp(),expires_at=EXCLUDED.expires_at WHERE collaboration_clients.user_id=EXCLUDED.user_id AND collaboration_clients.project_id=EXCLUDED.project_id AND collaboration_clients.token_hash=EXCLUDED.token_hash AND collaboration_clients.sequence<EXCLUDED.sequence`, clientID, p.WorkspaceID, projectID, body.BranchID, p.UserID, Hash(body.ClientToken), body.Sequence, state)
	if e != nil {
		return zero, e
	}
	if tag.RowsAffected() != 1 {
		return zero, domain.E("presence_conflict", "窗口身份或心跳已由并发请求更新")
	}
	v, e := participant(ctx, tx, clientID)
	if e != nil {
		return zero, e
	}
	if v.Sequence != body.Sequence {
		return zero, domain.E("presence_conflict", "窗口心跳已由并发请求更新")
	}
	if e = tx.Commit(ctx); e != nil {
		return zero, e
	}
	return v, nil
}
func (s *Store) LeavePresence(ctx context.Context, p Principal, projectID, clientID, token string) error {
	if p.TokenScope == "read" {
		return domain.E("forbidden", "只读 API token 不能修改协作状态")
	}
	if _, e := collaborationAccess(ctx, s.Pool, p, projectID, false, false); e != nil {
		return e
	}
	if !domain.ValidID(clientID) || !collaborationToken.MatchString(token) {
		return domain.E("invalid_argument", "窗口身份无效")
	}
	// Leaving presence does not silently transfer a still-valid edit lease.
	_, e := s.Pool.Exec(ctx, `DELETE FROM collaboration_clients WHERE id=$1 AND project_id=$2 AND user_id=$3 AND token_hash=$4`, clientID, projectID, p.UserID, Hash(token))
	return e
}
func liveCollaborationClient(ctx context.Context, q querier, p Principal, projectID, clientID, token string) (string, error) {
	if !domain.ValidID(clientID) || !collaborationToken.MatchString(token) {
		return "", domain.E("invalid_argument", "请先建立协作窗口")
	}
	var branch string
	e := q.QueryRow(ctx, `SELECT branch_id FROM collaboration_clients WHERE id=$1 AND project_id=$2 AND workspace_id=$3 AND user_id=$4 AND token_hash=$5 AND expires_at>clock_timestamp()`, clientID, projectID, p.WorkspaceID, p.UserID, Hash(token)).Scan(&branch)
	if errors.Is(e, pgx.ErrNoRows) {
		return "", domain.E("presence_unavailable", "协作窗口已离线，请恢复心跳后重新检查作品版本")
	}
	return branch, e
}
