package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
	"time"
)

type LongVideoHistoryItemV1 struct {
	InvocationID       string    `json:"invocationId"`
	SkillRef           string    `json:"skillRef"`
	Title              string    `json:"title"`
	SourceName         string    `json:"sourceName"`
	SourceDurationTick int64     `json:"sourceDurationTick"`
	SourceTimebase     int64     `json:"sourceTimebase"`
	BranchName         string    `json:"branchName"`
	AuthorName         string    `json:"authorName"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
	ExpiresAt          time.Time `json:"expiresAt"`
	Revision           int64     `json:"revision"`
	AdmissionState     string    `json:"admissionState"`
	Stage              string    `json:"stage"`
	ParentState        State     `json:"parentState"`
	ModelState         State     `json:"modelState"`
	Control            string    `json:"control"`
	IsOriginalActor    bool      `json:"isOriginalActor"`
	InstallEnabled     bool      `json:"installEnabled"`
	CanContinue        bool      `json:"canContinue"`
	Availability       string    `json:"availability"`
	HasPackage         bool      `json:"hasPackage"`
	HasUnresolved      bool      `json:"hasUnresolved"`
	VersionCount       int       `json:"versionCount"`
}
type LongVideoHistoryPageV1 struct {
	SchemaVersion int                      `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1   `json:"scope"`
	Items         []LongVideoHistoryItemV1 `json:"items"`
	NextCursor    string                   `json:"nextCursor"`
}
type LongVideoHistorySummaryV1 struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1 `json:"scope"`
	Item          LongVideoHistoryItemV1 `json:"item"`
}
type LongVideoHistoryRecordV1 struct {
	Kind        string    `json:"kind"`
	ID          string    `json:"id"`
	State       string    `json:"state"`
	RecordedAt  time.Time `json:"recordedAt"`
	RequestHash string    `json:"requestHash"`
}
type LongVideoHistoryRecordsV1 struct {
	SchemaVersion int                        `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1     `json:"scope"`
	Item          LongVideoHistoryItemV1     `json:"item"`
	RecordsDigest string                     `json:"recordsDigest"`
	Records       []LongVideoHistoryRecordV1 `json:"records"`
}

// This index contains original identities, including explicit rejections. It is
// never authority to send an operation or reinterpret another author's request.
const longVideoHistoryRecordUnion = `
 SELECT 'admission'::text kind,invocation_id id,state,recorded_at,request_hash FROM long_video_method_admissions WHERE invocation_id=$1
 UNION ALL SELECT CASE WHEN kind='adopt' THEN 'adopt' ELSE 'action' END,message_id,state,recorded_at,request_hash FROM long_video_method_actions WHERE invocation_id=$1
 UNION ALL SELECT 'cover',operation_id::text,'accepted',recorded_at,receipt->>'requestHash' FROM long_video_method_cover_jobs WHERE invocation_id=$1
 UNION ALL SELECT 'cover-review',operation_id::text,'applied',recorded_at,receipt->>'requestHash' FROM long_video_method_cover_reviews WHERE invocation_id=$1
 UNION ALL SELECT 'cover-review',operation_id::text,'rejected',recorded_at,request_hash FROM long_video_method_cover_review_rejections WHERE invocation_id=$1
 UNION ALL SELECT 'package',operation_id::text,'applied',recorded_at,request_hash FROM long_video_method_packages WHERE invocation_id=$1
 UNION ALL SELECT 'package',operation_id::text,'rejected',recorded_at,request_hash FROM long_video_method_package_rejections WHERE invocation_id=$1`

func longVideoHistoryAvailability(v LongVideoHistoryItemV1, role string, within bool, projectStatus string) string {
	if v.AdmissionState == "rejected" {
		return "rejected"
	}
	if v.HasPackage {
		return "complete"
	}
	if v.ParentState == Cancelled || v.ParentState == Failed || v.ParentState == Succeeded {
		return "ended"
	}
	if v.Control == "cancel" {
		return "ending"
	}
	if projectStatus != "active" || !v.IsOriginalActor || (role != "owner" && role != "editor") {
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

var longVideoHistoryColumns = `a.invocation_id,COALESCE(i.frozen#>>'{request,skillRef}',a.receipt#>>'{request,request,skillRef}'),COALESCE(NULLIF(i.draft->>'title',''),i.frozen#>>'{request,input,goal}',a.receipt#>>'{request,request,input,goal}'),
 COALESCE(i.frozen#>>'{source,media,name}',''),COALESCE((i.frozen#>>'{source,media,durationTick}')::bigint,0),COALESCE((i.frozen#>>'{source,media,timebase}')::bigint,0),b.name,u.name,
 a.recorded_at,GREATEST(a.recorded_at,pr.updated_at,mr.updated_at,(SELECT max(recorded_at) FROM (` + strings.ReplaceAll(longVideoHistoryRecordUnion, "$1", "a.invocation_id") + `) history_dates)),
 a.recorded_at+make_interval(secs=>COALESCE((i.frozen#>>'{request,input,maxDurationSeconds}')::integer,(a.receipt#>>'{request,request,input,maxDurationSeconds}')::integer)),COALESCE(i.revision,0),a.state,
 CASE WHEN a.state='rejected' THEN 'rejected' WHEN k.operation_id IS NOT NULL THEN 'complete' WHEN i.adopted_result IS NOT NULL THEN 'adopted' WHEN i.draft IS NOT NULL THEN 'authoring' ELSE 'suggestion' END,
 COALESCE(pr.state,''),COALESCE(mr.state,''),COALESCE(i.control,''),a.actor_id=$4,
 EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=i.frozen#>>'{request,methodSelection,installId}' AND s.workspace_id=a.workspace_id::text AND s.project_id=a.project_id::text AND s.status='enabled' AND s.revision=(i.frozen#>>'{request,methodSelection,expectedRevision}')::bigint AND s.dependency_lock_id=i.frozen#>>'{request,methodSelection,dependencyLockId}'),
 k.operation_id IS NOT NULL,
 COALESCE(mr.state IN('waiting_external','interrupted'),false) OR EXISTS(SELECT 1 FROM runtime_attempts pending WHERE pending.run_id=i.run_id AND pending.status IN('dispatching','accepted_pending','unknown_outcome')) OR EXISTS(SELECT 1 FROM long_video_method_cover_jobs c WHERE c.invocation_id=a.invocation_id AND c.state IN('queued','running','unknown')),
 COALESCE((SELECT jsonb_array_length(x.receipt#>'{plan,longVideo,outputs}') FROM long_video_method_actions x WHERE x.invocation_id=a.invocation_id AND x.kind='adopt' AND x.state='applied'),0),
 m.role,hp.status,now()<a.recorded_at+make_interval(secs=>COALESCE((i.frozen#>>'{request,input,maxDurationSeconds}')::integer,(a.receipt#>>'{request,request,input,maxDurationSeconds}')::integer))`

const longVideoHistoryFrom = ` FROM long_video_method_admissions a
 JOIN projects hp ON hp.id=a.project_id AND hp.workspace_id=a.workspace_id
 JOIN branches b ON b.id=a.branch_id AND b.project_id=a.project_id AND b.workspace_id=a.workspace_id
 JOIN users u ON u.id=a.actor_id
 JOIN memberships m ON m.workspace_id=a.workspace_id AND m.user_id=$4 AND m.disabled_at IS NULL
 LEFT JOIN long_video_method_invocations i ON i.invocation_id=a.invocation_id
 LEFT JOIN production_plans p ON p.id=i.invocation_id
 LEFT JOIN runtime_runs pr ON pr.id=p.run_id
 LEFT JOIN runtime_runs mr ON mr.id=i.run_id
 LEFT JOIN long_video_method_packages k ON k.invocation_id=i.invocation_id
 WHERE a.workspace_id=$1 AND a.project_id=$2 AND a.branch_id=$3 `

func scanLongVideoHistory(row pgx.Row) (v LongVideoHistoryItemV1, e error) {
	var role, projectStatus string
	var within bool
	e = row.Scan(&v.InvocationID, &v.SkillRef, &v.Title, &v.SourceName, &v.SourceDurationTick, &v.SourceTimebase, &v.BranchName, &v.AuthorName, &v.CreatedAt, &v.UpdatedAt, &v.ExpiresAt, &v.Revision, &v.AdmissionState, &v.Stage, &v.ParentState, &v.ModelState, &v.Control, &v.IsOriginalActor, &v.InstallEnabled, &v.HasPackage, &v.HasUnresolved, &v.VersionCount, &role, &projectStatus, &within)
	if e != nil {
		return
	}
	if !domain.ValidProjectRecipeID(v.InvocationID) || (v.AdmissionState != "accepted" && v.AdmissionState != "rejected") || (v.AdmissionState == "accepted" && (v.ParentState == "" || v.ModelState == "" || v.Revision < 1 || v.SourceTimebase < 1)) {
		return v, invocationError("LONG_VIDEO_HISTORY_UNVERIFIABLE", "原提案与制作身份无法完整核对")
	}
	v.Availability = longVideoHistoryAvailability(v, role, within, projectStatus)
	v.CanContinue = v.Availability == "available" || v.Availability == "paused"
	return
}
func (r *Repository) LongVideoMethodHistory(ctx context.Context, s Scope, cursor string, limit int) (out LongVideoHistoryPageV1, e error) {
	out = LongVideoHistoryPageV1{SchemaVersion: 1, Scope: invocationIdentity(s), Items: []LongVideoHistoryItemV1{}}
	limit, e = storyHistoryPageSize(limit)
	if e != nil {
		return
	}
	c, e := storyHistoryCursorRead(cursor, storyHistoryIdentity(s), "long-video-history:"+s.ActorID, 0)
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
	rows, e := tx.Query(ctx, `SELECT `+longVideoHistoryColumns+longVideoHistoryFrom+` AND (a.recorded_at,a.invocation_id)<($5,$6) ORDER BY a.recorded_at DESC,a.invocation_id DESC LIMIT $7`, s.WorkspaceID, s.ProjectID, s.BranchID, s.ActorID, c.At, c.ID, limit+1)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		v, err := scanLongVideoHistory(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		out.Items = append(out.Items, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		v := out.Items[len(out.Items)-1]
		out.NextCursor = storyHistoryCursorWrite(storyHistoryCursor{Identity: storyHistoryIdentity(s), Parent: "long-video-history:" + s.ActorID, At: v.CreatedAt, ID: v.InvocationID})
	}
	if e = tx.Commit(ctx); e != nil {
		return
	}
	e = readStoryOutlineAuthority(ctx, r.Pool, s, false)
	return
}
func (r *Repository) LongVideoMethodHistorySummary(ctx context.Context, s Scope, id string) (out LongVideoHistorySummaryV1, e error) {
	out = LongVideoHistorySummaryV1{SchemaVersion: 1, Scope: invocationIdentity(s)}
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("LONG_VIDEO_HISTORY_INVALID", "原提案身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, s, false); e != nil {
		return
	}
	out.Item, e = scanLongVideoHistory(tx.QueryRow(ctx, `SELECT `+longVideoHistoryColumns+longVideoHistoryFrom+` AND a.invocation_id=$5`, s.WorkspaceID, s.ProjectID, s.BranchID, s.ActorID, id))
	if e != nil {
		return
	}
	if e = tx.Commit(ctx); e != nil {
		return
	}
	e = readStoryOutlineAuthority(ctx, r.Pool, s, false)
	return
}
func (r *Repository) LongVideoMethodHistoryRecords(ctx context.Context, s Scope, id string) (out LongVideoHistoryRecordsV1, e error) {
	out = LongVideoHistoryRecordsV1{SchemaVersion: 1, Scope: invocationIdentity(s), Records: []LongVideoHistoryRecordV1{}}
	if !domain.ValidProjectRecipeID(id) {
		return out, invocationError("LONG_VIDEO_HISTORY_INVALID", "原提案身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, s, false); e != nil {
		return
	}
	out.Item, e = scanLongVideoHistory(tx.QueryRow(ctx, `SELECT `+longVideoHistoryColumns+longVideoHistoryFrom+` AND a.invocation_id=$5 AND a.actor_id=$4`, s.WorkspaceID, s.ProjectID, s.BranchID, s.ActorID, id))
	if e != nil {
		return
	}
	rows, e := tx.Query(ctx, `SELECT kind,id,state,recorded_at,request_hash FROM (`+longVideoHistoryRecordUnion+`) records ORDER BY recorded_at,id,kind LIMIT 4097`, id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v LongVideoHistoryRecordV1
		if e = rows.Scan(&v.Kind, &v.ID, &v.State, &v.RecordedAt, &v.RequestHash); e != nil {
			rows.Close()
			return
		}
		if !domain.ValidProjectRecipeID(v.ID) || !domain.ValidSHA256(v.RequestHash) {
			rows.Close()
			return out, invocationError("LONG_VIDEO_HISTORY_UNVERIFIABLE", "原记录索引无法核对")
		}
		out.Records = append(out.Records, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return
	}
	if len(out.Records) > 4096 {
		return out, invocationError("LONG_VIDEO_HISTORY_UNVERIFIABLE", "原操作超过完整恢复范围，请保留原制作")
	}
	digest := sha256.Sum256(marshal(out.Records))
	out.RecordsDigest = hex.EncodeToString(digest[:])
	if e = tx.Commit(ctx); e != nil {
		return
	}
	e = readStoryOutlineAuthority(ctx, r.Pool, s, false)
	return
}
