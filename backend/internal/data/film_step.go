package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type filmExecution struct {
	collect  bool
	kind     string
	reads    map[string]domain.FilmResourceVersionV1
	inserted map[string]bool
	slots    map[string]int
}

func newFilmExecution(kind string) *filmExecution {
	return &filmExecution{collect: true, kind: kind, reads: map[string]domain.FilmResourceVersionV1{}, inserted: map[string]bool{}, slots: map[string]int{}}
}
func containsFilmID(ids []string, id string) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
func filmSemanticRow(r domain.Row) domain.Row {
	if r == nil {
		return nil
	}
	out := domain.Row{}
	for k, v := range r {
		if k != "created_at" && k != "updated_at" {
			if k == "document" {
				// Only this explicit audit timestamp is volatile below a resource row.
				b, _ := json.Marshal(v)
				var d domain.Row
				if json.Unmarshal(b, &d) == nil {
					if segments, ok := d["segments"].([]any); ok {
						for _, seg := range segments {
							if sr, ok := seg.(map[string]any); ok {
								if reading, ok := sr["reading"].(map[string]any); ok {
									delete(reading, "confirmedAt")
								}
							}
						}
					}
					out[k] = d
					continue
				}
			}
			out[k] = v
		}
	}
	return out
}
func (f *filmExecution) read(kind string, r domain.Row) {
	id := domain.String(r, "id")
	key := kind + ":" + id
	if id == "" || f.inserted[key] {
		return
	}
	if _, ok := f.reads[key]; ok {
		return
	}
	raw, _ := json.Marshal(filmSemanticRow(r))
	f.reads[key] = domain.FilmResourceVersionV1{ResourceType: kind, ResourceID: id, Revision: int64(domain.Number(r, "revision")), SHA256: Hash(string(raw))}
}
func (f *filmExecution) deterministicInsert(command, kind string, r domain.Row) {
	if (kind == "boardItem" && (f.kind == "auxiliary-create" || f.kind == "story-auxiliary-create" || f.kind == "story-shot-apply" || f.kind == "story-subject-associate" || f.kind == "narration-output-create" || f.kind == "series-output-create" || f.kind == "series-speech" || f.kind == "reference-video-shot-adopt" || f.kind == "research-section-save" || f.kind == "research-translation-save" || f.kind == "research-shot-apply")) || domain.String(r, "id") == "" {
		slot := f.slots[kind]
		f.slots[kind]++
		r["id"] = domain.FilmDerivedID(command, f.kind, fmt.Sprintf("%s/%d", kind, slot))
	}
	if kind == "caption" && (f.kind == "transcript-apply-captions" || f.kind == "story-transcript-apply-captions") {
		r["id"] = domain.FilmDerivedID(command, f.kind, "caption/"+domain.String(asRow(r["source_anchor"]), "segmentId"))
	}
	f.inserted[kind+":"+domain.String(r, "id")] = true
}
func mergedFilmChanges(changes []domain.Change, semantic bool) []domain.Change {
	row := func(r domain.Row) domain.Row {
		if semantic {
			return filmSemanticRow(r)
		}
		return r
	}
	out := []domain.Change{}
	indices := map[string]int{}
	for _, c := range changes {
		key := c.ResourceType + ":" + c.ResourceID
		i, ok := indices[key]
		if !ok {
			i = len(out)
			indices[key] = i
			out = append(out, domain.Change{ResourceType: c.ResourceType, ResourceID: c.ResourceID, Before: row(c.Before), Fields: []string{}})
		}
		out[i].After = row(c.After)
		for _, f := range c.Fields {
			if (!semantic || (f != "created_at" && f != "updated_at")) && !containsFilmID(out[i].Fields, f) {
				out[i].Fields = append(out[i].Fields, f)
			}
		}
		sort.Strings(out[i].Fields)
	}
	return out
}
func normalizedFilmChanges(changes []domain.Change) []domain.Change {
	return mergedFilmChanges(changes, true)
}
func normalizedFilmScope(s domain.Scope) domain.Scope {
	if s.EntityIDs == nil {
		s.EntityIDs = []string{}
	}
	sort.Strings(s.EntityIDs)
	sort.Strings(s.UsageIDs)
	sort.Strings(s.AssetIDs)
	sort.Strings(s.BoardItemIDs)
	return s
}
func (x *commandTx) finishFilmPrimitive() error {
	// The closed operation set contains no provider, render publication, outbox,
	// Temporal, filesystem, or network operation. These are the original guards.
	for _, guard := range []func() error{x.guardPictureMotionChanges, x.guardEntityDetails, x.guardScriptProjection, x.checkBriefFieldConstraints, x.captureBriefRevisions, x.captureScriptRevisions, x.captureSpeechRevisions, x.captureTranscriptRevisions, x.invalidateMovedUsageCaptions, x.resolveGraphicAnchorChanges, x.guardBrandLayers, x.guardCaptionStyles, x.guardCollections} {
		if e := guard(); e != nil {
			return e
		}
	}
	return nil
}
func filmInput[T any](raw json.RawMessage) (T, error) {
	var v T
	e := json.Unmarshal(raw, &v)
	return v, e
}
func filmDependencies(r domain.FilmStepRequestV1) domain.FilmSourceDependenciesV1 {
	out := domain.FilmSourceDependenciesV1{}
	if r.Operation.Kind != "auxiliary-create" {
		target := r.Operation.Target
		out.Target = &target
	}
	return out
}

func (x *commandTx) filmPrimitive(r domain.FilmStepRequestV1, source domain.FrozenFilmSourceV1) (domain.Command, error) {
	return x.mediaPrimitive(r.Operation, mediaPrimitiveContext{ScriptDocumentID: r.Source.ScriptDocumentID, Target: source.Target, Usage: source.Usage, Links: source.Links})
}

// This is a command compiler, not a Film source resolver. Each caller must
// prove its own typed source before supplying these actual resources. Story
// methods therefore reuse the primitives without inventing an outline origin.
type mediaPrimitiveContext struct {
	ScriptDocumentID string
	Target           *domain.FrozenFilmEntityV1
	Usage            *domain.FrozenFilmUsageV1
	Links            []domain.ScriptLink
}

func (x *commandTx) mediaPrimitive(op domain.FilmStepOperationV1, source mediaPrimitiveContext) (domain.Command, error) {
	c := x.c
	c.Type = ""
	c.Scope = domain.Scope{EntityIDs: []string{}}
	c.ExpectedRevisions = map[string]int64{}
	c.Payload = nil
	target := op.Target.EntityID
	body := domain.Row{}
	checkDocument := func(id string) error {
		row, e := x.load("speechDocument", id, false)
		if e != nil {
			return e
		}
		if source.Target == nil || source.Target.Type != "audio" || domain.String(row, "entity_id") != target {
			return domain.E("scope_mismatch", "声句文档不属于本次声音对象")
		}
		return nil
	}
	checkTake := func(id string) error {
		row, e := x.load("take", id, false)
		if e != nil {
			return e
		}
		if domain.String(row, "entity_id") != target {
			return domain.E("scope_mismatch", "候选不属于本次制作对象")
		}
		return nil
	}
	checkUsage := func(id string) error {
		if source.Usage == nil || source.Usage.ID != id {
			return filmInvalid("需要固定本次明确使用位置")
		}
		row, e := x.load("clip", id, false)
		if e != nil {
			return e
		}
		if row["picture_motion"] != nil || row["audio_fades"] != nil || row["visual"] != nil {
			return filmInvalid("此单步入口尚不修改含运动、变换或淡变的已有使用，请保留原版")
		}
		return nil
	}
	switch op.Kind {
	case "auxiliary-create":
		v, e := filmInput[domain.FilmAuxiliaryCreateInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if !in(v.Type, "audio", "character", "location") || strings.TrimSpace(v.Title) == "" || len([]rune(v.Title)) > 200 || len([]rune(v.Content)) > 32000 {
			return c, filmInvalid("请明确命名本片声音、人物或地点对象")
		}
		var occupied bool
		if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1)`, target).Scan(&occupied); e != nil {
			return c, e
		}
		if occupied {
			return c, filmConflict("辅助对象身份已存在")
		}
		c.Type = "entity.create"
		body = domain.Row{"id": target, "type": v.Type, "title": v.Title, "content": v.Content, "x": v.X, "y": v.Y}
	case "reference-bind":
		v, e := filmInput[domain.FilmReferenceBindInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if v.Spec.TargetEntityID != target || v.Spec.VersionPolicy != "fixed" || !domain.ValidProjectRecipeID(v.Spec.TakeID) || !in(v.Spec.Role, "identity", "firstFrame") || v.Spec.Polarity != "include" || v.Spec.Range.Kind != "whole" {
			return c, filmInvalid("本次只建立一个固定正向整张人物或首帧引用")
		}
		take, e := x.load("take", v.Spec.TakeID, false)
		if e != nil {
			return c, e
		}
		if domain.String(take, "entity_id") != v.Spec.SourceEntityID {
			return c, filmInvalid("图像候选与来源对象不匹配")
		}
		asset, e := x.load("asset", domain.String(take, "asset_id"), false)
		if e != nil {
			return c, e
		}
		if !in(domain.String(asset, "mime_type"), "image/png", "image/jpeg") {
			return c, filmInvalid("制作参考必须为实际PNG/JPEG图像")
		}
		c.Type = "reference.bind"
		body = domain.Row{"id": v.ID, "spec": v.Spec}
	case "reference-confirm":
		v, e := filmInput[domain.FilmReferenceConfirmInputV1](op.Input)
		if e != nil {
			return c, e
		}
		row, e := x.load("referenceBinding", v.ID, false)
		if e != nil {
			return c, e
		}
		var spec domain.ReferenceSpec
		if e = strictValue(row["spec"], &spec); e != nil {
			return c, e
		}
		if spec.TargetEntityID != target || spec.VersionPolicy != "fixed" || spec.TakeID == "" || !in(v.Decision, "confirmed", "rejected") {
			return c, filmInvalid("只明确确认或停用本对象的固定参考，并保留原引用记录")
		}
		c.Type = "reference.confirm"
		body = domain.Row{"id": v.ID, "decision": v.Decision}
	case "take-select":
		v, e := filmInput[domain.FilmTakeSelectInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if e = checkTake(v.TakeID); e != nil {
			return c, e
		}
		c.Type = "take.select"
		body = domain.Row{"id": v.TakeID}
	case "speech-initialize":
		v, e := filmInput[domain.FilmSpeechInitializeInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if source.Target == nil || source.Target.Type != "audio" {
			return c, filmInvalid("先建立本片声音对象")
		}
		c.Type = "speech.initialize"
		body = domain.Row{"id": v.DocumentID, "entityId": target}
	case "speech-voice-create":
		v, e := filmInput[domain.FilmSpeechVoiceCreateInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if e = checkDocument(v.DocumentID); e != nil {
			return c, e
		}
		c.Type = "speech.voice.create"
		body = domain.Row{"id": v.DocumentID, "voice": v.Voice}
	case "speech-save":
		v, e := filmInput[domain.FilmSpeechSaveInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if e = checkDocument(v.DocumentID); e != nil {
			return c, e
		}
		c.Type = "speech.save"
		body = domain.Row{"id": v.DocumentID, "segments": v.Segments}
	case "speech-reading-confirm":
		v, e := filmInput[domain.FilmSpeechReadingConfirmInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if e = checkDocument(v.DocumentID); e != nil {
			return c, e
		}
		if !domain.ValidProjectRecipeID(v.DictionaryID) || !domain.ValidProjectRecipeID(v.SegmentID) || len(v.PreviewDigest) != 64 {
			return c, filmInvalid("请核对现有词典和本句实际送读预览")
		}
		c.Type = "pronunciation.confirm"
		body = domain.Row{"dictionaryId": v.DictionaryID, "selections": []pronunciationSelection{{DocumentID: v.DocumentID, SegmentID: v.SegmentID, PreviewDigest: v.PreviewDigest}}}
	case "speech-adopt":
		v, e := filmInput[domain.FilmSpeechAdoptInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if e = checkDocument(v.DocumentID); e != nil {
			return c, e
		}
		if e = checkTake(v.TakeID); e != nil {
			return c, e
		}
		c.Type = "speech.adopt"
		body = domain.Row{"id": v.DocumentID, "segmentId": v.SegmentID, "takeId": v.TakeID}
	case "usage-upsert":
		v, e := filmInput[domain.FilmUsageUpsertInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if !domain.ValidProjectRecipeID(v.UsageID) || v.DurationTick <= 0 || v.StartTick < 0 || v.SourceInTick < 0 || v.Volume < 0 || v.Volume > 4 {
			return c, filmInvalid("使用需要稳定身份、明确真实时长与有效源范围")
		}
		if e = checkTake(v.TakeID); e != nil {
			return c, e
		}
		if row, e := x.load("clip", v.UsageID, false); e == nil {
			if source.Usage == nil || source.Usage.ID != v.UsageID || domain.String(row, "entity_id") != target {
				return c, filmInvalid("调整已有片段必须固定原使用位置")
			}
			if e = checkUsage(v.UsageID); e != nil {
				return c, e
			}
		} else if !isFilmNotFound(e) {
			return c, e
		}
		c.Type = "clip.upsert"
		body = domain.Row{"id": v.UsageID, "timelineId": v.TimelineID, "entityId": target, "takeId": v.TakeID, "kind": "media", "trackId": v.TrackID, "startTick": v.StartTick, "sourceInTick": v.SourceInTick, "durationTick": v.DurationTick, "timebase": 1000, "sourceTimebase": 1000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": v.Volume}
	case "usage-replace":
		v, e := filmInput[domain.FilmUsageReplaceInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if e = checkUsage(v.UsageID); e != nil {
			return c, e
		}
		if source.Usage.TakeID != v.OldTakeID {
			return c, filmChanged("原使用的候选已变化")
		}
		if e = checkTake(v.NewTakeID); e != nil {
			return c, e
		}
		if v.SourceMap.NewEndTick-v.SourceMap.NewStartTick != v.SourceMap.OldEndTick-v.SourceMap.OldStartTick {
			return c, filmInvalid("本步不自动拉伸结果，请先明确调整使用时长或重新制作")
		}
		c.Type = "clip.replaceTake"
		body = domain.Row{"usageId": v.UsageID, "oldTakeId": v.OldTakeID, "newTakeId": v.NewTakeID, "sourceMap": v.SourceMap}
	case "coverage-confirm":
		v, e := filmInput[domain.FilmCoverageConfirmInputV1](op.Input)
		if e != nil {
			return c, e
		}
		found := false
		for _, l := range source.Links {
			if l.ID == v.LinkID && l.TargetEntityID == target {
				found = true
			}
		}
		if !found {
			return c, filmInvalid("覆盖确认必须对应本镜头真实剧本链接")
		}
		c.Type = "coverage.confirm"
		if e = checkTake(v.TakeID); e != nil {
			return c, e
		}
		body = domain.Row{"id": source.ScriptDocumentID, "linkId": v.LinkID, "takeId": v.TakeID, "reason": v.Reason}
	case "transcript-start":
		v, e := filmInput[domain.FilmTranscriptStartInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if source.Target == nil || source.Target.Type != "audio" {
			return c, filmInvalid("本片字幕转录须指定已有声音对象")
		}
		if v.SourceRange.Timebase != 1000 || v.SourceRange.StartTick < 0 || v.SourceRange.EndTick <= v.SourceRange.StartTick {
			return c, filmInvalid("转录需要明确的1000时间基准源区间")
		}
		if source.Usage != nil && source.Usage.TakeID != v.TakeID {
			return c, filmChanged("转录候选与固定声音使用不一致")
		}
		if e = checkTake(v.TakeID); e != nil {
			return c, e
		}
		c.Type = "transcript.start"
		body = domain.Row{"entityId": target, "takeId": v.TakeID, "startTick": v.SourceRange.StartTick, "endTick": v.SourceRange.EndTick, "language": v.Language, "granularity": v.Granularity}
	case "transcript-correct":
		v, e := filmInput[domain.FilmTranscriptCorrectInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if e = x.filmTranscriptOwned(v.TranscriptID, target, source); e != nil {
			return c, e
		}
		if v.UndoOriginalCommandID != "" {
			c.Type = "film.internal.resegment-undo"
			break
		}
		c.Type = "transcript.correct"
		body = domain.Row{"id": v.TranscriptID, "reason": v.Reason}
		if v.Resegment != nil {
			body["resegment"] = v.Resegment
		} else {
			body["patches"] = v.Patches
		}
	case "transcript-apply-captions":
		v, e := filmInput[domain.FilmTranscriptApplyCaptionsInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if e = checkUsage(v.UsageID); e != nil {
			return c, e
		}
		if e = x.filmTranscriptOwned(v.TranscriptID, target, source); e != nil {
			return c, e
		}
		c.Type = "transcript.applyCaptions"
		body = domain.Row{"id": v.TranscriptID, "usageId": v.UsageID, "segmentIds": v.SegmentIDs, "replaceCaptionIds": v.ReplaceCaptionIDs, "allowClipped": v.AllowClipped}
	case "caption-upsert":
		v, e := filmInput[domain.FilmCaptionUpsertInputV1](op.Input)
		if e != nil {
			return c, e
		}
		if source.Usage == nil {
			return c, filmInvalid("编辑字幕必须指定本片声音使用位置")
		}
		row, e := x.load("caption", v.CaptionID, false)
		if e != nil {
			return c, e
		}
		anchor := asRow(row["source_anchor"])
		if domain.String(anchor, "usageId") != source.Usage.ID || domain.String(anchor, "takeId") != source.Usage.TakeID {
			return c, filmChanged("字幕不对应这次声音使用版本")
		}
		c.Type = "caption.upsert"
		body = domain.Row{"id": v.CaptionID, "startTick": v.StartTick, "endTick": v.EndTick, "timebase": 1000, "text": v.Text}
	case "usage-replacement-undo":
		c.Type = "film.internal.replace-undo"
		body = domain.Row{}
	default:
		return c, filmInvalid("未支持的制作操作")
	}
	c.Payload, _ = json.Marshal(body)
	return c, nil
}
func isFilmNotFound(e error) bool {
	var de *domain.Error
	return errors.As(e, &de) && de.Code == "not_found"
}
func (x *commandTx) filmTranscriptOwned(id, target string, source mediaPrimitiveContext) error {
	row, e := x.load("transcript", id, false)
	if e != nil {
		return e
	}
	_, s, e := decodeTranscript(row)
	if e != nil {
		return e
	}
	if source.Target == nil || source.Target.Type != "audio" || s.EntityID != target {
		return domain.E("scope_mismatch", "字幕来源须为本片已确认声音")
	}
	if source.Usage != nil && source.Usage.TakeID != s.TakeID {
		return filmChanged("转录对应的声音已不是本次使用版本")
	}
	return nil
}

func compileFilmStep(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, r domain.FilmStepRequestV1) (plan domain.FilmStepPlanV1, err error) {
	// SAVEPOINT remains rollback-only, including audit revisions and undo markers.
	if _, err = tx.Exec(ctx, "SAVEPOINT film_compile"); err != nil {
		return
	}
	defer func() {
		if _, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT film_compile"); e != nil && err == nil {
			err = e
		}
		_, e := tx.Exec(ctx, "RELEASE SAVEPOINT film_compile")
		if e != nil && err == nil {
			err = e
		}
	}()
	raw, e := json.Marshal(r)
	if e != nil {
		return plan, e
	}
	var canonical domain.FilmStepRequestV1
	if e = json.Unmarshal(raw, &canonical); e != nil {
		return plan, e
	}
	r = canonical
	source, e := ResolveFilmSourceTx(ctx, tx, p, domain.String(project, "id"), r.BranchID, r.Source, filmDependencies(r))
	if e != nil {
		return plan, filmTypedError(e)
	}
	c := domain.Command{CommandID: r.CommandID, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: domain.String(project, "id"), BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, CorrelationID: r.CommandID}
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution(r.Operation.Kind)}
	// Register actual source rows, not only rows the primitive happens to edit.
	// Apply locks this complete set outside its rollback-only compilation savepoint.
	sourceReads := [][2]string{{"scriptDocument", r.Source.ScriptDocumentID}, {"entity", source.ScriptEntityID}}
	if source.Shot != nil {
		sourceReads = append(sourceReads, [2]string{"entity", source.Shot.EntityID})
	}
	if source.Target != nil {
		sourceReads = append(sourceReads, [2]string{"entity", source.Target.EntityID})
	}
	if source.Usage != nil {
		sourceReads = append(sourceReads, [2]string{"clip", source.Usage.ID}, [2]string{"take", source.Usage.TakeID})
	}
	for _, ref := range sourceReads {
		if _, e = x.load(ref[0], ref[1], false); e != nil {
			return plan, filmTypedError(e)
		}
	}
	primitive, e := x.filmPrimitive(r, source)
	if e != nil {
		return plan, filmTypedError(e)
	}
	primitive.ExpectedRevisions = x.c.ExpectedRevisions
	primitive.Scope = x.c.Scope
	x.c = primitive
	if r.Operation.Kind == "usage-replacement-undo" {
		e = x.undoFilmReplacement(r)
	} else if primitive.Type == "film.internal.resegment-undo" {
		e = x.undoFilmResegment(r)
	} else {
		e = x.apply()
	}
	if e == nil {
		e = x.finishFilmPrimitive()
	}
	if e != nil {
		return plan, filmTypedError(e)
	}
	if len(x.changes) == 0 {
		return plan, filmConflict("此步骤没有可提交的变化")
	}
	reads := []domain.FilmResourceVersionV1{}
	for _, v := range x.film.reads {
		reads = append(reads, v)
	}
	sort.Slice(reads, func(i, j int) bool {
		return reads[i].ResourceType+reads[i].ResourceID < reads[j].ResourceType+reads[j].ResourceID
	})
	for _, change := range x.changes {
		row := change.After
		if row == nil {
			row = change.Before
		}
		if change.ResourceType == "clip" && !containsFilmID(x.c.Scope.UsageIDs, change.ResourceID) {
			x.c.Scope.UsageIDs = append(x.c.Scope.UsageIDs, change.ResourceID)
		}
		if change.ResourceType == "boardItem" && !containsFilmID(x.c.Scope.BoardItemIDs, change.ResourceID) {
			x.c.Scope.BoardItemIDs = append(x.c.Scope.BoardItemIDs, change.ResourceID)
		}
		_ = row
	}
	plan = domain.FilmStepPlanV1{SchemaVersion: 1, Kind: "film-step-plan", CompilerVersion: domain.FilmStepCompiler, Request: r, Source: source, CommandScope: normalizedFilmScope(x.c.Scope), ExpectedRevisions: x.c.ExpectedRevisions, Changes: normalizedFilmChanges(x.changes), ReadResources: reads, VolatileFields: []string{"created_at", "updated_at", "document.segments[].reading.confirmedAt"}, AuditEffects: []string{"entity_revisions", "branch_identities", "source_document_revisions", "project_revision", "branch_revision", "command_log", "domain_event", "outbox"}}
	raw, e = json.Marshal(plan)
	if e != nil {
		return plan, e
	}
	plan.Digest = Hash(string(raw))
	return plan, nil
}
func (s *Store) PreviewFilmStep(ctx context.Context, p Principal, project string, r domain.FilmStepRequestV1) (domain.FilmStepPreviewV1, error) {
	var out domain.FilmStepPreviewV1
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	row, e := one(ctx, tx, "projects", project, project, true)
	if e != nil {
		return out, e
	}
	br, e := branchRow(ctx, tx, project, r.BranchID)
	if e != nil {
		return out, e
	}
	plan, e := compileFilmStep(ctx, tx, p, branchContext(row, br), r)
	if e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	return domain.FilmStepPreviewV1{Request: plan.Request, Plan: plan, CommandScope: plan.CommandScope, ExpectedRevisions: plan.ExpectedRevisions}, nil
}
func (x *commandTx) applyFilmStep() error {
	payload, e := domain.DecodeFilmStepPayload(x.c.Payload)
	if e != nil {
		return e
	}
	r := payload.Request
	if r.CommandID != x.c.CommandID || r.BranchID != x.c.BranchID {
		return filmInvalid("内外提交身份不一致")
	}
	// Lock every previously compiled dependency before the rollback-only recompile.
	// These locks survive that savepoint and remain held through the real commit.
	for _, v := range payload.Plan.ReadResources {
		if _, ok := tableNames[v.ResourceType]; !ok {
			return filmInvalid("读取范围包含未知资源")
		}
		row, e := x.load(v.ResourceType, v.ResourceID, false)
		if e != nil {
			return filmTypedError(e)
		}
		raw, _ := json.Marshal(filmSemanticRow(row))
		if Hash(string(raw)) != v.SHA256 {
			return filmConflict("步骤依赖或伴随对象已改变，请重新预览")
		}
	}
	compiled, e := compileFilmStep(x.ctx, x.tx, x.p, x.project, r)
	if e != nil {
		return e
	}
	a, _ := json.Marshal(compiled)
	b, _ := json.Marshal(payload.Plan)
	if !sameTextRevisionJSON(a, b) {
		return filmConflict("步骤计划或完整变更组已变化，请保留原稿重新核对")
	}
	if !reflect.DeepEqual(x.c.Scope, compiled.CommandScope) || !reflect.DeepEqual(x.c.ExpectedRevisions, compiled.ExpectedRevisions) {
		return filmInvalid("提交须保留完整作用域与预期修订")
	}
	inner := &commandTx{ctx: x.ctx, tx: x.tx, p: x.p, c: x.c, project: x.project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution(r.Operation.Kind)}
	primitive, e := inner.filmPrimitive(r, compiled.Source)
	if e != nil {
		return filmTypedError(e)
	}
	primitive.Scope = compiled.CommandScope
	primitive.ExpectedRevisions = cloneFilmRevisions(compiled.ExpectedRevisions)
	inner.c = primitive
	inner.film.collect = false
	if r.Operation.Kind == "usage-replacement-undo" {
		e = inner.undoFilmReplacement(r)
	} else if primitive.Type == "film.internal.resegment-undo" {
		e = inner.undoFilmResegment(r)
	} else {
		e = inner.apply()
	}
	if e == nil {
		e = inner.finishFilmPrimitive()
	}
	if e != nil {
		return filmTypedError(e)
	}
	if !reflect.DeepEqual(normalizedFilmChanges(inner.changes), compiled.Changes) {
		return filmConflict("原语实际变更与审核计划不一致，整步未提交")
	}
	x.changes, x.revisions = mergedFilmChanges(inner.changes, false), inner.revisions
	return nil
}
func cloneFilmRevisions(m map[string]int64) map[string]int64 {
	out := map[string]int64{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (x *commandTx) undoFilmReplacement(r domain.FilmStepRequestV1) error {
	v, e := filmInput[domain.FilmUsageReplacementUndoInputV1](r.Operation.Input)
	if e != nil {
		return e
	}
	var raw, changes []byte
	var actor string
	var undone *string
	e = x.tx.QueryRow(x.ctx, `SELECT payload,changes,actor_id::text,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='film.step.apply' FOR UPDATE`, v.OriginalCommandID, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID).Scan(&raw, &changes, &actor, &undone)
	if e != nil {
		return filmTypedError(e)
	}
	if actor != x.p.UserID {
		return domain.E("forbidden", "只能撤销自己确认的局部替换")
	}
	if undone != nil {
		return filmConflict("这次替换已经撤销")
	}
	original, e := domain.DecodeFilmStepPayload(raw)
	if e != nil {
		return e
	}
	if original.Request.Operation.Kind != "usage-replace" || original.Request.Source.ScriptDocumentID != r.Source.ScriptDocumentID || original.Request.Operation.Target.EntityID != r.Operation.Target.EntityID {
		return filmInvalid("仅撤销本片这一个镜头的原局部替换")
	}
	if r.Source.Usage == nil || original.Request.Source.Usage == nil || r.Source.Usage.ID != original.Request.Source.Usage.ID {
		return filmInvalid("撤销必须固定原U1使用位置")
	}
	var group []domain.Change
	if json.Unmarshal(changes, &group) != nil || len(group) == 0 {
		return filmConflict("原完整变更组暂不可核对")
	}
	for i := len(group) - 1; i >= 0; i-- {
		change := group[i]
		if change.ResourceType != "clip" && change.ResourceType != "clipReplacement" && change.ResourceType != "caption" {
			return filmInvalid("原替换组包含非预期资源")
		}
		current, e := x.load(change.ResourceType, change.ResourceID, false)
		if e != nil {
			return filmTypedError(e)
		}
		if !reflect.DeepEqual(filmSemanticRow(current), filmSemanticRow(change.After)) {
			return filmConflict("原替换对象或伴随字幕已有后续修改，未覆盖撤销")
		}
		if change.Before == nil {
			if e = x.remove(change.ResourceType, current); e != nil {
				return e
			}
			continue
		}
		patch := domain.Row{}
		for _, field := range change.Fields {
			if field == "updated_at" {
				patch[field] = Now()
			} else {
				patch[field] = change.Before[field]
			}
		}
		if e = x.update(change.ResourceType, current, patch); e != nil {
			return e
		}
	}
	_, e = x.tx.Exec(x.ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1`, v.OriginalCommandID, x.c.CommandID)
	return e
}
