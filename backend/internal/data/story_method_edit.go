package data

import (
	"encoding/json"
	"errors"
	"math/big"
	"orafo/internal/domain"

	"github.com/jackc/pgx/v5"
)

// The caller holds parent -> project and has checked all preceding human
// acceptances. This compiler is restricted to this method's real edit context.
func storyEditingCommand(x *commandTx, r domain.StoryMethodStepRequestV1, script domain.StoryMethodSourceSnapshotV1) (domain.Command, error) {
	v, a := r.Operation.Editing, r.Action
	if v == nil {
		return x.c, storyActionConflict("本次剪辑操作不完整")
	}
	if e := v.Validate(); e != nil {
		return x.c, e
	}
	op := v.Operation
	var selection domain.StoryMethodEditContextV1
	var audio, item string
	var raw []byte
	e := x.tx.QueryRow(x.ctx, `SELECT item_id::text,COALESCE(audio_entity_id::text,''),selection FROM story_method_edit_contexts WHERE invocation_id=$1`, a.InvocationID).Scan(&item, &audio, &raw)
	if op.Kind == "auxiliary-create" {
		var sound string
		if err := x.tx.QueryRow(x.ctx, `SELECT input->>'sound' FROM story_method_invocations WHERE invocation_id=$1`, a.InvocationID).Scan(&sound); err != nil {
			return x.c, err
		}
		if sound != "voice" {
			return x.c, storyActionConflict("无旁白路线请明确绑定时间线，不创建虚构声音对象")
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			if e == nil {
				e = storyActionConflict("本方法已有明确声音与时间线，不能重复建立")
			}
			return x.c, e
		}
		selection = *v.Context
		input, e := filmInput[domain.FilmAuxiliaryCreateInputV1](op.Input)
		if e != nil {
			return x.c, e
		}
		if input.Type != "audio" || v.Usage != nil {
			return x.c, storyActionConflict("此步骤只建立本方法声音对象")
		}
	} else {
		if e != nil {
			return x.c, e
		}
		if item != a.ItemID || json.Unmarshal(raw, &selection) != nil {
			return x.c, storyActionConflict("原声音剪辑位置不可核对")
		}
	}
	if e = storyEditContextReads(x, selection, op.Kind == "auxiliary-create"); e != nil {
		return x.c, e
	}
	source := mediaPrimitiveContext{ScriptDocumentID: script.Source.ScriptDocumentID}
	if op.Kind != "auxiliary-create" {
		row, e := x.load("entity", op.Target.EntityID, false)
		if e != nil {
			return x.c, e
		}
		entity := filmEntity(row)
		if entity.Revision != op.Target.Revision {
			return x.c, storyActionConflict("本次声音或镜头版本已变化")
		}
		if op.Kind != "usage-upsert" && entity.EntityID != audio {
			return x.c, storyActionConflict("此操作须针对本方法声音对象")
		}
		if entity.EntityID == audio && entity.Type != "audio" {
			return x.c, storyActionConflict("原声音对象类型不一致")
		}
		if entity.EntityID != audio {
			if op.Kind != "usage-upsert" || entity.Type != "shot" {
				return x.c, storyActionConflict("本次只剪入明确接收的本片镜头或本片声音")
			}
			found := false
			for _, shot := range script.OrderedShots {
				found = found || shot.Entity.ID == entity.EntityID
			}
			if !found {
				return x.c, storyActionConflict("镜头不属于本方法当前剧本")
			}
		}
		source.Target = &entity
	}
	if v.Usage != nil {
		usage, e := storyEditUsage(x, *v.Usage, op.Target.EntityID, selection)
		if e != nil {
			return x.c, e
		}
		source.Usage = &usage
	}
	if op.Kind == "usage-upsert" {
		input, e := filmInput[domain.FilmUsageUpsertInputV1](op.Input)
		if e != nil {
			return x.c, e
		}
		track := selection.VideoTrack.ID
		if op.Target.EntityID == audio {
			track = selection.AudioTrack.ID
		}
		if input.TimelineID != selection.Timeline.ID || input.TrackID != track {
			return x.c, storyActionConflict("使用位置必须属于已明确选择的时间线与对应轨道")
		}
		if op.Target.EntityID != audio {
			if e = storyAcceptedShotTake(x, a.InvocationID, op.Target.EntityID, input.TakeID); e != nil {
				return x.c, e
			}
		} else {
			// A sentence Take is not the complete voice track. The original
			// assembly provenance must be present before placing this audio.
			take, e := x.load("take", input.TakeID, false)
			if e != nil {
				return x.c, e
			}
			var assembly bool
			if e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND data->'scope'->>'branchId'=$4 AND data->'speechAssembly'->>'entityId'=$5 AND data->'productionDomain'->>'invocationId'=$6 AND state='succeeded')`, domain.String(asRow(asRow(take["provenance"])["storyMethod"]), "runId"), x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, audio, a.InvocationID).Scan(&assembly); e != nil {
				return x.c, e
			}
			if !assembly {
				return x.c, storyActionConflict("请先核对本片完整声音拼接，再放入时间线")
			}
			if e = storyAcceptedSoundTake(x, a, input.TakeID, "speech-assembly", "", ""); e != nil {
				return x.c, e
			}
		}
	}
	if op.Kind == "speech-adopt" {
		input, e := filmInput[domain.FilmSpeechAdoptInputV1](op.Input)
		if e != nil {
			return x.c, e
		}
		if e = storyAcceptedSoundTake(x, a, input.TakeID, "speech-segment", input.DocumentID, input.SegmentID); e != nil {
			return x.c, e
		}
	}
	if op.Kind == "transcript-correct" {
		input, e := filmInput[domain.FilmTranscriptCorrectInputV1](op.Input)
		if e != nil {
			return x.c, e
		}
		if input.UndoOriginalCommandID != "" {
			return x.c, storyActionConflict("请保留原拆合记录；此入口尚未声明拆合撤销")
		}
	}
	return x.mediaPrimitive(op, source)
}

func storyAcceptedSoundTake(x *commandTx, a domain.StoryMethodActionIdentityV1, takeID, role, document, segment string) error {
	var raw, runRaw []byte
	var digest string
	e := x.tx.QueryRow(x.ctx, `SELECT r.proof,r.checker_digest,u.data FROM story_method_results r JOIN runtime_runs u ON u.id=r.proof->'request'->>'runId' WHERE r.invocation_id=$1 AND r.group_id=$2 AND r.item_id=$3 AND r.proof->'request'->>'takeId'=$4 AND r.proof->>'role'=$5`, a.InvocationID, a.GroupID, a.ItemID, takeID, role).Scan(&raw, &digest, &runRaw)
	if e != nil {
		return e
	}
	var proof domain.StoryMethodCandidateCheckV1
	if json.Unmarshal(raw, &proof) != nil || !proof.Ready || proof.Digest != digest || proof.Scope != storySourceIdentity(x.p, x.c.ProjectID, x.c.BranchID) {
		return storyActionConflict("原声音尚无本方法的人工接收证明")
	}
	proof.Digest = ""
	if Hash(string(marshalJSON(proof))) != digest {
		return storyActionConflict("声音人工接收摘要不一致")
	}
	if document != "" {
		var run struct {
			SpeechSegment struct {
				DocumentID string `json:"documentId"`
				SegmentID  string `json:"segmentId"`
			} `json:"speechSegment"`
		}
		if json.Unmarshal(runRaw, &run) != nil || run.SpeechSegment.DocumentID != document || run.SpeechSegment.SegmentID != segment {
			return storyActionConflict("此声音不属于本次明确句段")
		}
	}
	take, e := x.load("take", takeID, false)
	if e != nil {
		return e
	}
	asset, e := x.load("asset", proof.AssetID, false)
	if e != nil {
		return e
	}
	if domain.String(take, "asset_id") != proof.AssetID || domain.String(asset, "sha256") != proof.SHA256 || int64(domain.Number(asset, "size")) != proof.Size || int64(domain.Number(asset, "duration_ms")) != proof.DurationMS {
		return storyActionConflict("原声音素材已变化")
	}
	return nil
}

func storyEditContextReads(x *commandTx, v domain.StoryMethodEditContextV1, initial bool) error {
	for _, ref := range []struct {
		kind  string
		ref   domain.FilmRevisionRefV1
		track string
	}{{"timeline", v.Timeline, ""}, {"track", v.VideoTrack, "video"}, {"track", v.AudioTrack, "audio"}, {"track", v.CaptionTrack, "caption"}} {
		row, e := x.load(ref.kind, ref.ref.ID, false)
		if e != nil {
			return e
		}
		if domain.String(row, "branch_id") != x.c.BranchID || initial && int64(domain.Number(row, "revision")) != ref.ref.Revision {
			return storyActionConflict("所选时间线或轨道版本不一致")
		}
		if ref.kind == "timeline" && ref.ref.ID != domain.String(x.project, "timeline_id") {
			return storyActionConflict("时间线不是当前方案的实际时间线")
		}
		if ref.kind == "track" && (domain.String(row, "timeline_id") != v.Timeline.ID || domain.String(row, "kind") != ref.track) {
			return storyActionConflict("轨道与本次明确作品不匹配")
		}
	}
	return nil
}

func storyEditUsage(x *commandTx, u domain.FilmUsageRefV1, target string, selection domain.StoryMethodEditContextV1) (domain.FrozenFilmUsageV1, error) {
	var out domain.FrozenFilmUsageV1
	row, e := x.load("clip", u.ID, false)
	if e != nil {
		return out, e
	}
	if domain.String(row, "branch_id") != x.c.BranchID || domain.String(row, "entity_id") != target || domain.String(row, "timeline_id") != selection.Timeline.ID || domain.String(row, "kind") != "media" || int64(domain.Number(row, "revision")) != u.Revision || domain.String(row, "take_id") != u.TakeID {
		return out, storyActionConflict("原使用位置或候选已变化")
	}
	if domain.Number(row, "timebase") != 1000 || domain.Number(row, "source_timebase") != 1000 {
		return out, storyActionConflict("原使用时间基准不可核对")
	}
	start, duration := int64(domain.Number(row, "source_in_tick")), int64(domain.Number(row, "duration_tick"))
	rate, e := rateRat(domain.DecodeRow(row["playback_rate"]))
	if e != nil {
		return out, e
	}
	end := new(big.Rat).Add(new(big.Rat).SetInt64(start), new(big.Rat).Mul(new(big.Rat).SetInt64(duration), rate))
	if !end.IsInt() || !end.Num().IsInt64() || !rate.Num().IsInt64() || !rate.Denom().IsInt64() {
		return out, storyActionConflict("原使用需要明确的可精确源范围")
	}
	return domain.FrozenFilmUsageV1{ID: u.ID, Revision: u.Revision, EntityID: target, TakeID: u.TakeID, TimelineID: selection.Timeline.ID, TrackID: domain.String(row, "track_id"), SourceStartTick: start, SourceEndTick: end.Num().Int64(), DurationTick: duration, SourceEnd: domain.RenderRational{Numerator: end.Num().Int64(), Denominator: 1}, PlaybackRate: domain.RenderRational{Numerator: rate.Num().Int64(), Denominator: rate.Denom().Int64()}, Timebase: 1000, SourceTimebase: 1000}, nil
}

func storyAcceptedShotTake(x *commandTx, parent, target, takeID string) error {
	var raw []byte
	var digest string
	e := x.tx.QueryRow(x.ctx, `SELECT r.proof,r.checker_digest FROM story_method_items i JOIN story_method_groups g ON g.id=i.group_id JOIN story_method_results r ON r.id=i.selected_result_id WHERE i.invocation_id=$1 AND i.entity_id=$2 AND g.stage_key='coverage' AND g.state='accepted' AND i.state='accepted'`, parent, target).Scan(&raw, &digest)
	if e != nil {
		return e
	}
	var proof domain.StoryMethodCandidateCheckV1
	if json.Unmarshal(raw, &proof) != nil || !proof.Ready || proof.Role != "shot" || proof.Digest != digest || proof.Request.TakeID != takeID || proof.Scope != storySourceIdentity(x.p, x.c.ProjectID, x.c.BranchID) {
		return storyActionConflict("当前片段不是本镜头明确接收的最终候选")
	}
	proof.Digest = ""
	if Hash(string(marshalJSON(proof))) != digest {
		return storyActionConflict("原镜头接收证明不完整")
	}
	take, e := x.load("take", takeID, false)
	if e != nil {
		return e
	}
	asset, e := x.load("asset", proof.AssetID, false)
	if e != nil {
		return e
	}
	if domain.String(take, "entity_id") != target || domain.String(take, "asset_id") != proof.AssetID || domain.String(asset, "sha256") != proof.SHA256 || int64(domain.Number(asset, "size")) != proof.Size || int64(domain.Number(asset, "duration_ms")) != proof.DurationMS {
		return storyActionConflict("原镜头实际素材已变化")
	}
	return nil
}
