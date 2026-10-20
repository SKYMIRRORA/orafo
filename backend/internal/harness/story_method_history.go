package harness

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type StoryMethodHistoryItemV1 struct {
	InvocationID       string    `json:"invocationId"`
	SkillRef           string    `json:"skillRef"`
	Goal               string    `json:"goal"`
	CreatedAt          time.Time `json:"createdAt"`
	ParentState        State     `json:"parentState"`
	Lifecycle          string    `json:"lifecycle"`
	ConfirmedGroups    int       `json:"confirmedGroups"`
	TotalGroups        int       `json:"totalGroups"`
	HasAcceptedPackage bool      `json:"hasAcceptedPackage"`
	IsOriginalActor    bool      `json:"isOriginalActor"`
}
type StoryMethodHistoryPageV1 struct {
	SchemaVersion int                        `json:"schemaVersion"`
	Identity      domain.FilmIdentityV1      `json:"identity"`
	Items         []StoryMethodHistoryItemV1 `json:"items"`
	NextCursor    string                     `json:"nextCursor"`
}
type StoryMethodRecordV1 struct {
	Kind       string    `json:"kind"`
	ID         string    `json:"id"`
	State      string    `json:"state"`
	RecordedAt time.Time `json:"recordedAt"`
}
type StoryMethodRecordsPageV1 struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1 `json:"scope"`
	InvocationID  string                 `json:"invocationId"`
	Revision      int64                  `json:"revision"`
	Records       []StoryMethodRecordV1  `json:"records"`
	NextCursor    string                 `json:"nextCursor"`
}
type storyHistoryCursor struct {
	Identity domain.FilmIdentityV1 `json:"identity"`
	Parent   string                `json:"parent"`
	Revision int64                 `json:"revision"`
	At       time.Time             `json:"at"`
	ID       string                `json:"id"`
	Kind     string                `json:"kind"`
}

func storyHistoryIdentity(scope Scope) domain.FilmIdentityV1 {
	return domain.FilmIdentityV1{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID}
}
func storyHistoryPageSize(n int) (int, error) {
	if n == 0 {
		n = 20
	}
	if n < 1 || n > 50 {
		return 0, invocationError("STORY_METHOD_HISTORY_INVALID", "每次可读取 1 至 50 项记录")
	}
	return n, nil
}
func storyHistoryCursorRead(raw string, identity domain.FilmIdentityV1, parent string, revision int64) (storyHistoryCursor, error) {
	c := storyHistoryCursor{Identity: identity, Parent: parent, Revision: revision, At: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), ID: "~", Kind: "~"}
	if raw == "" {
		return c, nil
	}
	b, e := base64.RawURLEncoding.DecodeString(raw)
	if e != nil || len(b) > 2048 || json.Unmarshal(b, &c) != nil || c.Identity != identity || c.Parent != parent || c.Revision != revision || c.At.IsZero() || c.ID == "" {
		return c, invocationError("STORY_METHOD_HISTORY_INVALID", "列表位置与当前范围不一致，请重新读取")
	}
	return c, nil
}
func storyHistoryCursorWrite(c storyHistoryCursor) string {
	return base64.RawURLEncoding.EncodeToString(marshal(c))
}
func (r *Repository) StoryMethodHistory(ctx context.Context, scope Scope, cursor string, limit int) (StoryMethodHistoryPageV1, error) {
	out := StoryMethodHistoryPageV1{SchemaVersion: 1, Identity: storyHistoryIdentity(scope), Items: []StoryMethodHistoryItemV1{}}
	limit, e := storyHistoryPageSize(limit)
	if e != nil {
		return out, e
	}
	c, e := storyHistoryCursorRead(cursor, out.Identity, "", 0)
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
	rows, e := tx.Query(ctx, `SELECT i.invocation_id,a.receipt#>>'{request,request,skillRef}',i.input->>'goal',i.created_at,r.state,i.lifecycle,(SELECT count(*) FROM story_method_groups g WHERE g.invocation_id=i.invocation_id AND g.state='accepted' AND g.accepted_result_id IS NOT NULL),EXISTS(SELECT 1 FROM story_method_packages k WHERE k.invocation_id=i.invocation_id),p.actor_id::text=$4 FROM story_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN runtime_runs r ON r.id=p.run_id JOIN story_method_invocation_admissions a ON a.invocation_id=i.invocation_id AND a.state='accepted' WHERE p.workspace_id=$1 AND p.project_id=$2 AND p.branch_id=$3 AND (i.created_at,i.invocation_id)<($5,$6) ORDER BY i.created_at DESC,i.invocation_id DESC LIMIT $7`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, c.At, c.ID, limit+1)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		v := StoryMethodHistoryItemV1{TotalGroups: 6}
		if e = rows.Scan(&v.InvocationID, &v.SkillRef, &v.Goal, &v.CreatedAt, &v.ParentState, &v.Lifecycle, &v.ConfirmedGroups, &v.HasAcceptedPackage, &v.IsOriginalActor); e != nil {
			rows.Close()
			return out, e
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
		last := out.Items[limit-1]
		out.NextCursor = storyHistoryCursorWrite(storyHistoryCursor{Identity: out.Identity, At: last.CreatedAt, ID: last.InvocationID, Kind: "~"})
	}
	return out, tx.Commit(ctx)
}

// Only metadata is enumerated here. Every original proof is subsequently read
// through its existing typed endpoint; no other actor's canonical is exposed.
func (r *Repository) StoryMethodRecords(ctx context.Context, scope Scope, parent, cursor string, expectedRevision int64, limit int) (StoryMethodRecordsPageV1, error) {
	out := StoryMethodRecordsPageV1{SchemaVersion: 1, Scope: invocationIdentity(scope), InvocationID: parent, Records: []StoryMethodRecordV1{}}
	limit, e := storyHistoryPageSize(limit)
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
	if e = tx.QueryRow(ctx, `SELECT i.records_revision FROM story_method_invocations i JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1 AND p.workspace_id=$2 AND p.project_id=$3 AND p.branch_id=$4 AND p.actor_id=$5`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID).Scan(&out.Revision); e != nil {
		return out, e
	}
	if expectedRevision != 0 && expectedRevision != out.Revision {
		return out, invocationError("STORY_METHOD_RECORDS_CHANGED", "原操作记录已变化，请重新核对完整记录")
	}
	if cursor != "" && expectedRevision == 0 {
		return out, invocationError("STORY_METHOD_HISTORY_INVALID", "续读必须固定原记录版本")
	}
	c, e := storyHistoryCursorRead(cursor, storyHistoryIdentity(scope), parent, out.Revision)
	if e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `WITH records AS (
 SELECT 'admission'::text kind,invocation_id id,state,recorded_at FROM story_method_invocation_admissions WHERE invocation_id=$1 AND actor_id=$2
 UNION ALL SELECT 'source',s.source_id::text,s.state,s.recorded_at FROM story_method_sources s JOIN story_method_invocations i ON i.input#>>'{saved,sourceId}'=s.source_id::text WHERE i.invocation_id=$1 AND s.actor_id=$2
 UNION ALL SELECT CASE receipt->>'actionType' WHEN 'create-idea-run' THEN 'idea' WHEN 'create-media-run' THEN 'media' WHEN 'create-sound-run' THEN 'sound' WHEN 'execute-domain-step' THEN 'step' WHEN 'accept-stage' THEN 'structure' WHEN 'reopen-structure' THEN 'reopen' WHEN 'accept-candidate' THEN 'candidate' WHEN 'import-candidate' THEN 'import' WHEN 'group-action' THEN 'group' WHEN 'item-control' THEN 'control' WHEN 'reuse-sample' THEN 'reuse' WHEN 'accept-package' THEN 'package' ELSE 'invalid' END,message_id::text,state,received_at FROM story_method_actions WHERE invocation_id=$1 AND actor_id=$2
 UNION ALL SELECT 'end',message_id::text,state,recorded_at FROM story_method_endings WHERE invocation_id=$1 AND actor_id=$2
 ) SELECT kind,id,state,recorded_at FROM records WHERE (recorded_at,id,kind)<($3,$4,$5) ORDER BY recorded_at DESC,id DESC,kind DESC LIMIT $6`, parent, scope.ActorID, c.At, c.ID, c.Kind, limit+1)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v StoryMethodRecordV1
		if e = rows.Scan(&v.Kind, &v.ID, &v.State, &v.RecordedAt); e != nil {
			rows.Close()
			return out, e
		}
		if v.Kind == "invalid" {
			rows.Close()
			return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原操作包含尚不可核验的记录类型")
		}
		out.Records = append(out.Records, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(out.Records) > limit {
		out.Records = out.Records[:limit]
		v := out.Records[limit-1]
		out.NextCursor = storyHistoryCursorWrite(storyHistoryCursor{Identity: storyHistoryIdentity(scope), Parent: parent, Revision: out.Revision, At: v.RecordedAt, ID: v.ID, Kind: v.Kind})
	}
	return out, tx.Commit(ctx)
}
