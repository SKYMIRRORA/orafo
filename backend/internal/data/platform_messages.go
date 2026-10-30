package data

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

const (
	platformMessageLimit = 100
	platformReadLimit    = 40
)

var platformModelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

var platformKinds = map[string]bool{
	"model_update": true,
	"model_retire": true,
	"discount":     true,
	"campaign":     true,
	"notice":       true,
}

var platformSubjects = map[string]bool{"studio": true, "model": true, "membership": true}

var platformActions = map[string]bool{
	"none":       true,
	"membership": true,
	"home":       true,
	"projects":   true,
	"skills":     true,
	"knowledge":  true,
	"explore":    true,
	"director":   true,
	"console":    true,
}

type PlatformMessageInput struct {
	ClientRequestID    string `json:"clientRequestId,omitempty"`
	Kind               string `json:"kind"`
	Title              string `json:"title"`
	Summary            string `json:"summary"`
	Body               string `json:"body"`
	ModelID            string `json:"modelId"`
	ReplacementModelID string `json:"replacementModelId"`
	Subject            string `json:"subject"`
	Action             string `json:"action"`
	Pinned             bool   `json:"pinned"`
	StartsAt           string `json:"startsAt"`
	EndsAt             string `json:"endsAt"`
	Publish            bool   `json:"publish"`
}

type PlatformMessagePatch struct {
	ExpectedRevision   int64  `json:"expectedRevision"`
	Kind               string `json:"kind"`
	Title              string `json:"title"`
	Summary            string `json:"summary"`
	Body               string `json:"body"`
	ModelID            string `json:"modelId"`
	ReplacementModelID string `json:"replacementModelId"`
	Subject            string `json:"subject"`
	Action             string `json:"action"`
	Pinned             bool   `json:"pinned"`
	StartsAt           string `json:"startsAt"`
	EndsAt             string `json:"endsAt"`
}

type PlatformInboxItem struct {
	ID                 string `json:"id"`
	Kind               string `json:"kind"`
	Title              string `json:"title"`
	Summary            string `json:"summary"`
	Body               string `json:"body"`
	ModelID            string `json:"modelId"`
	ReplacementModelID string `json:"replacementModelId"`
	Subject            string `json:"subject"`
	Action             string `json:"action"`
	Pinned             bool   `json:"pinned"`
	StartsAt           string `json:"startsAt,omitempty"`
	EndsAt             string `json:"endsAt,omitempty"`
	PublishedAt        string `json:"publishedAt"`
	Read               bool   `json:"read"`
	Revision           int64  `json:"revision"`
}

type PlatformInbox struct {
	Items      []PlatformInboxItem      `json:"items"`
	Unread     int                      `json:"unread"`
	Truncated  bool                     `json:"truncated"`
	NextCursor string                   `json:"nextCursor,omitempty"`
	PageScope  PlatformMessagePageScope `json:"pageScope"`
}

type PlatformManagedMessage struct {
	ID                 string `json:"id"`
	Kind               string `json:"kind"`
	Title              string `json:"title"`
	Summary            string `json:"summary"`
	Body               string `json:"body"`
	Status             string `json:"status"`
	ModelID            string `json:"modelId"`
	ReplacementModelID string `json:"replacementModelId"`
	Subject            string `json:"subject"`
	SupersededBy       string `json:"supersededBy,omitempty"`
	Action             string `json:"action"`
	Pinned             bool   `json:"pinned"`
	StartsAt           string `json:"startsAt,omitempty"`
	EndsAt             string `json:"endsAt,omitempty"`
	PublishedAt        string `json:"publishedAt,omitempty"`
	Read               bool   `json:"read"`
	ReadCount          int    `json:"readCount"`
	Revision           int64  `json:"revision"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
}

type PlatformManagedMessages struct {
	Items      []PlatformManagedMessage `json:"items"`
	Readers    int                      `json:"readers"`
	Truncated  bool                     `json:"truncated"`
	NextCursor string                   `json:"nextCursor,omitempty"`
	PageScope  PlatformMessagePageScope `json:"pageScope"`
}

// Page positions are untrusted navigation, never authorization. Every page
// rechecks current membership/owner rights and scopes its SQL to the principal.
type PlatformMessagePageQuery struct {
	Cursor string
	Limit  int
	Query  string
	Kind   string
	Read   string
	Status string
	// ModelIDs is resolved from the server's current local catalog, never a wire parameter.
	ModelIDs []string
}

type PlatformMessagePageScope struct {
	Query  string `json:"q"`
	Kind   string `json:"kind"`
	Read   string `json:"read"`
	Status string `json:"status"`
	Limit  int    `json:"limit"`
}

type platformMessageCursor struct {
	Version   int    `json:"v"`
	Workspace string `json:"w"`
	User      string `json:"u"`
	Pane      string `json:"p"`
	Filter    string `json:"f"`
	At        string `json:"at"`
	Pinned    bool   `json:"pin"`
	Before    string `json:"before"`
	ID        string `json:"id"`
}

type platformMessagePage struct {
	Scope  PlatformMessagePageScope
	Cursor *platformMessageCursor
	Filter string
	Models []string
}

func preparePlatformMessagePage(p Principal, pane string, queries []PlatformMessagePageQuery) (platformMessagePage, error) {
	var input PlatformMessagePageQuery
	if len(queries) > 1 {
		return platformMessagePage{}, messageInvalid("消息分页参数无效")
	}
	if len(queries) == 1 {
		input = queries[0]
	}
	if input.Limit == 0 {
		input.Limit = platformMessageLimit
	}
	input.Query = strings.TrimSpace(input.Query)
	if input.Kind == "" {
		input.Kind = "all"
	}
	if input.Read == "" {
		input.Read = "all"
	}
	if input.Status == "" {
		input.Status = "all"
	}
	if input.Limit < 1 || input.Limit > platformMessageLimit || !utf8.ValidString(input.Query) || utf8.RuneCountInString(input.Query) > 200 || messageControls(input.Query, false) {
		return platformMessagePage{}, messageInvalid("消息搜索最多200字，每页1到100条")
	}
	if input.Kind != "all" && !platformKinds[input.Kind] || input.Read != "all" && input.Read != "read" && input.Read != "unread" || input.Status != "all" && input.Status != "draft" && input.Status != "published" && input.Status != "archived" {
		return platformMessagePage{}, messageInvalid("消息筛选无效")
	}
	if pane != "inbox" && pane != "manage" || pane == "inbox" && input.Status != "all" && input.Status != "published" {
		return platformMessagePage{}, messageInvalid("收件箱不能读取管理状态")
	}
	out := platformMessagePage{Scope: PlatformMessagePageScope{input.Query, input.Kind, input.Read, input.Status, input.Limit}}
	if len(input.ModelIDs) > 512 {
		return out, messageInvalid("模型搜索范围过大")
	}
	models := map[string]bool{}
	for _, id := range input.ModelIDs {
		if !platformModelID.MatchString(id) {
			return out, messageInvalid("模型搜索编号无效")
		}
		models[id] = true
	}
	for id := range models {
		out.Models = append(out.Models, id)
	}
	sort.Strings(out.Models)
	encoded, _ := json.Marshal(struct {
		Scope  PlatformMessagePageScope
		Models []string
	}{out.Scope, out.Models})
	hash := sha256.Sum256(encoded)
	out.Filter = hex.EncodeToString(hash[:])
	if input.Cursor == "" {
		return out, nil
	}
	if len(input.Cursor) > 1024 {
		return out, messageInvalid("消息游标过长，请重新读取")
	}
	raw, e := base64.RawURLEncoding.DecodeString(input.Cursor)
	if e != nil {
		return out, messageInvalid("消息游标无效，请重新读取")
	}
	var cursor platformMessageCursor
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&cursor) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return out, messageInvalid("消息游标无效，请重新读取")
	}
	canonical, _ := json.Marshal(cursor)
	at, atError := time.Parse(time.RFC3339Nano, cursor.At)
	before, beforeError := time.Parse(time.RFC3339Nano, cursor.Before)
	if base64.RawURLEncoding.EncodeToString(canonical) != input.Cursor || cursor.Version != 1 || cursor.Workspace != p.WorkspaceID || cursor.User != p.UserID || cursor.Pane != pane || cursor.Filter != out.Filter || !domain.ValidID(cursor.ID) || atError != nil || beforeError != nil || at.IsZero() || before.IsZero() || cursor.At != at.UTC().Format(time.RFC3339Nano) || cursor.Before != before.UTC().Format(time.RFC3339Nano) || before.After(at) || pane == "manage" && cursor.Pinned {
		return out, messageInvalid("消息游标与当前账号、列表或搜索范围不一致，请重新读取")
	}
	out.Cursor = &cursor
	return out, nil
}

func (page platformMessagePage) position(ctx context.Context, tx pgx.Tx) (time.Time, any, any, bool, error) {
	var now time.Time
	if e := tx.QueryRow(ctx, `SELECT now()`).Scan(&now); e != nil {
		return now, nil, nil, false, e
	}
	if page.Cursor == nil {
		return now, nil, nil, false, nil
	}
	at, _ := time.Parse(time.RFC3339Nano, page.Cursor.At)
	before, _ := time.Parse(time.RFC3339Nano, page.Cursor.Before)
	if at.After(now) {
		return now, nil, nil, false, messageInvalid("消息游标时间无效，请重新读取")
	}
	return at, before, page.Cursor.ID, page.Cursor.Pinned, nil
}

func (page platformMessagePage) next(p Principal, pane string, at time.Time, before, id string, pinned bool) string {
	raw, _ := json.Marshal(platformMessageCursor{1, p.WorkspaceID, p.UserID, pane, page.Filter, at.UTC().Format(time.RFC3339Nano), pinned, before, id})
	return base64.RawURLEncoding.EncodeToString(raw)
}

const platformMessagePageFilter = ` AND ($3='' OR strpos(lower(concat_ws(' ',m.title,m.summary,m.body,m.model_id,m.replacement_model_id)),lower($3))>0 OR m.model_id=ANY($8::text[]) OR m.replacement_model_id=ANY($8::text[])) AND ($4='all' OR m.kind=$4) AND ($5='all' OR EXISTS(SELECT 1 FROM platform_message_reads r WHERE r.message_id=m.id AND r.user_id=$2)=($5='read')) AND ($6='all' OR m.status=$6) AND m.updated_at<=$7`

type preparedMessage struct {
	Kind          string
	Title         string
	Summary       string
	Body          string
	ModelID       string
	ReplacementID string
	Subject       string
	Action        string
	Pinned        bool
	StartsAt      *time.Time
	EndsAt        *time.Time
	Publish       bool
}

func messageInvalid(message string) error { return domain.E("invalid_argument", message) }

func messageMember(ctx context.Context, tx pgx.Tx, p Principal) error {
	if !domain.ValidID(p.UserID) || !domain.ValidID(p.WorkspaceID) {
		return domain.E("forbidden", "消息身份无效")
	}
	var role string
	e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role)
	if errors.Is(e, pgx.ErrNoRows) || (e == nil && role != "owner" && role != "editor" && role != "reviewer" && role != "viewer") {
		return domain.E("forbidden", "当前成员无权阅读消息")
	}
	return e
}

func messageOwner(ctx context.Context, tx pgx.Tx, p Principal) error {
	if e := messageMember(ctx, tx, p); e != nil {
		return e
	}
	if p.TokenScope == "read" {
		return domain.E("forbidden", "只读密钥不能写消息")
	}
	var role string
	e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, p.WorkspaceID, p.UserID).Scan(&role)
	if e != nil || role != "owner" {
		return domain.E("forbidden", "只有所有者可以给成员写消息")
	}
	return nil
}

func messageLock(ctx context.Context, tx pgx.Tx, workspace string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('orafo-platform-messages'), hashtext($1::text))`, workspace)
	return e
}

func (s *Store) messageTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = fn(tx); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

func cleanMessageLine(value, label string, max int) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || utf8.RuneCountInString(value) > max || strings.ContainsAny(value, "\r\n\x00") || messageControls(value, false) {
		return "", messageInvalid(label)
	}
	return value, nil
}

func cleanMessageBody(value string) (string, error) {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
	if value == "" || utf8.RuneCountInString(value) > 4000 || strings.ContainsRune(value, 0) || messageControls(value, true) {
		return "", messageInvalid("正文用 4000 字以内，不要放控制符")
	}
	return value, nil
}

func messageControls(value string, allowBreak bool) bool {
	for _, r := range value {
		if r == '\n' || r == '\t' {
			if allowBreak {
				continue
			}
			return true
		}
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func parseMessageClock(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, e := time.Parse(time.RFC3339Nano, value)
	if e != nil {
		if parsed, e = time.Parse(time.RFC3339, value); e != nil {
			return nil, messageInvalid("时间要用 RFC3339")
		}
	}
	parsed = parsed.UTC()
	return &parsed, nil
}

func preparePlatformMessage(kind, title, summary, body, modelID, replacementID, subject, action, startsAt, endsAt string, pinned, publish bool, now time.Time) (preparedMessage, error) {
	if !platformKinds[kind] {
		return preparedMessage{}, messageInvalid("类型只能是上新、下架、折扣、活动或公告")
	}
	title, e := cleanMessageLine(title, "标题用一行字，80 字以内", 80)
	if e != nil {
		return preparedMessage{}, e
	}
	summary, e = cleanMessageLine(summary, "摘要用一行字，160 字以内", 160)
	if e != nil {
		return preparedMessage{}, e
	}
	body, e = cleanMessageBody(body)
	if e != nil {
		return preparedMessage{}, e
	}
	modelID = strings.TrimSpace(modelID)
	replacementID = strings.TrimSpace(replacementID)
	subject = strings.TrimSpace(subject)
	if modelID != "" && !platformModelID.MatchString(modelID) || replacementID != "" && !platformModelID.MatchString(replacementID) {
		return preparedMessage{}, messageInvalid("模型编号只能用字母、数字、点、下划线和连字符")
	}
	if subject == "" {
		switch kind {
		case "model_update", "model_retire":
			subject = "model"
		case "discount":
			if modelID != "" {
				subject = "model"
			} else {
				subject = "membership"
			}
		default:
			subject = "studio"
		}
	}
	if !platformSubjects[subject] {
		return preparedMessage{}, messageInvalid("消息只能针对模型、会员或整个工作室")
	}
	if (kind == "model_update" || kind == "model_retire") && subject != "model" {
		return preparedMessage{}, messageInvalid("上新和下架只能针对一个模型")
	}
	if kind == "discount" && subject == "studio" {
		return preparedMessage{}, messageInvalid("折扣要针对一个模型，或针对会员")
	}
	if (kind == "campaign" || kind == "notice") && subject != "studio" {
		return preparedMessage{}, messageInvalid("活动和公告是给整个工作室的")
	}
	if kind != "model_retire" {
		replacementID = ""
	}
	if subject == "membership" {
		modelID = ""
	}
	if action == "" {
		action = "none"
	}
	if !platformActions[action] {
		return preparedMessage{}, messageInvalid("打开位置不在工作室里")
	}
	starts, e := parseMessageClock(startsAt)
	if e != nil {
		return preparedMessage{}, e
	}
	ends, e := parseMessageClock(endsAt)
	if e != nil {
		return preparedMessage{}, e
	}
	if publish && starts == nil {
		current := now.UTC()
		starts = &current
	}
	if starts != nil && (starts.Before(now.Add(-365*24*time.Hour)) || starts.After(now.Add(90*24*time.Hour))) {
		return preparedMessage{}, messageInvalid("开始时间要在过去一年到未来 90 天之间")
	}
	if ends != nil {
		if starts != nil {
			if !ends.After(*starts) {
				return preparedMessage{}, messageInvalid("结束时间要晚于开始时间")
			}
			if ends.Sub(*starts) > 366*24*time.Hour {
				return preparedMessage{}, messageInvalid("开始和结束不能隔超过 366 天")
			}
		}
		if publish && !ends.After(now) {
			return preparedMessage{}, messageInvalid("结束时间要晚于现在")
		}
	}
	if publish && (kind == "model_update" || kind == "model_retire") && modelID == "" {
		return preparedMessage{}, messageInvalid("上新和下架要写模型编号")
	}
	if publish && kind == "model_retire" && (replacementID == "" || replacementID == modelID) {
		return preparedMessage{}, messageInvalid("下架要写一个不同的改用模型")
	}
	if publish && kind == "discount" && subject == "model" && modelID == "" {
		return preparedMessage{}, messageInvalid("针对模型的折扣要写模型编号")
	}
	if publish && kind == "discount" && subject == "membership" && action != "membership" {
		return preparedMessage{}, messageInvalid("会员折扣要打开会员与积分")
	}
	if publish && (kind == "discount" || kind == "campaign") && ends == nil {
		return preparedMessage{}, messageInvalid("折扣和活动要写结束时间")
	}
	if publish && kind == "campaign" && action == "none" {
		return preparedMessage{}, messageInvalid("活动要选择打开的位置")
	}
	return preparedMessage{Kind: kind, Title: title, Summary: summary, Body: body, ModelID: modelID, ReplacementID: replacementID, Subject: subject, Action: action, Pinned: pinned, StartsAt: starts, EndsAt: ends, Publish: publish}, nil
}

func messageStamp(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

const messageBucket = `CASE WHEN kind IN ('model_update','model_retire') THEN 'model:'||model_id WHEN kind='discount' THEN 'discount:'||subject||':'||model_id ELSE id::text END`

// A scheduled message takes over when it becomes effective, not when it is queued.
// This runs under the same workspace lock for reads and writes, so inbox, unread,
// read receipts and management all observe one transition. Historical messages
// never become current again when their replacement expires or is archived.
func activateDuePlatformMessages(ctx context.Context, tx pgx.Tx, workspace string) error {
	_, e := tx.Exec(ctx, `WITH candidates AS (
		SELECT id, first_value(id) OVER (PARTITION BY `+messageBucket+` ORDER BY greatest(starts_at,published_at) DESC, published_at DESC, created_at DESC, id DESC) AS replacement
		FROM platform_messages WHERE workspace_id=$1 AND status='published' AND superseded_by IS NULL AND starts_at<=now()
		AND kind IN ('model_update','model_retire','discount')
	) UPDATE platform_messages m SET superseded_by=c.replacement, pinned=false, revision=revision+1, updated_at=now()
	FROM candidates c WHERE m.id=c.id AND m.id<>c.replacement`, workspace)
	return e
}

func messageCurrent(ctx context.Context, tx pgx.Tx, workspace string) error {
	if e := messageLock(ctx, tx, workspace); e != nil {
		return e
	}
	return activateDuePlatformMessages(ctx, tx, workspace)
}

func messagePinRoom(ctx context.Context, tx pgx.Tx, workspace string) error {
	var overflow bool
	// Check every known visibility boundary. Scheduled replacements share a slot
	// with the message they will replace; expired pins cannot consume a slot.
	if e := tx.QueryRow(ctx, `WITH candidates AS (
		SELECT *, `+messageBucket+` AS bucket FROM platform_messages WHERE workspace_id=$1 AND status='published' AND superseded_by IS NULL
	), boundaries AS (
		SELECT now() AS at UNION SELECT greatest(starts_at,published_at) FROM candidates WHERE greatest(starts_at,published_at)>now()
	), ranked AS (
		SELECT b.at, c.pinned, c.ends_at, row_number() OVER(PARTITION BY b.at,c.bucket ORDER BY greatest(c.starts_at,c.published_at) DESC,c.published_at DESC,c.created_at DESC,c.id DESC) AS position
		FROM boundaries b JOIN candidates c ON c.starts_at<=b.at
	), counts AS (
		SELECT at,count(*) AS n FROM ranked WHERE position=1 AND pinned AND (ends_at IS NULL OR ends_at>at) GROUP BY at
	) SELECT EXISTS(SELECT 1 FROM counts WHERE n>3)`, workspace).Scan(&overflow); e != nil {
		return e
	}
	if overflow {
		return messageInvalid("置顶最多三条。先取消一条再置顶。")
	}
	return nil
}

const managedSelect = `m.id, m.kind, m.title, m.summary, m.body, m.status, m.model_id, m.replacement_model_id, m.subject, m.action, m.pinned, m.starts_at, m.ends_at, m.published_at, m.revision, m.created_at, m.updated_at, COALESCE(m.superseded_by::text,''), EXISTS(SELECT 1 FROM platform_message_reads r WHERE r.message_id=m.id AND r.user_id=$2), (SELECT count(*) FROM platform_message_reads r WHERE r.message_id=m.id)`

func scanManaged(row pgx.Row) (PlatformManagedMessage, error) {
	var item PlatformManagedMessage
	var starts, ends, published *time.Time
	var created, updated time.Time
	e := row.Scan(&item.ID, &item.Kind, &item.Title, &item.Summary, &item.Body, &item.Status, &item.ModelID, &item.ReplacementModelID, &item.Subject, &item.Action, &item.Pinned, &starts, &ends, &published, &item.Revision, &created, &updated, &item.SupersededBy, &item.Read, &item.ReadCount)
	if e != nil {
		return item, e
	}
	item.StartsAt = messageStamp(starts)
	item.EndsAt = messageStamp(ends)
	item.PublishedAt = messageStamp(published)
	item.CreatedAt = created.UTC().Format(time.RFC3339Nano)
	item.UpdatedAt = updated.UTC().Format(time.RFC3339Nano)
	return item, nil
}

func loadManaged(ctx context.Context, tx pgx.Tx, workspace, user, id string) (PlatformManagedMessage, error) {
	item, e := scanManaged(tx.QueryRow(ctx, `SELECT `+managedSelect+` FROM platform_messages m WHERE m.workspace_id=$1 AND m.id=$3`, workspace, user, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return item, domain.E("not_found", "这条消息不存在")
	}
	return item, e
}

func (s *Store) PlatformInbox(ctx context.Context, p Principal, queries ...PlatformMessagePageQuery) (PlatformInbox, error) {
	out := PlatformInbox{Items: []PlatformInboxItem{}}
	page, e := preparePlatformMessagePage(p, "inbox", queries)
	if e != nil {
		return out, e
	}
	out.PageScope = page.Scope
	var pageAt time.Time
	e = s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageMember(ctx, tx, p); e != nil {
			return e
		}
		if e := messageCurrent(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM platform_messages m WHERE m.workspace_id=$1 AND m.status='published' AND m.superseded_by IS NULL AND m.starts_at<=now() AND (m.ends_at IS NULL OR m.ends_at>now()) AND NOT EXISTS (SELECT 1 FROM platform_message_reads r WHERE r.message_id=m.id AND r.user_id=$2)`, p.WorkspaceID, p.UserID).Scan(&out.Unread); e != nil {
			return e
		}
		at, before, beforeID, pinned, e := page.position(ctx, tx)
		if e != nil {
			return e
		}
		pageAt = at
		rows, e := tx.Query(ctx, `SELECT m.id, m.kind, m.title, m.summary, m.body, m.model_id, m.replacement_model_id, m.subject, m.action, m.pinned, m.starts_at, m.ends_at, m.published_at, m.revision, EXISTS(SELECT 1 FROM platform_message_reads r WHERE r.message_id=m.id AND r.user_id=$2) FROM platform_messages m WHERE m.workspace_id=$1 AND m.status='published' AND m.superseded_by IS NULL AND m.starts_at<=now() AND (m.ends_at IS NULL OR m.ends_at>now())`+platformMessagePageFilter+` AND ($9::timestamptz IS NULL OR (m.pinned,m.published_at,m.id)<($11::boolean,$9::timestamptz,$10::uuid)) ORDER BY m.pinned DESC, m.published_at DESC, m.id DESC LIMIT $12`, p.WorkspaceID, p.UserID, page.Scope.Query, page.Scope.Kind, page.Scope.Read, page.Scope.Status, at, page.Models, before, beforeID, pinned, page.Scope.Limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var item PlatformInboxItem
			var starts, ends, published *time.Time
			if e = rows.Scan(&item.ID, &item.Kind, &item.Title, &item.Summary, &item.Body, &item.ModelID, &item.ReplacementModelID, &item.Subject, &item.Action, &item.Pinned, &starts, &ends, &published, &item.Revision, &item.Read); e != nil {
				return e
			}
			item.StartsAt = messageStamp(starts)
			item.EndsAt = messageStamp(ends)
			item.PublishedAt = messageStamp(published)
			out.Items = append(out.Items, item)
		}
		return rows.Err()
	})
	if e == nil && len(out.Items) > page.Scope.Limit {
		out.Truncated = true
		out.Items = out.Items[:page.Scope.Limit]
		last := out.Items[len(out.Items)-1]
		out.NextCursor = page.next(p, "inbox", pageAt, last.PublishedAt, last.ID, last.Pinned)
	}
	return out, e
}

func (s *Store) PlatformUnread(ctx context.Context, p Principal) (int, error) {
	var n int
	e := s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageMember(ctx, tx, p); e != nil {
			return e
		}
		if e := messageCurrent(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM platform_messages m WHERE m.workspace_id=$1 AND m.status='published' AND m.superseded_by IS NULL AND m.starts_at<=now() AND (m.ends_at IS NULL OR m.ends_at>now()) AND NOT EXISTS (SELECT 1 FROM platform_message_reads r WHERE r.message_id=m.id AND r.user_id=$2)`, p.WorkspaceID, p.UserID).Scan(&n)
	})
	return n, e
}

func (s *Store) MarkPlatformMessagesRead(ctx context.Context, p Principal, ids []string) (int, error) {
	if len(ids) == 0 || len(ids) > platformReadLimit {
		return 0, messageInvalid("一次标已读要有 1 到 40 个编号")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !domain.ValidID(id) || seen[id] {
			return 0, messageInvalid("已读编号无效或重复")
		}
		seen[id] = true
	}
	var unread int
	e := s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageMember(ctx, tx, p); e != nil {
			return e
		}
		if p.TokenScope == "read" {
			return domain.E("forbidden", "只读密钥不能改阅读状态")
		}
		if e := messageCurrent(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO platform_message_reads(message_id, user_id, read_at) SELECT id, $2, now() FROM platform_messages WHERE workspace_id=$1 AND id::text = ANY($3::text[]) AND status='published' AND superseded_by IS NULL AND starts_at<=now() AND (ends_at IS NULL OR ends_at>now()) ON CONFLICT DO NOTHING`, p.WorkspaceID, p.UserID, ids); e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM platform_messages m WHERE m.workspace_id=$1 AND m.status='published' AND m.superseded_by IS NULL AND m.starts_at<=now() AND (m.ends_at IS NULL OR m.ends_at>now()) AND NOT EXISTS (SELECT 1 FROM platform_message_reads r WHERE r.message_id=m.id AND r.user_id=$2)`, p.WorkspaceID, p.UserID).Scan(&unread)
	})
	return unread, e
}

func (s *Store) PlatformManaged(ctx context.Context, p Principal, queries ...PlatformMessagePageQuery) (PlatformManagedMessages, error) {
	out := PlatformManagedMessages{Items: []PlatformManagedMessage{}}
	page, e := preparePlatformMessagePage(p, "manage", queries)
	if e != nil {
		return out, e
	}
	out.PageScope = page.Scope
	var pageAt time.Time
	e = s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageOwner(ctx, tx, p); e != nil {
			return e
		}
		if e := messageCurrent(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		at, before, beforeID, _, e := page.position(ctx, tx)
		if e != nil {
			return e
		}
		pageAt = at
		rows, e := tx.Query(ctx, `SELECT `+managedSelect+` FROM platform_messages m WHERE m.workspace_id=$1`+platformMessagePageFilter+` AND ($9::timestamptz IS NULL OR (m.updated_at,m.id)<($9::timestamptz,$10::uuid)) ORDER BY m.updated_at DESC, m.id DESC LIMIT $11`, p.WorkspaceID, p.UserID, page.Scope.Query, page.Scope.Kind, page.Scope.Read, page.Scope.Status, at, page.Models, before, beforeID, page.Scope.Limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			item, e := scanManaged(rows)
			if e != nil {
				return e
			}
			out.Items = append(out.Items, item)
		}
		if e = rows.Err(); e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM memberships WHERE workspace_id=$1 AND disabled_at IS NULL`, p.WorkspaceID).Scan(&out.Readers)
	})
	if e == nil && len(out.Items) > page.Scope.Limit {
		out.Truncated = true
		out.Items = out.Items[:page.Scope.Limit]
		last := out.Items[len(out.Items)-1]
		out.NextCursor = page.next(p, "manage", pageAt, last.UpdatedAt, last.ID, false)
	}
	return out, e
}

// PlatformManagedMessage reads one exact owner-side identity, including records
// older than the bounded management list. It never exposes another workspace.
func (s *Store) PlatformManagedMessage(ctx context.Context, p Principal, id string) (PlatformManagedMessage, error) {
	if !domain.ValidID(id) {
		return PlatformManagedMessage{}, messageInvalid("消息编号无效")
	}
	var out PlatformManagedMessage
	e := s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageOwner(ctx, tx, p); e != nil {
			return e
		}
		if e := messageCurrent(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		var e error
		out, e = loadManaged(ctx, tx, p.WorkspaceID, p.UserID, id)
		return e
	})
	return out, e
}

// PlatformMessageOriginal only reads the persisted original status for recovery.
// Unlike the ordinary management view, it never activates scheduled messages.
func (s *Store) PlatformMessageOriginal(ctx context.Context, p Principal, id string) (out PlatformManagedMessage, e error) {
	if !domain.ValidID(id) {
		return out, messageInvalid("消息编号无效")
	}
	e = s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageOwner(ctx, tx, p); e != nil {
			return e
		}
		out, e = loadManaged(ctx, tx, p.WorkspaceID, p.UserID, id)
		return e
	})
	return out, e
}

// Recover a lost create receipt by its frozen author/request identity. This
// never calls CreatePlatformMessage or activates a scheduled publication.
func (s *Store) PlatformMessageRequest(ctx context.Context, p Principal, requestID string) (out PlatformManagedMessage, e error) {
	if !domain.ValidID(requestID) {
		return out, messageInvalid("原消息请求编号无效")
	}
	e = s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageOwner(ctx, tx, p); e != nil {
			return e
		}
		var id string
		e := tx.QueryRow(ctx, `SELECT message_id::text FROM platform_message_requests WHERE workspace_id=$1 AND author_id=$2 AND client_request_id=$3`, p.WorkspaceID, p.UserID, requestID).Scan(&id)
		if errors.Is(e, pgx.ErrNoRows) {
			return domain.E("not_found", "原消息请求尚未找到")
		}
		if e != nil {
			return e
		}
		out, e = loadManaged(ctx, tx, p.WorkspaceID, p.UserID, id)
		return e
	})
	return out, e
}

func platformMessageRequestHash(in PlatformMessageInput) string {
	in.ClientRequestID = ""
	in.Title, in.Summary = strings.TrimSpace(in.Title), strings.TrimSpace(in.Summary)
	in.Body = strings.TrimSpace(strings.ReplaceAll(in.Body, "\r\n", "\n"))
	in.ModelID, in.ReplacementModelID = strings.TrimSpace(in.ModelID), strings.TrimSpace(in.ReplacementModelID)
	in.Subject, in.Action = strings.TrimSpace(in.Subject), strings.TrimSpace(in.Action)
	in.StartsAt, in.EndsAt = strings.TrimSpace(in.StartsAt), strings.TrimSpace(in.EndsAt)
	for _, clock := range []*string{&in.StartsAt, &in.EndsAt} {
		if parsed, e := parseMessageClock(*clock); e == nil && parsed != nil {
			*clock = messageTimeInput(parsed)
		}
	}
	raw, _ := json.Marshal(in)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreatePlatformMessage(ctx context.Context, p Principal, in PlatformMessageInput, now time.Time) (PlatformManagedMessage, error) {
	if in.ClientRequestID != "" && !domain.ValidID(in.ClientRequestID) {
		return PlatformManagedMessage{}, messageInvalid("创建请求编号须为 UUID")
	}
	id := domain.ID()
	requestHash := platformMessageRequestHash(in)
	var created PlatformManagedMessage
	e := s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageOwner(ctx, tx, p); e != nil {
			return e
		}
		if e := messageCurrent(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		if in.ClientRequestID != "" {
			var priorHash, priorID string
			e := tx.QueryRow(ctx, `SELECT request_hash, message_id::text FROM platform_message_requests WHERE workspace_id=$1 AND author_id=$2 AND client_request_id=$3`, p.WorkspaceID, p.UserID, in.ClientRequestID).Scan(&priorHash, &priorID)
			if e == nil {
				if priorHash != requestHash {
					return domain.E("idempotency_conflict", "这个创建请求已用于其他内容，请先找回原草稿")
				}
				created, e = loadManaged(ctx, tx, p.WorkspaceID, p.UserID, priorID)
				return e
			}
			if !errors.Is(e, pgx.ErrNoRows) {
				return e
			}
		}
		prepared, e := preparePlatformMessage(in.Kind, in.Title, in.Summary, in.Body, in.ModelID, in.ReplacementModelID, in.Subject, in.Action, in.StartsAt, in.EndsAt, in.Pinned, in.Publish, now)
		if e != nil {
			return e
		}
		status := "draft"
		var published *time.Time
		if prepared.Publish {
			status = "published"
			current := now.UTC()
			published = &current
		}
		if _, e := tx.Exec(ctx, `INSERT INTO platform_messages(id, workspace_id, author_id, kind, title, summary, body, status, model_id, replacement_model_id, subject, action, pinned, starts_at, ends_at, published_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, id, p.WorkspaceID, p.UserID, prepared.Kind, prepared.Title, prepared.Summary, prepared.Body, status, prepared.ModelID, prepared.ReplacementID, prepared.Subject, prepared.Action, prepared.Pinned, prepared.StartsAt, prepared.EndsAt, published); e != nil {
			return e
		}
		if status == "published" {
			if e := activateDuePlatformMessages(ctx, tx, p.WorkspaceID); e != nil {
				return e
			}
			if e := messagePinRoom(ctx, tx, p.WorkspaceID); e != nil {
				return e
			}
			if e := memberAudit(ctx, tx, p.WorkspaceID, p.UserID, "message.publish", id, nil, domain.Row{"kind": prepared.Kind, "title": prepared.Title}); e != nil {
				return e
			}
		}
		if in.ClientRequestID != "" {
			if _, e := tx.Exec(ctx, `INSERT INTO platform_message_requests(workspace_id,author_id,client_request_id,request_hash,message_id) VALUES($1,$2,$3,$4,$5)`, p.WorkspaceID, p.UserID, in.ClientRequestID, requestHash, id); e != nil {
				return e
			}
		}
		created, e = loadManaged(ctx, tx, p.WorkspaceID, p.UserID, id)
		return e
	})
	return created, e
}

func (s *Store) PatchPlatformMessage(ctx context.Context, p Principal, id string, in PlatformMessagePatch, now time.Time) (PlatformManagedMessage, error) {
	if !domain.ValidID(id) || in.ExpectedRevision < 1 {
		return PlatformManagedMessage{}, messageInvalid("消息编号或修订号无效")
	}
	prepared, e := preparePlatformMessage(in.Kind, in.Title, in.Summary, in.Body, in.ModelID, in.ReplacementModelID, in.Subject, in.Action, in.StartsAt, in.EndsAt, in.Pinned, false, now)
	if e != nil {
		return PlatformManagedMessage{}, e
	}
	var updated PlatformManagedMessage
	e = s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageOwner(ctx, tx, p); e != nil {
			return e
		}
		if e := messageCurrent(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		current, e := loadManaged(ctx, tx, p.WorkspaceID, p.UserID, id)
		if e != nil {
			return e
		}
		if current.Revision != in.ExpectedRevision {
			return &domain.Error{Code: "revision_conflict", Message: "这条消息已经改过，请重新读取", CurrentRevision: current.Revision}
		}
		if current.Status == "archived" {
			return messageInvalid("已归档的消息不能再改")
		}
		if current.Status == "published" && current.Kind != prepared.Kind {
			return messageInvalid("已发出的消息不能改类型")
		}
		publishing := current.Status == "published"
		checked := prepared
		if publishing {
			// Clearing an optional start during a text edit must not re-date an
			// already published message. Future schedules remain editable.
			if prepared.StartsAt == nil {
				prepared.StartsAt, e = parseMessageClock(current.StartsAt)
				if e != nil {
					return e
				}
			}
			checked, e = preparePlatformMessage(prepared.Kind, prepared.Title, prepared.Summary, prepared.Body, prepared.ModelID, prepared.ReplacementID, prepared.Subject, prepared.Action, messageTimeInput(prepared.StartsAt), messageTimeInput(prepared.EndsAt), prepared.Pinned, true, now)
			if e != nil {
				return e
			}
			var started bool
			if e = tx.QueryRow(ctx, `SELECT starts_at<=now() FROM platform_messages WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, id).Scan(&started); e != nil {
				return e
			}
			if started && messageStamp(checked.StartsAt) != current.StartsAt {
				original, parseErr := parseMessageClock(current.StartsAt)
				if parseErr != nil || original == nil || checked.StartsAt == nil || !original.Truncate(time.Minute).Equal(checked.StartsAt.Truncate(time.Minute)) {
					return messageInvalid("已经开始的消息不能再改开始时间")
				}
				// datetime-local editors round to minutes; retain the authoritative
				// instant rather than treating that round trip as a reschedule.
				checked.StartsAt = original
			}
		}
		tag, e := tx.Exec(ctx, `UPDATE platform_messages SET kind=$3, title=$4, summary=$5, body=$6, model_id=$7, replacement_model_id=$8, subject=$9, action=$10, pinned=$11, starts_at=$12, ends_at=$13, revision=revision+1, updated_at=$14 WHERE workspace_id=$1 AND id=$2 AND revision=$15`, p.WorkspaceID, id, checked.Kind, checked.Title, checked.Summary, checked.Body, checked.ModelID, checked.ReplacementID, checked.Subject, checked.Action, checked.Pinned, checked.StartsAt, checked.EndsAt, now.UTC(), in.ExpectedRevision)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return &domain.Error{Code: "revision_conflict", Message: "这条消息已经改过，请重新读取", CurrentRevision: current.Revision}
		}
		if publishing && (current.Title != checked.Title || current.Summary != checked.Summary || current.Body != checked.Body || current.ModelID != checked.ModelID || current.ReplacementModelID != checked.ReplacementID || current.Subject != checked.Subject) {
			if _, e = tx.Exec(ctx, `DELETE FROM platform_message_reads WHERE message_id=$1`, id); e != nil {
				return e
			}
		}
		if publishing {
			if e = activateDuePlatformMessages(ctx, tx, p.WorkspaceID); e != nil {
				return e
			}
			if e = messagePinRoom(ctx, tx, p.WorkspaceID); e != nil {
				return e
			}
		}
		updated, e = loadManaged(ctx, tx, p.WorkspaceID, p.UserID, id)
		return e
	})
	return updated, e
}

func messageTimeInput(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func (s *Store) PublishPlatformMessage(ctx context.Context, p Principal, id string, expected int64, now time.Time) (PlatformManagedMessage, error) {
	if !domain.ValidID(id) || expected < 1 {
		return PlatformManagedMessage{}, messageInvalid("消息编号或修订号无效")
	}
	var published PlatformManagedMessage
	e := s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageOwner(ctx, tx, p); e != nil {
			return e
		}
		if e := messageCurrent(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		current, e := loadManaged(ctx, tx, p.WorkspaceID, p.UserID, id)
		if e != nil {
			return e
		}
		if current.Revision != expected {
			return &domain.Error{Code: "revision_conflict", Message: "这条消息已经改过，请重新读取", CurrentRevision: current.Revision}
		}
		if current.Status == "published" {
			published = current
			return nil
		}
		if current.Status == "archived" {
			return messageInvalid("已归档的消息不能再发出")
		}
		prepared, e := preparePlatformMessage(current.Kind, current.Title, current.Summary, current.Body, current.ModelID, current.ReplacementModelID, current.Subject, current.Action, current.StartsAt, current.EndsAt, current.Pinned, true, now)
		if e != nil {
			return e
		}
		tag, e := tx.Exec(ctx, `UPDATE platform_messages SET status='published', model_id=$3, replacement_model_id=$4, subject=$5, action=$6, pinned=$7, starts_at=$8, ends_at=$9, published_at=$10, revision=revision+1, updated_at=$10 WHERE workspace_id=$1 AND id=$2 AND revision=$11 AND status='draft'`, p.WorkspaceID, id, prepared.ModelID, prepared.ReplacementID, prepared.Subject, prepared.Action, prepared.Pinned, prepared.StartsAt, prepared.EndsAt, now.UTC(), expected)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return &domain.Error{Code: "revision_conflict", Message: "这条消息已经改过，请重新读取", CurrentRevision: current.Revision}
		}
		if e = activateDuePlatformMessages(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		if e = messagePinRoom(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		if e = memberAudit(ctx, tx, p.WorkspaceID, p.UserID, "message.publish", id, domain.Row{"status": "draft"}, domain.Row{"kind": prepared.Kind, "title": prepared.Title}); e != nil {
			return e
		}
		published, e = loadManaged(ctx, tx, p.WorkspaceID, p.UserID, id)
		return e
	})
	return published, e
}

func (s *Store) ArchivePlatformMessage(ctx context.Context, p Principal, id string, expected int64, now time.Time) (PlatformManagedMessage, error) {
	if !domain.ValidID(id) || expected < 1 {
		return PlatformManagedMessage{}, messageInvalid("消息编号或修订号无效")
	}
	var archived PlatformManagedMessage
	e := s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageOwner(ctx, tx, p); e != nil {
			return e
		}
		if e := messageCurrent(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		current, e := loadManaged(ctx, tx, p.WorkspaceID, p.UserID, id)
		if e != nil {
			return e
		}
		if current.Revision != expected {
			return &domain.Error{Code: "revision_conflict", Message: "这条消息已经改过，请重新读取", CurrentRevision: current.Revision}
		}
		if current.Status == "archived" {
			archived = current
			return nil
		}
		tag, e := tx.Exec(ctx, `UPDATE platform_messages SET status='archived', pinned=false, revision=revision+1, updated_at=$3 WHERE workspace_id=$1 AND id=$2 AND revision=$4`, p.WorkspaceID, id, now.UTC(), expected)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return &domain.Error{Code: "revision_conflict", Message: "这条消息已经改过，请重新读取", CurrentRevision: current.Revision}
		}
		// Cancelling a scheduled replacement can keep its predecessor pinned
		// during later schedules, so validate those remaining boundaries too.
		if e = messagePinRoom(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		if e = memberAudit(ctx, tx, p.WorkspaceID, p.UserID, "message.archive", id, domain.Row{"status": current.Status}, domain.Row{"kind": current.Kind, "title": current.Title}); e != nil {
			return e
		}
		archived, e = loadManaged(ctx, tx, p.WorkspaceID, p.UserID, id)
		return e
	})
	return archived, e
}
