package domain

import (
	"encoding/json"
	"github.com/google/uuid"
	"sort"
)

type SeriesTextSourceUnitV1 struct {
	Unit       SeriesTextUnitV1   `json:"unit"`
	AnchorKind string             `json:"anchorKind"`
	AnchorID   string             `json:"anchorId"`
	Range      *SeriesTimeRangeV1 `json:"range,omitempty"`
}
type SeriesVariantIdentityV1 struct {
	Key               string `json:"key"`
	OutputEntityID    string `json:"outputEntityId"`
	EditProjectID     string `json:"editProjectId"`
	RenderOperationID string `json:"renderOperationId"`
}
type SeriesAdaptationInitialPlanV1 struct {
	SchemaVersion int                       `json:"schemaVersion"`
	Kind          string                    `json:"kind"`
	InvocationID  string                    `json:"invocationId"`
	Input         SeriesAdaptationInputV1   `json:"input"`
	Master        SeriesFrozenMasterV1      `json:"master"`
	MasterDigest  string                    `json:"masterDigest"`
	MatrixDigest  string                    `json:"matrixDigest"`
	TextUnits     []SeriesTextSourceUnitV1  `json:"textUnits"`
	Variants      []SeriesVariantIdentityV1 `json:"variants"`
	Stages        []SeriesAdaptationStageV1 `json:"stages"`
	MaxConcurrent int                       `json:"maxConcurrent"`
	Digest        string                    `json:"digest"`
}

func SeriesAdaptationDerivedIDV1(parent, purpose, key string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo/series-adaptation/v1/"+parent+"/"+purpose+"/"+key)).String()
}
func SeriesMasterTextUnitsV1(master SeriesFrozenMasterV1) ([]SeriesTextSourceUnitV1, error) {
	out := []SeriesTextSourceUnitV1{}
	if _, e := SeriesMasterDigestV1(master); e != nil {
		return out, e
	}
	if master.Selection.Kind == "media" {
		return SeriesMediaTextUnitsV1(*master.Selection.Media, master.MediaTranscript)
	}
	if d := master.Design; d != nil {
		for _, l := range d.Properties.Elements {
			if l.Type != "text" {
				continue
			}
			u := SeriesTextUnitV1{ID: l.ID, Revision: d.Revision, Text: l.Text, TextSHA256: ScriptHash(l.Text)}
			if e := u.Validate(); e != nil {
				return nil, e
			}
			out = append(out, SeriesTextSourceUnitV1{Unit: u, AnchorKind: "editable-layer", AnchorID: l.ID})
		}
	}
	if p := master.Program; p != nil {
		r := master.Selection.Program.Range
		for _, c := range p.Editable.Captions {
			text := String(c, "text")
			if text == "" {
				continue
			}
			start, end, tb := int64(Number(c, "startTick")), int64(Number(c, "endTick")), int64(Number(c, "timebase"))
			if tb != 1000 || start < 0 || end <= start {
				return nil, seriesInvalid("原字幕的实际时间基准无效")
			}
			if end <= r.StartTick || start >= r.EndTick {
				continue
			}
			id := String(c, "id")
			rev := int64(Number(c, "revision"))
			if rev < 1 {
				return nil, seriesInvalid("原字幕缺少固定修订")
			}
			u := SeriesTextUnitV1{ID: id, Revision: rev, Text: text, TextSHA256: ScriptHash(text)}
			if e := u.Validate(); e != nil {
				return nil, e
			}
			out = append(out, SeriesTextSourceUnitV1{Unit: u, AnchorKind: "caption", AnchorID: id, Range: &SeriesTimeRangeV1{StartTick: max(start, r.StartTick), EndTick: min(end, r.EndTick), Timebase: 1000}})
		}
	}
	if len(out) > 480 {
		return nil, seriesInvalid("原文字超过本次完整处理范围；不会截断")
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Range != nil && b.Range != nil && a.Range.StartTick != b.Range.StartTick {
			return a.Range.StartTick < b.Range.StartTick
		}
		return a.Unit.ID < b.Unit.ID
	})
	seen := map[string]bool{}
	for _, u := range out {
		if seen[u.Unit.ID] {
			return nil, seriesInvalid("原文字身份重复")
		}
		seen[u.Unit.ID] = true
	}
	return out, nil
}
func CompileSeriesAdaptationInitialPlanV1(id string, input SeriesAdaptationInputV1, master SeriesFrozenMasterV1, concurrent int) (SeriesAdaptationInitialPlanV1, error) {
	var out SeriesAdaptationInitialPlanV1
	if !ValidProjectRecipeID(id) || concurrent < 1 || concurrent > 4 {
		return out, seriesInvalid("本次制作身份与并行范围无效")
	}
	if e := input.Validate(); e != nil {
		return out, e
	}
	digest, e := SeriesMasterDigestV1(master)
	if e != nil {
		return out, e
	}
	a, _ := json.Marshal(input.Source)
	b, _ := json.Marshal(master.Selection)
	if string(a) != string(b) {
		return out, seriesInvalid("已核对原件与本次输入不同")
	}
	units, e := SeriesMasterTextUnitsV1(master)
	if e != nil {
		return out, e
	}
	matrix, e := json.Marshal(input.Variants)
	if e != nil {
		return out, e
	}
	out = SeriesAdaptationInitialPlanV1{SchemaVersion: 1, Kind: "series-adaptation-plan", InvocationID: id, Input: input, Master: master, MasterDigest: digest, MatrixDigest: ScriptHash(string(matrix)), TextUnits: units, Variants: []SeriesVariantIdentityV1{}, Stages: SeriesAdaptationStagesV1(), MaxConcurrent: concurrent}
	if _, e = SeriesPlanFontsV1(out); e != nil {
		return SeriesAdaptationInitialPlanV1{}, e
	}
	for _, v := range input.Variants {
		out.Variants = append(out.Variants, SeriesVariantIdentityV1{Key: v.Key, OutputEntityID: SeriesAdaptationDerivedIDV1(id, "output-entity", v.Key), EditProjectID: SeriesAdaptationDerivedIDV1(id, "editable-project", v.Key), RenderOperationID: SeriesAdaptationDerivedIDV1(id, "first-render", v.Key)})
	}
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	out.Digest = ScriptHash(string(raw))
	raw, e = json.Marshal(out)
	if e != nil {
		return out, e
	}
	var cloned SeriesAdaptationInitialPlanV1
	e = json.Unmarshal(raw, &cloned)
	return cloned, e
}
