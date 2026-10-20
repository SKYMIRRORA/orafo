package domain

import "encoding/json"

// A real current branch timeline and three existing tracks are selected before
// creating this method's audio object. No placeholder media is created.
type StoryMethodEditContextV1 struct {
	Timeline     FilmRevisionRefV1 `json:"timeline"`
	VideoTrack   FilmRevisionRefV1 `json:"videoTrack"`
	AudioTrack   FilmRevisionRefV1 `json:"audioTrack"`
	CaptionTrack FilmRevisionRefV1 `json:"captionTrack"`
}

func (v StoryMethodEditContextV1) Validate() error {
	seen := map[string]bool{}
	for _, r := range []FilmRevisionRefV1{v.Timeline, v.VideoTrack, v.AudioTrack, v.CaptionTrack} {
		if !ValidProjectRecipeID(r.ID) || r.Revision < 1 || seen[r.ID] {
			return E("story_method_action_invalid", "时间线与轨道身份不完整")
		}
		seen[r.ID] = true
	}
	return nil
}

type StoryMethodSilentEditV1 struct {
	Context       StoryMethodEditContextV1 `json:"context"`
	BriefID       string                   `json:"briefId"`
	BriefRevision int64                    `json:"briefRevision"`
	BriefDigest   string                   `json:"briefDigest"`
}

type StoryMethodEditingV1 struct {
	Operation FilmStepOperationV1       `json:"operation"`
	Context   *StoryMethodEditContextV1 `json:"context"`
	Usage     *FilmUsageRefV1           `json:"usage"`
}

func (v StoryMethodEditingV1) Validate() error {
	raw, e := json.Marshal(v.Operation)
	if e != nil {
		return e
	}
	var op FilmStepOperationV1
	if e = json.Unmarshal(raw, &op); e != nil {
		return e
	}
	allowed := false
	for _, kind := range []string{"auxiliary-create", "speech-initialize", "speech-voice-create", "speech-save", "speech-reading-confirm", "speech-adopt", "usage-upsert", "transcript-start", "transcript-correct", "transcript-apply-captions", "caption-upsert"} {
		allowed = allowed || v.Operation.Kind == kind
	}
	if !allowed || (v.Operation.Kind == "auxiliary-create") != (v.Context != nil) {
		return E("story_method_action_invalid", "请选择一项明确的声音或剪辑操作；首次建立声音时须核对时间线")
	}
	if v.Context != nil {
		seen := map[string]bool{}
		for _, r := range []FilmRevisionRefV1{v.Context.Timeline, v.Context.VideoTrack, v.Context.AudioTrack, v.Context.CaptionTrack} {
			if !ValidProjectRecipeID(r.ID) || r.Revision < 1 || seen[r.ID] {
				return E("story_method_action_invalid", "时间线与轨道身份不完整")
			}
			seen[r.ID] = true
		}
	}
	if v.Usage != nil && (!ValidProjectRecipeID(v.Usage.ID) || !ValidProjectRecipeID(v.Usage.TakeID) || v.Usage.Revision < 1) {
		return E("story_method_action_invalid", "已有使用位置需要原候选及版本")
	}
	return nil
}

func (v *StoryMethodEditingV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodEditingV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"operation"}); e != nil {
		return e
	}
	*v = StoryMethodEditingV1(p)
	return v.Validate()
}
