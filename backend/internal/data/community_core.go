package data

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// CommunityRequest is the closed browser mutation envelope. Public projections
// are built field by field and never use API(project) or Snapshot.
type CommunityRequest struct {
	ClientMutationID      string   `json:"clientMutationId"`
	ExposureToken         string   `json:"exposureToken"`
	ExpectedRevision      int64    `json:"expectedRevision"`
	ExpectedStateRevision int64    `json:"expectedStateRevision"`
	AssignmentRevision    int64    `json:"assignmentRevision"`
	BookmarkStateRevision int64    `json:"bookmarkStateRevision"`
	Handle                string   `json:"handle"`
	DisplayName           string   `json:"displayName"`
	Bio                   string   `json:"bio"`
	Title                 string   `json:"title"`
	Body                  string   `json:"body"`
	Tags                  []string `json:"tags"`
	Format                string   `json:"format"`
	ReuseMode             string   `json:"reuseMode"`
	MediaIDs              []string `json:"mediaIds"`
	RootID                string   `json:"rootId"`
	ReplyToID             string   `json:"replyToId"`
	Name                  string   `json:"name"`
	FolderIDs             []string `json:"folderIds"`
	IDs                   []string `json:"ids"`
	Action                string   `json:"action"`
	Reason                string   `json:"reason"`
	PostID                string   `json:"postId"`
	CommentID             string   `json:"commentId"`
	CommentPolicy         string   `json:"commentPolicy"`
	PinnedRootCommentID   string   `json:"pinnedRootCommentId"`
	Personalized          *bool    `json:"personalized"`
	Topics                []string `json:"topics"`
	ExcludedTopics        []string `json:"excludedTopics"`
	TargetWorkspaceID     string   `json:"targetWorkspaceId"`
	PostRevision          int64    `json:"postRevision"`
	OperationID           string   `json:"operationId"`
}

func communityJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// PostgreSQL JSON scans return raw bytes. DecodeRow's ordinary JSON round trip
// would encode []byte as base64, discarding every document and receipt field.
func communityDecodeJSON(raw []byte) domain.Row {
	out := domain.Row{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber() // Original bigint revisions and source identities stay exact.
	_ = decoder.Decode(&out)
	return out
}
func communityUID(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func communityErr(message string) error { return domain.E("invalid_argument", message) }
func communityCAS(got, want int64) error {
	if got != want {
		return &domain.Error{Code: "revision_conflict", Message: "内容已变化，请重新读取后操作", CurrentRevision: got}
	}
	return nil
}
func communityText(s string, max int) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= max
}
func communityLock(ctx context.Context, tx pgx.Tx, key string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "community:"+key)
	return e
}
func communityPair(ctx context.Context, tx pgx.Tx, a, b string) error {
	if a > b {
		a, b = b, a
	}
	return communityLock(ctx, tx, "pair:"+a+":"+b)
}
func communityActive(ctx context.Context, q querier, p Principal) error {
	if p.UserID == "" {
		return domain.E("unauthenticated", "请先登录")
	}
	if p.TokenScope != "" {
		return domain.E("forbidden", "社区写入需要浏览器账号会话")
	}
	var ok bool
	e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND disabled_at IS NULL) AND NOT EXISTS(SELECT 1 FROM community_profiles WHERE user_id=$1 AND disabled)`, p.UserID, p.WorkspaceID).Scan(&ok)
	if e != nil {
		return e
	}
	if !ok {
		return domain.E("forbidden", "当前账号不可操作社区")
	}
	return nil
}
func communityBlocked(ctx context.Context, q querier, a, b string) (bool, error) {
	if a == "" || b == "" || a == b {
		return false, nil
	}
	var v bool
	e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM community_blocks WHERE active AND ((user_id=$1 AND target_id=$2) OR(user_id=$2 AND target_id=$1)))`, a, b).Scan(&v)
	return v, e
}
func communityProfile(ctx context.Context, q querier, user string) (domain.Row, error) {
	var raw []byte
	e := q.QueryRow(ctx, `SELECT jsonb_build_object('id',user_id,'handle',handle,'displayName',display_name,'bio',bio,'revision',revision) FROM community_profiles WHERE user_id=$1 AND NOT disabled`, user).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "公开资料不存在")
	}
	if e != nil {
		return nil, e
	}
	out := communityDecodeJSON(raw)
	pop, e := communityAuthorPopularity(ctx, q, user)
	if e != nil {
		return nil, e
	}
	out["popularity"] = pop.Value
	out["recentPopularity"] = pop.Recent
	out["popularityDetail"] = popularityDetail(pop)
	return out, nil
}

type communityPost struct {
	ID, Author, Workspace, State, PublicState                 string
	Revision, PublishedRevision, Generation, SettingsRevision int64
	Document, PublicDocument                                  domain.Row
	PublishedAt, CreatedAt                                    time.Time
	Policy, Pinned, Reason, Digest                            string
}

func communityLoadPost(ctx context.Context, q querier, id, lock string) (communityPost, error) {
	v := communityPost{}
	if !domain.ValidID(id) {
		return v, domain.E("not_found", "作品不存在")
	}
	var doc, pub []byte
	var published *time.Time
	e := q.QueryRow(ctx, `SELECT id,author_id,COALESCE(workspace_id::text,''),state,public_state,revision,COALESCE(published_revision,0),visibility_generation,settings_revision,document,COALESCE(public_document,'{}'),first_published_at,created_at,comment_policy,COALESCE(pinned_root_id::text,''),moderation_reason,content_digest FROM community_posts WHERE id=$1 `+lock, id).Scan(&v.ID, &v.Author, &v.Workspace, &v.State, &v.PublicState, &v.Revision, &v.PublishedRevision, &v.Generation, &v.SettingsRevision, &doc, &pub, &published, &v.CreatedAt, &v.Policy, &v.Pinned, &v.Reason, &v.Digest)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, domain.E("not_found", "作品不存在")
	}
	if e != nil {
		return v, e
	}
	v.Document = communityDecodeJSON(doc)
	v.PublicDocument = communityDecodeJSON(pub)
	if published != nil {
		v.PublishedAt = *published
	}
	return v, nil
}
func communityManage(ctx context.Context, q querier, p Principal, v communityPost) bool {
	if p.UserID == "" {
		return false
	}
	if v.Workspace == "" {
		return v.Author == p.UserID
	}
	var ok bool
	q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND role='owner' AND disabled_at IS NULL)`, p.UserID, v.Workspace).Scan(&ok)
	return ok
}
func communityVisible(ctx context.Context, q querier, p Principal, v communityPost) (bool, error) {
	if v.PublicState != "published" {
		return false, nil
	}
	b, e := communityBlocked(ctx, q, p.UserID, v.Author)
	if e != nil || b {
		return false, e
	}
	var ok bool
	e = q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM community_publication_grants g JOIN community_profiles pr ON pr.user_id=$2 AND NOT pr.disabled WHERE g.post_id=$1 AND g.active AND(g.expires_at IS NULL OR g.expires_at>clock_timestamp()) AND NOT EXISTS(SELECT 1 FROM community_grant_dependencies d LEFT JOIN source_publication_generations s ON s.asset_id=d.asset_id LEFT JOIN assets a ON a.id=d.asset_id WHERE d.post_id=g.post_id AND(s.generation IS DISTINCT FROM d.generation OR a.sha256 IS DISTINCT FROM d.sha256 OR a.size IS DISTINCT FROM d.size)))`, v.ID, v.Author).Scan(&ok)
	return ok, e
}
func communityPostDTO(ctx context.Context, q querier, p Principal, v communityPost, manage bool) (domain.Row, error) {
	ok, e := communityVisible(ctx, q, p, v)
	if e != nil {
		return nil, e
	}
	if !ok && !manage {
		return nil, domain.E("not_found", "作品暂不可用")
	}
	doc := v.PublicDocument
	rev := v.PublishedRevision
	if manage {
		doc = v.Document
		rev = v.Revision
	}
	author, e := communityProfile(ctx, q, v.Author)
	if e != nil {
		return nil, e
	}
	out := domain.Row{"id": v.ID, "revision": rev, "author": author, "title": domain.String(doc, "title"), "body": domain.String(doc, "body"), "tags": doc["tags"], "format": domain.String(doc, "format"), "reuseMode": domain.String(doc, "reuseMode"), "createdAt": v.CreatedAt, "publishedAt": v.PublishedAt, "state": v.State, "commentPolicy": v.Policy, "settingsRevision": v.SettingsRevision, "pinnedRootCommentId": v.Pinned, "media": []domain.Row{}, "liked": false, "bookmarked": false, "likeStateRevision": int64(0), "bookmarkStateRevision": int64(0), "assignmentRevision": int64(0), "likesCount": int64(0), "commentsCount": int64(0), "allowedActions": domain.Row{"manage": communityManage(ctx, q, p, v), "comment": p.UserID != "" && ok && v.Policy == "open", "reuse": p.UserID != "" && ok && domain.String(doc, "reuseMode") == "idea"}}
	if !manage {
		out["state"] = "published"
	}
	if manage {
		out["moderationReason"] = v.Reason
	}
	var likes, comments int64
	if e = q.QueryRow(ctx, `SELECT(SELECT count(*) FROM community_post_likes WHERE post_id=$1 AND active),(SELECT count(*) FROM community_comments WHERE post_id=$1 AND state='visible')`, v.ID).Scan(&likes, &comments); e != nil {
		return nil, e
	}
	out["likesCount"] = likes
	out["commentsCount"] = comments
	pop, e := communityPopularity(ctx, q, v.ID)
	if e != nil {
		return nil, e
	}
	out["popularity"] = pop.Value
	out["recentPopularity"] = pop.Recent
	out["popularityDetail"] = popularityDetail(pop)
	if p.UserID != "" {
		var liked, book bool
		var lr, br, ar int64
		e = q.QueryRow(ctx, `SELECT COALESCE((SELECT active FROM community_post_likes WHERE user_id=$1 AND post_id=$2),false),COALESCE((SELECT state_revision FROM community_post_likes WHERE user_id=$1 AND post_id=$2),0),COALESCE((SELECT active FROM community_bookmarks WHERE user_id=$1 AND post_id=$2),false),COALESCE((SELECT state_revision FROM community_bookmarks WHERE user_id=$1 AND post_id=$2),0),COALESCE((SELECT assignment_revision FROM community_bookmarks WHERE user_id=$1 AND post_id=$2),0)`, p.UserID, v.ID).Scan(&liked, &lr, &book, &br, &ar)
		if e != nil {
			return nil, e
		}
		out["liked"] = liked
		out["bookmarked"] = book
		out["likeStateRevision"] = lr
		out["bookmarkStateRevision"] = br
		out["assignmentRevision"] = ar
	}
	for _, id := range communityStrings(doc["mediaIds"]) {
		var b []byte
		e = q.QueryRow(ctx, `SELECT jsonb_build_object('id',id,'mimeType',mime_type,'width',width,'height',height,'durationMs',duration_ms) FROM community_media WHERE id=$1`, id).Scan(&b)
		if e != nil {
			return nil, e
		}
		m := communityDecodeJSON(b)
		m["url"] = "/api/v1/community/posts/" + v.ID + "/media/" + id
		if manage {
			m["url"] = "/api/v1/community/me/media/" + id
		}
		out["media"] = append(out["media"].([]domain.Row), m)
	}
	return out, nil
}
func communityStrings(v any) []string {
	out := []string{}
	switch a := v.(type) {
	case []string:
		return a
	case []any:
		for _, s := range a {
			if t, ok := s.(string); ok {
				out = append(out, t)
			}
		}
	}
	return out
}
func communityDoc(in CommunityRequest) (domain.Row, error) {
	if strings.TrimSpace(in.Title) == "" || !communityText(in.Title, 120) || !communityText(in.Body, 12000) || len(in.Tags) > 12 || len(in.MediaIDs) > 8 {
		return nil, communityErr("标题、正文或标签超出限制")
	}
	for _, s := range in.Tags {
		if strings.TrimSpace(s) == "" || !communityText(s, 40) {
			return nil, communityErr("标签无效")
		}
	}
	if in.Format == "" {
		in.Format = "text"
	}
	if in.Format != "text" && in.Format != "image" && in.Format != "video" {
		return nil, communityErr("媒介无效")
	}
	if in.ReuseMode == "" {
		in.ReuseMode = "none"
	}
	if in.ReuseMode != "none" && in.ReuseMode != "idea" {
		return nil, communityErr("复用范围无效")
	}
	if in.Tags == nil {
		in.Tags = []string{}
	}
	if in.MediaIDs == nil {
		in.MediaIDs = []string{}
	}
	for _, id := range in.MediaIDs {
		if !domain.ValidID(id) {
			return nil, communityErr("媒体编号无效")
		}
	}
	if in.Format == "text" && len(in.MediaIDs) > 0 || in.Format != "text" && len(in.MediaIDs) == 0 {
		return nil, communityErr("媒介与展示文件不一致")
	}
	return domain.Row{"title": strings.TrimSpace(in.Title), "body": in.Body, "tags": in.Tags, "format": in.Format, "reuseMode": in.ReuseMode, "mediaIds": in.MediaIDs}, nil
}
func communityContentDigest(doc domain.Row) string {
	if domain.String(doc, "format") == "text" {
		return Hash(domain.String(doc, "body"))
	}
	return Hash(string(communityJSON(doc["mediaIds"])))
}
func communityEvent(ctx context.Context, tx pgx.Tx, actor, recipient, post, comment, kind string) error {
	if actor == recipient {
		recipient = ""
	}
	_, e := tx.Exec(ctx, `INSERT INTO community_outbox(id,actor_id,recipient_id,post_id,comment_id,kind)VALUES($1,$2,$3,$4,$5,$6)`, domain.ID(), actor, communityUID(recipient), communityUID(post), communityUID(comment), kind)
	return e
}
func (s *Store) CommunityMutation(ctx context.Context, p Principal, op, target string, in CommunityRequest, moderator bool) (out domain.Row, err error) {
	if !domain.ValidID(in.ClientMutationID) {
		return nil, communityErr("clientMutationId 需要稳定 UUID")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = communityActive(ctx, tx, p); e != nil {
		return nil, e
	}
	if e = communityLock(ctx, tx, "actor:"+p.UserID); e != nil {
		return nil, e
	}
	request := communityJSON(domain.Row{"op": op, "target": target, "body": in})
	digest := Hash(string(request))
	var previous string
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT request_hash,receipt FROM community_mutations WHERE user_id=$1 AND id=$2`, p.UserID, in.ClientMutationID).Scan(&previous, &raw)
	if e == nil {
		if previous != digest {
			return nil, domain.E("idempotency_conflict", "同一动作编号已用于不同内容")
		}
		return communityDecodeJSON(raw), nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	out, e = s.communityApply(ctx, tx, p, op, target, in, moderator)
	if e != nil {
		return nil, e
	}
	out["mutationId"] = in.ClientMutationID
	if _, e = tx.Exec(ctx, `INSERT INTO community_mutations(user_id,id,request_hash,receipt)VALUES($1,$2,$3,$4)`, p.UserID, in.ClientMutationID, digest, communityJSON(out)); e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return out, nil
}
func (s *Store) CommunityReceipt(ctx context.Context, p Principal, id string) (domain.Row, error) {
	if !domain.ValidID(id) {
		return nil, communityErr("动作编号无效")
	}
	var b []byte
	e := s.Pool.QueryRow(ctx, `SELECT receipt FROM community_mutations WHERE user_id=$1 AND id=$2`, p.UserID, id).Scan(&b)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "原动作尚未提交")
	}
	return communityDecodeJSON(b), e
}

func (s *Store) communityApply(ctx context.Context, tx pgx.Tx, p Principal, op, target string, in CommunityRequest, moderator bool) (domain.Row, error) {
	result := domain.Row{"objectId": target, "revision": int64(1)}
	switch op {
	case "profile":
		if !communityText(in.DisplayName, 60) || strings.TrimSpace(in.DisplayName) == "" || !communityText(in.Bio, 1000) {
			return nil, communityErr("公开资料无效")
		}
		var rev int64
		e := tx.QueryRow(ctx, `SELECT revision FROM community_profiles WHERE user_id=$1 FOR UPDATE`, p.UserID).Scan(&rev)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return nil, e
		}
		if e = communityCAS(rev, in.ExpectedRevision); e != nil {
			return nil, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO community_profiles(user_id,handle,display_name,bio)VALUES($1,$2,$3,$4) ON CONFLICT(user_id)DO UPDATE SET handle=EXCLUDED.handle,display_name=EXCLUDED.display_name,bio=EXCLUDED.bio,revision=community_profiles.revision+1`, p.UserID, in.Handle, in.DisplayName, in.Bio)
		if e != nil {
			return nil, communityErr("公开标识无效或已被使用")
		}
		result["objectId"] = p.UserID
		result["revision"] = rev + 1
		return result, nil
	case "post.create", "post.edit":
		if _, e := communityProfile(ctx, tx, p.UserID); e != nil {
			return nil, domain.E("forbidden", "请先建立公开资料")
		}
		doc, e := communityDoc(in)
		if e != nil {
			return nil, e
		}
		workspace := ""
		for _, id := range in.MediaIDs {
			var owner, w string
			e = tx.QueryRow(ctx, `SELECT owner_id,COALESCE(workspace_id::text,'') FROM community_media WHERE id=$1`, id).Scan(&owner, &w)
			if e != nil || owner != p.UserID {
				return nil, domain.E("forbidden", "展示文件不属于当前账号")
			}
			if workspace != "" && w != "" && workspace != w {
				return nil, communityErr("同一作品来源须属于同一工作区")
			}
			if w != "" {
				workspace = w
			}
		}
		rev := int64(1)
		if op == "post.create" {
			target = domain.ID()
			_, e = tx.Exec(ctx, `INSERT INTO community_posts(id,author_id,workspace_id,document,content_digest)VALUES($1,$2,$3,$4,$5)`, target, p.UserID, communityUID(workspace), communityJSON(doc), communityContentDigest(doc))
		} else {
			v, err := communityLoadPost(ctx, tx, target, "FOR UPDATE")
			if err != nil {
				return nil, err
			}
			if !communityManage(ctx, tx, p, v) {
				return nil, domain.E("forbidden", "没有发布管理权限")
			}
			if err = communityCAS(v.Revision, in.ExpectedRevision); err != nil {
				return nil, err
			}
			if !v.PublishedAt.IsZero() && communityContentDigest(doc) != v.Digest {
				return nil, communityErr("主体作品变更需要新建作品")
			}
			rev = v.Revision + 1
			_, e = tx.Exec(ctx, `UPDATE community_posts SET document=$2,revision=$3,state='draft' WHERE id=$1`, target, communityJSON(doc), rev)
		}
		if e != nil {
			return nil, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO community_post_revisions(post_id,revision,document,digest)VALUES($1,$2,$3,$4)`, target, rev, communityJSON(doc), Hash(string(communityJSON(doc))))
		if e != nil {
			return nil, e
		}
		result["objectId"] = target
		result["revision"] = rev
		result["state"] = "draft"
		return result, nil
	case "post.submit", "post.withdraw", "post.decision", "post.settings":
		v, e := communityLoadPost(ctx, tx, target, "")
		if e != nil {
			return nil, e
		}
		if op == "post.submit" || op == "post.decision" {
			if e = communityLockSources(ctx, tx, v); e != nil {
				return nil, e
			}
		}
		if op != "post.settings" {
			var grantID string
			e = tx.QueryRow(ctx, `SELECT post_id FROM community_publication_grants WHERE post_id=$1 FOR UPDATE`, target).Scan(&grantID)
			if e != nil && !errors.Is(e, pgx.ErrNoRows) {
				return nil, e
			}
		}
		v, e = communityLoadPost(ctx, tx, target, "FOR UPDATE")
		if e != nil {
			return nil, e
		}
		if op != "post.decision" && !communityManage(ctx, tx, p, v) {
			return nil, domain.E("forbidden", "没有发布管理权限")
		}
		if op == "post.decision" && !moderator {
			return nil, domain.E("forbidden", "需要平台审核权限")
		}
		if op == "post.settings" {
			if e = communityCAS(v.SettingsRevision, in.ExpectedRevision); e != nil {
				return nil, e
			}
			if in.CommentPolicy != "open" && in.CommentPolicy != "closed" {
				return nil, communityErr("评论设置无效")
			}
			if in.PinnedRootCommentID != "" {
				var ok bool
				e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM community_comments WHERE id=$1 AND post_id=$2 AND root_id IS NULL AND state='visible')`, in.PinnedRootCommentID, target).Scan(&ok)
				if e != nil {
					return nil, e
				}
				if !ok {
					return nil, communityErr("置顶目标必须为本作品可见根评论")
				}
			}
			_, e = tx.Exec(ctx, `UPDATE community_posts SET comment_policy=$2,pinned_root_id=$3,settings_revision=settings_revision+1 WHERE id=$1`, target, in.CommentPolicy, communityUID(in.PinnedRootCommentID))
			result["revision"] = v.SettingsRevision + 1
			return result, e
		}
		if e = communityCAS(v.Revision, in.ExpectedRevision); e != nil {
			return nil, e
		}
		switch op {
		case "post.submit":
			if v.State != "draft" && v.State != "rejected" && v.State != "withdrawn" {
				return nil, communityErr("当前状态不能提交")
			}
			if e = s.communityGrant(ctx, tx, p, v, false); e != nil {
				return nil, e
			}
			_, e = tx.Exec(ctx, `UPDATE community_posts SET state='reviewing',revision=revision+1 WHERE id=$1`, target)
			result["state"] = "reviewing"
		case "post.withdraw":
			_, e = tx.Exec(ctx, `UPDATE community_posts SET state='withdrawn',public_state='unpublished',visibility_generation=visibility_generation+1,revision=revision+1 WHERE id=$1`, target)
			if e == nil {
				_, e = tx.Exec(ctx, `UPDATE community_publication_grants SET active=false,generation=generation+1 WHERE post_id=$1`, target)
			}
			result["state"] = "withdrawn"
		case "post.decision":
			if !communityText(in.Reason, 1000) || strings.TrimSpace(in.Reason) == "" {
				return nil, communityErr("审核需要理由")
			}
			if in.Action == "approve" {
				if v.State != "reviewing" {
					return nil, communityErr("只有待审核内容可以批准")
				}
				if e = s.communityGrant(ctx, tx, p, v, true); e != nil {
					return nil, e
				}
				_, e = tx.Exec(ctx, `UPDATE community_posts SET state='published',public_state='published',public_document=document,published_revision=revision+1,first_published_at=COALESCE(first_published_at,now()),revision=revision+1,moderation_reason=$2 WHERE id=$1`, target, in.Reason)
				result["state"] = "published"
			} else if in.Action == "reject" || in.Action == "hide" {
				state := "rejected"
				if in.Action == "hide" {
					state = "hidden"
				}
				_, e = tx.Exec(ctx, `UPDATE community_posts SET state=$2,public_state=CASE WHEN $2='hidden' THEN 'unpublished' ELSE public_state END,revision=revision+1,moderation_reason=$3,visibility_generation=visibility_generation+1 WHERE id=$1`, target, state, in.Reason)
				result["state"] = state
			} else {
				return nil, communityErr("审核动作无效")
			}
			if e == nil {
				_, e = tx.Exec(ctx, `INSERT INTO community_moderation_actions(id,actor_id,post_id,revision,action,reason)VALUES($1,$2,$3,$4,$5,$6)`, domain.ID(), p.UserID, target, v.Revision, in.Action, in.Reason)
			}
		}
		if e != nil {
			return nil, e
		}
		result["revision"] = v.Revision + 1
		return result, communityEvent(ctx, tx, p.UserID, "", target, "", op)
	}
	return s.communityInteraction(ctx, tx, p, op, target, in, result, moderator)
}

// Source locks are taken before public post admission. Read gates compare the
// current source generation; triggers invalidate every grant on policy changes.
func (s *Store) communityGrant(ctx context.Context, tx pgx.Tx, p Principal, v communityPost, approval bool) error {
	var expires *time.Time
	grantActor := p.UserID
	if approval {
		if e := tx.QueryRow(ctx, `SELECT COALESCE(granted_by::text,'') FROM community_publication_grants WHERE post_id=$1`, v.ID).Scan(&grantActor); e != nil || grantActor == "" {
			return domain.E("forbidden", "发布授权不存在")
		}
	}
	for _, id := range communityStrings(v.Document["mediaIds"]) {
		var source, workspace string
		var generation int64
		e := tx.QueryRow(ctx, `SELECT COALESCE(original_source_asset_id::text,''),COALESCE(workspace_id::text,''),COALESCE(source_generation,0) FROM community_media WHERE id=$1`, id).Scan(&source, &workspace, &generation)
		if e != nil {
			return e
		}
		if source == "" {
			continue
		}
		var role string
		e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND disabled_at IS NULL FOR SHARE`, grantActor, workspace).Scan(&role)
		if e != nil || role != "owner" {
			return domain.E("forbidden", "来源发布者已没有工作区所有者权限")
		}
		var raw []byte
		e = tx.QueryRow(ctx, `SELECT to_jsonb(a) FROM assets a WHERE id=$1 FOR SHARE`, source).Scan(&raw)
		if e != nil {
			return e
		}
		var sourceIdentity struct {
			ProjectID string `json:"project_id"`
			SHA256    string `json:"sha256"`
			Size      int64  `json:"size"`
		}
		if e = json.Unmarshal(raw, &sourceIdentity); e != nil {
			return e
		}
		pr := Principal{UserID: grantActor, WorkspaceID: workspace, Role: "owner"}
		records, e := LoadAssetUseRecords(ctx, tx, pr, sourceIdentity.ProjectID, []domain.AssetUseIdentity{{AssetID: source, SHA256: sourceIdentity.SHA256, Size: sourceIdentity.Size}}, false)
		if e != nil {
			return e
		}
		record := records[0]
		evaluation := domain.EvaluateAssetUse(record, domain.AssetUseContext{Purpose: "public_distribution", Commercial: "no"}, false, time.Now().UTC())
		for _, f := range evaluation.Findings {
			if f.Status != "satisfied" {
				return domain.E("forbidden", "来源的公开分发使用条件尚未满足")
			}
		}
		if record.ExpiresAtUTC != "" {
			t, e := time.Parse(time.RFC3339Nano, record.ExpiresAtUTC)
			if e != nil {
				return e
			}
			if expires == nil || t.Before(*expires) {
				expires = &t
			}
		}
		var current int64
		if e = tx.QueryRow(ctx, `SELECT generation FROM source_publication_generations WHERE asset_id=$1`, source).Scan(&current); e != nil {
			return e
		}
		if current != generation {
			return domain.E("revision_conflict", "来源授权已变化，请重新准备展示文件")
		}
	}
	_, e := tx.Exec(ctx, `INSERT INTO community_publication_grants(post_id,expires_at,granted_by)VALUES($1,$2,$3) ON CONFLICT(post_id) DO UPDATE SET active=true,expires_at=EXCLUDED.expires_at,granted_by=EXCLUDED.granted_by`, v.ID, expires, grantActor)
	if e != nil {
		return e
	}
	for _, id := range communityStrings(v.Document["mediaIds"]) {
		_, e = tx.Exec(ctx, `INSERT INTO community_grant_dependencies(post_id,asset_id,generation,sha256,size,record_revision) SELECT $1,m.source_asset_id,m.source_generation,a.sha256,a.size,r.revision FROM community_media m JOIN assets a ON a.id=m.source_asset_id JOIN asset_use_records r ON r.asset_id=a.id WHERE m.id=$2 ON CONFLICT(post_id,asset_id) DO UPDATE SET generation=EXCLUDED.generation,sha256=EXCLUDED.sha256,size=EXCLUDED.size,record_revision=EXCLUDED.record_revision`, v.ID, id)
		if e != nil {
			return e
		}
	}
	return nil
}

func communityLockSources(ctx context.Context, tx pgx.Tx, v communityPost) error {
	sources := []string{}
	for _, id := range communityStrings(v.Document["mediaIds"]) {
		var source string
		if e := tx.QueryRow(ctx, `SELECT COALESCE(original_source_asset_id::text,'') FROM community_media WHERE id=$1`, id).Scan(&source); e != nil {
			return e
		}
		if source != "" {
			sources = append(sources, source)
		}
	}
	for _, id := range communitySorted(sources...) {
		var found string
		if e := tx.QueryRow(ctx, `SELECT id FROM assets WHERE id=$1 FOR SHARE`, id).Scan(&found); e != nil {
			return domain.E("forbidden", "原始来源已删除，不能重新发布")
		}
		if e := tx.QueryRow(ctx, `SELECT id FROM asset_use_records WHERE asset_id=$1 FOR SHARE`, id).Scan(&found); e != nil {
			return domain.E("forbidden", "原始使用条件已撤回")
		}
	}
	return nil
}

// Stable sort is also used for lock acquisition with multiple reply recipients.
func communitySorted(values ...string) []string {
	sort.Strings(values)
	out := []string{}
	for _, v := range values {
		if v != "" && (len(out) == 0 || out[len(out)-1] != v) {
			out = append(out, v)
		}
	}
	return out
}
