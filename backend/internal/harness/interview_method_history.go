package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type InterviewHistoryItemV1 struct {
	InvocationID    string    `json:"invocationId"`
	SkillRef        string    `json:"skillRef"`
	Title           string    `json:"title"`
	CreatedAt       time.Time `json:"createdAt"`
	ExpiresAt       time.Time `json:"expiresAt"`
	Revision        int64     `json:"revision"`
	Stage           string    `json:"stage"`
	ParentState     State     `json:"parentState"`
	ModelState      State     `json:"modelState"`
	Control         string    `json:"control"`
	IsOriginalActor bool      `json:"isOriginalActor"`
	InstallEnabled  bool      `json:"installEnabled"`
	CanContinue     bool      `json:"canContinue"`
	Availability    string    `json:"availability"`
	HasPackage      bool      `json:"hasPackage"`
	HasUnresolved   bool      `json:"hasUnresolved"`
}
type InterviewHistoryPageV1 struct {
	SchemaVersion int                      `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1   `json:"scope"`
	Items         []InterviewHistoryItemV1 `json:"items"`
	NextCursor    string                   `json:"nextCursor"`
}
type InterviewHistoryRecordV1 struct {
	Kind        string    `json:"kind"`
	ID          string    `json:"id"`
	State       string    `json:"state"`
	RecordedAt  time.Time `json:"recordedAt"`
	RequestHash string    `json:"requestHash"`
}
type InterviewHistoryRecordsV1 struct {
	SchemaVersion int                        `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1     `json:"scope"`
	Item          InterviewHistoryItemV1     `json:"item"`
	RecordsDigest string                     `json:"recordsDigest"`
	Records       []InterviewHistoryRecordV1 `json:"records"`
}

func interviewHistoryAvailability(v InterviewHistoryItemV1, role string, within bool) string {
	if v.HasPackage {
		return "complete"
	}
	if v.ParentState == Cancelled || v.ParentState == Failed || v.ParentState == Succeeded {
		return "ended"
	}
	if v.Control == "cancel" {
		return "ending"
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

// The suggestion child may succeed or fail while author work remains open.
// Only original parent authority and the actual fixed package end a production.
const interviewHistoryColumns = `i.invocation_id,i.frozen#>>'{request,skillRef}',COALESCE(NULLIF(i.draft->>'title',''),i.frozen#>>'{request,input,goal}'),i.created_at,i.created_at+make_interval(secs=>(i.frozen#>>'{request,input,maxDurationSeconds}')::integer),i.revision,
 CASE WHEN k.operation_id IS NOT NULL THEN 'complete' WHEN i.adopted_result IS NOT NULL THEN 'adopted' WHEN i.draft IS NOT NULL THEN 'authoring' ELSE 'suggestion' END,
 pr.state,mr.state,i.control,a.actor_id=$4,
 EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=i.frozen#>>'{request,methodSelection,installId}' AND s.workspace_id=a.workspace_id::text AND s.project_id=a.project_id::text AND s.status='enabled' AND s.dependency_lock_id=i.frozen#>>'{request,methodSelection,dependencyLockId}'),
 k.operation_id IS NOT NULL,
 (mr.state IN('waiting_external','interrupted') OR EXISTS(SELECT 1 FROM interview_method_cover_jobs c WHERE c.invocation_id=i.invocation_id AND c.state IN('queued','running','unknown')) OR EXISTS(SELECT 1 FROM interview_method_audio_actions x JOIN media_exports e ON e.id=x.job_id WHERE x.invocation_id=i.invocation_id AND e.state IN('queued','running'))),
 m.role,now()<i.created_at+make_interval(secs=>(i.frozen#>>'{request,input,maxDurationSeconds}')::integer)`
const interviewHistoryFrom = ` FROM interview_method_invocations i JOIN interview_method_admissions a ON a.invocation_id=i.invocation_id AND a.state='accepted' JOIN production_plans p ON p.id=i.invocation_id JOIN runtime_runs pr ON pr.id=p.run_id JOIN runtime_runs mr ON mr.id=i.run_id JOIN memberships m ON m.workspace_id=a.workspace_id AND m.user_id=$4 AND m.disabled_at IS NULL LEFT JOIN interview_method_packages k ON k.invocation_id=i.invocation_id WHERE a.workspace_id=$1 AND a.project_id=$2 AND a.branch_id=$3 `

func scanInterviewHistory(row pgx.Row) (v InterviewHistoryItemV1, e error) {
	var role string
	var within bool
	e = row.Scan(&v.InvocationID, &v.SkillRef, &v.Title, &v.CreatedAt, &v.ExpiresAt, &v.Revision, &v.Stage, &v.ParentState, &v.ModelState, &v.Control, &v.IsOriginalActor, &v.InstallEnabled, &v.HasPackage, &v.HasUnresolved, &role, &within)
	if e == nil {
		v.Availability = interviewHistoryAvailability(v, role, within)
		v.CanContinue = v.Availability == "available" || v.Availability == "paused"
	}
	return
}

// Metadata uses current membership and branch authority. Another author's
// canonical request is never retrieved by this list.
func (r *Repository) InterviewMethodHistory(ctx context.Context, s Scope, cursor string, limit int) (out InterviewHistoryPageV1, e error) {
	out = InterviewHistoryPageV1{SchemaVersion: 1, Scope: invocationIdentity(s), Items: []InterviewHistoryItemV1{}}
	limit, e = storyHistoryPageSize(limit)
	if e != nil {
		return
	}
	c, e := storyHistoryCursorRead(cursor, storyHistoryIdentity(s), "interview-history:"+s.ActorID, 0)
	if e != nil {
		return out, e
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, s, false); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT `+interviewHistoryColumns+interviewHistoryFrom+` AND (i.created_at,i.invocation_id)<($5,$6) ORDER BY i.created_at DESC,i.invocation_id DESC LIMIT $7`, s.WorkspaceID, s.ProjectID, s.BranchID, s.ActorID, c.At, c.ID, limit+1)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		v, err := scanInterviewHistory(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		out.Items = append(out.Items, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		v := out.Items[len(out.Items)-1]
		out.NextCursor = storyHistoryCursorWrite(storyHistoryCursor{Identity: storyHistoryIdentity(s), Parent: "interview-history:" + s.ActorID, At: v.CreatedAt, ID: v.InvocationID})
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	e = readStoryOutlineAuthority(ctx, r.Pool, s, false)
	return
}

// A complete bounded receipt index is read before and after HTTP hydration.
// Rejected actions are included even when the method revision did not change.
func (r *Repository) InterviewMethodHistoryRecords(ctx context.Context, s Scope, id string) (out InterviewHistoryRecordsV1, e error) {
	out = InterviewHistoryRecordsV1{SchemaVersion: 1, Scope: invocationIdentity(s), Records: []InterviewHistoryRecordV1{}}
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("INTERVIEW_HISTORY_INVALID", "原制作身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, s, false); e != nil {
		return out, e
	}
	out.Item, e = scanInterviewHistory(tx.QueryRow(ctx, `SELECT `+interviewHistoryColumns+interviewHistoryFrom+` AND i.invocation_id=$5 AND a.actor_id=$4`, s.WorkspaceID, s.ProjectID, s.BranchID, s.ActorID, id))
	if e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT kind,id,state,recorded_at,request_hash FROM (
 SELECT 'admission'::text kind,invocation_id id,state,recorded_at,request_hash FROM interview_method_admissions WHERE invocation_id=$1
 UNION ALL SELECT CASE WHEN kind='adopt' THEN 'adopt' ELSE 'action' END,message_id,state,recorded_at,request_hash FROM interview_method_actions WHERE invocation_id=$1
 UNION ALL SELECT 'audio',operation_id::text,state,recorded_at,request_hash FROM interview_method_audio_actions WHERE invocation_id=$1
 UNION ALL SELECT 'audio-review',operation_id::text,'applied',recorded_at,request_hash FROM interview_method_audio_reviews WHERE invocation_id=$1
 UNION ALL SELECT 'audio-review',operation_id::text,'rejected',recorded_at,request_hash FROM interview_method_audio_review_rejections WHERE invocation_id=$1
 UNION ALL SELECT 'cover',operation_id::text,'accepted',recorded_at,receipt->>'requestHash' FROM interview_method_cover_jobs WHERE invocation_id=$1
 UNION ALL SELECT 'cover-review',operation_id::text,'applied',recorded_at,request_hash FROM interview_method_cover_reviews WHERE invocation_id=$1
 UNION ALL SELECT 'cover-review',operation_id::text,'rejected',recorded_at,request_hash FROM interview_method_cover_review_rejections WHERE invocation_id=$1
 UNION ALL SELECT 'package',operation_id::text,'applied',recorded_at,request_hash FROM interview_method_packages WHERE invocation_id=$1
 UNION ALL SELECT 'package',operation_id::text,'rejected',recorded_at,request_hash FROM interview_method_package_rejections WHERE invocation_id=$1
 ) records ORDER BY recorded_at,id,kind LIMIT 4097`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v InterviewHistoryRecordV1
		if e = rows.Scan(&v.Kind, &v.ID, &v.State, &v.RecordedAt, &v.RequestHash); e != nil {
			rows.Close()
			return out, e
		}
		out.Records = append(out.Records, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Records) > 4096 {
		return out, invocationError("INTERVIEW_HISTORY_UNVERIFIABLE", "原操作超过完整恢复范围，请保留原制作")
	}
	digest := sha256.Sum256(marshal(out.Records))
	out.RecordsDigest = hex.EncodeToString(digest[:])
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	e = readStoryOutlineAuthority(ctx, r.Pool, s, false)
	return
}
