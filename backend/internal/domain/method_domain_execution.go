package domain

import "encoding/json"

// One Skill execution slot, one implemented domain profile. The envelope is
// optional on Skill, so all legacy nil encodings and published hashes survive.
// Declaring a typed contract does not register a runtime implementation.
type MethodDomainExecutionV1 struct {
	LongVideo        *LongVideoMethodExecutionV1  `json:"longVideo,omitempty"`
	Comic            *ComicMethodExecutionV1      `json:"comic,omitempty"`
	ReferenceVideo   *ReferenceVideoExecutionV1   `json:"referenceVideo,omitempty"`
	SchemaVersion    int                          `json:"schemaVersion"`
	Kind             string                       `json:"kind"`
	Story            *StoryMethodExecutionV1      `json:"story,omitempty"`
	Character        *CharacterMethodExecutionV1  `json:"character,omitempty"`
	ProductVisual    *ProductVisualExecutionV1    `json:"productVisual,omitempty"`
	Narration        *NarrationMethodExecutionV1  `json:"narration,omitempty"`
	Research         *ResearchMethodExecutionV1   `json:"research,omitempty"`
	SeriesAdaptation *SeriesAdaptationExecutionV1 `json:"seriesAdaptation,omitempty"`
	Interview        *InterviewMethodExecutionV1  `json:"interview,omitempty"`
}

func (v MethodDomainExecutionV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "long-video-recut" && v.LongVideo != nil || v.Kind != "comic-structure" && v.Comic != nil || v.Kind != "series-adaptation" && v.SeriesAdaptation != nil || v.Kind != "interview-program" && v.Interview != nil {
		return E("method_domain_invalid", "领域执行版本无效")
	}
	switch v.Kind {
	case "interview-program":
		if v.Interview == nil || v.Comic != nil || v.Story != nil || v.Character != nil || v.ProductVisual != nil || v.Narration != nil || v.ReferenceVideo != nil || v.Research != nil {
			return E("method_domain_invalid", "访谈只接受一份对应执行合同")
		}
		return v.Interview.Validate()
	case "long-video-recut":
		if v.LongVideo == nil || v.Comic != nil || v.Story != nil || v.Character != nil || v.ProductVisual != nil || v.Narration != nil || v.ReferenceVideo != nil || v.Research != nil {
			return E("method_domain_invalid", "长片只接受对应执行合同")
		}
		return v.LongVideo.Validate()
	case "comic-structure":
		if v.Comic == nil || v.Story != nil || v.Character != nil || v.ProductVisual != nil || v.Narration != nil || v.ReferenceVideo != nil || v.Research != nil {
			return E("method_domain_invalid", "漫画结构只接受一份对应执行合同")
		}
		return v.Comic.Validate()
	case "story-short":
		if v.Story == nil || v.Character != nil || v.ProductVisual != nil || v.Narration != nil || v.ReferenceVideo != nil || v.Research != nil || v.SeriesAdaptation != nil {
			return E("method_domain_invalid", "故事方法只接受一份对应的故事执行合同")
		}
		return v.Story.Validate()
	case "character-package":
		if v.Character == nil || v.Story != nil || v.ProductVisual != nil || v.Narration != nil || v.ReferenceVideo != nil || v.Research != nil || v.SeriesAdaptation != nil {
			return E("method_domain_invalid", "角色方法只接受一份对应的角色执行合同")
		}
		return v.Character.Validate()
	case "product-visual":
		if v.ProductVisual == nil || v.Story != nil || v.Character != nil || v.Narration != nil || v.ReferenceVideo != nil || v.Research != nil || v.SeriesAdaptation != nil {
			return E("method_domain_invalid", "商品方法只接受一份对应执行合同")
		}
		return v.ProductVisual.Validate()
	case "narration-caption":
		if v.Narration == nil || v.Story != nil || v.Character != nil || v.ProductVisual != nil || v.ReferenceVideo != nil || v.Research != nil || v.SeriesAdaptation != nil {
			return E("method_domain_invalid", "旁白方法只接受一份对应的声音与字幕执行合同")
		}
		return v.Narration.Validate()
	case "reference-video":
		if v.ReferenceVideo == nil || v.Story != nil || v.Character != nil || v.ProductVisual != nil || v.Narration != nil || v.Research != nil || v.SeriesAdaptation != nil {
			return E("method_domain_invalid", "参考视频只能携带对应的执行合同")
		}
		return v.ReferenceVideo.Validate()
	case "research-writing":
		if v.Research == nil || v.Story != nil || v.Character != nil || v.ProductVisual != nil || v.Narration != nil || v.ReferenceVideo != nil || v.SeriesAdaptation != nil {
			return E("method_domain_invalid", "资料写作只接受一份对应执行合同")
		}
		return v.Research.Validate()
	case "series-adaptation":
		if v.SeriesAdaptation == nil || v.Story != nil || v.Character != nil || v.ProductVisual != nil || v.Narration != nil || v.Comic != nil || v.ReferenceVideo != nil || v.Research != nil {
			return E("method_domain_invalid", "系列适配只接受一份对应执行合同")
		}
		return v.SeriesAdaptation.Validate()
	default:
		return E("method_domain_invalid", "未实现的领域执行类型")
	}
}
func (v *MethodDomainExecutionV1) UnmarshalJSON(raw []byte) error {
	var kind struct {
		Kind string `json:"kind"`
	}
	if e := json.Unmarshal(raw, &kind); e != nil {
		return e
	}
	keys := []string{"schemaVersion", "kind"}
	switch kind.Kind {
	case "interview-program":
		keys = append(keys, "interview")
	case "long-video-recut":
		keys = append(keys, "longVideo")
	case "comic-structure":
		keys = append(keys, "comic")
	case "story-short":
		keys = append(keys, "story")
	case "character-package":
		keys = append(keys, "character")
	case "product-visual":
		keys = append(keys, "productVisual")
	case "narration-caption":
		keys = append(keys, "narration")
	case "reference-video":
		keys = append(keys, "referenceVideo")
	case "research-writing":
		keys = append(keys, "research")
	case "series-adaptation":
		keys = append(keys, "seriesAdaptation")
	default:
		return E("method_domain_invalid", "未实现的领域执行类型")
	}
	type plain MethodDomainExecutionV1
	var p plain
	if e := DecodeTextRevisionObjectStrict(raw, &p, keys, nil); e != nil {
		return e
	}
	*v = MethodDomainExecutionV1(p)
	return v.Validate()
}
func (v MethodDomainExecutionV1) MarshalJSON() ([]byte, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	type plain MethodDomainExecutionV1
	return json.Marshal(plain(v))
}
