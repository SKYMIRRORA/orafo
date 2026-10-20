package data

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"reflect"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func filmChanged(message string) error  { return domain.E("film_source_changed", message) }
func filmInvalid(message string) error  { return domain.E("film_step_invalid", message) }
func filmConflict(message string) error { return domain.E("film_step_conflict", message) }

func filmRow(ctx context.Context, tx pgx.Tx, table, id, project, branch string) (domain.Row, error) {
	r, e := one(ctx, tx, table, id, project, false)
	if e != nil {
		return nil, e
	}
	if b := domain.String(r, "branch_id"); b != "" && b != branch {
		return nil, domain.E("scope_mismatch", "制作来源不属于当前分支")
	}
	return r, nil
}
func filmEntity(r domain.Row) domain.FrozenFilmEntityV1 {
	return domain.FrozenFilmEntityV1{EntityID: domain.String(r, "id"), Revision: int64(domain.Number(r, "revision")), Type: domain.String(r, "type"), Title: domain.String(r, "title"), Content: domain.String(r, "content")}
}
func filmAuxiliaryOwned(ctx context.Context, tx pgx.Tx, project, branch, script, entity string) (bool, error) {
	var found bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE project_id=$1 AND branch_id=$2 AND type='film.step.apply' AND payload->'request'->'source'->>'scriptDocumentId'=$3 AND payload->'request'->'operation'->>'kind'='auxiliary-create' AND payload->'request'->'operation'->'target'->>'entityId'=$4 AND undone_by IS NULL)`, project, branch, script, entity).Scan(&found)
	return found, e
}

// ResolveFilmSourceTx reads the exact selected project/branch objects in the
// caller's transaction. It never creates an object or starts a Run. Callers
// that will write must acquire the original project aggregate lock first.
func ResolveFilmSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, s domain.FilmSourceSelectionV1, deps domain.FilmSourceDependenciesV1) (domain.FrozenFilmSourceV1, error) {
	out := domain.FrozenFilmSourceV1{SchemaVersion: 1, Identity: domain.FilmIdentityV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch}, Selection: s, Dependencies: deps, Blocks: []domain.ScriptBlock{}, Requirements: []domain.ScriptRequirement{}, Links: []domain.ScriptLink{}}
	for _, id := range []string{p.WorkspaceID, p.UserID, project, branch, s.ScriptDocumentID, s.OriginOutlineCommandID} {
		if !domain.ValidProjectRecipeID(id) {
			return out, filmInvalid("制作来源身份必须为规范 UUID")
		}
	}
	if s.SchemaVersion != 1 || s.ScriptRevision < 1 {
		return out, filmInvalid("制作来源版本无效")
	}
	var access bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id JOIN branches b ON b.project_id=p.id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL AND m.role IN ('owner','editor','reviewer','viewer') AND b.id=$4)`, project, p.WorkspaceID, p.UserID, branch).Scan(&access); e != nil {
		return out, e
	}
	if !access {
		return out, domain.E("forbidden", "当前身份不能读取制作来源")
	}
	r, e := filmRow(ctx, tx, "script_documents", s.ScriptDocumentID, project, branch)
	if e != nil {
		return out, e
	}
	if int64(domain.Number(r, "revision")) < s.ScriptRevision || (s.Shot == nil && int64(domain.Number(r, "revision")) != s.ScriptRevision) {
		return out, filmChanged("剧本版本已变化，请保留制作草稿并重新核对")
	}
	out.ScriptRevision = s.ScriptRevision
	out.ScriptEntityID = domain.String(r, "entity_id")
	var raw []byte
	var undone *string
	e = tx.QueryRow(ctx, `SELECT payload,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='script.outline.apply'`, s.OriginOutlineCommandID, p.WorkspaceID, project, branch).Scan(&raw, &undone)
	if e != nil {
		return out, e
	}
	var origin domain.StoryOutlineApplyPayload
	if json.Unmarshal(raw, &origin) != nil || origin.Plan.ScriptDocumentID != s.ScriptDocumentID || origin.Plan.ScriptEntityID != out.ScriptEntityID || undone != nil {
		return out, filmChanged("剧本与原起稿命令不匹配或已撤销")
	}
	d, e := decodeScript(r)
	if e != nil {
		return out, e
	}
	if e = domain.ValidateScript(d); e != nil {
		return out, filmChanged("剧本结构暂不可核对")
	}
	if s.Shot != nil {
		if !domain.ValidProjectRecipeID(s.Shot.EntityID) || s.Shot.Revision < 1 {
			return out, filmInvalid("镜头身份与版本无效")
		}
		row, e := filmRow(ctx, tx, "creative_entities", s.Shot.EntityID, project, branch)
		if e != nil {
			return out, e
		}
		entity := filmEntity(row)
		if entity.Type != "shot" || entity.Revision != s.Shot.Revision {
			return out, filmChanged("当前镜头已变化")
		}
		out.Shot = &entity
		for _, link := range d.Links {
			if link.TargetEntityID != entity.EntityID || link.Deleted {
				continue
			}
			for _, req := range d.Requirements {
				if req.ID != link.RequirementID || req.Disposition != "active" {
					continue
				}
				if !domain.ScriptAnchorCurrent(d, req.Anchor) {
					return out, filmChanged("本镜头的原文锚点已变化")
				}
				out.Links = append(out.Links, link)
				out.Requirements = append(out.Requirements, req)
				for _, block := range d.Blocks {
					if block.ID == req.Anchor.BlockID {
						out.Blocks = append(out.Blocks, block)
					}
				}
			}
		}
		if len(out.Links) == 0 {
			return out, filmChanged("镜头不在当前剧本有效关联中")
		}
	} else {
		out.Blocks = append(out.Blocks, d.Blocks...)
	}
	if s.Shot != nil && int64(domain.Number(r, "revision")) != s.ScriptRevision {
		var historical []byte
		if e = tx.QueryRow(ctx, `SELECT snapshot FROM script_revisions WHERE script_id=$1 AND revision=$2 AND project_id=$3 AND branch_id=$4`, s.ScriptDocumentID, s.ScriptRevision, project, branch).Scan(&historical); e != nil {
			return out, filmChanged("原剧本版本暂不可核对")
		}
		var historicRow domain.Row
		if json.Unmarshal(historical, &historicRow) != nil {
			return out, filmChanged("原剧本版本无效")
		}
		old, e := decodeScript(historicRow)
		if e != nil {
			return out, e
		}
		oldBlocks, oldReqs, oldLinks := filmShotSource(old, s.Shot.EntityID)
		if !reflect.DeepEqual(oldBlocks, out.Blocks) || !reflect.DeepEqual(oldReqs, out.Requirements) || !reflect.DeepEqual(oldLinks, out.Links) {
			return out, filmChanged("本镜头实际原文或链接已变化")
		}
	}
	if deps.Target != nil {
		if !domain.ValidProjectRecipeID(deps.Target.EntityID) || deps.Target.Revision < 1 {
			return out, filmInvalid("制作对象身份与版本无效")
		}
		row, e := filmRow(ctx, tx, "creative_entities", deps.Target.EntityID, project, branch)
		if e != nil {
			return out, e
		}
		entity := filmEntity(row)
		if entity.Revision != deps.Target.Revision {
			return out, filmChanged("制作对象已变化")
		}
		if s.Shot == nil || s.Shot.EntityID != entity.EntityID {
			if entity.Type != "audio" && entity.Type != "character" && entity.Type != "location" {
				return out, filmInvalid("仅使用本片镜头或明确建立的声音、人物、地点对象")
			}
			owned, e := filmAuxiliaryOwned(ctx, tx, project, branch, s.ScriptDocumentID, entity.EntityID)
			if e != nil {
				return out, e
			}
			if !owned {
				return out, domain.E("scope_mismatch", "辅助对象尚未归属本片")
			}
		}
		out.Target = &entity
	}
	if s.Usage != nil {
		u := s.Usage
		if !domain.ValidProjectRecipeID(u.ID) || !domain.ValidProjectRecipeID(u.TakeID) || u.Revision < 1 {
			return out, filmInvalid("使用位置身份无效")
		}
		row, e := filmRow(ctx, tx, "clips", u.ID, project, branch)
		if e != nil {
			return out, e
		}
		entity := domain.String(row, "entity_id")
		if (out.Shot == nil || entity != out.Shot.EntityID) && (out.Target == nil || entity != out.Target.EntityID) {
			return out, domain.E("scope_mismatch", "使用位置不属于本次镜头或声音对象")
		}
		if domain.String(row, "kind") != "media" || int64(domain.Number(row, "revision")) != u.Revision || domain.String(row, "take_id") != u.TakeID {
			return out, filmChanged("原使用位置或固定候选已变化")
		}
		if domain.Number(row, "timebase") != 1000 || domain.Number(row, "source_timebase") != 1000 {
			return out, filmInvalid("此制作入口只支持1000时间基准的明确使用")
		}
		start := int64(domain.Number(row, "source_in_tick"))
		duration := int64(domain.Number(row, "duration_tick"))
		rate, e := rateRat(domain.DecodeRow(row["playback_rate"]))
		if e != nil {
			return out, e
		}
		end := new(big.Rat).Add(new(big.Rat).SetInt64(start), new(big.Rat).Mul(new(big.Rat).SetInt64(duration), rate))
		if !end.Num().IsInt64() || !end.Denom().IsInt64() {
			return out, filmInvalid("源范围超出精确表示")
		}
		if !end.IsInt() {
			return out, filmInvalid("此制作入口暂不支持源出点为分数的已有使用；请保留原使用")
		}
		out.Usage = &domain.FrozenFilmUsageV1{ID: u.ID, Revision: u.Revision, EntityID: entity, TakeID: u.TakeID, TimelineID: domain.String(row, "timeline_id"), TrackID: domain.String(row, "track_id"), SourceStartTick: start, SourceEndTick: end.Num().Int64(), DurationTick: duration, SourceEnd: domain.RenderRational{Numerator: end.Num().Int64(), Denominator: end.Denom().Int64()}, PlaybackRate: domain.RenderRational{Numerator: rate.Num().Int64(), Denominator: rate.Denom().Int64()}, Timebase: int64(domain.Number(row, "timebase")), SourceTimebase: int64(domain.Number(row, "source_timebase"))}
	}
	if deps.ImageBinding != nil {
		image, e := resolveFilmImage(ctx, tx, p, project, branch, out, deps.ImageBinding)
		if e != nil {
			return out, e
		}
		out.Image = &image
	}
	if deps.Speech != nil && deps.Document != nil {
		return out, filmInvalid("一次来源只选择一句声音或整份已采用声音文档")
	}
	if deps.Speech != nil || deps.Document != nil {
		id, revision := "", int64(0)
		if deps.Speech != nil {
			id, revision = deps.Speech.DocumentID, deps.Speech.Revision
		} else {
			id, revision = deps.Document.ID, deps.Document.Revision
		}
		row, e := filmRow(ctx, tx, "speech_documents", id, project, branch)
		if e != nil {
			return out, e
		}
		if out.Target == nil || out.Target.Type != "audio" || domain.String(row, "entity_id") != out.Target.EntityID {
			return out, domain.E("scope_mismatch", "声音文档不属于本次声音对象")
		}
		if (deps.Document != nil && int64(domain.Number(row, "revision")) != revision) || int64(domain.Number(row, "revision")) < revision {
			return out, filmChanged("声音文稿版本已变化")
		}
		var prior *domain.SpeechDocument
		if deps.Speech != nil && int64(domain.Number(row, "revision")) != revision {
			var snapshot []byte
			if e = tx.QueryRow(ctx, `SELECT snapshot FROM speech_revisions WHERE document_id=$1 AND revision=$2 AND project_id=$3 AND branch_id=$4`, id, revision, project, branch).Scan(&snapshot); e != nil {
				return out, filmChanged("原声音版本暂不可核对")
			}
			var historic domain.Row
			if json.Unmarshal(snapshot, &historic) != nil {
				return out, filmChanged("原声音版本记录无效")
			}
			old, err := decodeSpeech(historic)
			if err != nil {
				return out, err
			}
			prior = &old
		}
		doc, e := decodeSpeech(row)
		if e != nil {
			return out, e
		}
		if deps.Document != nil {
			out.Document = &domain.FrozenFilmSpeechDocumentV1{ID: id, Revision: revision, EntityID: out.Target.EntityID, Document: doc}
		} else {
			for _, seg := range doc.Segments {
				if seg.ID != deps.Speech.SegmentID {
					continue
				}
				voice, ok := domain.SpeechVoice(doc, deps.Speech.VoiceVersionID)
				if !ok || seg.ContentRevision != deps.Speech.ContentRevision || seg.VoiceVersionID != voice.ID {
					return out, filmChanged("本句文字或固定声线已变化")
				}
				if prior != nil {
					found := false
					oldVoice, vok := domain.SpeechVoice(*prior, voice.ID)
					for _, oldSeg := range prior.Segments {
						if oldSeg.ID == seg.ID {
							found = reflect.DeepEqual(filmSpeechConsumed(oldSeg), filmSpeechConsumed(seg)) && vok && reflect.DeepEqual(oldVoice, voice)
						}
					}
					if !found {
						return out, filmChanged("本句原文、声线或送读确认已变化")
					}
				}
				seg = filmSpeechConsumed(seg)
				out.Speech = &domain.FrozenFilmSpeechV1{DocumentID: id, DocumentRevision: revision, EntityID: out.Target.EntityID, Segment: seg, Voice: voice, AudioDigest: domain.SpeechSegmentDigest(seg, voice)}
			}
			if out.Speech == nil {
				return out, filmChanged("本句已不在声音文稿中")
			}
		}
	}
	if out.Blocks == nil {
		out.Blocks = []domain.ScriptBlock{}
	}
	sort.Slice(out.Links, func(i, j int) bool { return out.Links[i].ID < out.Links[j].ID })
	raw, e = json.Marshal(out)
	if e != nil {
		return out, e
	}
	out.Digest = Hash(string(raw))
	return out, nil
}
func resolveFilmImage(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, source domain.FrozenFilmSourceV1, choice *domain.FilmRevisionRefV1) (domain.FrozenFilmImageV1, error) {
	target := ""
	if source.Target != nil {
		target = source.Target.EntityID
	} else if source.Shot != nil {
		target = source.Shot.EntityID
	}
	return resolveFixedProductionImage(ctx, tx, p, project, branch, target, choice)
}

// Both typed profiles use the actual fixed binding contract; this helper does
// not manufacture an origin, authorize a target, or read another profile.
func resolveFixedProductionImage(ctx context.Context, tx pgx.Tx, p Principal, project, branch, target string, choice *domain.FilmRevisionRefV1) (domain.FrozenFilmImageV1, error) {
	var out domain.FrozenFilmImageV1
	if !domain.ValidProjectRecipeID(choice.ID) || choice.Revision < 1 {
		return out, filmInvalid("参考身份无效")
	}
	row, e := filmRow(ctx, tx, "reference_bindings", choice.ID, project, branch)
	if e != nil {
		return out, e
	}
	if int64(domain.Number(row, "revision")) != choice.Revision {
		return out, filmChanged("固定参考已变化")
	}
	var spec domain.ReferenceSpec
	if e = strictValue(row["spec"], &spec); e != nil {
		return out, e
	}
	var extra bool
	// A one-image adapter must not silently omit another active include reference.
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reference_bindings WHERE project_id=$1 AND branch_id=$2 AND id<>$3 AND spec->>'targetEntityId'=$4 AND spec->>'polarity'='include' AND spec->>'status' IN ('confirmed','proposed'))`, project, branch, choice.ID, target).Scan(&extra); e != nil {
		return out, e
	}
	if extra {
		return out, filmInvalid("该对象还有其他待消费参考；当前单图制作入口不能静默丢弃，请先明确整理参考")
	}
	if target == "" || spec.TargetEntityID != target {
		return out, domain.E("scope_mismatch", "参考未绑定本次明确制作对象")
	}
	if spec.VersionPolicy != "fixed" || spec.Status != "confirmed" || spec.Polarity != "include" || spec.Range.Kind != "whole" || spec.TakeID == "" || !in(spec.Role, "identity", "firstFrame") {
		return out, filmInvalid("使用已确认的固定整张正向人物或首帧图，不忽略其他条件")
	}
	// Fixed snapshot identity survives a later default Take selection. It never
	// resolves the current/default Take again or switches an image to a video.
	snapshot := asRow(row["source_snapshot"])
	asset := asRow(snapshot["asset"])
	out = domain.FrozenFilmImageV1{BindingID: choice.ID, BindingRevision: choice.Revision, Role: spec.Role, VersionPolicy: "fixed", SourceEntityID: spec.SourceEntityID, SourceEntityRevision: int64(domain.Number(snapshot, "entityRevision")), TakeID: spec.TakeID, TakeRevision: int64(domain.Number(snapshot, "takeRevision")), AssetID: domain.String(asset, "id"), SHA256: domain.String(asset, "sha256"), MIME: domain.String(asset, "mimeType"), Size: int64(domain.Number(asset, "size")), Width: int(domain.Number(asset, "width")), Height: int(domain.Number(asset, "height"))}
	var actualHash, mime, entityType string
	var size int64
	var width, height int
	e = tx.QueryRow(ctx, `SELECT a.sha256,a.mime_type,a.size,a.width,a.height,e.type FROM assets a JOIN takes t ON t.asset_id=a.id JOIN creative_entities e ON e.id=t.entity_id WHERE a.id=$1 AND t.id=$2 AND e.id=$3 AND a.workspace_id=$4 AND a.project_id=$5 AND t.branch_id=$6 AND e.branch_id=$6`, out.AssetID, out.TakeID, out.SourceEntityID, p.WorkspaceID, project, branch).Scan(&actualHash, &mime, &size, &width, &height, &entityType)
	if e != nil {
		return out, e
	}
	out.SourceEntityType = entityType
	if !strings.HasPrefix(mime, "image/") || out.SHA256 != actualHash || out.MIME != mime || out.Size != size || out.Width != width || out.Height != height || out.SourceEntityRevision < 1 || out.TakeRevision < 1 {
		return out, filmChanged("参考图原件与确认快照不一致")
	}
	return out, nil
}

func filmTypedError(err error) error {
	var e *domain.Error
	if !errors.As(err, &e) {
		return err
	}
	switch e.Code {
	case "film_source_changed", "film_step_conflict", "film_step_invalid":
		return err
	case "not_found", "revision_conflict", "replacement_base_conflict", "source_changed", "anchor_changed", "undo_conflict", "already_exists", "source_map_incomplete", "source_map_precision", "source_range_exceeded", "source_duration_unknown", "speech_source_conflict", "speech_segment_locked", "track_locked", "timeline_overlap", "scope_mismatch", "constraint_violation", "no_change":
		return filmConflict(e.Message)
	case "invalid_argument", "unsupported_timebase", "control_unsupported", "confirmation_required", "replacement_plan_required", "alignment_confirmation_required", "revision_required":
		return filmInvalid(e.Message)
	}
	return err
}

// Only facts actually sent to the speech producer belong to a sentence dependency.
func filmSpeechConsumed(s domain.SpeechSegment) domain.SpeechSegment {
	s.PauseAfterMS = 0
	s.Locked = false
	s.SelectedTakeID = ""
	s.SelectedDigest = ""
	s.SelectionNeedsReview = false
	return s
}

// ValidateFilmGenerationDependenciesTx applies the one-image generation adapter
// boundary without imposing that limitation on non-generating film mutations.
func ValidateFilmGenerationDependenciesTx(ctx context.Context, tx pgx.Tx, project, branch string, source domain.FrozenFilmSourceV1) error {
	target := ""
	if source.Target != nil {
		target = source.Target.EntityID
	} else if source.Shot != nil {
		target = source.Shot.EntityID
	}
	return validateProductionImageDependenciesTx(ctx, tx, project, branch, target, source.Image)
}
func validateProductionImageDependenciesTx(ctx context.Context, tx pgx.Tx, project, branch, target string, image *domain.FrozenFilmImageV1) error {
	if target == "" {
		return filmInvalid("生成对象缺失")
	}
	chosen := ""
	if image != nil {
		chosen = image.BindingID
	}
	var extra bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reference_bindings WHERE project_id=$1 AND branch_id=$2 AND spec->>'targetEntityId'=$3 AND spec->>'polarity'='include' AND spec->>'status' IN ('confirmed','proposed') AND id::text<>$4)`, project, branch, target, chosen).Scan(&extra); e != nil {
		return e
	}
	if extra {
		return filmInvalid("对象还声明其他有效参考；本次生成不能静默忽略，请明确选择或整理后再制作")
	}
	return nil
}

func filmShotSource(d domain.ScriptDocument, id string) ([]domain.ScriptBlock, []domain.ScriptRequirement, []domain.ScriptLink) {
	b, r, l := []domain.ScriptBlock{}, []domain.ScriptRequirement{}, []domain.ScriptLink{}
	for _, link := range d.Links {
		if link.Deleted || link.TargetEntityID != id {
			continue
		}
		for _, req := range d.Requirements {
			if req.ID != link.RequirementID || req.Disposition != "active" {
				continue
			}
			l = append(l, link)
			r = append(r, req)
			for _, block := range d.Blocks {
				if block.ID == req.Anchor.BlockID {
					b = append(b, block)
				}
			}
		}
	}
	return b, r, l
}
