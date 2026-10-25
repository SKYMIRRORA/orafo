package data

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"strings"
)

func (s *Store) communityInteraction(ctx context.Context, tx pgx.Tx, p Principal, op, target string, in CommunityRequest, out domain.Row, moderator bool) (domain.Row, error) {
	var e error
	switch op {
	case "like.put", "like.delete", "bookmark.put", "bookmark.delete":
		v, e := communityLoadPost(ctx, tx, target, "")
		if e != nil {
			return nil, e
		}
		if e = communityPair(ctx, tx, p.UserID, v.Author); e != nil {
			return nil, e
		}
		v, e = communityLoadPost(ctx, tx, target, "FOR SHARE")
		if e != nil {
			return nil, e
		}
		active := strings.HasSuffix(op, ".put")
		if active {
			ok, err := communityVisible(ctx, tx, p, v)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, domain.E("not_found", "作品暂不可用")
			}
		}
		table := "community_post_likes"
		if strings.HasPrefix(op, "bookmark") {
			table = "community_bookmarks"
		}
		_, e = tx.Exec(ctx, `INSERT INTO `+table+`(user_id,post_id)VALUES($1,$2)ON CONFLICT DO NOTHING`, p.UserID, target)
		if e != nil {
			return nil, e
		}
		var current bool
		var revision int64
		e = tx.QueryRow(ctx, `SELECT active,state_revision FROM `+table+` WHERE user_id=$1 AND post_id=$2 FOR UPDATE`, p.UserID, target).Scan(&current, &revision)
		if e != nil {
			return nil, e
		}
		if e = communityCAS(revision, in.ExpectedStateRevision); e != nil {
			return nil, e
		}
		_, e = tx.Exec(ctx, `UPDATE `+table+` SET active=$3,state_revision=state_revision+1,created_at=CASE WHEN NOT active AND $3 THEN now() ELSE created_at END WHERE user_id=$1 AND post_id=$2`, p.UserID, target, active)
		if e != nil {
			return nil, e
		}
		if !active && table == "community_bookmarks" {
			_, e = tx.Exec(ctx, `DELETE FROM community_bookmark_members WHERE user_id=$1 AND post_id=$2`, p.UserID, target)
			if e != nil {
				return nil, e
			}
		}
		out["stateRevision"] = revision + 1
		out["revision"] = revision + 1
		out["state"] = active
		if current != active {
			kind := "like"
			if table == "community_bookmarks" {
				kind = "bookmark"
			}
			if !active {
				if _, e = tx.Exec(ctx, `UPDATE community_quality_actions SET active=false,state_at=clock_timestamp() WHERE user_id=$1 AND post_id=$2 AND kind=$3 AND active`, p.UserID, target, kind); e != nil {
					return nil, e
				}
			} else if in.ExposureToken != "" {
				token, err := communityActionToken(ctx, tx, p, target, in.ExposureToken)
				if err != nil {
					return nil, err
				}
				if token != nil {
					if _, e = tx.Exec(ctx, `INSERT INTO community_quality_actions(id,user_id,post_id,kind,exposure_token,qualified)VALUES($1,$2,$3,$4,$5,true)`, domain.ID(), p.UserID, target, kind, token); e != nil {
						return nil, e
					}
				}
			}
			recipient := ""
			if table == "community_post_likes" && active {
				recipient = v.Author
			}
			if e = communityEvent(ctx, tx, p.UserID, recipient, target, "", op); e != nil {
				return nil, e
			}
		}
		return out, nil
	case "follow.put", "follow.delete", "block.put", "block.delete":
		if !domain.ValidID(target) || target == p.UserID {
			return nil, communityErr("目标账号无效")
		}
		if _, e = communityProfile(ctx, tx, target); e != nil {
			return nil, e
		}
		if e = communityPair(ctx, tx, p.UserID, target); e != nil {
			return nil, e
		}
		active := strings.HasSuffix(op, ".put")
		table := "community_follows"
		if strings.HasPrefix(op, "block") {
			table = "community_blocks"
		} else if active {
			b, err := communityBlocked(ctx, tx, p.UserID, target)
			if err != nil {
				return nil, err
			}
			if b {
				return nil, domain.E("forbidden", "屏蔽关系禁止关注")
			}
		}
		_, e = tx.Exec(ctx, `INSERT INTO `+table+`(user_id,target_id)VALUES($1,$2)ON CONFLICT DO NOTHING`, p.UserID, target)
		if e != nil {
			return nil, e
		}
		var rev int64
		var old bool
		e = tx.QueryRow(ctx, `SELECT active,state_revision FROM `+table+` WHERE user_id=$1 AND target_id=$2 FOR UPDATE`, p.UserID, target).Scan(&old, &rev)
		if e != nil {
			return nil, e
		}
		if e = communityCAS(rev, in.ExpectedStateRevision); e != nil {
			return nil, e
		}
		_, e = tx.Exec(ctx, `UPDATE `+table+` SET active=$3,state_revision=state_revision+1 WHERE user_id=$1 AND target_id=$2`, p.UserID, target, active)
		if e != nil {
			return nil, e
		}
		if table == "community_blocks" && active {
			_, e = tx.Exec(ctx, `UPDATE community_follows SET active=false,state_revision=state_revision+1 WHERE active AND((user_id=$1 AND target_id=$2)OR(user_id=$2 AND target_id=$1))`, p.UserID, target)
			if e != nil {
				return nil, e
			}
		}
		out["state"] = active
		out["stateRevision"] = rev + 1
		out["revision"] = rev + 1
		if table == "community_follows" && active && !old {
			e = communityEvent(ctx, tx, p.UserID, target, "", "", "follow")
		}
		return out, e
	case "comment.create", "comment.edit", "comment.delete":
		postID := target
		var comment domain.Row
		if op != "comment.create" {
			var raw []byte
			e = tx.QueryRow(ctx, `SELECT to_jsonb(c) FROM community_comments c WHERE id=$1`, target).Scan(&raw)
			if e != nil {
				return nil, domain.E("not_found", "评论不存在")
			}
			comment = communityDecodeJSON(raw)
			postID = domain.String(comment, "post_id")
			if domain.String(comment, "author_id") != p.UserID {
				return nil, domain.E("forbidden", "只能编辑自己的评论")
			}
		}
		v, e := communityLoadPost(ctx, tx, postID, "")
		if e != nil {
			return nil, e
		}
		recipients := []string{v.Author}
		if in.ReplyToID != "" {
			var author string
			e = tx.QueryRow(ctx, `SELECT author_id FROM community_comments WHERE id=$1 AND post_id=$2`, in.ReplyToID, postID).Scan(&author)
			if e != nil {
				return nil, communityErr("回复目标无效")
			}
			recipients = append(recipients, author)
		}
		for _, u := range communitySorted(recipients...) {
			if e = communityPair(ctx, tx, p.UserID, u); e != nil {
				return nil, e
			}
		}
		v, e = communityLoadPost(ctx, tx, postID, "FOR SHARE")
		if e != nil {
			return nil, e
		}
		if op == "comment.create" {
			if _, err := communityProfile(ctx, tx, p.UserID); err != nil {
				return nil, domain.E("forbidden", "请先建立公开资料")
			}
			ok, err := communityVisible(ctx, tx, p, v)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, domain.E("not_found", "作品暂不可用")
			}
			if v.Policy != "open" {
				return nil, domain.E("forbidden", "作者已关闭评论")
			}
			if strings.TrimSpace(in.Body) == "" || !communityText(in.Body, 1000) {
				return nil, communityErr("评论需要 1 至 1000 个字符")
			}
			if (in.RootID == "") != (in.ReplyToID == "") {
				return nil, communityErr("回复需要根评论和目标评论")
			}
			recipient := v.Author
			for _, id := range communitySorted(in.RootID, in.ReplyToID) {
				var author, state, root string
				e = tx.QueryRow(ctx, `SELECT author_id,state,COALESCE(root_id::text,'') FROM community_comments WHERE id=$1 AND post_id=$2 FOR SHARE`, id, postID).Scan(&author, &state, &root)
				if e != nil || state != "visible" {
					return nil, communityErr("回复目标已不可用")
				}
				if id == in.RootID && root != "" || id == in.ReplyToID && id != in.RootID && root != in.RootID {
					return nil, communityErr("回复不属于指定根评论")
				}
				blocked, err := communityBlocked(ctx, tx, p.UserID, author)
				if err != nil {
					return nil, err
				}
				if blocked {
					return nil, domain.E("forbidden", "屏蔽关系禁止回复")
				}
				if id == in.ReplyToID {
					recipient = author
				}
			}
			target = domain.ID()
			_, e = tx.Exec(ctx, `INSERT INTO community_comments(id,post_id,author_id,post_revision,root_id,reply_to_id,body)VALUES($1,$2,$3,$4,$5,$6,$7)`, target, postID, p.UserID, v.PublishedRevision, communityUID(in.RootID), communityUID(in.ReplyToID), in.Body)
			if e != nil {
				return nil, e
			}
			out["objectId"] = target
			out["postId"] = postID
			return out, communityEvent(ctx, tx, p.UserID, recipient, postID, target, "comment")
		}
		var revision int64
		var state string
		e = tx.QueryRow(ctx, `SELECT revision,state FROM community_comments WHERE id=$1 FOR UPDATE`, target).Scan(&revision, &state)
		if e != nil {
			return nil, e
		}
		if e = communityCAS(revision, in.ExpectedRevision); e != nil {
			return nil, e
		}
		if op == "comment.edit" {
			if state != "visible" || !communityText(in.Body, 1000) || strings.TrimSpace(in.Body) == "" {
				return nil, communityErr("评论不可编辑或正文无效")
			}
			_, e = tx.Exec(ctx, `UPDATE community_comments SET body=$2,revision=revision+1 WHERE id=$1`, target, in.Body)
		} else {
			_, e = tx.Exec(ctx, `UPDATE community_comments SET body='',state='removed',revision=revision+1 WHERE id=$1`, target)
			if e == nil {
				_, e = tx.Exec(ctx, `UPDATE community_posts SET pinned_root_id=NULL,settings_revision=settings_revision+1 WHERE id=$1 AND pinned_root_id=$2`, postID, target)
			}
		}
		out["revision"] = revision + 1
		out["postId"] = postID
		return out, e
	case "folder.create", "folder.edit", "folder.delete":
		if op != "folder.delete" && (strings.TrimSpace(in.Name) == "" || !communityText(in.Name, 60)) {
			return nil, communityErr("收藏夹名称无效")
		}
		if op == "folder.create" {
			target = domain.ID()
			_, e = tx.Exec(ctx, `INSERT INTO community_bookmark_folders(id,user_id,name)VALUES($1,$2,$3)`, target, p.UserID, in.Name)
			out["objectId"] = target
			return out, e
		}
		var rev int64
		e = tx.QueryRow(ctx, `SELECT revision FROM community_bookmark_folders WHERE id=$1 AND user_id=$2 AND active FOR UPDATE`, target, p.UserID).Scan(&rev)
		if e != nil {
			return nil, domain.E("not_found", "收藏夹不存在")
		}
		if e = communityCAS(rev, in.ExpectedRevision); e != nil {
			return nil, e
		}
		if op == "folder.delete" {
			_, e = tx.Exec(ctx, `UPDATE community_bookmarks SET assignment_revision=assignment_revision+1 WHERE user_id=$1 AND post_id IN(SELECT post_id FROM community_bookmark_members WHERE user_id=$1 AND folder_id=$2)`, p.UserID, target)
			if e == nil {
				_, e = tx.Exec(ctx, `DELETE FROM community_bookmark_members WHERE user_id=$1 AND folder_id=$2`, p.UserID, target)
			}
		}
		if e != nil {
			return nil, e
		}
		_, e = tx.Exec(ctx, `UPDATE community_bookmark_folders SET name=CASE WHEN $3 THEN name ELSE $4 END,active=NOT $3,revision=revision+1 WHERE id=$1 AND user_id=$2`, target, p.UserID, op == "folder.delete", in.Name)
		out["revision"] = rev + 1
		return out, e
	case "folders.assign":
		var ar, br int64
		var active bool
		e = tx.QueryRow(ctx, `SELECT active,assignment_revision,state_revision FROM community_bookmarks WHERE user_id=$1 AND post_id=$2 FOR UPDATE`, p.UserID, target).Scan(&active, &ar, &br)
		if e != nil || !active {
			return nil, domain.E("not_found", "请先收藏作品")
		}
		if e = communityCAS(ar, in.AssignmentRevision); e != nil {
			return nil, e
		}
		if e = communityCAS(br, in.BookmarkStateRevision); e != nil {
			return nil, e
		}
		if len(in.FolderIDs) > 30 {
			return nil, communityErr("每条收藏最多归入 30 个收藏夹")
		}
		for _, id := range in.FolderIDs {
			var ok bool
			if !domain.ValidID(id) {
				return nil, communityErr("收藏夹编号无效")
			}
			e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM community_bookmark_folders WHERE id=$1 AND user_id=$2 AND active)`, id, p.UserID).Scan(&ok)
			if e != nil {
				return nil, e
			}
			if !ok {
				return nil, domain.E("forbidden", "只能归入本人现存收藏夹")
			}
		}
		_, e = tx.Exec(ctx, `DELETE FROM community_bookmark_members WHERE user_id=$1 AND post_id=$2`, p.UserID, target)
		if e != nil {
			return nil, e
		}
		for _, id := range communitySorted(in.FolderIDs...) {
			_, e = tx.Exec(ctx, `INSERT INTO community_bookmark_members(user_id,post_id,folder_id)VALUES($1,$2,$3)`, p.UserID, target, id)
			if e != nil {
				return nil, e
			}
		}
		_, e = tx.Exec(ctx, `UPDATE community_bookmarks SET assignment_revision=assignment_revision+1 WHERE user_id=$1 AND post_id=$2`, p.UserID, target)
		out["revision"] = ar + 1
		return out, e
	case "preferences", "preferences.reset":
		_, e = tx.Exec(ctx, `INSERT INTO community_preferences(user_id)VALUES($1)ON CONFLICT DO NOTHING`, p.UserID)
		if e != nil {
			return nil, e
		}
		var revision int64
		var raw []byte
		e = tx.QueryRow(ctx, `SELECT revision,document FROM community_preferences WHERE user_id=$1 FOR UPDATE`, p.UserID).Scan(&revision, &raw)
		if e != nil {
			return nil, e
		}
		if e = communityCAS(revision, in.ExpectedRevision); e != nil {
			return nil, e
		}
		doc := communityDecodeJSON(raw)
		if op == "preferences" {
			if in.Personalized != nil {
				doc["personalized"] = *in.Personalized
			}
			if in.Topics != nil {
				doc["topics"] = in.Topics
			}
			if in.ExcludedTopics != nil {
				doc["excludedTopics"] = in.ExcludedTopics
			}
			if len(in.Topics) > 50 || len(in.ExcludedTopics) > 50 {
				return nil, communityErr("主题偏好超出限制")
			}
		}
		_, e = tx.Exec(ctx, `UPDATE community_preferences SET document=$2,revision=revision+1,personalization_revision=personalization_revision+1,reset_at=now() WHERE user_id=$1`, p.UserID, communityJSON(doc))
		out["objectId"] = p.UserID
		out["revision"] = revision + 1
		return out, e
	case "feedback.put", "feedback.delete":
		if !domain.ValidID(target) {
			return nil, communityErr("作品编号无效")
		}
		if op == "feedback.put" {
			_, e = tx.Exec(ctx, `INSERT INTO community_hidden_posts(user_id,post_id)VALUES($1,$2)ON CONFLICT DO NOTHING`, p.UserID, target)
		} else {
			_, e = tx.Exec(ctx, `DELETE FROM community_hidden_posts WHERE user_id=$1 AND post_id=$2`, p.UserID, target)
		}
		if e == nil {
			_, e = tx.Exec(ctx, `UPDATE community_preferences SET personalization_revision=personalization_revision+1 WHERE user_id=$1`, p.UserID)
		}
		return out, e
	case "notifications.read":
		if len(in.IDs) > 100 {
			return nil, communityErr("一次最多标读 100 条")
		}
		for _, id := range in.IDs {
			if !domain.ValidID(id) {
				return nil, communityErr("通知编号无效")
			}
		}
		_, e = tx.Exec(ctx, `UPDATE community_notifications SET read_at=COALESCE(read_at,now()) WHERE recipient_id=$1 AND id=ANY($2::uuid[])`, p.UserID, in.IDs)
		return out, e
	case "report":
		if strings.TrimSpace(in.Reason) == "" || !communityText(in.Reason, 1000) {
			return nil, communityErr("请填写举报理由")
		}
		post := in.PostID
		if in.CommentID != "" {
			e = tx.QueryRow(ctx, `SELECT post_id FROM community_comments WHERE id=$1 AND state='visible'`, in.CommentID).Scan(&post)
			if e != nil {
				return nil, domain.E("not_found", "举报目标不存在")
			}
		}
		v, e := communityLoadPost(ctx, tx, post, "FOR SHARE")
		if e != nil {
			return nil, e
		}
		ok, e := communityVisible(ctx, tx, p, v)
		if e != nil {
			return nil, e
		}
		if !ok {
			return nil, domain.E("not_found", "举报目标不存在")
		}
		target = domain.ID()
		_, e = tx.Exec(ctx, `INSERT INTO community_reports(id,actor_id,post_id,comment_id,reason)VALUES($1,$2,$3,$4,$5)`, target, p.UserID, post, communityUID(in.CommentID), in.Reason)
		out["objectId"] = target
		return out, e
	case "start-project":
		return s.communityAdopt(ctx, tx, p, target, in, out)
	}
	return nil, communityErr("不支持的社区动作")
}

func communityActionToken(ctx context.Context, q querier, p Principal, post, token string) (any, error) {
	if token == "" {
		return nil, nil
	}
	if !domain.ValidID(token) {
		return nil, communityErr("曝光凭据无效")
	}
	var valid bool
	e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM community_feed_exposures e JOIN community_feed_sessions f ON f.id=e.session_id LEFT JOIN community_preferences pr ON pr.user_id=e.actor_id WHERE e.token=$1 AND e.actor_id=$2 AND e.post_id=$3 AND e.exposed_at IS NOT NULL AND e.exposed_at>now()-interval '24 hours' AND e.created_at>now()-interval '24 hours' AND f.personalization_revision=COALESCE(pr.personalization_revision,0))`, token, p.UserID, post).Scan(&valid)
	if e != nil {
		return nil, e
	}
	if !valid {
		return nil, communityErr("曝光凭据不属于当前账号、作品或有效窗口")
	}
	return token, nil
}

// Notification projection is durable and idempotent. A bounded drain is called
// by the inbox as well as the API background runner, so page shutdown loses none.
func (s *Store) CommunityDrain(ctx context.Context) error {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	rows, e := tx.Query(ctx, `SELECT id,actor_id,COALESCE(recipient_id::text,''),COALESCE(post_id::text,''),COALESCE(comment_id::text,''),kind FROM community_outbox WHERE delivered_at IS NULL ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 100`)
	if e != nil {
		return e
	}
	type event struct{ id, a, r, p, c, k string }
	events := []event{}
	for rows.Next() {
		var v event
		if e = rows.Scan(&v.id, &v.a, &v.r, &v.p, &v.c, &v.k); e != nil {
			rows.Close()
			return e
		}
		events = append(events, v)
	}
	rows.Close()
	for _, v := range events {
		valid := v.r != ""
		if valid {
			b, err := communityBlocked(ctx, tx, v.a, v.r)
			if err != nil {
				return err
			}
			valid = !b
		}
		if valid && v.p != "" {
			post, err := communityLoadPost(ctx, tx, v.p, "")
			if err != nil {
				return err
			}
			valid, err = communityVisible(ctx, tx, Principal{UserID: v.r}, post)
			if err != nil {
				return err
			}
		}
		if valid && v.k == "like.put" {
			tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM community_post_likes WHERE user_id=$1 AND post_id=$2 AND active)`, v.a, v.p).Scan(&valid)
		}
		if valid {
			_, e = tx.Exec(ctx, `INSERT INTO community_notifications(id,recipient_id,actor_id,post_id,comment_id,kind) SELECT $1,$2,$3,$4,$5,$6 WHERE NOT EXISTS(SELECT 1 FROM community_notifications WHERE recipient_id=$2 AND actor_id=$3 AND kind=$6 AND post_id IS NOT DISTINCT FROM $4::uuid AND created_at>now()-interval '1 day' AND $6 IN('like.put','follow')) ON CONFLICT DO NOTHING`, v.id, v.r, v.a, communityUID(v.p), communityUID(v.c), v.k)
			if e != nil {
				return e
			}
		}
		if _, e = tx.Exec(ctx, `UPDATE community_outbox SET delivered_at=now() WHERE id=$1`, v.id); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

var _ = errors.Is
