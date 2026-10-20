package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type NarrationHistoryItemV1 struct {
	InvocationID    string    `json:"invocationId"`
	SkillRef        string    `json:"skillRef"`
	Title           string    `json:"title"`
	CreatedAt       time.Time `json:"createdAt"`
	ExpiresAt       time.Time `json:"expiresAt"`
	Revision        int64     `json:"revision"`
	Stage           string    `json:"stage"`
	RunState        State     `json:"runState"`
	Control         string    `json:"control"`
	IsOriginalActor bool      `json:"isOriginalActor"`
	InstallEnabled  bool      `json:"installEnabled"`
	CanContinue     bool      `json:"canContinue"`
	Availability    string    `json:"availability"`
	HasPackage      bool      `json:"hasPackage"`
	TTSOperations   int       `json:"ttsOperations"`
	ASROperations   int       `json:"asrOperations"`
	LocalMixes      int       `json:"localMixes"`
}
type NarrationHistoryPageV1 struct {
	SchemaVersion int                      `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1   `json:"scope"`
	Items         []NarrationHistoryItemV1 `json:"items"`
	NextCursor    string                   `json:"nextCursor"`
}
type NarrationHistoryRecordV1 struct {
	Kind        string    `json:"kind"`
	ID          string    `json:"id"`
	State       string    `json:"state"`
	RecordedAt  time.Time `json:"recordedAt"`
	RequestHash string    `json:"requestHash"`
}
type NarrationHistoryRecordsV1 struct {
	SchemaVersion int                        `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1     `json:"scope"`
	InvocationID  string                     `json:"invocationId"`
	Revision      int64                      `json:"revision"`
	CanContinue   bool                       `json:"canContinue"`
	ExpiresAt     time.Time                  `json:"expiresAt"`
	RecordsDigest string                     `json:"recordsDigest"`
	Records       []NarrationHistoryRecordV1 `json:"records"`
}

func narrationHistoryAvailability(v NarrationHistoryItemV1, role string, within bool) string {
	if v.Stage == "complete" {
		return "complete"
	}
	if v.Control == "cancel" || v.RunState == Cancelled || v.RunState == Failed || v.RunState == Succeeded {
		return "ended"
	}
	if !v.IsOriginalActor || (role != "owner" && role != "editor") {
		return "read-only"
	}
	if !within {
		return "expired"
	}
	if !v.InstallEnabled {
		return "install-disabled"
	}
	if v.Control == "pause" {
		return "paused"
	}
	return "available"
}

// History enumerates metadata under current membership and branch authority.
// It neither extends a budget nor retrieves another author's canonical request.
func (r *Repository) NarrationMethodHistory(ctx context.Context, scope Scope, cursor string, limit int) (NarrationHistoryPageV1, error) {
	out := NarrationHistoryPageV1{SchemaVersion: 1, Scope: invocationIdentity(scope), Items: []NarrationHistoryItemV1{}}
	limit, e := storyHistoryPageSize(limit)
	if e != nil {
		return out, e
	}
	c, e := storyHistoryCursorRead(cursor, storyHistoryIdentity(scope), "narration-history", 0)
	if e != nil {
		return out, e
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT n.invocation_id,a.receipt#>>'{request,request,skillRef}',n.plan#>>'{input,outputTitle}',n.created_at,n.created_at+make_interval(secs=>(n.plan#>>'{budget,maxDurationSeconds}')::integer),n.revision,n.stage,r.state,p.control,n.actor_id=$4,
 EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.workspace_id=n.workspace_id::text AND s.project_id=n.project_id::text AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),
 EXISTS(SELECT 1 FROM narration_method_packages k WHERE k.invocation_id=n.invocation_id),n.tts_spent,n.asr_spent,n.mixes_spent,m.role,now()<n.created_at+make_interval(secs=>(n.plan#>>'{budget,maxDurationSeconds}')::integer)
 FROM narration_method_invocations n JOIN production_plans p ON p.id=n.invocation_id JOIN runtime_runs r ON r.id=p.run_id JOIN narration_method_admissions a ON a.invocation_id=n.invocation_id AND a.state='accepted' JOIN memberships m ON m.workspace_id=n.workspace_id AND m.user_id=$4 AND m.disabled_at IS NULL
 WHERE n.workspace_id=$1 AND n.project_id=$2 AND n.branch_id=$3 AND (n.created_at,n.invocation_id)<($5,$6) ORDER BY n.created_at DESC,n.invocation_id DESC LIMIT $7`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, c.At, c.ID, limit+1)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v NarrationHistoryItemV1
		var role string
		var within bool
		if e = rows.Scan(&v.InvocationID, &v.SkillRef, &v.Title, &v.CreatedAt, &v.ExpiresAt, &v.Revision, &v.Stage, &v.RunState, &v.Control, &v.IsOriginalActor, &v.InstallEnabled, &v.HasPackage, &v.TTSOperations, &v.ASROperations, &v.LocalMixes, &role, &within); e != nil {
			rows.Close()
			return out, e
		}
		v.Availability = narrationHistoryAvailability(v, role, within)
		v.CanContinue = v.Availability == "available" || v.Availability == "paused"
		out.Items = append(out.Items, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		v := out.Items[limit-1]
		out.NextCursor = storyHistoryCursorWrite(storyHistoryCursor{Identity: storyHistoryIdentity(scope), Parent: "narration-history", At: v.CreatedAt, ID: v.InvocationID})
	}
	return out, tx.Commit(ctx)
}

// Complete bounded index, read twice by a restoring client. Its digest includes
// rejected and received actions, whose changes need not increment the plan revision.
func (r *Repository) NarrationMethodHistoryRecords(ctx context.Context, scope Scope, id string) (NarrationHistoryRecordsV1, error) {
	out := NarrationHistoryRecordsV1{SchemaVersion: 1, Scope: invocationIdentity(scope), InvocationID: id, Records: []NarrationHistoryRecordV1{}}
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("NARRATION_HISTORY_INVALID", "原制作身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT n.revision,n.created_at+make_interval(secs=>(n.plan#>>'{budget,maxDurationSeconds}')::integer),
 m.role IN('owner','editor') AND n.stage<>'complete' AND p.control<>'cancel' AND r.state NOT IN('cancelled','failed','succeeded') AND now()<n.created_at+make_interval(secs=>(n.plan#>>'{budget,maxDurationSeconds}')::integer) AND EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.workspace_id=n.workspace_id::text AND s.project_id=n.project_id::text AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id')
 FROM narration_method_invocations n JOIN production_plans p ON p.id=n.invocation_id JOIN runtime_runs r ON r.id=p.run_id JOIN memberships m ON m.workspace_id=n.workspace_id AND m.user_id=$5 AND m.disabled_at IS NULL WHERE n.invocation_id=$1 AND n.workspace_id=$2 AND n.project_id=$3 AND n.branch_id=$4 AND n.actor_id=$5`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID).Scan(&out.Revision, &out.ExpiresAt, &out.CanContinue); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT kind,id,state,recorded_at,request_hash FROM (
 SELECT 'admission'::text kind,invocation_id id,state,recorded_at,request_hash FROM narration_method_admissions WHERE invocation_id=$1
 UNION ALL SELECT CASE WHEN kind IN('source-save','source-confirm') THEN 'text' WHEN kind='sound-create' THEN 'sound' WHEN kind LIKE 'control.%' THEN 'control' WHEN kind LIKE 'step:%' THEN 'step' ELSE 'invalid' END,message_id::text,state,recorded_at,request_hash FROM narration_method_actions WHERE invocation_id=$1
 ) records ORDER BY recorded_at,id,kind LIMIT 4097`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v NarrationHistoryRecordV1
		if e = rows.Scan(&v.Kind, &v.ID, &v.State, &v.RecordedAt, &v.RequestHash); e != nil {
			rows.Close()
			return out, e
		}
		if v.Kind == "invalid" {
			rows.Close()
			return out, invocationError("NARRATION_HISTORY_UNVERIFIABLE", "原操作类型无法核对")
		}
		out.Records = append(out.Records, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Records) > 4096 {
		return out, invocationError("NARRATION_HISTORY_UNVERIFIABLE", "原操作超过可完整恢复范围，请保留原制作")
	}
	digest := sha256.Sum256(marshal(out.Records))
	out.RecordsDigest = hex.EncodeToString(digest[:])
	return out, tx.Commit(ctx)
}
