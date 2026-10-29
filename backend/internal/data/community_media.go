package data

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/community"
	"orafo/internal/domain"
	"time"
)

type CommunityMediaInput struct {
	MutationID, SourceAssetID, MIME, SHA string
	Payload                              []byte
	Width, Height                        int
	DurationMS                           int64
}

func (s *Store) CommunitySaveMedia(ctx context.Context, p Principal, in CommunityMediaInput) (domain.Row, error) {
	if !domain.ValidID(in.MutationID) || len(in.Payload) == 0 || len(in.Payload) > 64<<20 {
		return nil, communityErr("展示文件或动作编号无效")
	}
	if in.MIME != "image/png" && in.MIME != "video/mp4" {
		return nil, communityErr("仅支持安全图片和 MP4 展示文件")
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
	digest := Hash("media:" + in.SHA + ":" + in.SourceAssetID)
	var old string
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT request_hash,receipt FROM community_mutations WHERE user_id=$1 AND id=$2`, p.UserID, in.MutationID).Scan(&old, &raw)
	if e == nil {
		if old != digest {
			return nil, domain.E("idempotency_conflict", "上传动作编号已用于不同文件")
		}
		return communityDecodeJSON(raw), nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	workspace := ""
	var generation *int64
	if in.SourceAssetID != "" {
		var project string
		e = tx.QueryRow(ctx, `SELECT workspace_id,project_id FROM assets WHERE id=$1 FOR SHARE`, in.SourceAssetID).Scan(&workspace, &project)
		if e != nil {
			return nil, domain.E("not_found", "来源素材不存在")
		}
		var role string
		e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, workspace, p.UserID).Scan(&role)
		if e != nil || role != "owner" {
			return nil, domain.E("forbidden", "只有来源工作区所有者可以准备公开展示文件")
		}
		_, e = tx.Exec(ctx, `INSERT INTO source_publication_generations(asset_id)VALUES($1)ON CONFLICT DO NOTHING`, in.SourceAssetID)
		if e != nil {
			return nil, e
		}
		var g int64
		if e = tx.QueryRow(ctx, `SELECT generation FROM source_publication_generations WHERE asset_id=$1 FOR SHARE`, in.SourceAssetID).Scan(&g); e != nil {
			return nil, e
		}
		generation = &g
	}
	id := domain.ID()
	_, e = tx.Exec(ctx, `INSERT INTO community_media(id,owner_id,workspace_id,source_asset_id,original_source_asset_id,source_generation,mime_type,sha256,size,width,height,duration_ms,payload)VALUES($1,$2,$3,$4,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, p.UserID, communityUID(workspace), communityUID(in.SourceAssetID), generation, in.MIME, in.SHA, len(in.Payload), in.Width, in.Height, in.DurationMS, in.Payload)
	if e != nil {
		return nil, e
	}
	out := domain.Row{"mutationId": in.MutationID, "objectId": id, "revision": int64(1)}
	_, e = tx.Exec(ctx, `INSERT INTO community_mutations(user_id,id,request_hash,receipt)VALUES($1,$2,$3,$4)`, p.UserID, in.MutationID, digest, communityJSON(out))
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return out, nil
}
func (s *Store) CommunityMediaInfo(ctx context.Context, p Principal, id string) (domain.Row, error) {
	var raw []byte
	e := s.Pool.QueryRow(ctx, `SELECT jsonb_build_object('id',id,'mimeType',mime_type,'width',width,'height',height,'durationMs',duration_ms) FROM community_media WHERE id=$1 AND owner_id=$2`, id, p.UserID).Scan(&raw)
	if e != nil {
		return nil, domain.E("not_found", "展示文件不存在")
	}
	out := communityDecodeJSON(raw)
	out["url"] = "/api/v1/community/me/media/" + id
	return out, nil
}

func (s *Store) CommunityPreviewMedia(ctx context.Context, p Principal, id string, moderator bool) ([]byte, string, error) {
	if !domain.ValidID(id) {
		return nil, "", domain.E("not_found", "展示文件不存在")
	}
	var b []byte
	var mime string
	e := s.Pool.QueryRow(ctx, `SELECT m.payload,m.mime_type FROM community_media m WHERE m.id=$1 AND(m.owner_id=$2 OR $3 OR EXISTS(SELECT 1 FROM community_posts p JOIN memberships member ON member.workspace_id=p.workspace_id AND member.user_id=$2 AND member.role='owner' AND member.disabled_at IS NULL WHERE p.document->'mediaIds' ? m.id::text))`, id, p.UserID, moderator).Scan(&b, &mime)
	if e != nil {
		return nil, "", domain.E("not_found", "展示文件不存在")
	}
	return b, mime, nil
}
func (s *Store) CommunityMediaBytes(ctx context.Context, p Principal, post, id string) ([]byte, string, error) {
	v, e := communityLoadPost(ctx, s.Pool, post, "")
	if e != nil {
		return nil, "", e
	}
	ok, e := communityVisible(ctx, s.Pool, p, v)
	if e != nil {
		return nil, "", e
	}
	if !ok {
		return nil, "", domain.E("not_found", "作品暂不可用")
	}
	found := false
	for _, s := range communityStrings(v.PublicDocument["mediaIds"]) {
		if s == id {
			found = true
		}
	}
	if !found {
		return nil, "", domain.E("not_found", "展示文件不存在")
	}
	var b []byte
	var mime string
	e = s.Pool.QueryRow(ctx, `SELECT payload,mime_type FROM community_media WHERE id=$1`, id).Scan(&b, &mime)
	if e != nil {
		return nil, "", e
	}
	fresh, e := communityLoadPost(ctx, s.Pool, post, "")
	if e != nil {
		return nil, "", e
	}
	ok, e = communityVisible(ctx, s.Pool, p, fresh)
	if e != nil {
		return nil, "", e
	}
	if !ok || fresh.Generation != v.Generation {
		return nil, "", domain.E("not_found", "作品暂不可用")
	}
	return b, mime, nil
}

func (s *Store) communitySources(ctx context.Context, p Principal) (domain.Row, error) {
	rr, e := rows(ctx, s.Pool, `SELECT jsonb_build_object('id',a.id,'name',a.name,'mimeType',a.mime_type,'width',a.width,'height',a.height,'durationMs',a.duration_ms,'projectId',a.project_id,'workspaceId',a.workspace_id,'sha256',a.sha256,'size',a.size) FROM assets a JOIN memberships m ON m.workspace_id=a.workspace_id AND m.user_id=$1 AND m.role='owner' AND m.disabled_at IS NULL ORDER BY a.created_at DESC,a.id LIMIT 100`, p.UserID)
	if e != nil {
		return nil, e
	}
	out := []domain.Row{}
	for _, a := range rr {
		mime := domain.String(a, "mimeType")
		if mime != "image/png" && mime != "image/jpeg" && mime != "image/webp" && mime != "video/mp4" {
			continue
		}
		a["eligible"] = false
		a["reason"] = "公开分发使用条件尚未满足"
		pr := p
		pr.WorkspaceID = domain.String(a, "workspaceId")
		records, err := LoadAssetUseRecords(ctx, s.Pool, pr, domain.String(a, "projectId"), []domain.AssetUseIdentity{{AssetID: domain.String(a, "id"), SHA256: domain.String(a, "sha256"), Size: int64(domain.Number(a, "size"))}}, false)
		if err == nil {
			evaluation := domain.EvaluateAssetUse(records[0], domain.AssetUseContext{Purpose: "public_distribution", Commercial: "no"}, false, time.Now().UTC())
			ready := true
			for _, f := range evaluation.Findings {
				if f.Status != "satisfied" {
					ready = false
					a["reason"] = f.Message
				}
			}
			a["eligible"] = ready
			if ready {
				a["reason"] = "已登记公开分发条件可用"
			}
		}
		delete(a, "workspaceId")
		delete(a, "projectId")
		delete(a, "sha256")
		out = append(out, a)
	}
	return communityPage(out, ""), nil
}

type CommunityEventInput struct {
	EventID         string  `json:"eventId"`
	PostID          string  `json:"postId"`
	Token           string  `json:"token"`
	Kind            string  `json:"kind"`
	VisibleMillis   int64   `json:"visibleMillis"`
	VisibleFraction float64 `json:"visibleFraction"`
	Foreground      bool    `json:"foreground"`
	PlayedMillis    int64   `json:"playedMillis"`
	DurationMillis  int64   `json:"durationMillis"`
	ReachedMiddle   bool    `json:"reachedMiddle"`
}

func (s *Store) CommunityEvents(ctx context.Context, p Principal, events []CommunityEventInput) (domain.Row, error) {
	if len(events) > 50 {
		return nil, communityErr("一次最多上报 50 条事件")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	accepted := 0
	for _, in := range events {
		if !domain.ValidID(in.EventID) || !domain.ValidID(in.PostID) || !domain.ValidID(in.Token) {
			return nil, communityErr("事件身份无效")
		}
		if in.Kind != "exposure" && in.Kind != "read" {
			return nil, communityErr("事件类型无效")
		}
		if in.VisibleMillis < 0 || in.VisibleMillis > 86400000 || in.PlayedMillis < 0 || in.PlayedMillis > 86400000 || !community.ExposureEligible(in.VisibleFraction, time.Duration(in.VisibleMillis)*time.Millisecond, in.Foreground) {
			continue
		}
		var post, scene string
		var revision int64
		var created time.Time
		var exposed *time.Time
		e = tx.QueryRow(ctx, `SELECT e.post_id,e.post_revision,e.scene,e.created_at,e.exposed_at FROM community_feed_exposures e JOIN community_feed_sessions f ON f.id=e.session_id LEFT JOIN community_preferences pr ON pr.user_id=e.actor_id WHERE e.token=$1 AND e.actor_id IS NOT DISTINCT FROM $2::uuid AND f.personalization_revision=COALESCE(pr.personalization_revision,0) AND e.created_at>now()-interval '24 hours' FOR UPDATE OF e`, in.Token, communityUID(p.UserID)).Scan(&post, &revision, &scene, &created, &exposed)
		if errors.Is(e, pgx.ErrNoRows) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if post != in.PostID || time.Since(created) < time.Second {
			continue
		}
		v, e := communityLoadPost(ctx, tx, post, "")
		if e != nil {
			return nil, e
		}
		ok, e := communityVisible(ctx, tx, p, v)
		if e != nil {
			return nil, e
		}
		if !ok || revision > v.PublishedRevision {
			continue
		}
		if in.Kind == "read" {
			if exposed == nil {
				continue
			}
			valid := false
			switch domain.String(v.PublicDocument, "format") {
			case "text":
				valid = in.VisibleMillis >= 10000 && in.ReachedMiddle && time.Since(created) >= 10*time.Second
			case "image":
				valid = in.VisibleMillis >= 8000 && time.Since(created) >= 8*time.Second
			case "video":
				duration := int64(0)
				for _, id := range communityStrings(v.PublicDocument["mediaIds"]) {
					tx.QueryRow(ctx, `SELECT duration_ms FROM community_media WHERE id=$1`, id).Scan(&duration)
					if duration > 0 {
						break
					}
				}
				threshold := duration / 2
				if threshold > 15000 {
					threshold = 15000
				}
				valid = duration > 0 && in.PlayedMillis >= threshold && time.Since(created) >= time.Duration(threshold)*time.Millisecond
			}
			if !valid {
				continue
			}
		}
		tag, e := tx.Exec(ctx, `INSERT INTO community_interaction_events(id,user_id,post_id,kind)VALUES($1,$2,$3,$4)ON CONFLICT DO NOTHING`, in.EventID, communityUID(p.UserID), post, in.Kind)
		if e != nil {
			return nil, e
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		column := "exposed_at"
		if in.Kind == "read" {
			column = "read_at"
		}
		_, e = tx.Exec(ctx, `UPDATE community_feed_exposures SET `+column+`=COALESCE(`+column+`,now()) WHERE token=$1`, in.Token)
		if e != nil {
			return nil, e
		}
		accepted++
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return domain.Row{"accepted": accepted}, nil
}
