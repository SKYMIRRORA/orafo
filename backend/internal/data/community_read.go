package data

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/community"
	"orafo/internal/domain"
)

type CommunityQuery struct {
	Tab, Format, Topic, Language, Q, Cursor, RootID, FolderID, Scene string
	Limit                                                            int
}

func communityPage(items []domain.Row, cursor string) domain.Row {
	return domain.Row{"items": items, "nextCursor": cursor}
}
func communityLimit(n int) int {
	if n < 1 {
		return 20
	}
	if n > 50 {
		return 50
	}
	return n
}
func communityListCursor(raw string) (time.Time, string, error) {
	if raw == "" {
		return time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), "ffffffff-ffff-ffff-ffff-ffffffffffff", nil
	}
	b, e := base64.RawURLEncoding.DecodeString(raw)
	if e != nil {
		return time.Time{}, "", communityErr("分页游标无效")
	}
	var v struct {
		Time time.Time `json:"t"`
		ID   string    `json:"i"`
	}
	if json.Unmarshal(b, &v) != nil || !domain.ValidID(v.ID) {
		return time.Time{}, "", communityErr("分页游标无效")
	}
	return v.Time, v.ID, nil
}
func communityCursor(t time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString(communityJSON(domain.Row{"t": t, "i": id}))
}
func (s *Store) CommunityPost(ctx context.Context, p Principal, id string, manage bool) (domain.Row, error) {
	v, e := communityLoadPost(ctx, s.Pool, id, "")
	if e != nil {
		return nil, e
	}
	if manage && !communityManage(ctx, s.Pool, p, v) {
		return nil, domain.E("not_found", "作品不存在")
	}
	return communityPostDTO(ctx, s.Pool, p, v, manage)
}
func (s *Store) CommunityProfile(ctx context.Context, p Principal, handle string) (domain.Row, error) {
	var user string
	e := s.Pool.QueryRow(ctx, `SELECT user_id FROM community_profiles WHERE handle=$1 AND NOT disabled`, handle).Scan(&user)
	if e != nil {
		return nil, domain.E("not_found", "作者不存在")
	}
	b, e := communityBlocked(ctx, s.Pool, p.UserID, user)
	if e != nil {
		return nil, e
	}
	if b {
		return nil, domain.E("not_found", "作者暂不可用")
	}
	out, e := communityProfile(ctx, s.Pool, user)
	if e != nil {
		return nil, e
	}
	out["following"] = false
	out["blocked"] = false
	out["followStateRevision"] = int64(0)
	out["blockStateRevision"] = int64(0)
	if p.UserID != "" && p.UserID != user {
		var f, b bool
		var fr, br int64
		e = s.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT active FROM community_follows WHERE user_id=$1 AND target_id=$2),false),COALESCE((SELECT state_revision FROM community_follows WHERE user_id=$1 AND target_id=$2),0),COALESCE((SELECT active FROM community_blocks WHERE user_id=$1 AND target_id=$2),false),COALESCE((SELECT state_revision FROM community_blocks WHERE user_id=$1 AND target_id=$2),0)`, p.UserID, user).Scan(&f, &fr, &b, &br)
		out["following"] = f
		out["blocked"] = b
		out["followStateRevision"] = fr
		out["blockStateRevision"] = br
	}
	return out, e
}

func (s *Store) CommunityList(ctx context.Context, p Principal, kind, target string, query CommunityQuery) (domain.Row, error) {
	items := []domain.Row{}
	limit := communityLimit(query.Limit)
	switch kind {
	case "me.profile":
		if p.UserID == "" {
			return nil, domain.E("unauthenticated", "请先登录")
		}
		return communityProfile(ctx, s.Pool, p.UserID)
	case "preferences":
		_, e := s.Pool.Exec(ctx, `INSERT INTO community_preferences(user_id)VALUES($1)ON CONFLICT DO NOTHING`, p.UserID)
		if e != nil {
			return nil, e
		}
		var raw []byte
		var r, pr int64
		e = s.Pool.QueryRow(ctx, `SELECT document,revision,personalization_revision FROM community_preferences WHERE user_id=$1`, p.UserID).Scan(&raw, &r, &pr)
		out := communityDecodeJSON(raw)
		out["revision"] = r
		out["personalizationRevision"] = pr
		return out, e
	case "folders":
		rr, e := rows(ctx, s.Pool, `SELECT jsonb_build_object('id',id,'name',name,'revision',revision) FROM community_bookmark_folders WHERE user_id=$1 AND active ORDER BY name,id LIMIT 500`, p.UserID)
		if e != nil {
			return nil, e
		}
		return communityPage(rr, ""), nil
	case "assignments":
		var active bool
		var ar, br int64
		e := s.Pool.QueryRow(ctx, `SELECT active,assignment_revision,state_revision FROM community_bookmarks WHERE user_id=$1 AND post_id=$2`, p.UserID, target).Scan(&active, &ar, &br)
		if e != nil || !active {
			return nil, domain.E("not_found", "收藏不存在")
		}
		r, e := s.Pool.Query(ctx, `SELECT folder_id FROM community_bookmark_members WHERE user_id=$1 AND post_id=$2 ORDER BY folder_id`, p.UserID, target)
		if e != nil {
			return nil, e
		}
		ids := []string{}
		for r.Next() {
			var id string
			if e = r.Scan(&id); e != nil {
				r.Close()
				return nil, e
			}
			ids = append(ids, id)
		}
		r.Close()
		return domain.Row{"folderIds": ids, "assignmentRevision": ar, "bookmarkStateRevision": br}, nil
	case "feedback":
		rr, e := rows(ctx, s.Pool, `SELECT jsonb_build_object('postId',post_id) FROM community_hidden_posts WHERE user_id=$1 ORDER BY post_id LIMIT 500`, p.UserID)
		if e != nil {
			return nil, e
		}
		return communityPage(rr, ""), nil
	case "sources":
		return s.communitySources(ctx, p)
	case "notifications":
		if e := s.CommunityDrain(ctx); e != nil {
			return nil, e
		}
		rr, e := rows(ctx, s.Pool, `SELECT jsonb_build_object('id',n.id,'postId',n.post_id,'commentId',n.comment_id,'kind',n.kind,'read',n.read_at IS NOT NULL,'readAt',n.read_at,'createdAt',n.created_at,'actorId',n.actor_id,'rootId',COALESCE(c.root_id,c.id)) FROM community_notifications n LEFT JOIN community_comments c ON c.id=n.comment_id WHERE n.recipient_id=$1 ORDER BY n.created_at DESC,n.id DESC LIMIT 100`, p.UserID)
		if e != nil {
			return nil, e
		}
		for _, n := range rr {
			n["available"] = false
			n["title"] = "收到一条互动"
			n["body"] = ""
			n["actor"] = nil
			actorID := domain.String(n, "actorId")
			delete(n, "actorId")
			blocked, err := communityBlocked(ctx, s.Pool, p.UserID, actorID)
			if err != nil {
				return nil, err
			}
			if blocked {
				n["title"] = "内容暂不可用"
				items = append(items, n)
				continue
			}
			if profile, err := communityProfile(ctx, s.Pool, actorID); err == nil {
				n["actor"] = profile
			}
			if id := domain.String(n, "postId"); id != "" {
				if v, e := communityLoadPost(ctx, s.Pool, id, ""); e == nil {
					ok, err := communityVisible(ctx, s.Pool, p, v)
					if err != nil {
						return nil, err
					}
					n["available"] = ok
					if ok {
						switch domain.String(n, "kind") {
						case "comment":
							n["title"] = "收到一条评论或回复"
						case "like.put":
							n["title"] = "有人赞了你的作品"
						}
					}
				}
			}
			if commentID := domain.String(n, "commentId"); commentID != "" {
				var visible bool
				if e := s.Pool.QueryRow(ctx, `SELECT state='visible' FROM community_comments WHERE id=$1`, commentID).Scan(&visible); e != nil || !visible {
					n["available"] = false
					n["title"] = "内容暂不可用"
				}
			}
			items = append(items, n)
		}
		var count int64
		e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM community_notifications WHERE recipient_id=$1 AND read_at IS NULL`, p.UserID).Scan(&count)
		return domain.Row{"items": items, "unreadCount": count, "nextCursor": ""}, e
	case "comments":
		v, e := communityLoadPost(ctx, s.Pool, target, "")
		if e != nil {
			return nil, e
		}
		ok, e := communityVisible(ctx, s.Pool, p, v)
		if e != nil {
			return nil, e
		}
		if !ok {
			return nil, domain.E("not_found", "作品暂不可用")
		}
		after, id, e := communityListCursor(query.Cursor)
		if e != nil {
			return nil, e
		}
		if query.Cursor == "" {
			after = time.Time{}
			id = "00000000-0000-0000-0000-000000000000"
		}
		rr, e := rows(ctx, s.Pool, `SELECT to_jsonb(c) FROM community_comments c WHERE post_id=$1 AND root_id IS NOT DISTINCT FROM $2::uuid AND state<>'hidden' AND(created_at,id)>($3,$4::uuid) ORDER BY created_at,id LIMIT $5`, target, communityUID(query.RootID), after, id, limit+1)
		if e != nil {
			return nil, e
		}
		next := ""
		if len(rr) > limit {
			rr = rr[:limit]
			last := rr[len(rr)-1]
			t, _ := time.Parse(time.RFC3339Nano, domain.String(last, "created_at"))
			next = communityCursor(t, domain.String(last, "id"))
		}
		for _, r := range rr {
			author, e := communityProfile(ctx, s.Pool, domain.String(r, "author_id"))
			if e != nil {
				continue
			}
			blocked, e := communityBlocked(ctx, s.Pool, p.UserID, domain.String(r, "author_id"))
			if e != nil {
				return nil, e
			}
			if blocked {
				continue
			}
			items = append(items, domain.Row{"id": r["id"], "postId": r["post_id"], "author": author, "rootId": r["root_id"], "replyToId": r["reply_to_id"], "body": r["body"], "state": r["state"], "revision": r["revision"], "postRevision": r["post_revision"], "createdAt": r["created_at"]})
		}
		return communityPage(items, next), nil
	}
	before, id, e := communityListCursor(query.Cursor)
	if e != nil {
		return nil, e
	}
	base := `SELECT p.id FROM community_posts p WHERE(p.created_at,p.id)<($1,$2::uuid)`
	args := []any{before, id}
	manage := false
	switch kind {
	case "me.posts":
		manage = true
		base += ` AND(p.workspace_id IS NULL AND p.author_id=$3 OR EXISTS(SELECT 1 FROM memberships m WHERE m.workspace_id=p.workspace_id AND m.user_id=$3 AND m.role='owner' AND m.disabled_at IS NULL))`
		args = append(args, p.UserID)
	case "moderation.posts":
		manage = true
		base += ` AND p.state='reviewing'`
	case "author.posts":
		base += ` AND p.author_id=(SELECT user_id FROM community_profiles WHERE handle=$3)`
		args = append(args, target)
	case "bookmarks":
		base = `SELECT p.id FROM community_bookmarks b JOIN community_posts p ON p.id=b.post_id WHERE b.user_id=$3 AND b.active AND(b.created_at,b.post_id)<($1,$2::uuid)`
		args = append(args, p.UserID)
		if query.FolderID != "" {
			base += ` AND EXISTS(SELECT 1 FROM community_bookmark_members bm WHERE bm.user_id=b.user_id AND bm.post_id=b.post_id AND bm.folder_id=$4)`
			args = append(args, query.FolderID)
		}
	default:
		return nil, communityErr("列表种类无效")
	}
	if kind == "bookmarks" {
		base += ` ORDER BY b.created_at DESC,b.post_id DESC LIMIT 101`
	} else {
		base += ` ORDER BY p.created_at DESC,p.id DESC LIMIT 101`
	}
	r, e := s.Pool.Query(ctx, base, args...)
	if e != nil {
		return nil, e
	}
	ids := []string{}
	for r.Next() {
		var id string
		if e = r.Scan(&id); e != nil {
			r.Close()
			return nil, e
		}
		ids = append(ids, id)
	}
	r.Close()
	next := ""
	for i, id := range ids {
		if i == 100 {
			break
		}
		v, e := communityLoadPost(ctx, s.Pool, id, "")
		if e != nil {
			return nil, e
		}
		t := v.CreatedAt
		if kind == "bookmarks" {
			e = s.Pool.QueryRow(ctx, `SELECT created_at FROM community_bookmarks WHERE user_id=$1 AND post_id=$2`, p.UserID, id).Scan(&t)
			if e != nil {
				return nil, e
			}
		}
		next = communityCursor(t, id)
		dto, e := communityPostDTO(ctx, s.Pool, p, v, manage)
		if e != nil {
			if kind == "bookmarks" {
				var revision, ar int64
				e = s.Pool.QueryRow(ctx, `SELECT state_revision,assignment_revision FROM community_bookmarks WHERE user_id=$1 AND post_id=$2`, p.UserID, id).Scan(&revision, &ar)
				if e != nil {
					return nil, e
				}
				dto = domain.Row{"id": id, "unavailable": true, "bookmarked": true, "bookmarkStateRevision": revision, "assignmentRevision": ar, "folderIds": []string{}}
			} else {
				continue
			}
		}
		if kind == "bookmarks" {
			assign, e := s.CommunityList(ctx, p, "assignments", id, CommunityQuery{})
			if e != nil {
				return nil, e
			}
			dto["folderIds"] = assign["folderIds"]
			dto["postId"] = id
			if unavailable, _ := dto["unavailable"].(bool); unavailable {
				dto["post"] = nil
			} else {
				copy := domain.Row{}
				for key, value := range dto {
					copy[key] = value
				}
				dto["post"] = copy
			}
		}
		items = append(items, dto)
		if len(items) == limit {
			if i == len(ids)-1 {
				next = ""
			}
			return communityPage(items, next), nil
		}
	}
	if len(ids) < 101 {
		next = ""
	}
	return communityPage(items, next), nil
}

func (s *Store) CommunityFeed(ctx context.Context, p Principal, q CommunityQuery) (domain.Row, error) {
	if q.Tab == "" {
		q.Tab = "recommend"
	}
	if q.Scene == "" {
		q.Scene = "explore"
	}
	if q.Tab != "recommend" && q.Tab != "following" && q.Tab != "latest" && q.Tab != "popular" {
		return nil, communityErr("推荐页签无效")
	}
	if q.Tab == "following" && p.UserID == "" {
		return nil, domain.E("unauthenticated", "关注页需要登录")
	}
	limit := communityLimit(q.Limit)
	queryDigest := Hash(string(communityJSON(domain.Row{"tab": q.Tab, "format": q.Format, "topic": q.Topic, "q": q.Q, "scene": q.Scene})))
	viewer := community.Viewer{Personalized: p.UserID != "", Topics: map[string]float64{}, Styles: map[string]float64{}, FollowedAuthors: map[string]bool{}, AuthorExposures: map[string]int{}}
	prefRevision := int64(0)
	excluded := []string{}
	if p.UserID != "" {
		prefs, e := s.CommunityList(ctx, p, "preferences", "", CommunityQuery{})
		if e != nil {
			return nil, e
		}
		var exact bool
		prefRevision, exact = prefs["personalizationRevision"].(int64)
		if !exact || prefRevision < 0 {
			return nil, errors.New("community preference revision is not an exact database integer")
		}
		if personalized, ok := prefs["personalized"].(bool); ok {
			viewer.Personalized = personalized
		}
		for _, t := range communityStrings(prefs["topics"]) {
			viewer.Topics[t] = 1
		}
		excluded = communityStrings(prefs["excludedTopics"])
		r, e := s.Pool.Query(ctx, `SELECT target_id FROM community_follows WHERE user_id=$1 AND active`, p.UserID)
		if e != nil {
			return nil, e
		}
		for r.Next() {
			var id string
			r.Scan(&id)
			viewer.FollowedAuthors[id] = true
		}
		r.Close()
	}
	var session string
	var cursorSecret string
	index := 0
	previousAuthor := ""
	frozen := []community.RankedCandidate{}
	if q.Cursor != "" {
		parts := strings.Split(q.Cursor, ".")
		if len(parts) != 2 {
			return nil, communityErr("推荐游标签名无效")
		}
		b, e := base64.RawURLEncoding.DecodeString(parts[0])
		if e != nil {
			return nil, communityErr("推荐游标无效")
		}
		var c struct {
			Session  string `json:"s"`
			Index    int    `json:"i"`
			Previous string `json:"p"`
		}
		if json.Unmarshal(b, &c) != nil || !domain.ValidID(c.Session) || c.Index < 0 {
			return nil, communityErr("推荐游标无效")
		}
		var raw []byte
		e = s.Pool.QueryRow(ctx, `SELECT items,cursor_secret FROM community_feed_sessions WHERE id=$1 AND user_id IS NOT DISTINCT FROM $2::uuid AND query_hash=$3 AND personalization_revision=$4 AND expires_at>now()`, c.Session, communityUID(p.UserID), queryDigest, prefRevision).Scan(&raw, &cursorSecret)
		if e != nil {
			return nil, domain.E("conflict", "推荐会话已过期，请刷新")
		}
		if !hmac.Equal([]byte(communityCursorMAC(parts[0], cursorSecret)), []byte(parts[1])) {
			return nil, communityErr("推荐游标签名无效")
		}
		if json.Unmarshal(raw, &frozen) != nil {
			return nil, communityErr("推荐会话不可读取")
		}
		session = c.Session
		index = c.Index
		previousAuthor = c.Previous
	} else {
		r, e := s.Pool.Query(ctx, `SELECT id FROM community_posts WHERE public_state='published' ORDER BY first_published_at DESC,id DESC LIMIT 900`)
		if e != nil {
			return nil, e
		}
		ids := []string{}
		for r.Next() {
			var id string
			r.Scan(&id)
			ids = append(ids, id)
		}
		r.Close()
		candidates := []community.Candidate{}
		for _, id := range ids {
			v, e := communityLoadPost(ctx, s.Pool, id, "")
			if e != nil {
				return nil, e
			}
			ok, e := communityVisible(ctx, s.Pool, p, v)
			if e != nil {
				return nil, e
			}
			if !ok || q.Tab == "recommend" && v.Author == p.UserID {
				continue
			}
			if q.Tab == "following" && !viewer.FollowedAuthors[v.Author] {
				continue
			}
			doc := v.PublicDocument
			if q.Format != "" && domain.String(doc, "format") != q.Format {
				continue
			}
			if q.Q != "" && !strings.Contains(strings.ToLower(domain.String(doc, "title")+domain.String(doc, "body")), strings.ToLower(q.Q)) {
				continue
			}
			tags := communityStrings(doc["tags"])
			has := func(t string) bool {
				for _, x := range tags {
					if t == x {
						return true
					}
				}
				return false
			}
			if q.Topic != "" && !has(q.Topic) {
				continue
			}
			blocked := false
			for _, t := range excluded {
				if has(t) {
					blocked = true
				}
			}
			if blocked {
				continue
			}
			if p.UserID != "" {
				var hidden bool
				e = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM community_hidden_posts WHERE user_id=$1 AND post_id=$2)`, p.UserID, id).Scan(&hidden)
				if e != nil {
					return nil, e
				}
				if hidden {
					continue
				}
			}
			if p.UserID != "" && q.Tab == "recommend" {
				var seen bool
				e = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM community_feed_exposures e WHERE e.actor_id=$1 AND e.post_id=$2 AND(e.exposed_at>now()-interval '24 hours' OR e.created_at>now()-interval '10 minutes'))`, p.UserID, id).Scan(&seen)
				if e != nil {
					return nil, e
				}
				if seen {
					continue
				}
			}
			sources := []community.RecallSource{"quality"}
			if time.Since(v.PublishedAt) <= 72*time.Hour {
				sources = append(sources, "new")
			}
			if viewer.Personalized && viewer.FollowedAuthors[v.Author] {
				sources = append(sources, "following")
			}
			for _, tag := range tags {
				if viewer.Personalized && viewer.Topics[tag] > 0 {
					sources = append(sources, "interest")
					break
				}
			}
			c := community.Candidate{ID: id, AuthorID: v.Author, ContentHash: v.Digest, Topics: tags, PublishedAt: v.PublishedAt, ContentGeneration: 1, Followed: viewer.FollowedAuthors[v.Author], RecallSources: sources}
			candidates = append(candidates, c)
		}
		session = domain.ID()
		if q.Tab == "popular" {
			popularIDs := make([]string, len(candidates))
			for i, candidate := range candidates {
				popularIDs[i] = candidate.ID
			}
			scores, err := communityPopularityMap(ctx, s.Pool, popularIDs, time.Now().UTC().Add(-community.QualityWindow))
			if err != nil {
				return nil, err
			}
			frozen = community.OrderByPopularity(candidates, scores)
		} else {
			candidates, e = s.communityRecommendationSignals(ctx, p, &viewer, candidates, q.Scene)
			if e != nil {
				return nil, e
			}
			if q.Tab == "recommend" && q.Q == "" {
				frozen = community.SelectFeedCandidates(candidates, viewer, community.FeedOptions{Now: time.Now().UTC(), Seed: session, Limit: 400})
			} else {
				for _, c := range candidates {
					frozen = append(frozen, community.RankedCandidate{Candidate: c, Reason: "近期公开作品"})
					if len(frozen) >= 400 {
						break
					}
				}
			}
		}
		e = s.Pool.QueryRow(ctx, `INSERT INTO community_feed_sessions(id,user_id,query_hash,personalization_revision,items,expires_at)VALUES($1,$2,$3,$4,$5,now()+interval '30 minutes') RETURNING cursor_secret`, session, communityUID(p.UserID), queryDigest, prefRevision, communityJSON(frozen)).Scan(&cursorSecret)
		if e != nil {
			return nil, e
		}
	}
	items := []domain.Row{}
	var readErr error
	dtos := map[string]domain.Row{}
	page := community.FillFeedPage(frozen, index, community.PageOptions{Limit: limit, MaxScan: 100, PreviousAuthor: previousAuthor, PreserveOrder: q.Tab == "popular"}, func(c community.Candidate) bool {
		if p.UserID != "" {
			var hidden bool
			if e := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM community_hidden_posts WHERE user_id=$1 AND post_id=$2)`, p.UserID, c.ID).Scan(&hidden); e != nil {
				readErr = e
				return false
			}
			if hidden {
				return false
			}
		}
		v, e := communityLoadPost(ctx, s.Pool, c.ID, "")
		if e != nil {
			readErr = e
			return false
		}
		dto, e := communityPostDTO(ctx, s.Pool, p, v, false)
		if e != nil {
			return false
		}
		dtos[c.ID] = dto
		return true
	})
	if readErr != nil {
		return nil, readErr
	}
	for _, c := range page.Items {
		dto := dtos[c.ID]
		// The DTO was built from the live SQL int64 above. Exposure identity and
		// cursor fencing must never make a float64 round trip through Number.
		revision, exact := dto["revision"].(int64)
		if !exact || revision < 1 {
			return nil, errors.New("community post revision is not an exact database integer")
		}
		token := domain.ID()
		var actual string
		e := s.Pool.QueryRow(ctx, `INSERT INTO community_feed_exposures(token,session_id,post_id,post_revision,actor_id,scene)VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(session_id,post_id)DO UPDATE SET token=community_feed_exposures.token RETURNING token`, token, session, c.ID, revision, communityUID(p.UserID), q.Scene).Scan(&actual)
		if e != nil {
			return nil, e
		}
		dto["exposureToken"] = actual
		dto["recommendationReason"] = c.Reason
		items = append(items, dto)
	}
	next := ""
	if !page.Exhausted {
		raw := base64.RawURLEncoding.EncodeToString(communityJSON(domain.Row{"s": session, "i": page.NextIndex, "p": page.LastAuthor}))
		next = raw + "." + communityCursorMAC(raw, cursorSecret)
	}
	return domain.Row{"items": items, "nextCursor": next, "sessionId": session}, nil
}

func communityCursorMAC(payload, secret string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

func (s *Store) communityAdopt(ctx context.Context, tx pgx.Tx, p Principal, target string, in CommunityRequest, out domain.Row) (domain.Row, error) {
	if !domain.ValidID(in.OperationID) || !domain.ValidID(in.TargetWorkspaceID) || in.ReuseMode != "idea" {
		return nil, communityErr("需要稳定操作编号、目标工作区和明确复用范围")
	}
	var original string
	e := tx.QueryRow(ctx, `SELECT project_id FROM community_source_adoptions WHERE user_id=$1 AND operation_id=$2`, p.UserID, in.OperationID).Scan(&original)
	if e == nil {
		out["projectId"] = original
		return out, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	var grant string
	e = tx.QueryRow(ctx, `SELECT post_id FROM community_publication_grants WHERE post_id=$1 FOR SHARE`, target).Scan(&grant)
	if e != nil {
		return nil, domain.E("not_found", "来源暂不可用")
	}
	v, e := communityLoadPost(ctx, tx, target, "FOR SHARE")
	if e != nil {
		return nil, e
	}
	ok, e := communityVisible(ctx, tx, p, v)
	if e != nil {
		return nil, e
	}
	if !ok || domain.String(v.PublicDocument, "reuseMode") != "idea" {
		return nil, domain.E("forbidden", "来源当前没有授权复用")
	}
	if e = communityCAS(v.PublishedRevision, in.PostRevision); e != nil {
		return nil, e
	}
	var role string
	e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND disabled_at IS NULL FOR SHARE`, p.UserID, in.TargetWorkspaceID).Scan(&role)
	if e != nil || !editRole(role) {
		return nil, domain.E("forbidden", "没有目标工作区创作权限")
	}
	project, branch, board, timeline, entity, command := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	title := domain.String(v.PublicDocument, "title")
	body := domain.String(v.PublicDocument, "body")
	name := "从此灵感开始 · " + title
	if len([]rune(name)) > 80 {
		name = string([]rune(name)[:80])
	}
	_, e = tx.Exec(ctx, `INSERT INTO projects(id,workspace_id,branch_id,board_id,timeline_id,name,kind,description)VALUES($1,$2,$3,$4,$5,$6,'blank',$7)`, project, in.TargetWorkspaceID, branch, board, timeline, name, body)
	if e != nil {
		return nil, e
	}
	queries := []struct {
		q string
		a []any
	}{{`INSERT INTO branches(id,project_id,workspace_id,name,board_id,timeline_id)VALUES($1,$2,$3,'主方案',$4,$5)`, []any{branch, project, in.TargetWorkspaceID, board, timeline}}, {`INSERT INTO boards(id,workspace_id,project_id,branch_id,name)VALUES($1,$2,$3,$4,'创作画布')`, []any{board, in.TargetWorkspaceID, project, branch}}, {`INSERT INTO timelines(id,workspace_id,project_id,branch_id,name)VALUES($1,$2,$3,$4,'主时间线')`, []any{timeline, in.TargetWorkspaceID, project, branch}}, {`INSERT INTO briefs(id,workspace_id,project_id,branch_id,goal)VALUES($1,$2,$3,$4,$5)`, []any{domain.ID(), in.TargetWorkspaceID, project, branch, body}}, {`INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,content)VALUES($1,$2,$3,$4,'note',$5,$6)`, []any{entity, in.TargetWorkspaceID, project, branch, "公开灵感来源 · " + title, body}}, {`INSERT INTO board_items(id,workspace_id,project_id,branch_id,board_id,entity_id)VALUES($1,$2,$3,$4,$5,$6)`, []any{domain.ID(), in.TargetWorkspaceID, project, branch, board, entity}}}
	for _, q := range queries {
		if _, e = tx.Exec(ctx, q.q, q.a...); e != nil {
			return nil, e
		}
	}
	for i, k := range []string{"video", "audio", "caption"} {
		_, e = tx.Exec(ctx, `INSERT INTO tracks(id,workspace_id,project_id,branch_id,timeline_id,name,kind,sort_order)VALUES($1,$2,$3,$4,$5,$6,$6,$7)`, domain.ID(), in.TargetWorkspaceID, project, branch, timeline, k, i)
		if e != nil {
			return nil, e
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO commands(id,workspace_id,project_id,branch_id,actor_id,type,request_hash,payload,result,changes,correlation_id)VALUES($1,$2,$3,$4,$5,'community.startProject',$6,$7,$8,'[]',$9)`, command, in.TargetWorkspaceID, project, branch, p.UserID, Hash(body), communityJSON(domain.Row{"postId": target, "revision": v.PublishedRevision}), communityJSON(domain.Row{"projectId": project}), in.OperationID)
	if e != nil {
		return nil, e
	}
	token, e := communityActionToken(ctx, tx, p, target, in.ExposureToken)
	if e != nil {
		return nil, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO community_source_adoptions(user_id,operation_id,post_id,post_revision,project_id,description_hash,exposure_token)VALUES($1,$2,$3,$4,$5,$6,$7)`, p.UserID, in.OperationID, target, v.PublishedRevision, project, Hash(body), token)
	if e != nil {
		return nil, e
	}
	out["projectId"] = project
	out["objectId"] = project
	return out, nil
}

var _ = fmt.Sprint
var _ = strconv.Itoa
var _ = uuid.Nil
