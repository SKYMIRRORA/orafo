package domain

import (
	"bytes"
	"encoding/json"
)

const (
	MaxPictureMotionDurationTick int64 = 3600000
	MaxPictureMotionSamples      int64 = 100000
	MaxPictureMotionGraphBytes   int64 = 32 * 1024 * 1024
	PictureMotionInterpolation         = "linear-bp-v1"
	PictureMotionSamplingPolicy        = "global-25fps-bp-half-up-v1"
)

// ValidatePictureMotionBudget is applied to the whole accepted plan, not per
// source asset or separately per usage. graphBytes includes the derived graph.
func ValidatePictureMotionBudget(sampleCount, graphBytes int64) error {
	if sampleCount < 0 || graphBytes < 0 {
		return pictureMotionInvalid()
	}
	for _, item := range []struct {
		name          string
		actual, limit int64
	}{{"motionSamples", sampleCount, MaxPictureMotionSamples}, {"filterGraphBytes", graphBytes, MaxPictureMotionGraphBytes}} {
		if item.actual > item.limit {
			err := E("picture_motion_budget_exceeded", "本次图片运动超过首批采样或执行图预算，请减少运动使用位置或缩短运动片段")
			err.Details = Row{"budget": item.name, "actual": item.actual, "limit": item.limit}
			return err
		}
	}
	return nil
}

// ClipPictureMotion stores the original motion and the retained usage window.
// The start position and scale are owned only by ClipVisual, never copied here.
type ClipPictureMotion struct {
	Version           int                  `json:"version"`
	Timebase          int                  `json:"timebase"`
	Interpolation     string               `json:"interpolation"`
	BasisDurationTick int64                `json:"basisDurationTick"`
	OffsetTick        int64                `json:"offsetTick"`
	End               ClipPictureMotionEnd `json:"end"`
}

type ClipPictureMotionEnd struct {
	Position ClipVisualPosition `json:"position"`
	ScaleBP  int                `json:"scaleBP"`
}

func pictureMotionInvalid() error {
	return E("picture_motion_invalid", "图片运动需要完整的版本化对象、整数两端参数和有效原运动区间")
}

// ClipPictureMotionFrom rejects incomplete/unknown/nested-null fields. A
// same-position motion remains explicit intent; it is not rewritten to null.
func ClipPictureMotionFrom(value any) (*ClipPictureMotion, error) {
	if value == nil {
		return nil, nil
	}
	b, err := json.Marshal(value)
	if err != nil {
		return nil, pictureMotionInvalid()
	}
	if bytes.Equal(b, []byte("null")) {
		return nil, nil
	}
	fields := func(raw []byte, names ...string) (map[string]json.RawMessage, error) {
		var v map[string]json.RawMessage
		if json.Unmarshal(raw, &v) != nil || v == nil || len(v) != len(names) {
			return nil, pictureMotionInvalid()
		}
		for _, name := range names {
			field, ok := v[name]
			if !ok || bytes.Equal(bytes.TrimSpace(field), []byte("null")) {
				return nil, pictureMotionInvalid()
			}
		}
		return v, nil
	}
	f, err := fields(b, "version", "timebase", "interpolation", "basisDurationTick", "offsetTick", "end")
	if err != nil {
		return nil, err
	}
	e, err := fields(f["end"], "position", "scaleBP")
	if err != nil {
		return nil, err
	}
	if _, err = fields(e["position"], "xBP", "yBP"); err != nil {
		return nil, err
	}
	var v ClipPictureMotion
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || v.Validate() != nil {
		return nil, pictureMotionInvalid()
	}
	return &v, nil
}

func (v ClipPictureMotion) Validate() error {
	if v.Version != 1 || v.Timebase != 1000 || v.Interpolation != PictureMotionInterpolation || v.BasisDurationTick < 1 || v.BasisDurationTick > MaxPictureMotionDurationTick || v.OffsetTick < 0 || v.OffsetTick >= v.BasisDurationTick || v.End.Position.XBP < -10000 || v.End.Position.XBP > 10000 || v.End.Position.YBP < -10000 || v.End.Position.YBP > 10000 || v.End.ScaleBP < 2500 || v.End.ScaleBP > 40000 {
		return pictureMotionInvalid()
	}
	return nil
}

func ValidateClipPictureMotion(v *ClipPictureMotion, visual *ClipVisual, duration int64) error {
	if v == nil {
		return nil
	}
	if err := v.Validate(); err != nil {
		return err
	}
	if visual == nil {
		return E("picture_motion_visual_required", "图片运动需要显式画面设置，起点不能来自旧不透明补边")
	}
	if err := visual.Validate(); err != nil {
		return err
	}
	return validatePictureMotionWindow(v, duration)
}

func validatePictureMotionWindow(v *ClipPictureMotion, duration int64) error {
	if err := v.Validate(); err != nil {
		return err
	}
	if duration < 1 || duration > v.BasisDurationTick-v.OffsetTick {
		return E("picture_motion_window_invalid", "图片运动保留窗口必须完整位于原运动区间内")
	}
	return nil
}

// TrimClipPictureMotion cannot extend even within unused original-basis time.
// oldDuration is needed to distinguish a legal inner trim from such extension.
func TrimClipPictureMotion(v *ClipPictureMotion, oldDuration, trimStart, duration int64) (*ClipPictureMotion, error) {
	if v == nil {
		return nil, nil
	}
	if err := validatePictureMotionWindow(v, oldDuration); err != nil {
		return nil, err
	}
	if trimStart < 0 || duration < 1 || trimStart > oldDuration || duration > oldDuration-trimStart {
		return nil, E("picture_motion_extend_required", "先清除运动或显式重设两端，再延长片段")
	}
	out := *v
	out.OffsetTick += trimStart
	if err := validatePictureMotionWindow(&out, duration); err != nil {
		return nil, err
	}
	return &out, nil
}

// ValidateClipPictureMotionUse verifies metadata intent only. Actual original
// SHA, image codec, orientation, SAR and raster budgets belong to media probing.
func ValidateClipPictureMotionUse(v *ClipPictureMotion, visual *ClipVisual, kind, trackKind, mime string, duration, timebase, sourceTimebase int64, unitRate bool) error {
	if v == nil {
		return nil
	}
	if err := ValidateClipPictureMotion(v, visual, duration); err != nil {
		return err
	}
	if kind != "media" || (trackKind != "video" && trackKind != "image") || (mime != "image/png" && mime != "image/jpeg") || timebase != 1000 || sourceTimebase != 1000 || !unitRate {
		return E("picture_motion_source_unsupported", "图片运动只支持画面轨上的原速PNG/JPEG图片与毫秒时基")
	}
	return nil
}

// ValidateClipPictureMotionForClip takes canonical Snapshot camelCase rows.
// It never authorizes an operation or probes source bytes.
func ValidateClipPictureMotionForClip(snapshot Snapshot, clip Row) error {
	motion, err := ClipPictureMotionFrom(clip["pictureMotion"])
	if err != nil || motion == nil {
		return err
	}
	visual, err := ClipVisualFrom(clip["visual"])
	if err != nil {
		return err
	}
	find := func(rows []Row, id string) (Row, bool) {
		var found Row
		count := 0
		for _, row := range rows {
			if id != "" && String(row, "id") == id {
				found, count = row, count+1
			}
		}
		return found, count == 1
	}
	track, trackOK := find(snapshot.Tracks, String(clip, "trackId"))
	take, takeOK := find(snapshot.Takes, String(clip, "takeId"))
	asset, assetOK := find(snapshot.Assets, String(take, "assetId"))
	if !trackOK || !takeOK || !assetOK || String(clip, "entityId") == "" || String(take, "entityId") != String(clip, "entityId") {
		return E("picture_motion_source_unsupported", "图片运动的轨道、使用位置、素材版本或原件关系无效")
	}
	values := map[string]int64{}
	for _, key := range []string{"startTick", "durationTick", "timebase", "sourceTimebase"} {
		value, ok := pictureMotionRowInteger(clip[key])
		if !ok {
			return E("picture_motion_window_invalid", "图片运动需要精确的片段时间")
		}
		values[key] = value
	}
	start, duration := values["startTick"], values["durationTick"]
	if start < 0 || duration < 1 || start > MaxPictureMotionDurationTick || duration > MaxPictureMotionDurationTick-start {
		return E("picture_motion_window_invalid", "图片运动片段必须位于一小时节目范围内")
	}
	// Canonical snapshots carry a rational object, not a scalar rate. Retain
	// JSON numbers exactly here so a tiny fractional numerator cannot become 1.
	rateBytes, rateErr := json.Marshal(clip["playbackRate"])
	var rate map[string]any
	decoder := json.NewDecoder(bytes.NewReader(rateBytes))
	decoder.UseNumber()
	decodeErr := decoder.Decode(&rate)
	numerator, numOK := pictureMotionRowInteger(rate["numerator"])
	denominator, denOK := pictureMotionRowInteger(rate["denominator"])
	unitRate := rateErr == nil && decodeErr == nil && len(rate) == 2 && numOK && denOK && numerator == 1 && denominator == 1
	return ValidateClipPictureMotionUse(motion, visual, String(clip, "kind"), String(track, "kind"), String(asset, "mimeType"), duration, values["timebase"], values["sourceTimebase"], unitRate)
}

func pictureMotionRowInteger(raw any) (int64, bool) {
	var value float64
	switch v := raw.(type) {
	case int:
		value = float64(v)
	case int64:
		value = float64(v)
	case float64:
		value = v
	case json.Number:
		// Do not round a retained JSON number such as 1001.00000000000001
		// through float64 and accidentally accept it as an integer tick.
		integer, err := v.Int64()
		if err != nil || integer < -9007199254740991 || integer > 9007199254740991 {
			return 0, false
		}
		return integer, true
	default:
		return 0, false
	}
	if !RenderSafeInteger(value) {
		return 0, false
	}
	return int64(value), true
}
