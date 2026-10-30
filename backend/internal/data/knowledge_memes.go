package data

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/dramacontext"
)

const KnowledgeRefreshMinutes = 30

type MemeSource struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	PublishedAt string `json:"publishedAt,omitempty"`
	CheckedAt   string `json:"checkedAt,omitempty"`
}

type KnowledgeMemeInput struct {
	ID         string       `json:"id"`
	Title      string       `json:"title"`
	Summary    string       `json:"summary"`
	ObservedAt string       `json:"observedAt"`
	ExpiresAt  string       `json:"expiresAt"`
	Tags       []string     `json:"tags"`
	Mechanism  string       `json:"mechanism"`
	Characters []string     `json:"characters"`
	Uses       []string     `json:"uses"`
	Pitfalls   []string     `json:"pitfalls"`
	Sources    []MemeSource `json:"sources"`
}

type KnowledgeMeme struct {
	KnowledgeMemeInput
	Status               string                         `json:"status"`
	VerifiedAt           string                         `json:"verifiedAt,omitempty"`
	LastObservedAt       string                         `json:"lastObservedAt,omitempty"`
	Revision             int64                          `json:"revision"`
	ModelInputPermission *KnowledgeModelInputPermission `json:"modelInputPermission,omitempty"`
}

type MemeFeedStatus struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	URL             string `json:"url"`
	Enabled         bool   `json:"enabled"`
	IntervalMinutes int    `json:"intervalMinutes"`
	LastAttemptAt   string `json:"lastAttemptAt,omitempty"`
	LastSuccessAt   string `json:"lastSuccessAt,omitempty"`
	LastError       string `json:"lastError,omitempty"`
	ItemCount       int    `json:"itemCount"`
	SourceUpdatedAt string `json:"sourceUpdatedAt,omitempty"`
	Freshness       string `json:"freshness"`
}

type MemeRefreshStatus struct {
	State         string           `json:"state"`
	LastAttemptAt string           `json:"lastAttemptAt,omitempty"`
	LastSuccessAt string           `json:"lastSuccessAt,omitempty"`
	Message       string           `json:"message"`
	Sources       []MemeFeedStatus `json:"sources,omitempty"`
}

type MemeAutomation struct {
	Enabled         bool   `json:"enabled"`
	IntervalMinutes int    `json:"intervalMinutes"`
	NextRefreshAt   string `json:"nextRefreshAt,omitempty"`
}

type KnowledgeMemes struct {
	Items      []KnowledgeMeme   `json:"items"`
	UpdatedAt  string            `json:"updatedAt"`
	Refresh    MemeRefreshStatus `json:"refresh"`
	Automation MemeAutomation    `json:"automation"`
	Sources    []MemeFeedStatus  `json:"sources"`
	Truncated  bool              `json:"truncated"`
	NextCursor string            `json:"nextCursor,omitempty"`
	PageSize   int               `json:"pageSize"`
}

func knowledgeInvalid(message string) error { return domain.E("invalid_argument", message) }

// Always read current membership. A cached principal role must not authorize a
// member who was disabled or demoted while an external feed was being fetched.
func knowledgeAccess(ctx context.Context, tx pgx.Tx, p Principal, write bool) error {
	if !domain.ValidID(p.UserID) || !domain.ValidID(p.WorkspaceID) {
		return domain.E("forbidden", "知识库身份无效")
	}
	var role string
	e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("forbidden", "当前成员无权访问知识库")
	}
	if e != nil {
		return e
	}
	if write && (p.TokenScope == "read" || (role != "owner" && role != "editor")) {
		return domain.E("forbidden", "需要编辑权限才能更新知识库")
	}
	return nil
}

func validMemeText(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, '\x00')
}

func ValidateKnowledgeMeme(in KnowledgeMemeInput, now time.Time, imported bool) error {
	return validateKnowledgeMeme(in, now, imported, "")
}

func validateKnowledgeMeme(in KnowledgeMemeInput, now time.Time, imported bool, lastObservedAt string) error {
	if !domain.ValidID(in.ID) || strings.TrimSpace(in.Title) == "" || !validMemeText(in.Title, 120) || !validMemeText(in.Summary, 2000) || !validMemeText(in.Mechanism, 1000) {
		return knowledgeInvalid("梗的名称、说明或机制长度无效")
	}
	observed, e := time.Parse(time.RFC3339Nano, in.ObservedAt)
	if e != nil || observed.After(now.Add(5*time.Minute)) {
		return knowledgeInvalid("观测时间必须是有效的过去时间")
	}
	expires, e := time.Parse(time.RFC3339Nano, in.ExpiresAt)
	anchor := observed
	if last, e := time.Parse(time.RFC3339Nano, lastObservedAt); e == nil && last.After(anchor) && !last.After(now.Add(5*time.Minute)) {
		anchor = last
	}
	if e != nil || !expires.After(observed) || expires.After(anchor.Add(7*24*time.Hour)) {
		return knowledgeInvalid("有效期须在观测时间之后，最长七天；历史梗可保留为已过期")
	}
	for _, list := range [][]string{in.Tags, in.Characters, in.Uses, in.Pitfalls} {
		if len(list) > 16 {
			return knowledgeInvalid("每组标签或创作提示最多十六项")
		}
		for _, text := range list {
			if strings.TrimSpace(text) == "" || !validMemeText(text, 500) {
				return knowledgeInvalid("标签或创作提示为空或过长")
			}
		}
	}
	if len(in.Sources) < 1 || len(in.Sources) > 8 {
		return knowledgeInvalid("须提供一至八条可回溯来源")
	}
	for _, source := range in.Sources {
		u, e := url.Parse(source.URL)
		if e != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || len(source.URL) > 2048 || strings.TrimSpace(source.Title) == "" || !validMemeText(source.Title, 200) {
			return knowledgeInvalid("来源须包含名称和有效网页地址")
		}
		if imported && source.CheckedAt != "" {
			return knowledgeInvalid("来源核验时间由服务端记录")
		}
		if source.PublishedAt != "" {
			if t, e := time.Parse(time.RFC3339Nano, source.PublishedAt); e != nil || t.After(now.Add(5*time.Minute)) {
				return knowledgeInvalid("来源发布时间无效")
			}
		}
	}
	return nil
}

func initializeMemeLists(in *KnowledgeMemeInput) {
	if in.Tags == nil {
		in.Tags = []string{}
	}
	if in.Characters == nil {
		in.Characters = []string{}
	}
	if in.Uses == nil {
		in.Uses = []string{}
	}
	if in.Pitfalls == nil {
		in.Pitfalls = []string{}
	}
}

func effectiveMeme(m KnowledgeMeme, now time.Time) KnowledgeMeme {
	expires, e := time.Parse(time.RFC3339Nano, m.ExpiresAt)
	if m.Status != "archived" && (e != nil || !now.Before(expires)) {
		m.Status = "expired"
	}
	return m
}

func readKnowledgeMeme(ctx context.Context, tx pgx.Tx, workspaceID, id string, lock bool) (KnowledgeMeme, string, error) {
	query := `SELECT document,request_digest FROM knowledge_memes WHERE workspace_id=$1 AND id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	var raw []byte
	var digest string
	var out KnowledgeMeme
	e := tx.QueryRow(ctx, query, workspaceID, id).Scan(&raw, &digest)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, "", domain.E("not_found", "知识条目不存在")
	}
	if e == nil {
		e = json.Unmarshal(raw, &out)
	}
	return out, digest, e
}

func (s *Store) ImportKnowledgeMeme(ctx context.Context, p Principal, in KnowledgeMemeInput) (KnowledgeMeme, error) {
	now := time.Now().UTC()
	initializeMemeLists(&in)
	if e := ValidateKnowledgeMeme(in, now, true); e != nil {
		return KnowledgeMeme{}, e
	}
	raw, _ := json.Marshal(in)
	digest := Hash(string(raw))
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return KnowledgeMeme{}, e
	}
	defer tx.Rollback(ctx)
	if e = knowledgeAccess(ctx, tx, p, true); e != nil {
		return KnowledgeMeme{}, e
	}
	e = LockKnowledgeWorkspaceTx(ctx, tx, p.WorkspaceID)
	if e != nil {
		return KnowledgeMeme{}, e
	}
	old, oldDigest, e := readKnowledgeMeme(ctx, tx, p.WorkspaceID, in.ID, false)
	if e == nil {
		if oldDigest != digest {
			return KnowledgeMeme{}, domain.E("revision_conflict", "同一条目编号已用于不同内容")
		}
		return effectiveMeme(old, now), nil
	}
	var de *domain.Error
	if !errors.As(e, &de) || de.Code != "not_found" {
		return KnowledgeMeme{}, e
	}
	out := KnowledgeMeme{KnowledgeMemeInput: in, Status: "candidate", LastObservedAt: in.ObservedAt, Revision: 1}
	raw, _ = json.Marshal(out)
	_, e = tx.Exec(ctx, `INSERT INTO knowledge_memes(workspace_id,id,author_id,origin_key,request_digest,document) VALUES($1,$2,$3,$4,$5,$6)`, p.WorkspaceID, in.ID, p.UserID, "manual:"+in.ID, digest, raw)
	if e == nil {
		e = tx.Commit(ctx)
	}
	return effectiveMeme(out, now), e
}

func (s *Store) KnowledgeMeme(ctx context.Context, p Principal, id string) (KnowledgeMeme, error) {
	if !domain.ValidID(id) {
		return KnowledgeMeme{}, knowledgeInvalid("知识条目编号无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return KnowledgeMeme{}, e
	}
	defer tx.Rollback(ctx)
	if e = knowledgeAccess(ctx, tx, p, false); e != nil {
		return KnowledgeMeme{}, e
	}
	m, _, e := readKnowledgeMeme(ctx, tx, p.WorkspaceID, id, false)
	return effectiveMeme(m, time.Now().UTC()), e
}

func (s *Store) PatchKnowledgeMeme(ctx context.Context, p Principal, id string, revision int64, status string, content *KnowledgeMemeInput) (KnowledgeMeme, error) {
	if !domain.ValidID(id) || revision < 1 || (status != "verified" && status != "archived" && status != "candidate") {
		return KnowledgeMeme{}, knowledgeInvalid("知识条目状态或修订号无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return KnowledgeMeme{}, e
	}
	defer tx.Rollback(ctx)
	if e = knowledgeAccess(ctx, tx, p, true); e != nil {
		return KnowledgeMeme{}, e
	}
	if e = LockKnowledgeWorkspaceTx(ctx, tx, p.WorkspaceID); e != nil {
		return KnowledgeMeme{}, e
	}
	out, _, e := readKnowledgeMeme(ctx, tx, p.WorkspaceID, id, true)
	if e != nil {
		return out, e
	}
	if out.Revision != revision {
		return out, &domain.Error{Code: "revision_conflict", Message: "条目已更新，请重新读取后核对", CurrentRevision: out.Revision}
	}
	now := time.Now().UTC()
	if content != nil {
		if content.ID != id {
			return out, knowledgeInvalid("条目编号不能改变")
		}
		initializeMemeLists(content)
		if e = validateKnowledgeMeme(*content, now, true, out.LastObservedAt); e != nil {
			return out, e
		}
		out.KnowledgeMemeInput = *content
		if observed, _ := time.Parse(time.RFC3339Nano, content.ObservedAt); observed.After(now.Add(-time.Minute)) {
			out.LastObservedAt = content.ObservedAt
		}
	}
	if status == "verified" {
		expires, expiryError := time.Parse(time.RFC3339Nano, out.ExpiresAt)
		if expiryError != nil || !now.Before(expires) || strings.TrimSpace(out.Mechanism) == "" || len(out.Uses) == 0 || len(out.Pitfalls) == 0 {
			return out, knowledgeInvalid("请先补齐剧情机制、应用方式、避坑提示并核对有效期，再确认已人工核验")
		}
		out.VerifiedAt = now.Format(time.RFC3339Nano)
		for i := range out.Sources {
			out.Sources[i].CheckedAt = out.VerifiedAt
		}
	} else {
		out.VerifiedAt = ""
	}
	out.Status = status
	out.Revision++
	clearKnowledgePermission(&out)
	raw, _ := json.Marshal(out)
	_, e = tx.Exec(ctx, `UPDATE knowledge_memes SET document=$3,updated_at=now() WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, id, raw)
	if e == nil {
		e = dramacontext.InvalidateKnowledgeTx(ctx, tx, p.WorkspaceID, id, true)
	}
	// Content/status patch clears model_input; drop durable retrieve chunks in the same tx
	// so permission-change and index stay consistent (no stale granted bodies until next retrieve).
	if e == nil {
		e = DeleteKnowledgeRetrieveChunksTx(ctx, tx, p.WorkspaceID, id)
	}
	if e == nil {
		e = tx.Commit(ctx)
	}
	return effectiveMeme(out, now), e
}

func (s *Store) KnowledgeMemes(ctx context.Context, p Principal, query, status, mechanism string) (KnowledgeMemes, error) {
	return s.KnowledgeMemesPage(ctx, p, query, status, mechanism, KnowledgeMemePage{Limit: 500})
}
func (s *Store) KnowledgeMemesPage(ctx context.Context, p Principal, query, status, mechanism string, page KnowledgeMemePage) (KnowledgeMemes, error) {
	out := KnowledgeMemes{Items: []KnowledgeMeme{}, Sources: []MemeFeedStatus{}, UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano), Refresh: MemeRefreshStatus{State: "idle", Message: "尚未检查公开热榜"}, Automation: MemeAutomation{IntervalMinutes: KnowledgeRefreshMinutes}}
	if !validMemeText(query, 200) || !validMemeText(mechanism, 1000) {
		return out, knowledgeInvalid("检索词过长")
	}
	if status != "" && status != "candidate" && status != "verified" && status != "expired" && status != "archived" {
		return out, knowledgeInvalid("知识库筛选状态无效")
	}
	if page.Limit < 1 || page.Limit > 500 {
		return out, knowledgeInvalid("每次读取条数须为1至500")
	}
	out.PageSize = page.Limit
	cursor, e := parseKnowledgeMemeCursor(page.Cursor, knowledgeMemeBinding(p, query, status, mechanism, page.Limit))
	if e != nil {
		return out, e
	}
	var before *time.Time
	afterID := "00000000-0000-0000-0000-000000000000"
	if page.Cursor != "" {
		before = &cursor.ObservedAt
		afterID = cursor.ID
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = knowledgeAccess(ctx, tx, p, false); e != nil {
		return out, e
	}
	var refresh []byte
	var next time.Time
	var until *time.Time
	e = tx.QueryRow(ctx, `SELECT state,enabled,next_refresh_at,lease_until FROM knowledge_meme_refresh WHERE workspace_id=$1`, p.WorkspaceID).Scan(&refresh, &out.Automation.Enabled, &next, &until)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if e = json.Unmarshal(refresh, &out.Refresh); e != nil {
			return out, e
		}
		if out.Automation.Enabled {
			out.Automation.NextRefreshAt = next.UTC().Format(time.RFC3339Nano)
		}
	}
	if out.Refresh.State == "running" && (until == nil || time.Now().After(*until)) {
		out.Refresh.State = "failed"
		out.Refresh.Message = "上次检查中断，已有条目保留；可以重新检查"
	}
	out.Sources = out.Refresh.Sources
	if out.Sources == nil {
		out.Sources = []MemeFeedStatus{}
	}
	out.Refresh.Sources = nil
	// Filter before limiting: a new wave of candidates must not hide an older
	// verified entry from an exact-title search.
	query = strings.ToLower(strings.Join(strings.Fields(query), " "))
	mechanism = strings.ToLower(strings.TrimSpace(mechanism))
	rows, e := tx.Query(ctx, `SELECT document,(document->>'observedAt')::timestamptz FROM knowledge_memes WHERE workspace_id=$1
	AND (($2='' AND document->>'status'<>'archived') OR $2=CASE WHEN document->>'status'='archived' THEN 'archived' WHEN (document->>'expiresAt')::timestamptz<=now() THEN 'expired' ELSE document->>'status' END)
	AND ($3='' OR NOT EXISTS(SELECT 1 FROM unnest(string_to_array($3,' ')) AS terms(term) WHERE strpos(lower(COALESCE(document->>'title','') || ' ' || COALESCE(document->>'summary','') || ' ' || COALESCE(document->>'mechanism','') || ' ' || COALESCE((document->'tags')::text,'') || ' ' || COALESCE((document->'characters')::text,'') || ' ' || COALESCE((document->'uses')::text,'') || ' ' || COALESCE((document->'pitfalls')::text,'')),term)=0))
	AND ($4='' OR strpos(lower(COALESCE(document->>'mechanism','')),$4)>0)
	AND ($5::timestamptz IS NULL OR (document->>'observedAt')::timestamptz<$5 OR ((document->>'observedAt')::timestamptz=$5 AND id>$6::uuid))
	ORDER BY (document->>'observedAt')::timestamptz DESC,id LIMIT $7`, p.WorkspaceID, status, query, mechanism, before, afterID, page.Limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	now := time.Now().UTC()
	count := 0
	for rows.Next() {
		var raw []byte
		var m KnowledgeMeme
		var observedSort time.Time
		if e = rows.Scan(&raw, &observedSort); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &m); e != nil {
			return out, e
		}
		count++
		if count > page.Limit {
			out.Truncated = true
			out.NextCursor = encodeKnowledgeMemeCursor(cursor)
			break
		}
		cursor.ID = m.ID
		cursor.ObservedAt = observedSort
		m = effectiveMeme(m, now)
		if status != "" && m.Status != status {
			continue
		}
		if status == "" && m.Status == "archived" {
			continue
		}
		out.Items = append(out.Items, m)
	}
	return out, rows.Err()
}

func (s *Store) SetMemeAutomation(ctx context.Context, p Principal, enabled bool) error {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = knowledgeAccess(ctx, tx, p, true); e != nil {
		return e
	}
	if e = LockKnowledgeWorkspaceTx(ctx, tx, p.WorkspaceID); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO knowledge_meme_refresh(workspace_id,actor_id,enabled) VALUES($1,$2,$3) ON CONFLICT(workspace_id) DO UPDATE SET enabled=$3,actor_id=$2,next_refresh_at=CASE WHEN knowledge_meme_refresh.enabled THEN knowledge_meme_refresh.next_refresh_at ELSE now() END,updated_at=now()`, p.WorkspaceID, p.UserID, enabled)
	if e == nil {
		e = tx.Commit(ctx)
	}
	return e
}

// Claim is durable and time-limited, so API replicas and manual/automatic
// refreshes cannot issue concurrent source requests for the same workspace.
func (s *Store) BeginMemeRefresh(ctx context.Context, p Principal) (string, bool, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return "", false, e
	}
	defer tx.Rollback(ctx)
	if e = knowledgeAccess(ctx, tx, p, true); e != nil {
		return "", false, e
	}
	if e = LockKnowledgeWorkspaceTx(ctx, tx, p.WorkspaceID); e != nil {
		return "", false, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO knowledge_meme_refresh(workspace_id,actor_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, p.WorkspaceID, p.UserID)
	if e != nil {
		return "", false, e
	}
	var raw []byte
	var until *time.Time
	e = tx.QueryRow(ctx, `SELECT state,lease_until FROM knowledge_meme_refresh WHERE workspace_id=$1 FOR UPDATE`, p.WorkspaceID).Scan(&raw, &until)
	if e != nil {
		return "", false, e
	}
	var state MemeRefreshStatus
	if e = json.Unmarshal(raw, &state); e != nil {
		return "", false, e
	}
	now := time.Now().UTC()
	if until != nil && now.Before(*until) {
		return "", false, nil
	}
	if last, e := time.Parse(time.RFC3339Nano, state.LastAttemptAt); e == nil && now.Sub(last) < time.Minute {
		return "", false, nil
	}
	lease := domain.ID()
	state.State = "running"
	state.LastAttemptAt = now.Format(time.RFC3339Nano)
	state.Message = "正在检查公开热榜；新线索仍需人工核验"
	raw, _ = json.Marshal(state)
	_, e = tx.Exec(ctx, `UPDATE knowledge_meme_refresh SET lease_id=$2,lease_until=now()+interval '2 minutes',state=$3,next_refresh_at=now()+interval '30 minutes',updated_at=now() WHERE workspace_id=$1`, p.WorkspaceID, lease, raw)
	if e == nil {
		e = tx.Commit(ctx)
	}
	return lease, e == nil, e
}

func (s *Store) FinishMemeRefresh(ctx context.Context, p Principal, lease string, candidates []KnowledgeMemeInput, feeds []MemeFeedStatus) error {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = knowledgeAccess(ctx, tx, p, true); e != nil {
		return e
	}
	if e = LockKnowledgeWorkspaceTx(ctx, tx, p.WorkspaceID); e != nil {
		return e
	}
	var raw []byte
	var current string
	e = tx.QueryRow(ctx, `SELECT state,COALESCE(lease_id::text,'') FROM knowledge_meme_refresh WHERE workspace_id=$1 FOR UPDATE`, p.WorkspaceID).Scan(&raw, &current)
	if e != nil {
		return e
	}
	if current != lease {
		return domain.E("revision_conflict", "热榜检查已由新一轮接管")
	}
	var state MemeRefreshStatus
	if e = json.Unmarshal(raw, &state); e != nil {
		return e
	}
	now := time.Now().UTC()
	for _, in := range candidates {
		initializeMemeLists(&in)
		if e = ValidateKnowledgeMeme(in, now, false); e != nil {
			return e
		}
		m := KnowledgeMeme{KnowledgeMemeInput: in, Status: "candidate", LastObservedAt: in.ObservedAt, Revision: 1}
		raw, _ = json.Marshal(m)
		origin := "feed:" + Hash(in.Sources[0].URL+"\n"+in.Title)
		// A real repeat observation refreshes only an unverified lead. It never
		// extends a human review, replaces authored mechanisms, or unarchives it.
		var changedID string
		e = tx.QueryRow(ctx, `INSERT INTO knowledge_memes(workspace_id,id,author_id,origin_key,request_digest,document) VALUES($1,$2,$3,$4,$5,$6)
		ON CONFLICT(workspace_id,origin_key) DO UPDATE SET document=(knowledge_memes.document-'modelInputPermission') || jsonb_build_object('lastObservedAt',EXCLUDED.document->'observedAt','expiresAt',EXCLUDED.document->'expiresAt','revision',(knowledge_memes.document->>'revision')::bigint+1) || CASE WHEN knowledge_memes.document ? 'modelInputPermission' THEN jsonb_build_object('modelInputPermission',jsonb_build_object('status','unknown','revision',COALESCE((knowledge_memes.document#>>'{modelInputPermission,revision}')::bigint,0)+1)) ELSE '{}'::jsonb END,updated_at=now()
		WHERE knowledge_memes.document->>'status'='candidate' RETURNING id`, p.WorkspaceID, in.ID, p.UserID, origin, Hash(string(raw)), raw).Scan(&changedID)
		if errors.Is(e, pgx.ErrNoRows) {
			continue
		}
		if e != nil {
			return e
		}
		if e = dramacontext.InvalidateKnowledgeTx(ctx, tx, p.WorkspaceID, changedID, true); e != nil {
			return e
		}
	}
	state.Sources = feeds
	success := 0
	for _, feed := range feeds {
		if feed.LastError == "" {
			success++
		}
	}
	if success == 0 {
		state.State = "failed"
		state.Message = "公开来源暂时不可用；已保留原条目和核验时间"
	} else {
		state.State = "completed"
		state.LastSuccessAt = now.Format(time.RFC3339Nano)
		state.Message = "已检查公开热榜；榜单线索不等于已核验热梗，请筛选后人工核验"
		if success < len(feeds) {
			state.Message = "部分公开来源不可用；成功来源已更新，旧条目的核验时间保持原样"
		}
	}
	raw, _ = json.Marshal(state)
	_, e = tx.Exec(ctx, `UPDATE knowledge_meme_refresh SET state=$3,lease_id=NULL,lease_until=NULL,updated_at=now() WHERE workspace_id=$1 AND lease_id=$2`, p.WorkspaceID, lease, raw)
	if e == nil {
		e = tx.Commit(ctx)
	}
	return e
}

func (s *Store) DueMemeWorkspaces(ctx context.Context) ([]Principal, error) {
	rows, e := s.Pool.Query(ctx, `SELECT r.workspace_id::text,r.actor_id::text,m.role FROM knowledge_meme_refresh r JOIN memberships m ON m.workspace_id=r.workspace_id AND m.user_id=r.actor_id WHERE r.enabled AND r.next_refresh_at<=now() AND (r.lease_until IS NULL OR r.lease_until<now()) AND m.disabled_at IS NULL AND m.role IN ('owner','editor') ORDER BY r.next_refresh_at LIMIT 20`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Principal{}
	for rows.Next() {
		var p Principal
		if e = rows.Scan(&p.WorkspaceID, &p.UserID, &p.Role); e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
