package data

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"reflect"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
)

func init() { tableNames["mediaCandidateReview"] = "media_candidate_reviews" }

type MediaCandidateChoice struct {
	TakeID   string `json:"takeId"`
	Label    string `json:"label"`
	MimeType string `json:"mimeType"`
}
type MediaCandidateReviewView struct {
	RecheckAssessment *domain.MediaCandidateRecheckAssessment `json:"recheckAssessment,omitempty"`
	ID                string                                  `json:"id"`
	ReviewerID        string                                  `json:"reviewerId"`
	Revision          int64                                   `json:"revision"`
	Digest            string                                  `json:"digest"`
	Document          domain.MediaCandidateReview             `json:"document"`
	Current           bool                                    `json:"current"`
}
type MediaCandidateSource struct {
	Pin         domain.MediaCandidateSourcePin `json:"pin"`
	Digest      string                         `json:"digest"`
	Choices     []MediaCandidateChoice         `json:"choices"`
	MoreChoices bool                           `json:"moreChoices"`
	Reviews     []MediaCandidateReviewView     `json:"reviews"`
}
type MediaCandidateReviewReceipt struct {
	SchemaVersion int            `json:"schemaVersion"`
	RequestHash   string         `json:"requestHash"`
	Request       domain.Command `json:"request"`
	Result        domain.Result  `json:"result"`
}

func mediaCandidateSourceRowsTx(ctx context.Context, q PropOriginQuerier, p Principal, project, branch, usage, takeID string, lock bool) ([]domain.Row, error) {
	suffix := ""
	if lock {
		suffix = " FOR SHARE OF c,e,t,k NOWAIT FOR UPDATE OF a NOWAIT"
	}
	var raw [5][]byte
	e := q.QueryRow(ctx, `SELECT to_jsonb(c),to_jsonb(e),to_jsonb(t),to_jsonb(a),to_jsonb(k) FROM clips c JOIN creative_entities e ON e.id=c.entity_id AND e.project_id=c.project_id AND e.branch_id=c.branch_id AND e.workspace_id=c.workspace_id JOIN takes t ON t.id=$5 AND t.entity_id=e.id AND t.project_id=c.project_id AND t.branch_id=c.branch_id AND t.workspace_id=c.workspace_id JOIN assets a ON a.id=t.asset_id AND a.project_id=c.project_id AND a.workspace_id=c.workspace_id JOIN tracks k ON k.id=c.track_id AND k.project_id=c.project_id AND k.branch_id=c.branch_id AND k.workspace_id=c.workspace_id WHERE c.workspace_id=$1 AND c.project_id=$2 AND c.branch_id=$3 AND c.id=$4`+suffix, p.WorkspaceID, project, branch, usage, takeID).Scan(&raw[0], &raw[1], &raw[2], &raw[3], &raw[4])
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("media_review_source_unavailable", "原媒体、对象或使用位置不属于本工程当前分支")
	}
	if e != nil {
		var pe *pgconn.PgError
		if errors.As(e, &pe) && pe.Code == "55P03" {
			return nil, domain.E("media_review_source_busy", "原媒体依赖正在变更，本次没有沿旧来源继续")
		}
		return nil, e
	}
	result := make([]domain.Row, 5)
	for i := range raw {
		if e = json.Unmarshal(raw[i], &result[i]); e != nil {
			return nil, e
		}
	}
	return result, nil
}

func mediaCandidateSourceTx(ctx context.Context, q PropOriginQuerier, p Principal, project, branch, usage, takeID string, verify func(context.Context, domain.Row) error, lock bool) (domain.MediaCandidateSourcePin, error) {
	out := domain.MediaCandidateSourcePin{}
	for _, id := range []string{project, branch, usage, takeID} {
		if !domain.ValidProjectRecipeID(id) {
			return out, domain.E("media_review_invalid", "媒体来源身份无效")
		}
	}
	if verify == nil {
		return out, domain.E("media_review_source_unavailable", "原媒体字节核对服务尚未配置")
	}
	var allowed bool
	if e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND p.status='active' AND m.user_id=$3 AND m.disabled_at IS NULL)`, project, p.WorkspaceID, p.UserID).Scan(&allowed); e != nil {
		return out, e
	}
	if !allowed {
		return out, domain.E("media_review_source_unavailable", "原工程已归档或当前权限已撤回")
	}
	if _, e := branchRow(ctx, q, project, branch); e != nil {
		return out, e
	}
	loaded, e := mediaCandidateSourceRowsTx(ctx, q, p, project, branch, usage, takeID, lock)
	if e != nil {
		return out, e
	}
	clip, entity, take, asset, track := loaded[0], loaded[1], loaded[2], loaded[3], loaded[4]
	if domain.String(clip, "branch_id") != branch || clip["kind"] != "media" {
		return out, domain.E("media_review_source_unavailable", "请明确选择当前分支真实媒体片段")
	}
	entityID := domain.String(clip, "entity_id")
	if domain.String(take, "workspace_id") != p.WorkspaceID || domain.String(take, "branch_id") != branch || domain.String(take, "entity_id") != entityID || take["status"] == "rejected" {
		return out, domain.E("media_review_source_unavailable", "候选不属于本使用位置的当前可读对象，或已退回")
	}
	var trashed bool
	trashQuery := `SELECT trashed FROM asset_trash WHERE asset_id=$1`
	if lock {
		trashQuery += " FOR SHARE NOWAIT"
	}
	if e = q.QueryRow(ctx, trashQuery, asset["id"]).Scan(&trashed); e != nil && !errors.Is(e, pgx.ErrNoRows) {
		var pe *pgconn.PgError
		if errors.As(e, &pe) && pe.Code == "55P03" {
			return out, domain.E("media_review_source_busy", "原媒体回收状态正在变更，本次没有继续")
		}
		return out, e
	}
	if trashed {
		return out, domain.E("media_review_source_unavailable", "原媒体已移入回收站，不能沿历史人审继续使用")
	}
	if domain.String(track, "branch_id") != branch {
		return out, domain.E("media_review_source_unavailable", "媒体轨道不属于当前分支")
	}
	if lock && track["locked"] == true {
		return out, domain.E("track_locked", "原轨道已锁定，本次没有沿先前检查继续")
	}
	mime, kind := domain.String(asset, "mime_type"), domain.String(track, "kind")
	if kind == "video" && !strings.HasPrefix(mime, "image/") && !strings.HasPrefix(mime, "video/") || kind == "audio" && !strings.HasPrefix(mime, "audio/") && !strings.HasPrefix(mime, "video/") {
		return out, domain.E("track_media_mismatch", "候选与原轨道类型不兼容")
	}
	rate := domain.DecodeRow(clip["playback_rate"])
	out = domain.MediaCandidateSourcePin{ProjectID: project, BranchID: branch, EntityID: entityID, EntityRevision: int64(domain.Number(entity, "revision")), UsageID: usage, UsageRevision: int64(domain.Number(clip, "revision")), TimelineID: domain.String(clip, "timeline_id"), TrackID: domain.String(clip, "track_id"), TrackKind: kind, OldTakeID: domain.String(clip, "take_id"), StartTick: timelineTick(clip, "start_tick"), SourceInTick: timelineTick(clip, "source_in_tick"), DurationTick: timelineTick(clip, "duration_tick"), PlaybackRate: domain.MediaReviewRate{Numerator: int64(domain.Number(rate, "numerator")), Denominator: int64(domain.Number(rate, "denominator"))}, TakeID: takeID, TakeRevision: int64(domain.Number(take, "revision")), AssetID: domain.String(asset, "id"), SHA256: domain.String(asset, "sha256"), Size: int64(domain.Number(asset, "size")), MimeType: mime, DurationMS: int64(domain.Number(asset, "duration_ms")), ProvenanceSHA256: domain.MediaCandidateReviewDigest(take["provenance"])}
	if e = out.Validate(); e != nil {
		return out, e
	}
	if e = verify(ctx, asset); e != nil {
		return domain.MediaCandidateSourcePin{}, e
	}
	return out, nil
}
func mediaReviewView(row domain.Row) (MediaCandidateReviewView, error) {
	var d domain.MediaCandidateReview
	if e := strictValue(row["document"], &d); e != nil {
		return MediaCandidateReviewView{}, e
	}
	if e := d.Validate(); e != nil {
		return MediaCandidateReviewView{}, e
	}
	return MediaCandidateReviewView{ID: domain.String(row, "id"), ReviewerID: domain.String(row, "reviewer_id"), Revision: int64(domain.Number(row, "revision")), Digest: domain.MediaCandidateReviewDigest(d), Document: d}, nil
}

func (s *Store) MediaCandidateSource(ctx context.Context, p Principal, project, branch, usage, takeID string) (MediaCandidateSource, error) {
	out := MediaCandidateSource{Choices: []MediaCandidateChoice{}, Reviews: []MediaCandidateReviewView{}}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out.Pin, e = mediaCandidateSourceTx(ctx, tx, p, project, branch, usage, takeID, s.MediaCandidateVerifier, false)
	if e != nil {
		return out, e
	}
	out.Digest = domain.MediaCandidateReviewDigest(out.Pin)
	choices, e := rows(ctx, tx, `SELECT jsonb_build_object('takeId',t.id,'label',t.label,'mimeType',a.mime_type) FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.workspace_id=$1 AND t.project_id=$2 AND t.branch_id=$3 AND t.entity_id=$4 AND t.status<>'rejected' AND a.project_id=$2 AND (($5='audio' AND (a.mime_type LIKE 'audio/%' OR a.mime_type LIKE 'video/%')) OR ($5='video' AND (a.mime_type LIKE 'image/%' OR a.mime_type LIKE 'video/%'))) ORDER BY t.created_at DESC,t.id LIMIT 65`, p.WorkspaceID, project, branch, out.Pin.EntityID, out.Pin.TrackKind)
	if e != nil {
		return out, e
	}
	out.MoreChoices = len(choices) > 64
	if out.MoreChoices {
		choices = choices[:64]
	}
	for _, c := range choices {
		out.Choices = append(out.Choices, MediaCandidateChoice{domain.String(c, "takeId"), domain.String(c, "label"), domain.String(c, "mimeType")})
	}
	rr, e := rows(ctx, tx, `SELECT to_jsonb(r) FROM media_candidate_reviews r WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND document->'source'->>'usageId'=$4 AND document->'source'->>'takeId'=$5 ORDER BY updated_at DESC,id LIMIT 20`, p.WorkspaceID, project, branch, usage, takeID)
	if e != nil {
		return out, e
	}
	for _, r := range rr {
		v, e := mediaReviewView(r)
		if e != nil {
			return out, e
		}
		v.Current = reflect.DeepEqual(v.Document.Source, out.Pin)
		v.RecheckAssessment, e = mediaCandidateRecheckAssessmentTx(ctx, tx, p, v, s.MediaCandidateVerifier, false)
		if e != nil {
			return out, e
		}
		out.Reviews = append(out.Reviews, v)
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return MediaCandidateSource{}, e
	}
	return out, nil
}
func (s *Store) MediaCandidateReview(ctx context.Context, p Principal, project, branch, id string) (MediaCandidateReviewView, error) {
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(branch) {
		return MediaCandidateReviewView{}, domain.E("media_review_invalid", "人审身份无效")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return MediaCandidateReviewView{}, e
	}
	row, e := one(ctx, s.Pool, "media_candidate_reviews", id, project, false)
	if e != nil {
		return MediaCandidateReviewView{}, e
	}
	if domain.String(row, "branch_id") != branch || domain.String(row, "workspace_id") != p.WorkspaceID {
		return MediaCandidateReviewView{}, domain.E("not_found", "本分支没有此人审记录")
	}
	v, e := mediaReviewView(row)
	if e != nil {
		return v, e
	}
	pin, e := mediaCandidateSourceTx(ctx, s.Pool, p, project, branch, v.Document.Source.UsageID, v.Document.Source.TakeID, s.MediaCandidateVerifier, false)
	v.Current = e == nil && reflect.DeepEqual(pin, v.Document.Source)
	v.RecheckAssessment, e = mediaCandidateRecheckAssessmentTx(ctx, s.Pool, p, v, s.MediaCandidateVerifier, false)
	if e != nil {
		return v, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return MediaCandidateReviewView{}, e
	}
	return v, nil
}
func (x *commandTx) saveMediaCandidateReview() error {
	r, e := payload(x.c, "id", "document")
	if e != nil {
		return e
	}
	id := domain.String(r, "id")
	if !domain.ValidProjectRecipeID(id) {
		return domain.E("media_review_invalid", "人审记录身份无效")
	}
	var d domain.MediaCandidateReview
	if e = strictValue(r["document"], &d); e != nil {
		return e
	}
	if e = d.Validate(); e != nil {
		return e
	}
	if e = x.scoped(d.Source.EntityID); e != nil {
		return e
	}
	pin, e := mediaCandidateSourceTx(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, d.Source.UsageID, d.Source.TakeID, x.mediaCandidateVerifier, true)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(pin, d.Source) {
		return domain.E("media_review_source_changed", "原候选、设计或使用位置已变化，请保留输入并重新核对")
	}
	if e = x.validateMediaCandidateRecheckSave(id, d); e != nil {
		return e
	}
	row, e := one(x.ctx, x.tx, "media_candidate_reviews", id, x.c.ProjectID, true)
	if e == nil {
		if domain.String(row, "reviewer_id") != x.p.UserID || domain.String(row, "branch_id") != x.c.BranchID {
			return domain.E("forbidden", "只有原核对人能修改其人审声明")
		}
		if row, e = x.load("mediaCandidateReview", id, true); e != nil {
			return e
		}
		return x.update("mediaCandidateReview", row, domain.Row{"document": asRow(d), "updated_at": Now()})
	}
	var de *domain.Error
	if !errors.As(e, &de) || de.Code != "not_found" {
		return e
	}
	if rev, ok := x.c.ExpectedRevisions[id]; !ok || rev != 0 {
		return domain.E("revision_required", "新人审记录必须明确版本0")
	}
	return x.insert("mediaCandidateReview", domain.Row{"id": id, "reviewer_id": x.p.UserID, "document": asRow(d)})
}

// Root calls this immediately before original replaceTake updates. Absence
// preserves the existing ordinary command; a supplied pin must pass every gate.
func (x *commandTx) guardMediaCandidateReviewUse(r domain.Row, clip domain.Row, sourceInTick, durationTick int64, rate domain.Row) error {
	value, ok := r["mediaReview"]
	if !ok {
		return nil
	}
	var pin domain.MediaCandidateReviewUsePin
	if e := strictValue(value, &pin); e != nil {
		return e
	}
	if !domain.ValidProjectRecipeID(pin.ID) || pin.Revision < 1 || !domain.ValidSHA256(pin.Digest) {
		return domain.E("media_review_invalid", "人审使用需固定原记录、版本与摘要")
	}
	if !containsFilmID(x.c.Scope.UsageIDs, domain.String(clip, "id")) {
		return domain.E("scope_mismatch", "人审使用必须明确冻结原scope.usageIds")
	}
	row, e := x.load("mediaCandidateReview", pin.ID, true)
	if e != nil {
		return e
	}
	if int64(domain.Number(row, "revision")) != pin.Revision {
		return domain.E("media_review_conflict", "人审声明已换版")
	}
	v, e := mediaReviewView(row)
	if e != nil {
		return e
	}
	if v.Digest != pin.Digest || v.Document.Decision != "usable" {
		return domain.E("media_review_conflict", "人审声明不匹配或仍需修改")
	}
	d := v.Document
	current, e := mediaCandidateSourceTx(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, domain.String(clip, "id"), domain.String(r, "newTakeId"), x.mediaCandidateVerifier, true)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(current, d.Source) {
		return domain.E("media_review_source_changed", "人审绑定的原媒体或使用位置已变化，未采用")
	}
	if !strings.HasPrefix(current.MimeType, "image/") {
		ratio, e := rateRat(rate)
		if e != nil {
			return e
		}
		end := new(big.Rat).Add(new(big.Rat).SetInt64(sourceInTick), new(big.Rat).Mul(new(big.Rat).SetInt64(durationTick), ratio))
		if sourceInTick < d.Window.StartTick || end.Cmp(new(big.Rat).SetInt64(d.Window.EndTick)) > 0 {
			return domain.E("media_review_range_uncovered", "实际映射使用范围超出本人人审确认范围，未采用")
		}
	}
	return x.guardMediaCandidateRecheckUse(v)
}

func (s *Store) MediaCandidateReviewCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (MediaCandidateReviewReceipt, error) {
	out := MediaCandidateReviewReceipt{}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(branch) {
		return out, domain.E("media_review_invalid", "原命令身份无效")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	var request, result []byte
	var hash string
	e := s.Pool.QueryRow(ctx, `SELECT semantic_request,result,request_hash FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type=$6`, id, p.WorkspaceID, project, branch, p.UserID, domain.MediaCandidateReviewSaveCommand).Scan(&request, &result, &hash)
	if e != nil {
		return out, domain.E("not_found", "没有可核对的原本人人审命令")
	}
	var c domain.Command
	var rr domain.Result
	if json.Unmarshal(request, &c) != nil || json.Unmarshal(result, &rr) != nil || c.CommandID != id || c.Actor.ID != p.UserID || c.WorkspaceID != p.WorkspaceID || c.ProjectID != project || c.BranchID != branch || c.Type != domain.MediaCandidateReviewSaveCommand {
		return out, domain.E("media_review_receipt_unavailable", "原人审请求无法核对")
	}
	body, e := domain.CanonicalMediaCandidateReviewPayload(c.Payload)
	if e != nil {
		return out, e
	}
	c.Payload = body
	raw, _ := json.Marshal(c)
	if Hash(string(raw)) != hash || rr.CommandID != id {
		return out, domain.E("media_review_receipt_unavailable", "原人审请求指纹不一致")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	return MediaCandidateReviewReceipt{1, hash, c, rr}, nil
}
