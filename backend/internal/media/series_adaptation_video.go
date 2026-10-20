package media

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type SeriesVideoCompilationV1 struct {
	SchemaVersion       int                 `json:"schemaVersion"`
	VariantPlanDigest   string              `json:"variantPlanDigest"`
	SourcePlanDigest    string              `json:"sourcePlanDigest"`
	ProtectionDigest    string              `json:"protectionDigest"`
	SourceProjectSHA256 string              `json:"sourceProjectSHA256"`
	Plan                domain.RenderPlanV3 `json:"plan"`
	CaptionMeasurements []CaptionLayout     `json:"captionMeasurements"`
	Digest              string              `json:"digest"`
}

// Every piece contains an explicit visual transform, so the minimum existing
// renderer is V3. This does not manufacture V5 motion or discard the original
// source time mapping. The same plan is used for the sample and delivered MP4.
func CompileSeriesVideoV1(ctx context.Context, plan domain.SeriesAdaptationInitialPlanV1, rules []domain.SeriesProtectionV1, draft domain.SeriesVariantDraftV1, compiler *PlanCompiler, resolve PlanResolver) (SeriesVideoCompilationV1, domain.Snapshot, domain.Row, error) {
	return CompileSeriesVideoWithDubbingV1(ctx, plan, rules, draft, nil, compiler, resolve)
}

func CompileSeriesVideoWithDubbingV1(ctx context.Context, plan domain.SeriesAdaptationInitialPlanV1, rules []domain.SeriesProtectionV1, draft domain.SeriesVariantDraftV1, dubbing *domain.SeriesDubbingSourceV1, compiler *PlanCompiler, resolve PlanResolver) (SeriesVideoCompilationV1, domain.Snapshot, domain.Row, error) {
	out := SeriesVideoCompilationV1{SchemaVersion: 1, CaptionMeasurements: []CaptionLayout{}}
	snapshot, audit, e := data.BuildSeriesVideoSourceProjectWithDubbingV1(plan, rules, draft, dubbing)
	if e != nil {
		return out, snapshot, audit, e
	}
	var spec domain.SeriesVariantSpecV1
	for _, v := range plan.Input.Variants {
		if v.Key == draft.VariantKey {
			spec = v
		}
	}
	bad := func(message string) (SeriesVideoCompilationV1, domain.Snapshot, domain.Row, error) {
		return out, snapshot, audit, domain.E("series_video_incomplete", message)
	}
	if compiler == nil || resolve == nil {
		return bad("固定视频执行器或实际原件读取未配置")
	}
	if len(snapshot.Captions) > 0 {
		style := draft.CaptionStyle
		if style == nil || !style.EnforceSafeArea || style.SafeLeftBP < spec.SafeArea.LeftBP || style.SafeRightBP < spec.SafeArea.RightBP || style.SafeTopBP < spec.SafeArea.TopBP || style.SafeBottomBP < spec.SafeArea.BottomBP || float64(style.FontSizeBP*min(spec.Width, spec.Height))/10000 < float64(spec.SafeArea.MinFontPixels) {
			return bad("字幕必须遵守本版安全区与最小字号，不能以缩小字号绕过")
		}
		for _, c := range snapshot.Captions {
			measured, e := RenderCaptionLayout(ctx, domain.String(c, "text"), int64(domain.Number(c, "startTick")), int64(domain.Number(c, "endTick")), style, spec.Width, spec.Height)
			if e != nil {
				return out, snapshot, audit, e
			}
			if !measured.CanRender {
				return bad("实际字幕字形超出本版边界，请调整换行或版式")
			}
			measured.PNG = ""
			out.CaptionMeasurements = append(out.CaptionMeasurements, measured)
		}
	}
	out.Plan, e = compiler.CompileV3(ctx, snapshot, Options{Mode: "final", Width: spec.Width, Height: spec.Height}, resolve)
	if e != nil {
		return out, snapshot, audit, e
	}
	if out.Plan.Output.ProgramDurationTick != spec.DurationMS || out.Plan.Output.OutputDurationTick != spec.DurationMS {
		return bad("实际成片时长不等于本版规格，请按25帧时间基准调整到40毫秒的整数倍")
	}
	check, e := domain.CheckSeriesVariantPlanV1(plan, rules, draft)
	if e != nil {
		return out, snapshot, audit, e
	}
	out.SourcePlanDigest = plan.Digest
	out.VariantPlanDigest = check.PlanDigest
	out.ProtectionDigest = check.ProtectionDigest
	raw, e := json.Marshal(snapshot)
	if e != nil {
		return out, snapshot, audit, e
	}
	out.SourceProjectSHA256 = domain.ScriptHash(string(raw))
	out.Digest = domain.RenderDigest(out)
	return out, snapshot, audit, nil
}
