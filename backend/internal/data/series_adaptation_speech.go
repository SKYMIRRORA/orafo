package data

import (
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
)

func (x *commandTx) seriesSpeechCommand(r domain.SeriesStepRequestV1, s seriesStepState) (domain.Command, error) {
	c := x.c
	c.Scope = domain.Scope{EntityIDs: []string{}}
	c.ExpectedRevisions = map[string]int64{}
	x.c = c
	target := domain.SeriesSpeechEntityIDV1(r.InvocationID, r.VariantKey)
	document := domain.SeriesSpeechDocumentIDV1(r.InvocationID, r.VariantKey)
	op := domain.FilmStepOperationV1{Target: domain.FilmEntityRefV1{EntityID: target}}
	context := mediaPrimitiveContext{}
	if r.Speech.Kind != "output-create" {
		row, e := x.load("entity", target, false)
		if e != nil {
			return c, e
		}
		if domain.String(row, "type") != "audio" {
			return c, seriesStepConflict("本版声音落点已变化")
		}
		context.Target = &domain.FrozenFilmEntityV1{EntityID: target, Revision: int64(domain.Number(row, "revision")), Type: "audio"}
	}
	switch r.Speech.Kind {
	case "output-create":
		c.Type = "entity.create"
		c.Scope.EntityIDs = []string{target}
		c.ExpectedRevisions[target] = 0
		c.Payload = marshalJSON(domain.Row{"id": target, "type": "audio", "title": s.Spec.Title, "content": "", "x": 0, "y": 0})
		return c, nil
	case "initialize":
		op.Kind = "speech-initialize"
		op.Input = marshalJSON(domain.FilmSpeechInitializeInputV1{DocumentID: document})
	case "voice-create":
		if r.Speech.Voice.RoleID != domain.SeriesSpeechRoleIDV1(r.InvocationID, r.VariantKey) {
			return c, seriesStepConflict("本次声线只属于本版明确的配音角色")
		}
		op.Kind = "speech-voice-create"
		op.Input = marshalJSON(domain.FilmSpeechVoiceCreateInputV1{DocumentID: document, Voice: *r.Speech.Voice})
	case "save":
		if len(r.Speech.Segments) != len(s.Draft.TargetText) {
			return c, seriesStepConflict("声稿必须完整对应本版已确认译文，不能漏句或截断")
		}
		for i, unit := range s.Draft.TargetText {
			part := r.Speech.Segments[i]
			if part.ID != unit.ID || part.Text != unit.Text {
				return c, seriesStepConflict("声稿文字或顺序不属于当前已确认译文；请先在译稿中修改并核对")
			}
		}
		op.Kind = "speech-save"
		op.Input = marshalJSON(domain.FilmSpeechSaveInputV1{DocumentID: document, Segments: r.Speech.Segments})
	case "adopt":
		if e := x.seriesSpeechAdoption(r, s); e != nil {
			return c, e
		}
		op.Kind = "speech-adopt"
		op.Input = marshalJSON(domain.FilmSpeechAdoptInputV1{DocumentID: document, SegmentID: r.Speech.Accept.SegmentID, TakeID: r.Speech.Accept.TakeID})
	case "transcribe":
		input, e := x.seriesTranscriptionInput(r, s)
		if e != nil {
			return c, e
		}
		op.Kind = "transcript-start"
		op.Input = marshalJSON(input)
	case "alignment-correct":
		input, e := x.seriesAlignmentInput(r, s)
		if e != nil {
			return c, e
		}
		op.Kind = "transcript-correct"
		op.Input = marshalJSON(input)
	default:
		return c, seriesStepConflict("此操作没有可执行的本版声音修改")
	}
	return x.mediaPrimitive(op, context)
}

func seriesSpeechCommandType(v domain.SeriesSpeechOperationV1) string {
	return map[string]string{"output-create": "entity.create", "initialize": "speech.initialize", "voice-create": "speech.voice.create", "save": "speech.save", "adopt": "speech.adopt", "transcribe": "transcript.start", "alignment-correct": "transcript.correct"}[v.Kind]
}

// Receipt validation binds the exact original primitive and the complete one
// document change, independent of today's project head. Applying still replays
// the original compiler under the parent/project/command locks.
func validateSeriesSpeechChanges(v domain.SeriesStepPlanV1) error {
	r, c := v.Request, v.Command
	target := domain.SeriesSpeechEntityIDV1(r.InvocationID, r.VariantKey)
	document := domain.SeriesSpeechDocumentIDV1(r.InvocationID, r.VariantKey)
	if len(c.Scope.EntityIDs) != 1 || c.Scope.EntityIDs[0] != target || len(c.Scope.UsageIDs)+len(c.Scope.AssetIDs)+len(c.Scope.BoardItemIDs) != 0 {
		return seriesStepConflict("声音修改的范围不能扩大")
	}
	var body domain.Row
	if json.Unmarshal(c.Payload, &body) != nil {
		return seriesStepConflict("原声音命令内容无法核对")
	}
	if r.Speech.Kind == "transcribe" {
		_, e := seriesTranscriptionSource(v)
		return e
	}
	if r.Speech.Kind == "alignment-correct" {
		return validateSeriesAlignmentChanges(v)
	}
	if r.Speech.Kind == "output-create" {
		board := domain.FilmDerivedID(c.CommandID, "series-speech", "boardItem/0")
		if len(body) != 6 || domain.String(body, "id") != target || domain.String(body, "type") != "audio" || len(c.ExpectedRevisions) != 2 || c.ExpectedRevisions[target] != 0 || c.ExpectedRevisions[board] != 0 || len(v.Changes) != 2 || len(v.RequiredEditLeases) != 0 {
			return seriesStepConflict("本版声音落点必须完整新建")
		}
		seen := map[string]bool{}
		for _, ch := range v.Changes {
			if seen[ch.ResourceType] || ch.Before != nil || ch.After == nil || domain.String(ch.After, "id") != ch.ResourceID {
				return seriesStepConflict("声音落点变更组不完整")
			}
			seen[ch.ResourceType] = true
			switch ch.ResourceType {
			case "entity":
				if ch.ResourceID != target || domain.String(ch.After, "type") != "audio" {
					return seriesStepConflict("声音对象身份不一致")
				}
			case "boardItem":
				if ch.ResourceID != domain.FilmDerivedID(c.CommandID, "series-speech", "boardItem/0") || domain.String(ch.After, "entity_id") != target {
					return seriesStepConflict("声音画布入口不一致")
				}
			default:
				return seriesStepConflict("不能附带其他资源修改")
			}
		}
		return nil
	}
	if len(v.Changes) != 1 {
		return seriesStepConflict("本次只修改一个完整声音文档")
	}
	ch := v.Changes[0]
	fields := 2
	if r.Speech.Kind == "adopt" {
		fields = 3
	}
	if ch.ResourceType != "speechDocument" || ch.ResourceID != document || ch.After == nil || domain.String(ch.After, "id") != document || domain.String(ch.After, "entity_id") != target || domain.String(body, "id") != document || len(body) != fields {
		return seriesStepConflict("原声稿及声音对象的绑定不一致")
	}
	after, e := decodeSpeech(ch.After)
	if e != nil || domain.ValidateSpeechDocument(after) != nil {
		return seriesStepConflict("完整声稿结果无法核对")
	}
	if r.Speech.Kind == "initialize" {
		if ch.Before != nil || domain.String(body, "entityId") != target || len(after.Segments)+len(after.Voices)+len(after.RetiredSegmentIDs) != 0 {
			return seriesStepConflict("新声稿必须是当前声音对象的空文档")
		}
		return nil
	}
	if ch.Before == nil || domain.String(ch.Before, "id") != document || domain.String(ch.Before, "entity_id") != target {
		return seriesStepConflict("缺少完整的原声稿版本")
	}
	before, e := decodeSpeech(ch.Before)
	if e != nil {
		return e
	}
	if r.Speech.Kind == "adopt" {
		a := r.Speech.Accept
		if domain.String(body, "segmentId") != a.SegmentID || domain.String(body, "takeId") != a.TakeID || len(before.Segments) != len(after.Segments) || !reflect.DeepEqual(before.Voices, after.Voices) || !reflect.DeepEqual(before.RetiredSegmentIDs, after.RetiredSegmentIDs) {
			return seriesStepConflict("采用不能改写声线或其他句段")
		}
		found := false
		for i, old := range before.Segments {
			got := after.Segments[i]
			if old.ID == a.SegmentID {
				found = true
				if got.SelectedTakeID != a.TakeID || got.SelectionNeedsReview || !domain.ValidSHA256(got.SelectedDigest) {
					return seriesStepConflict("原候选未被完整采用")
				}
				old.SelectedTakeID = got.SelectedTakeID
				old.SelectedDigest = got.SelectedDigest
				old.SelectionNeedsReview = false
			}
			if !reflect.DeepEqual(old, got) {
				return seriesStepConflict("采用修改了原句内容或其他句段")
			}
		}
		if !found {
			return seriesStepConflict("采用原句不存在")
		}
		return nil
	}
	if r.Speech.Kind == "voice-create" {
		if !sameTextRevisionJSON(marshalJSON(body["voice"]), marshalJSON(r.Speech.Voice)) || len(after.Voices) != len(before.Voices)+1 || !reflect.DeepEqual(after.Segments, before.Segments) || !reflect.DeepEqual(after.RetiredSegmentIDs, before.RetiredSegmentIDs) {
			return seriesStepConflict("声线版本不能附带改句或删除")
		}
		for i, old := range before.Voices {
			if after.Voices[i] != old {
				return seriesStepConflict("旧声线不可改写")
			}
		}
		want := *r.Speech.Voice
		var max int64
		for _, old := range before.Voices {
			if old.RoleID == want.RoleID && old.Version > max {
				max = old.Version
			}
		}
		want.Version = max + 1
		if after.Voices[len(after.Voices)-1] != want {
			return seriesStepConflict("新声线版本不属于原请求")
		}
	} else {
		if !sameTextRevisionJSON(marshalJSON(body["segments"]), marshalJSON(r.Speech.Segments)) || len(after.Segments) != len(r.Speech.Segments) || !reflect.DeepEqual(after.Voices, before.Voices) {
			return seriesStepConflict("保存的句稿与原请求不一致")
		}
		for i, part := range r.Speech.Segments {
			got := after.Segments[i]
			if got.ID != part.ID || got.Text != part.Text || got.VoiceVersionID != part.VoiceVersionID || got.PauseAfterMS != part.PauseAfterMS {
				return seriesStepConflict("保存的完整声句与原请求不一致")
			}
		}
	}
	return nil
}
