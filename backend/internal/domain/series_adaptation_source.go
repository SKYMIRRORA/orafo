package domain

import "encoding/json"

type SeriesTimeRangeV1 struct {
	StartTick int64 `json:"startTick"`
	EndTick   int64 `json:"endTick"`
	Timebase  int64 `json:"timebase"`
}

func (v *SeriesTimeRangeV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesTimeRangeV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"startTick", "endTick", "timebase"}, nil); e != nil {
		return e
	}
	*v = SeriesTimeRangeV1(p)
	return seriesSourceRange(*v)
}

// Selections are requests, not evidence that an asset exists or is authorized.
// The server resolver must bind actual bytes and the original saved version.
type SeriesProgramSelectionV1 struct {
	RenderID   string            `json:"renderId"`
	PlanDigest string            `json:"planDigest"`
	Range      SeriesTimeRangeV1 `json:"range"`
}
type SeriesDesignSelectionV1 struct {
	EntityID       string `json:"entityId"`
	Revision       int64  `json:"revision"`
	DocumentSHA256 string `json:"documentSHA256"`
}
type SeriesMediaSelectionV1 struct {
	EntityID       string                      `json:"entityId"`
	EntityRevision int64                       `json:"entityRevision"`
	TakeID         string                      `json:"takeId"`
	TakeRevision   int64                       `json:"takeRevision"`
	AssetID        string                      `json:"assetId"`
	SHA256         string                      `json:"sha256"`
	Range          SeriesTimeRangeV1           `json:"range"`
	Text           *SeriesMediaTextSelectionV1 `json:"text,omitempty"`
}
type SeriesMasterSelectionV1 struct {
	Kind    string                    `json:"kind"`
	Program *SeriesProgramSelectionV1 `json:"program,omitempty"`
	Design  *SeriesDesignSelectionV1  `json:"design,omitempty"`
	Media   *SeriesMediaSelectionV1   `json:"media,omitempty"`
}

func (v SeriesMasterSelectionV1) Validate() error {
	switch v.Kind {
	case "program":
		if v.Program == nil || v.Design != nil || v.Media != nil || !ValidProjectRecipeID(v.Program.RenderID) || !ValidSHA256(v.Program.PlanDigest) {
			return seriesInvalid("请选择完整的已存成片版本")
		}
		return seriesSourceRange(v.Program.Range)
	case "design":
		if v.Design == nil || v.Program != nil || v.Media != nil || !ValidProjectRecipeID(v.Design.EntityID) || v.Design.Revision < 1 || !ValidSHA256(v.Design.DocumentSHA256) {
			return seriesInvalid("请选择完整的可编辑设计版本")
		}
		return nil
	case "media":
		if v.Media == nil || v.Program != nil || v.Design != nil {
			return seriesInvalid("请选择唯一固定主作品")
		}
		m := v.Media
		if m.Text != nil {
			if e := m.Text.Validate(); e != nil {
				return e
			}
		}
		if !ValidProjectRecipeID(m.EntityID) || m.EntityRevision < 1 || !ValidProjectRecipeID(m.TakeID) || m.TakeRevision < 1 || !ValidProjectRecipeID(m.AssetID) || !ValidSHA256(m.SHA256) {
			return seriesInvalid("原媒体身份与实际资产不完整")
		}
		return seriesSourceRange(m.Range)
	default:
		return seriesInvalid("不支持此主作品来源")
	}
}
func seriesSourceRange(r SeriesTimeRangeV1) error {
	if r.Timebase != 1000 || r.StartTick < 0 || r.EndTick <= r.StartTick || r.EndTick-r.StartTick > SeriesAdaptationMaxMillisecondsV1 {
		return seriesInvalid("请明确本次原件范围，最多500秒；不会自动截取")
	}
	return nil
}
func (v *SeriesMasterSelectionV1) UnmarshalJSON(raw []byte) error {
	var k struct {
		Kind string `json:"kind"`
	}
	if e := json.Unmarshal(raw, &k); e != nil {
		return e
	}
	keys := []string{"kind"}
	switch k.Kind {
	case "program", "design", "media":
		keys = append(keys, k.Kind)
	default:
		return seriesInvalid("不支持此主作品来源")
	}
	type plain SeriesMasterSelectionV1
	var p plain
	if e := seriesJSON(raw, &p, keys, nil); e != nil {
		return e
	}
	*v = SeriesMasterSelectionV1(p)
	return v.Validate()
}
func (v *SeriesProgramSelectionV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesProgramSelectionV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"renderId", "planDigest", "range"}, nil); e != nil {
		return e
	}
	*v = SeriesProgramSelectionV1(p)
	return seriesSourceRange(v.Range)
}
func (v *SeriesDesignSelectionV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesDesignSelectionV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"entityId", "revision", "documentSHA256"}, nil); e != nil {
		return e
	}
	*v = SeriesDesignSelectionV1(p)
	return nil
}
func (v *SeriesMediaSelectionV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesMediaSelectionV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"entityId", "entityRevision", "takeId", "takeRevision", "assetId", "sha256", "range"}, []string{"text"}); e != nil {
		return e
	}
	*v = SeriesMediaSelectionV1(p)
	return seriesSourceRange(v.Range)
}
