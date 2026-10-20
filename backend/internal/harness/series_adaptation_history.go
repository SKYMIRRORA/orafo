package harness

import (
	"context"
	"encoding/base64"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"sort"
	"strings"
	"time"
)

type SeriesHistoryItemV1 struct {
	InvocationID       string    `json:"invocationId"`
	SkillRef           string    `json:"skillRef"`
	Goal               string    `json:"goal"`
	CreatedAt          time.Time `json:"createdAt"`
	RunState           State     `json:"runState"`
	Stage              string    `json:"stage"`
	Control            string    `json:"control"`
	TotalVariants      int       `json:"totalVariants"`
	AdoptedVariants    int       `json:"adoptedVariants"`
	HasCompletePackage bool      `json:"hasCompletePackage"`
	IsOriginalActor    bool      `json:"isOriginalActor"`
}
type SeriesHistoryPageV1 struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Identity      domain.FilmIdentityV1 `json:"identity"`
	Items         []SeriesHistoryItemV1 `json:"items"`
	NextCursor    string                `json:"nextCursor"`
}
type SeriesHistoryRecordV1 struct {
	Kind          string    `json:"kind"`
	ID            string    `json:"id"`
	State         string    `json:"state"`
	RecordedAt    time.Time `json:"recordedAt"`
	RequestHash   string    `json:"requestHash"`
	ReceiptSHA256 string    `json:"receiptSHA256"`
}
type SeriesHistoryRecordsV1 struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Scope         SkillInvocationScopeV1  `json:"scope"`
	InvocationID  string                  `json:"invocationId"`
	RecordsDigest string                  `json:"recordsDigest"`
	Records       []SeriesHistoryRecordV1 `json:"records"`
	NextCursor    string                  `json:"nextCursor"`
}
type seriesHistoryCursor struct {
	Identity domain.FilmIdentityV1 `json:"identity"`
	Parent   string                `json:"parent"`
	Digest   string                `json:"digest"`
	At       time.Time             `json:"at"`
	ID       string                `json:"id"`
	Kind     string                `json:"kind"`
}

func seriesHistorySize(limit int) (int, error) {
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return 0, invocationError("SERIES_HISTORY_INVALID", "每页可读取1至50项原记录")
	}
	return limit, nil
}
func seriesHistoryReadCursor(raw string, identity domain.FilmIdentityV1, parent, digest string) (seriesHistoryCursor, error) {
	c := seriesHistoryCursor{Identity: identity, Parent: parent, Digest: digest, At: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), ID: "~", Kind: "~"}
	if raw == "" {
		return c, nil
	}
	b, e := base64.RawURLEncoding.DecodeString(raw)
	if e != nil || len(b) > 2048 || domain.DecodeTextRevisionObjectStrict(b, &c, []string{"identity", "parent", "digest", "at", "id", "kind"}, nil) != nil || c.Identity != identity || c.Parent != parent || c.Digest != digest || c.At.IsZero() || !domain.ValidProjectRecipeID(c.ID) {
		return c, invocationError("SERIES_HISTORY_INVALID", "原分页位置与当前项目或记录集合不一致")
	}
	return c, nil
}
func seriesHistoryWriteCursor(c seriesHistoryCursor) string {
	return base64.RawURLEncoding.EncodeToString(marshal(c))
}
func (r *Repository) SeriesAdaptationHistory(ctx context.Context, scope Scope, cursor string, limit int) (SeriesHistoryPageV1, error) {
	out := SeriesHistoryPageV1{SchemaVersion: 1, Identity: storyHistoryIdentity(scope), Items: []SeriesHistoryItemV1{}}
	limit, e := seriesHistorySize(limit)
	if e != nil {
		return out, e
	}
	c, e := seriesHistoryReadCursor(cursor, out.Identity, "", "")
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
	rows, e := tx.Query(ctx, `SELECT i.invocation_id,a.receipt#>>'{request,request,skillRef}',i.plan#>>'{input,goal}',i.created_at,r.state,i.stage,i.control,(SELECT count(*) FROM series_adaptation_variants v WHERE v.invocation_id=i.invocation_id),(SELECT count(*) FROM series_adaptation_variants v WHERE v.invocation_id=i.invocation_id AND v.adopted IS NOT NULL AND v.adopted<>'null'::jsonb),EXISTS(SELECT 1 FROM series_adaptation_packages k WHERE k.invocation_id=i.invocation_id AND k.state='complete'),i.actor_id::text=$4 FROM series_adaptation_invocations i JOIN series_adaptation_admissions a ON a.invocation_id=i.invocation_id AND a.state='accepted' JOIN production_plans p ON p.id=i.invocation_id JOIN runtime_runs r ON r.id=p.run_id WHERE i.workspace_id=$1 AND i.project_id=$2 AND i.branch_id=$3 AND (i.created_at,i.invocation_id)<($5,$6) ORDER BY i.created_at DESC,i.invocation_id DESC LIMIT $7`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, c.At, c.ID, limit+1)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var v SeriesHistoryItemV1
		if e = rows.Scan(&v.InvocationID, &v.SkillRef, &v.Goal, &v.CreatedAt, &v.RunState, &v.Stage, &v.Control, &v.TotalVariants, &v.AdoptedVariants, &v.HasCompletePackage, &v.IsOriginalActor); e != nil {
			rows.Close()
			return out, e
		}
		if !domain.ValidProjectRecipeID(v.InvocationID) || v.TotalVariants < 1 || v.TotalVariants > 24 || v.AdoptedVariants < 0 || v.AdoptedVariants > v.TotalVariants || v.SkillRef == "" {
			rows.Close()
			return out, invocationError("SERIES_HISTORY_UNVERIFIABLE", "原制作索引无法完整核对")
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
		out.NextCursor = seriesHistoryWriteCursor(seriesHistoryCursor{Identity: out.Identity, At: last.CreatedAt, ID: last.InvocationID, Kind: "~"})
	}
	return out, tx.Commit(ctx)
}
func seriesHistoryKind(kind string) string {
	switch kind {
	case "series-adaptation-admission":
		return "admission"
	case "series-adaptation-action":
		return "action"
	case "series-step-receipt":
		return "step"
	case "series-board-render-receipt":
		return "board"
	case "series-video-render-receipt":
		return "video"
	case "series-assembly-render-receipt":
		return "assembly"
	case "series-translation-receipt":
		return "translation"
	case "series-sound-receipt":
		return "sound"
	case "series-control-receipt":
		return "control"
	}
	return ""
}

// Enumerates only the original actor's existing proofs. Full canonical requests
// remain behind the original typed GET endpoints. The digest freezes every page
// and detects received-to-applied updates without adding another revision table.
func (r *Repository) SeriesAdaptationHistoryRecords(ctx context.Context, scope Scope, parent, cursor, expectedDigest string, limit int) (SeriesHistoryRecordsV1, error) {
	out := SeriesHistoryRecordsV1{SchemaVersion: 1, Scope: invocationIdentity(scope), InvocationID: parent, Records: []SeriesHistoryRecordV1{}}
	limit, e := seriesHistorySize(limit)
	if e != nil {
		return out, e
	}
	if !domain.ValidProjectRecipeID(parent) || expectedDigest != "" && !domain.ValidSHA256(expectedDigest) || cursor != "" && expectedDigest == "" {
		return out, invocationError("SERIES_HISTORY_INVALID", "续读需固定原制作及完整记录摘要")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM series_adaptation_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID).Scan(&actor); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT kind,id,state,recorded_at,request_hash,encode(sha256(convert_to(receipt::text,'UTF8')),'hex') FROM (SELECT receipt->>'kind' kind,invocation_id id,state,recorded_at,request_hash,receipt FROM series_adaptation_admissions WHERE invocation_id=$1 AND actor_id=$2 UNION ALL SELECT receipt->>'kind',operation_id::text,state,recorded_at,request_hash,receipt FROM series_adaptation_actions WHERE invocation_id=$1) records ORDER BY recorded_at DESC,id DESC,kind DESC LIMIT 50001`, parent, scope.ActorID)
	if e != nil {
		return out, e
	}
	all := []SeriesHistoryRecordV1{}
	for rows.Next() {
		var v SeriesHistoryRecordV1
		var kind string
		if e = rows.Scan(&kind, &v.ID, &v.State, &v.RecordedAt, &v.RequestHash, &v.ReceiptSHA256); e != nil {
			rows.Close()
			return out, e
		}
		v.Kind = seriesHistoryKind(kind)
		if v.Kind == "" || !domain.ValidProjectRecipeID(v.ID) || !domain.ValidSHA256(v.RequestHash) || !domain.ValidSHA256(v.ReceiptSHA256) {
			rows.Close()
			return out, invocationError("SERIES_HISTORY_UNVERIFIABLE", "有一项原证明不能完整索引")
		}
		all = append(all, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(all) > 50000 {
		return out, invocationError("SERIES_HISTORY_UNAVAILABLE", "原记录集合超过完整核对上限，请保留原身份")
	}
	sort.Slice(all, func(i, j int) bool {
		if !all[i].RecordedAt.Equal(all[j].RecordedAt) {
			return all[i].RecordedAt.After(all[j].RecordedAt)
		}
		if all[i].ID != all[j].ID {
			return all[i].ID > all[j].ID
		}
		return all[i].Kind > all[j].Kind
	})
	out.RecordsDigest = imageHash(marshal(all))
	if expectedDigest != "" && expectedDigest != out.RecordsDigest {
		return out, invocationError("SERIES_HISTORY_CHANGED", "原记录已变化，请重新读取完整原证明")
	}
	c, e := seriesHistoryReadCursor(cursor, storyHistoryIdentity(scope), parent, out.RecordsDigest)
	if e != nil {
		return out, e
	}
	for _, v := range all {
		if v.RecordedAt.Before(c.At) || v.RecordedAt.Equal(c.At) && (strings.Compare(v.ID, c.ID) < 0 || v.ID == c.ID && strings.Compare(v.Kind, c.Kind) < 0) {
			out.Records = append(out.Records, v)
			if len(out.Records) > limit {
				break
			}
		}
	}
	if len(out.Records) > limit {
		out.Records = out.Records[:limit]
		last := out.Records[limit-1]
		out.NextCursor = seriesHistoryWriteCursor(seriesHistoryCursor{Identity: storyHistoryIdentity(scope), Parent: parent, Digest: out.RecordsDigest, At: last.RecordedAt, ID: last.ID, Kind: last.Kind})
	}
	return out, tx.Commit(ctx)
}
