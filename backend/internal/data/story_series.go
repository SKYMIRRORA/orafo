package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
)

const StorySeriesSourceMaxBytes = 256 << 10

func init() { tableNames["storySeries"] = "story_series" }

type StorySeriesView struct {
	ID           string                       `json:"id"`
	ProjectID    string                       `json:"projectId"`
	BranchID     string                       `json:"branchId"`
	OwnerActorID string                       `json:"ownerActorId"`
	Revision     int64                        `json:"revision"`
	Digest       string                       `json:"digest"`
	Document     domain.StorySeries           `json:"document"`
	Sources      []domain.StorySeriesSource   `json:"sources"`
	Projection   domain.StorySeriesProjection `json:"projection"`
}
type StorySeriesListItem struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Digest   string `json:"digest"`
	Title    string `json:"title"`
}
type StorySeriesList struct {
	Items      []StorySeriesListItem `json:"items"`
	NextCursor string                `json:"nextCursor"`
}
type StorySeriesCommandReceipt struct {
	SchemaVersion int            `json:"schemaVersion"`
	RequestHash   string         `json:"requestHash"`
	Request       domain.Command `json:"request"`
	Result        domain.Result  `json:"result"`
}

func storySeriesQueryError(e error) error {
	var pg *pgconn.PgError
	if errors.As(e, &pg) && pg.Code == "55P03" {
		return domain.E("story_series_source_busy", "原稿正在变更，本次没有沿旧来源继续，请保留草稿后重新读取")
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("story_series_source_unavailable", "当前无权读取原稿，或原稿已移除")
	}
	return e
}

// The same bounded source reader is used by ordinary views and Runtime freeze.
// All IDs are scoped to the one current workspace; a series grants no access.
func StorySeriesSourceTx(ctx context.Context, q PropOriginQuerier, p Principal, m domain.StorySeriesMember, lock bool) (domain.StorySeriesSource, error) {
	out := domain.StorySeriesSource{MemberID: m.ID, Pin: m, Characters: []domain.StorySeriesCharacter{}}
	for _, id := range []string{p.WorkspaceID, p.UserID, m.ID, m.ProjectID, m.BranchID, m.EntityID, m.ScriptID} {
		if !domain.ValidProjectRecipeID(id) {
			return out, domain.E("story_series_invalid", "联合原稿身份无效")
		}
	}
	var active bool
	if e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL)`, p.WorkspaceID, p.UserID).Scan(&active); e != nil {
		return out, e
	}
	if !active {
		return out, domain.E("forbidden", "当前工作室权限已失效")
	}
	suffix := ""
	if lock {
		suffix = " FOR SHARE OF p,e,d NOWAIT"
	}
	var raw []byte
	var status, kind string
	var entityRevision, revision int64
	e := q.QueryRow(ctx, `SELECT p.status,e.type,e.revision,d.revision,d.document FROM projects p JOIN branches b ON b.project_id=p.id AND b.workspace_id=p.workspace_id JOIN script_documents d ON d.project_id=p.id AND d.workspace_id=p.workspace_id AND d.branch_id=b.id JOIN creative_entities e ON e.id=d.entity_id AND e.project_id=p.id AND e.workspace_id=p.workspace_id AND e.branch_id=b.id WHERE p.workspace_id=$1 AND p.id=$2 AND b.id=$3 AND e.id=$4 AND d.id=$5`+suffix, p.WorkspaceID, m.ProjectID, m.BranchID, m.EntityID, m.ScriptID).Scan(&status, &kind, &entityRevision, &revision, &raw)
	if e != nil {
		return out, storySeriesQueryError(e)
	}
	if status != "active" || kind != "script" {
		return out, domain.E("story_series_source_unavailable", "原稿工程已归档或对象已不再是剧本")
	}
	if len(raw) > StorySeriesSourceMaxBytes {
		return out, domain.E("story_series_source_too_large", "原稿超过联合读取字节上限，没有截断")
	}
	var doc domain.ScriptDocument
	if e = json.Unmarshal(raw, &doc); e != nil {
		return out, e
	}
	if e = domain.ValidateScript(doc); e != nil {
		return out, e
	}
	if len(doc.Blocks) > 200 {
		return out, domain.E("story_series_source_too_large", "联合原稿每份最多200个正文块，没有截断")
	}
	out.Pin.Revision = revision
	out.Pin.EntityRevision = entityRevision
	out.Pin.DocumentSHA256 = domain.ScriptDocumentSHA256(doc)
	out.Document = &doc
	out.Available = true
	charSQL := `SELECT id::text,title FROM creative_entities WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND type='character' ORDER BY id LIMIT 501`
	if lock {
		charSQL += " FOR SHARE NOWAIT"
	}
	rows, e := q.Query(ctx, charSQL, p.WorkspaceID, m.ProjectID, m.BranchID)
	if e != nil {
		return out, storySeriesQueryError(e)
	}
	defer rows.Close()
	for rows.Next() {
		var c domain.StorySeriesCharacter
		if e = rows.Scan(&c.ID, &c.Name); e != nil {
			return out, e
		}
		out.Characters = append(out.Characters, c)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Characters) > 500 {
		return out, domain.E("story_series_source_too_large", "原稿人物超过本次完整读取范围，没有截断")
	}
	return out, nil
}

func storySeriesSourcesTx(ctx context.Context, q PropOriginQuerier, p Principal, series domain.StorySeries, lock, strict bool) ([]domain.StorySeriesSource, error) {
	ordered := append([]domain.StorySeriesMember{}, series.Members...)
	sort.Slice(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if a.ProjectID != b.ProjectID {
			return a.ProjectID < b.ProjectID
		}
		if a.BranchID != b.BranchID {
			return a.BranchID < b.BranchID
		}
		return a.ScriptID < b.ScriptID
	})
	byID := map[string]domain.StorySeriesSource{}
	bytes := 0
	for _, m := range ordered {
		src, e := StorySeriesSourceTx(ctx, q, p, m, lock)
		if e != nil {
			if strict {
				return nil, e
			}
			var de *domain.Error
			if !errors.As(e, &de) {
				return nil, e
			}
			src = domain.StorySeriesSource{MemberID: m.ID, Pin: m, Available: false, Code: de.Code, Characters: []domain.StorySeriesCharacter{}}
		}
		if src.Document != nil {
			raw, _ := json.Marshal(src.Document)
			bytes += len(raw)
			if bytes > StorySeriesSourceMaxBytes {
				return nil, domain.E("story_series_source_too_large", "联合原稿总量超过256KiB，没有截断或使用部分资料")
			}
		}
		byID[m.ID] = src
	}
	out := []domain.StorySeriesSource{}
	for _, m := range series.Members {
		out = append(out, byID[m.ID])
	}
	return out, nil
}

// LoadStorySeriesTx is author-scoped and suitable for the existing prepare/send
// transaction. Semantic findings remain review hints; missing/stale sources do
// not become a truncated context.
func LoadStorySeriesTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string, expectedRevision int64, expectedDigest string, lock bool) (StorySeriesView, error) {
	out := StorySeriesView{}
	var raw []byte
	var revision int64
	suffix := ""
	if lock {
		suffix = " FOR SHARE NOWAIT"
	}
	e := tx.QueryRow(ctx, `SELECT revision,document FROM story_series WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND owner_actor_id=$5`+suffix, id, p.WorkspaceID, project, branch, p.UserID).Scan(&revision, &raw)
	if e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return out, domain.E("not_found", "联合核对记录不存在或不属于当前作者")
		}
		return out, storySeriesQueryError(e)
	}
	var document domain.StorySeries
	if e = json.Unmarshal(raw, &document); e != nil {
		return out, e
	}
	if e = domain.ValidateStorySeries(document); e != nil {
		return out, e
	}
	digest := domain.StorySeriesDigest(document)
	if expectedRevision > 0 && (revision != expectedRevision || digest != expectedDigest) {
		return out, domain.E("story_series_conflict", "联合核对配置已换版，请保留原准备记录重新核对")
	}
	sources, e := storySeriesSourcesTx(ctx, tx, p, document, lock, lock)
	if e != nil {
		return out, e
	}
	out = StorySeriesView{ID: id, ProjectID: project, BranchID: branch, OwnerActorID: p.UserID, Revision: revision, Digest: digest, Document: document, Sources: sources, Projection: domain.ProjectStorySeries(document, sources)}
	if lock {
		for _, m := range out.Projection.Members {
			if m.State != "current" {
				return StorySeriesView{}, domain.E("story_series_source_changed", "联合原稿已换版或不可读，旧准备没有继续发送")
			}
		}
	}
	return out, nil
}

func (s *Store) StorySeries(ctx context.Context, p Principal, project, branch, id string) (StorySeriesView, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return StorySeriesView{}, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return StorySeriesView{}, e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, project, branch); e != nil {
		return StorySeriesView{}, e
	}
	out, e := LoadStorySeriesTx(ctx, tx, p, project, branch, id, 0, "", false)
	if e != nil {
		return StorySeriesView{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return StorySeriesView{}, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return StorySeriesView{}, e
	}
	return out, nil
}
func (s *Store) StorySeriesList(ctx context.Context, p Principal, project, branch, cursor string) (StorySeriesList, error) {
	out := StorySeriesList{Items: []StorySeriesListItem{}}
	if cursor != "" && !domain.ValidProjectRecipeID(cursor) {
		return out, domain.E("invalid_argument", "分页游标无效")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	rows, e := s.Pool.Query(ctx, `SELECT id::text,revision,document FROM story_series WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND owner_actor_id=$4 AND ($5='' OR id::text>$5) ORDER BY id LIMIT 21`, p.WorkspaceID, project, branch, p.UserID, cursor)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var revision int64
		var raw []byte
		if e = rows.Scan(&id, &revision, &raw); e != nil {
			return out, e
		}
		if len(out.Items) == 20 {
			out.NextCursor = out.Items[19].ID
			break
		}
		var doc domain.StorySeries
		if e = json.Unmarshal(raw, &doc); e != nil {
			return out, e
		}
		out.Items = append(out.Items, StorySeriesListItem{id, revision, domain.StorySeriesDigest(doc), doc.Title})
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return StorySeriesList{}, e
	}
	return out, nil
}
func (s *Store) StorySeriesSource(ctx context.Context, p Principal, project, branch string, m domain.StorySeriesMember) (domain.StorySeriesSource, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return domain.StorySeriesSource{}, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return domain.StorySeriesSource{}, e
	}
	defer tx.Rollback(ctx)
	if _, e = branchRow(ctx, tx, project, branch); e != nil {
		return domain.StorySeriesSource{}, e
	}
	out, e := StorySeriesSourceTx(ctx, tx, p, m, false)
	if e != nil {
		return domain.StorySeriesSource{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return domain.StorySeriesSource{}, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return domain.StorySeriesSource{}, e
	}
	return out, nil
}

func (x *commandTx) saveStorySeries() error {
	r, e := payload(x.c, "id", "document")
	if e != nil {
		return e
	}
	id := domain.String(r, "id")
	if !domain.ValidProjectRecipeID(id) {
		return domain.E("story_series_invalid", "联合核对身份无效")
	}
	var next domain.StorySeries
	if e = strictValue(r["document"], &next); e != nil {
		return e
	}
	if e = domain.ValidateStorySeries(next); e != nil {
		return e
	}
	row, e := one(x.ctx, x.tx, "story_series", id, x.c.ProjectID, true)
	exists := e == nil
	if e != nil {
		var de *domain.Error
		if !errors.As(e, &de) || de.Code != "not_found" {
			return e
		}
	}
	var before domain.StorySeries
	if exists {
		if domain.String(row, "branch_id") != x.c.BranchID || domain.String(row, "owner_actor_id") != x.p.UserID {
			return domain.E("not_found", "联合核对记录不属于当前作者和分支")
		}
		row, e = x.load("storySeries", id, true)
		if e != nil {
			return e
		}
		if e = strictValue(row["document"], &before); e != nil {
			return e
		}
	} else {
		if rev, ok := x.c.ExpectedRevisions[id]; !ok || rev != 0 {
			return domain.E("revision_required", "新联合核对必须明确expectedRevisions为0")
		}
	}
	sources, e := storySeriesSourcesTx(x.ctx, x.tx, x.p, next, true, true)
	if e != nil {
		return e
	}
	byID := map[string]domain.StorySeriesSource{}
	for _, src := range sources {
		byID[src.MemberID] = src
	}
	for _, m := range next.Members {
		if !domain.StorySeriesMemberCurrent(m, byID[m.ID].Pin) {
			return domain.E("story_series_source_changed", "原稿或人物版本已换，请明确重选来源，不自动更新旧pin")
		}
	}
	retained := func(id string, a domain.StorySeriesAnchor) bool {
		for _, k := range before.Knowledge {
			if k.ID == id {
				if reflect.DeepEqual(k.Acquired, a) {
					return true
				}
				for _, u := range k.Uses {
					if reflect.DeepEqual(domain.StorySeriesAnchor{MemberID: u.MemberID, Anchor: u.Anchor}, a) {
						return true
					}
				}
			}
		}
		for _, d := range before.Debts {
			if d.ID == id {
				for _, p := range d.Payoff {
					if reflect.DeepEqual(p, a) {
						return true
					}
				}
			}
		}
		return false
	}
	anchor := func(id string, a domain.StorySeriesAnchor) error {
		src := byID[a.MemberID]
		if src.Document == nil || !a.Anchor.Current(*src.Document, src.Pin.ScriptID, src.Pin.BranchID) || !retained(id, a) && a.Anchor.ScriptRevision != src.Pin.Revision {
			return domain.E("story_series_anchor_stale", "新增跨稿依据不属于明确选定的当前原稿版本")
		}
		return nil
	}
	for _, s := range next.Subjects {
		for _, b := range s.Bindings {
			found := false
			for _, c := range byID[b.MemberID].Characters {
				found = found || c.ID == b.EntityID
			}
			if !found {
				return domain.E("story_series_subject_unavailable", "人物映射必须引用成员原稿中的当前真实人物")
			}
		}
	}
	for _, k := range next.Knowledge {
		src := byID[k.Fact.MemberID]
		found := false
		if src.Document.StoryState != nil {
			for _, f := range src.Document.StoryState.Facts {
				found = found || f.ID == k.Fact.RecordID
			}
		}
		if !found {
			return domain.E("story_series_fact_unavailable", "跨稿事实必须选择原稿中的真实登记")
		}
		if e = anchor(k.ID, k.Acquired); e != nil {
			return e
		}
		for _, u := range k.Uses {
			if e = anchor(k.ID, domain.StorySeriesAnchor{MemberID: u.MemberID, Anchor: u.Anchor}); e != nil {
				return e
			}
		}
	}
	for _, d := range next.Debts {
		src := byID[d.Obligation.MemberID]
		found := false
		if src.Document.StoryState != nil {
			for _, o := range src.Document.StoryState.Obligations {
				found = found || o.ID == d.Obligation.RecordID
			}
		}
		if !found {
			return domain.E("story_series_obligation_unavailable", "跨稿回收必须选择原稿的真实伏笔登记")
		}
		for _, a := range d.Payoff {
			if e = anchor(d.ID, a); e != nil {
				return e
			}
		}
	}
	if exists {
		if reflect.DeepEqual(before, next) {
			return domain.E("no_change", "联合核对没有未保存修改")
		}
		return x.update("storySeries", row, domain.Row{"document": asRow(next), "updated_at": Now()})
	}
	return x.insert("storySeries", domain.Row{"id": id, "owner_actor_id": x.p.UserID, "document": asRow(next)})
}

func (s *Store) StorySeriesCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (StorySeriesCommandReceipt, error) {
	out := StorySeriesCommandReceipt{}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	var raw, semantic, changes []byte
	var hash, correlation string
	e := s.Pool.QueryRow(ctx, `SELECT result,semantic_request,request_hash,changes,correlation_id FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type='story.series.save'`, id, p.WorkspaceID, project, branch, p.UserID).Scan(&raw, &semantic, &hash, &changes, &correlation)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "服务器暂无此作者的原保存回执；不能据此重新派发")
	}
	if e != nil {
		return out, e
	}
	bad := func() (StorySeriesCommandReceipt, error) {
		return out, domain.E("command_receipt_unavailable", "原完整保存身份或摘要无法核对，保留原编号只查询")
	}
	var request domain.Command
	if len(semantic) == 0 || json.Unmarshal(semantic, &request) != nil || request.Validate() != nil || request.CommandID != id || request.Type != domain.StorySeriesSaveCommand || request.WorkspaceID != p.WorkspaceID || request.ProjectID != project || request.BranchID != branch || request.Actor != (domain.Actor{Kind: "user", ID: p.UserID}) || request.CorrelationID != correlation || len(request.EditLeases) != 0 {
		return bad()
	}
	request.Payload, e = domain.CanonicalStorySeriesPayload(request.Payload)
	if e != nil {
		return bad()
	}
	canonical, e := json.Marshal(request)
	if e != nil || Hash(string(canonical)) != hash {
		return bad()
	}
	var result domain.Result
	var cc []domain.Change
	if json.Unmarshal(raw, &result) != nil || json.Unmarshal(changes, &cc) != nil || result.CommandID != id || result.BranchID != branch || result.EventID < 1 || !sameFilmChanges(result.Changes, cc) {
		return bad()
	}
	var in domain.StorySeriesSaveInput
	if json.Unmarshal(request.Payload, &in) != nil {
		return bad()
	}
	matched := false
	for _, change := range result.Changes {
		if change.ResourceType == "storySeries" && change.ResourceID == in.ID && domain.String(change.After, "owner_actor_id") == p.UserID && domain.String(change.After, "project_id") == project && domain.String(change.After, "branch_id") == branch {
			var doc domain.StorySeries
			if strictValue(change.After["document"], &doc) == nil && domain.StorySeriesDigest(doc) == domain.StorySeriesDigest(in.Document) && int64(domain.Number(change.After, "revision")) == request.ExpectedRevisions[in.ID]+1 {
				matched = true
			}
		}
	}
	if !matched {
		return bad()
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return StorySeriesCommandReceipt{}, e
	}
	return StorySeriesCommandReceipt{1, hash, request, result}, nil
}
