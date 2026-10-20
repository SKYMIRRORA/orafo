package data

import (
	"context"
	"errors"
	"regexp"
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
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Summary  string `json:"summary"`
	Body     string `json:"body"`
	ModelID  string `json:"modelId"`
	Action   string `json:"action"`
	Pinned   bool   `json:"pinned"`
	StartsAt string `json:"startsAt"`
	EndsAt   string `json:"endsAt"`
	Publish  bool   `json:"publish"`
}

type PlatformMessagePatch struct {
	ExpectedRevision int64  `json:"expectedRevision"`
	Kind             string `json:"kind"`
	Title            string `json:"title"`
	Summary          string `json:"summary"`
	Body             string `json:"body"`
	ModelID          string `json:"modelId"`
	Action           string `json:"action"`
	Pinned           bool   `json:"pinned"`
	StartsAt         string `json:"startsAt"`
	EndsAt           string `json:"endsAt"`
}

type PlatformInboxItem struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	Body        string `json:"body"`
	ModelID     string `json:"modelId"`
	Action      string `json:"action"`
	Pinned      bool   `json:"pinned"`
	StartsAt    string `json:"startsAt,omitempty"`
	EndsAt      string `json:"endsAt,omitempty"`
	PublishedAt string `json:"publishedAt"`
	Read        bool   `json:"read"`
	Revision    int64  `json:"revision"`
}

type PlatformInbox struct {
	Items     []PlatformInboxItem `json:"items"`
	Unread    int                 `json:"unread"`
	Truncated bool                `json:"truncated"`
}

type PlatformManagedMessage struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	Body        string `json:"body"`
	Status      string `json:"status"`
	ModelID     string `json:"modelId"`
	Action      string `json:"action"`
	Pinned      bool   `json:"pinned"`
	StartsAt    string `json:"startsAt,omitempty"`
	EndsAt      string `json:"endsAt,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
	Read        bool   `json:"read"`
	ReadCount   int    `json:"readCount"`
	Revision    int64  `json:"revision"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

type PlatformManagedMessages struct {
	Items     []PlatformManagedMessage `json:"items"`
	Truncated bool                     `json:"truncated"`
}

type preparedMessage struct {
	Kind     string
	Title    string
	Summary  string
	Body     string
	ModelID  string
	Action   string
	Pinned   bool
	StartsAt *time.Time
	EndsAt   *time.Time
	Publish  bool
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

func preparePlatformMessage(kind, title, summary, body, modelID, action, startsAt, endsAt string, pinned, publish bool, now time.Time) (preparedMessage, error) {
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
	if modelID != "" && !platformModelID.MatchString(modelID) {
		return preparedMessage{}, messageInvalid("模型编号只能用字母、数字、点、下划线和连字符")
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
		if starts == nil || !ends.After(*starts) {
			return preparedMessage{}, messageInvalid("结束时间要晚于开始时间")
		}
		if ends.Sub(*starts) > 366*24*time.Hour {
			return preparedMessage{}, messageInvalid("开始和结束不能隔超过 366 天")
		}
		if publish && !ends.After(now) {
			return preparedMessage{}, messageInvalid("结束时间要晚于现在")
		}
	}
	if publish && (kind == "model_update" || kind == "model_retire") && modelID == "" {
		return preparedMessage{}, messageInvalid("上新和下架要写模型编号")
	}
	if publish && (kind == "discount" || kind == "campaign") && ends == nil {
		return preparedMessage{}, messageInvalid("折扣和活动要写结束时间")
	}
	return preparedMessage{Kind: kind, Title: title, Summary: summary, Body: body, ModelID: modelID, Action: action, Pinned: pinned, StartsAt: starts, EndsAt: ends, Publish: publish}, nil
}

func messageStamp(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func messagePinRoom(ctx context.Context, tx pgx.Tx, workspace, except string, pinned bool) error {
	if !pinned {
		return nil
	}
	var n int
	if e := tx.QueryRow(ctx, `SELECT count(*) FROM platform_messages WHERE workspace_id=$1 AND status='published' AND pinned AND id<>$2`, workspace, except).Scan(&n); e != nil {
		return e
	}
	if n >= 3 {
		return messageInvalid("置顶最多三条。先取消一条再置顶。")
	}
	return nil
}

const managedSelect = `m.id, m.kind, m.title, m.summary, m.body, m.status, m.model_id, m.action, m.pinned, m.starts_at, m.ends_at, m.published_at, m.revision, m.created_at, m.updated_at, EXISTS(SELECT 1 FROM platform_message_reads r WHERE r.message_id=m.id AND r.user_id=$2), (SELECT count(*) FROM platform_message_reads r WHERE r.message_id=m.id)`

func scanManaged(row pgx.Row) (PlatformManagedMessage, error) {
	var item PlatformManagedMessage
	var starts, ends, published *time.Time
	var created, updated time.Time
	e := row.Scan(&item.ID, &item.Kind, &item.Title, &item.Summary, &item.Body, &item.Status, &item.ModelID, &item.Action, &item.Pinned, &starts, &ends, &published, &item.Revision, &created, &updated, &item.Read, &item.ReadCount)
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

func (s *Store) PlatformInbox(ctx context.Context, p Principal) (PlatformInbox, error) {
	out := PlatformInbox{Items: []PlatformInboxItem{}}
	e := s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageMember(ctx, tx, p); e != nil {
			return e
		}
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM platform_messages m WHERE m.workspace_id=$1 AND m.status='published' AND m.starts_at<=now() AND (m.ends_at IS NULL OR m.ends_at>now()) AND NOT EXISTS (SELECT 1 FROM platform_message_reads r WHERE r.message_id=m.id AND r.user_id=$2)`, p.WorkspaceID, p.UserID).Scan(&out.Unread); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT m.id, m.kind, m.title, m.summary, m.body, m.model_id, m.action, m.pinned, m.starts_at, m.ends_at, m.published_at, m.revision, EXISTS(SELECT 1 FROM platform_message_reads r WHERE r.message_id=m.id AND r.user_id=$2) FROM platform_messages m WHERE m.workspace_id=$1 AND m.status='published' AND m.starts_at<=now() AND (m.ends_at IS NULL OR m.ends_at>now()) ORDER BY m.pinned DESC, m.published_at DESC, m.id DESC LIMIT $3`, p.WorkspaceID, p.UserID, platformMessageLimit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var item PlatformInboxItem
			var starts, ends, published *time.Time
			if e = rows.Scan(&item.ID, &item.Kind, &item.Title, &item.Summary, &item.Body, &item.ModelID, &item.Action, &item.Pinned, &starts, &ends, &published, &item.Revision, &item.Read); e != nil {
				return e
			}
			item.StartsAt = messageStamp(starts)
			item.EndsAt = messageStamp(ends)
			item.PublishedAt = messageStamp(published)
			out.Items = append(out.Items, item)
		}
		return rows.Err()
	})
	if len(out.Items) > platformMessageLimit {
		out.Truncated = true
		out.Items = out.Items[:platformMessageLimit]
	}
	return out, e
}

func (s *Store) PlatformUnread(ctx context.Context, p Principal) (int, error) {
	var n int
	e := s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageMember(ctx, tx, p); e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM platform_messages m WHERE m.workspace_id=$1 AND m.status='published' AND m.starts_at<=now() AND (m.ends_at IS NULL OR m.ends_at>now()) AND NOT EXISTS (SELECT 1 FROM platform_message_reads r WHERE r.message_id=m.id AND r.user_id=$2)`, p.WorkspaceID, p.UserID).Scan(&n)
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
		if e := messageLock(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO platform_message_reads(message_id, user_id, read_at) SELECT id, $2, now() FROM platform_messages WHERE workspace_id=$1 AND id::text = ANY($3::text[]) AND status='published' AND starts_at<=now() AND (ends_at IS NULL OR ends_at>now()) ON CONFLICT DO NOTHING`, p.WorkspaceID, p.UserID, ids); e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM platform_messages m WHERE m.workspace_id=$1 AND m.status='published' AND m.starts_at<=now() AND (m.ends_at IS NULL OR m.ends_at>now()) AND NOT EXISTS (SELECT 1 FROM platform_message_reads r WHERE r.message_id=m.id AND r.user_id=$2)`, p.WorkspaceID, p.UserID).Scan(&unread)
	})
	return unread, e
}

func (s *Store) PlatformManaged(ctx context.Context, p Principal) (PlatformManagedMessages, error) {
	out := PlatformManagedMessages{Items: []PlatformManagedMessage{}}
	e := s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageOwner(ctx, tx, p); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT `+managedSelect+` FROM platform_messages m WHERE m.workspace_id=$1 ORDER BY m.updated_at DESC, m.id DESC LIMIT $3`, p.WorkspaceID, p.UserID, platformMessageLimit+1)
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
		return rows.Err()
	})
	if len(out.Items) > platformMessageLimit {
		out.Truncated = true
		out.Items = out.Items[:platformMessageLimit]
	}
	return out, e
}

func (s *Store) CreatePlatformMessage(ctx context.Context, p Principal, in PlatformMessageInput, now time.Time) (PlatformManagedMessage, error) {
	prepared, e := preparePlatformMessage(in.Kind, in.Title, in.Summary, in.Body, in.ModelID, in.Action, in.StartsAt, in.EndsAt, in.Pinned, in.Publish, now)
	if e != nil {
		return PlatformManagedMessage{}, e
	}
	id := domain.ID()
	var created PlatformManagedMessage
	e = s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageOwner(ctx, tx, p); e != nil {
			return e
		}
		if e := messageLock(ctx, tx, p.WorkspaceID); e != nil {
			return e
		}
		status := "draft"
		var published *time.Time
		if prepared.Publish {
			status = "published"
			if e := messagePinRoom(ctx, tx, p.WorkspaceID, id, prepared.Pinned); e != nil {
				return e
			}
			current := now.UTC()
			published = &current
		}
		if _, e := tx.Exec(ctx, `INSERT INTO platform_messages(id, workspace_id, author_id, kind, title, summary, body, status, model_id, action, pinned, starts_at, ends_at, published_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, id, p.WorkspaceID, p.UserID, prepared.Kind, prepared.Title, prepared.Summary, prepared.Body, status, prepared.ModelID, prepared.Action, prepared.Pinned, prepared.StartsAt, prepared.EndsAt, published); e != nil {
			return e
		}
		if status == "published" {
			if e := memberAudit(ctx, tx, p.WorkspaceID, p.UserID, "message.publish", id, nil, domain.Row{"kind": prepared.Kind, "title": prepared.Title}); e != nil {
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
	prepared, e := preparePlatformMessage(in.Kind, in.Title, in.Summary, in.Body, in.ModelID, in.Action, in.StartsAt, in.EndsAt, in.Pinned, false, now)
	if e != nil {
		return PlatformManagedMessage{}, e
	}
	var updated PlatformManagedMessage
	e = s.messageTx(ctx, func(tx pgx.Tx) error {
		if e := messageOwner(ctx, tx, p); e != nil {
			return e
		}
		if e := messageLock(ctx, tx, p.WorkspaceID); e != nil {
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
			checked, e = preparePlatformMessage(prepared.Kind, prepared.Title, prepared.Summary, prepared.Body, prepared.ModelID, prepared.Action, messageTimeInput(prepared.StartsAt), messageTimeInput(prepared.EndsAt), prepared.Pinned, true, now)
			if e != nil {
				return e
			}
			if e = messagePinRoom(ctx, tx, p.WorkspaceID, id, checked.Pinned); e != nil {
				return e
			}
		}
		tag, e := tx.Exec(ctx, `UPDATE platform_messages SET kind=$3, title=$4, summary=$5, body=$6, model_id=$7, action=$8, pinned=$9, starts_at=$10, ends_at=$11, revision=revision+1, updated_at=$12 WHERE workspace_id=$1 AND id=$2 AND revision=$13`, p.WorkspaceID, id, checked.Kind, checked.Title, checked.Summary, checked.Body, checked.ModelID, checked.Action, checked.Pinned, checked.StartsAt, checked.EndsAt, now.UTC(), in.ExpectedRevision)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return &domain.Error{Code: "revision_conflict", Message: "这条消息已经改过，请重新读取", CurrentRevision: current.Revision}
		}
		if publishing && (current.Title != checked.Title || current.Summary != checked.Summary || current.Body != checked.Body) {
			if _, e = tx.Exec(ctx, `DELETE FROM platform_message_reads WHERE message_id=$1`, id); e != nil {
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
		if e := messageLock(ctx, tx, p.WorkspaceID); e != nil {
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
		prepared, e := preparePlatformMessage(current.Kind, current.Title, current.Summary, current.Body, current.ModelID, current.Action, current.StartsAt, current.EndsAt, current.Pinned, true, now)
		if e != nil {
			return e
		}
		if e = messagePinRoom(ctx, tx, p.WorkspaceID, id, prepared.Pinned); e != nil {
			return e
		}
		tag, e := tx.Exec(ctx, `UPDATE platform_messages SET status='published', pinned=$3, starts_at=$4, ends_at=$5, published_at=$6, revision=revision+1, updated_at=$6 WHERE workspace_id=$1 AND id=$2 AND revision=$7 AND status='draft'`, p.WorkspaceID, id, prepared.Pinned, prepared.StartsAt, prepared.EndsAt, now.UTC(), expected)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return &domain.Error{Code: "revision_conflict", Message: "这条消息已经改过，请重新读取", CurrentRevision: current.Revision}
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
		if e := messageLock(ctx, tx, p.WorkspaceID); e != nil {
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
		if e = memberAudit(ctx, tx, p.WorkspaceID, p.UserID, "message.archive", id, domain.Row{"status": current.Status}, domain.Row{"kind": current.Kind, "title": current.Title}); e != nil {
			return e
		}
		archived, e = loadManaged(ctx, tx, p.WorkspaceID, p.UserID, id)
		return e
	})
	return archived, e
}
