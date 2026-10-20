package media

import (
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
)

// Reuses the original audio renderer with a clearly identified method-local
// projection. No source, Take, project Clip or saved video plan is mutated.
func CompileNarrationMixPlanV1(project domain.Project, parent string, revision int64, sourceDigest, subtitleDigest string, choices domain.NarrationMixChoicesV1, padding *domain.NarrationMillisecondPaddingV1, profile domain.AudioRenderProfile, facts []domain.RenderSource) (domain.NarrationMixPlanV1, error) {
	var out domain.NarrationMixPlanV1
	if e := choices.Validate(); e != nil {
		return out, e
	}
	if !domain.ValidProjectRecipeID(parent) || revision < 1 || !domain.ValidSHA256(sourceDigest) || !domain.ValidSHA256(subtitleDigest) {
		return out, domain.E("narration_mix_invalid", "本次制作与字幕核对身份不完整")
	}
	if choices.Mode == "dub" {
		s := choices.Layers[0].Source
		if padding == nil || padding.SchemaVersion != 1 || padding.Policy != "copy-original-pcm16-append-0-to-23-zero-samples-v1" || padding.SampleRate != 24000 || padding.OriginalSamples < 1 || padding.PaddingSamples != (24-padding.OriginalSamples%24)%24 || padding.OutputSamples != padding.OriginalSamples+padding.PaddingSamples || padding.DurationMS*24 != padding.OutputSamples || padding.OutputSHA256 != s.SHA256 || s.StartMS != 0 || s.EndMS != padding.DurationMS || !domain.ValidSHA256(padding.OriginalSHA256) || !domain.ValidSHA256(padding.OriginalPCMSHA256) || !domain.ValidSHA256(padding.OutputPCMSHA256) {
			return out, domain.E("narration_mix_invalid", "原拼接全部样本与尾部补零证明不完整")
		}
	} else if padding != nil {
		return out, domain.E("narration_mix_invalid", "保留原声不能夹带无关配音补零证明")
	}
	project.TimelineID = domain.NarrationMethodDerivedID(parent, "audio-projection", "timeline")
	row := func(id string) domain.Row {
		return domain.Row{"id": id, "workspaceId": project.WorkspaceID, "projectId": project.ID, "branchId": project.BranchID, "revision": revision}
	}
	snap := domain.Snapshot{Project: project, Timeline: row(project.TimelineID), Tracks: []domain.Row{}, Entities: []domain.Row{}, Takes: []domain.Row{}, Assets: []domain.Row{}, Clips: []domain.Row{}, Captions: []domain.Row{}}
	snap.Timeline["timebase"] = int64(1000)
	entities, takes, assets := map[string]domain.Row{}, map[string]domain.Row{}, map[string]domain.Row{}
	add := func(dest *[]domain.Row, index map[string]domain.Row, v domain.Row) error {
		id := domain.String(v, "id")
		if old, ok := index[id]; ok {
			if !reflect.DeepEqual(old, v) {
				return domain.E("narration_mix_invalid", "重复声音身份具有不同原件事实")
			}
			return nil
		}
		index[id] = v
		*dest = append(*dest, v)
		return nil
	}
	for i, l := range choices.Layers {
		s := l.Source
		track := row(domain.NarrationMethodDerivedID(parent, "audio-projection-track", l.Role))
		track["timelineId"] = project.TimelineID
		track["kind"] = "audio"
		track["order"] = i
		track["muted"] = false
		track["locked"] = false
		snap.Tracks = append(snap.Tracks, track)
		entity := row(s.EntityID)
		entity["revision"] = s.EntityRevision
		entity["type"] = "audio"
		entity["title"] = s.EntityTitle
		take := row(s.TakeID)
		take["revision"] = s.TakeRevision
		take["entityId"] = s.EntityID
		take["assetId"] = s.AssetID
		take["selected"] = false
		take["status"] = "candidate"
		asset := row(s.AssetID)
		delete(asset, "revision")
		asset["mimeType"] = s.MIMEType
		asset["sha256"] = s.SHA256
		asset["size"] = s.Size
		asset["name"] = s.Name
		if e := add(&snap.Entities, entities, entity); e != nil {
			return out, e
		}
		if e := add(&snap.Takes, takes, take); e != nil {
			return out, e
		}
		if e := add(&snap.Assets, assets, asset); e != nil {
			return out, e
		}
		clip := row(domain.NarrationMethodDerivedID(parent, "audio-projection-usage", l.Role))
		clip["timelineId"] = project.TimelineID
		clip["entityId"] = s.EntityID
		clip["takeId"] = s.TakeID
		clip["trackId"] = track["id"]
		clip["kind"] = "media"
		clip["startTick"] = l.ProgramStartMS
		clip["sourceInTick"] = s.StartMS
		clip["durationTick"] = s.EndMS - s.StartMS
		clip["timebase"] = int64(1000)
		clip["sourceTimebase"] = int64(1000)
		clip["playbackRate"] = domain.Row{"numerator": 1, "denominator": 1}
		clip["volume"] = l.GainLinear
		if l.FadeInMS != 0 || l.FadeOutMS != 0 {
			clip["audioFades"] = domain.ClipAudioFades{SchemaVersion: 1, Curve: "linear-amplitude", BasisDurationTick: s.EndMS - s.StartMS, FadeInTick: l.FadeInMS, FadeOutTick: l.FadeOutMS}
		}
		snap.Clips = append(snap.Clips, clip)
	}
	render, e := CompileAudioRenderPlanV1(snap, profile, facts)
	if e != nil {
		return out, e
	}
	out = domain.NarrationMixPlanV1{SchemaVersion: 1, Kind: "narration-method-local-audio-projection", InvocationID: parent, InvocationRevision: revision, SourceDigest: sourceDigest, SubtitleDigest: subtitleDigest, Choices: choices, Padding: padding, Projection: snap, Render: render}
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	// Snapshot rows contain interface values. Normalize once to their actual
	// JSON representation before persistence so recompilation and restored
	// plans have identical Go types as well as identical canonical bytes.
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	out.Digest = domain.ScriptHash(string(raw))
	return out, nil
}
