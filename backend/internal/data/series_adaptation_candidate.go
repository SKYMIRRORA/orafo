package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"math/big"
	"orafo/internal/domain"
)

// The persisted generation is the provenance bridge; a caller cannot supply a
// random existing Take and label it a rendered version of this master.
func VerifySeriesBoardCandidateTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, parent, variant, target, planDigest string, c domain.SeriesBoardCandidateV1) error {
	if e := c.Validate(); e != nil {
		return e
	}
	var raw, pin []byte
	var operation, state, runState, kind string
	e := tx.QueryRow(ctx, `SELECT g.operation_id::text,g.state,g.result,g.pin,r.state,g.kind FROM series_adaptation_generations g JOIN runtime_runs r ON r.id=g.run_id WHERE g.invocation_id=$1 AND g.variant_key=$2 AND g.run_id=$3 AND g.kind IN('board','video')`, parent, variant, c.RunID).Scan(&operation, &state, &raw, &pin, &runState, &kind)
	if e != nil {
		return e
	}
	var fixed struct {
		Digest              string              `json:"digest"`
		VariantPlanDigest   string              `json:"variantPlanDigest"`
		Width               int                 `json:"width"`
		Height              int                 `json:"height"`
		SourceProjectSHA256 string              `json:"sourceProjectSHA256"`
		RenderPlan          domain.RenderPlanV3 `json:"renderPlan"`
	}
	if state != "delivered" || runState != "succeeded" || !sameTextRevisionJSON(raw, marshalJSON(c)) || json.Unmarshal(pin, &fixed) != nil || fixed.Digest != c.PreviewDigest || fixed.VariantPlanDigest != planDigest || fixed.SourceProjectSHA256 != c.SourceProjectSHA256 || fixed.Width != c.Width || fixed.Height != c.Height || c.RunID != domain.SeriesAdaptationDerivedIDV1(operation, "run", kind) || (kind == "video") != (c.Video != nil) {
		return seriesStepConflict("原图像候选与本版固定制作不一致")
	}
	if c.Video != nil && (domain.ValidateRenderPlanIdentityV3(fixed.RenderPlan) != nil || c.Video.PlanDigest != fixed.RenderPlan.PlanDigest || c.Video.DurationMS != fixed.RenderPlan.Output.OutputDurationTick || c.Video.FrameCount != fixed.RenderPlan.Output.FrameCount || c.Video.AudioSampleCount != fixed.RenderPlan.Output.AudioSampleCount) {
		return seriesStepConflict("原视频完整执行事实已改变")
	}
	var asset string
	var provenance []byte
	e = tx.QueryRow(ctx, `SELECT asset_id::text,provenance FROM takes WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND entity_id=$5`, c.TakeID, p.WorkspaceID, project, branch, target).Scan(&asset, &provenance)
	if e != nil {
		return e
	}
	var origin domain.Row
	if asset != c.AssetID || json.Unmarshal(provenance, &origin) != nil || domain.String(origin, "operationId") != c.RunID+"-series-"+kind+"-v1" {
		return seriesStepConflict("原候选不能换用其他图像")
	}
	actual, e := seriesReadAsset(ctx, tx, p, project, asset)
	if e != nil {
		return e
	}
	mime := "image/png"
	if kind == "video" {
		mime = "video/mp4"
	}
	if actual.SHA256 != c.SHA256 || actual.Size != c.Bytes || actual.MIMEType != mime {
		return seriesStepConflict("原候选登记资料已变化")
	}
	verifiers, _ := ctx.Value(seriesSourceVerifierKey{}).(seriesSourceVerifiers)
	if verifiers.asset == nil {
		return domain.E("series_source_unavailable", "实际原件核验尚不可用")
	}
	proof, e := verifiers.asset(ctx, p, actual)
	if e != nil {
		return e
	}
	if proof.AssetSHA256 != c.SHA256 || proof.Size != c.Bytes {
		return seriesStepConflict("原候选实际图像字节无法核验")
	}
	if kind == "board" {
		if proof.Image == nil || !proof.Image.Static || proof.Image.Format != "png" || proof.Image.Width != c.Width || proof.Image.Height != c.Height || proof.Image.Orientation != 1 {
			return seriesStepConflict("原图像实际尺寸无法核验")
		}
	} else {
		video, audio := 0, 0
		for _, stream := range proof.Streams {
			switch stream.Type {
			case "video":
				video++
				if stream.Timebase.Denominator <= 0 || stream.Timebase.Numerator <= 0 || stream.DurationPTS <= 0 {
					return seriesStepConflict("实际视频时间基准无效")
				}
				duration := new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(stream.DurationPTS), big.NewInt(stream.Timebase.Numerator)), big.NewInt(stream.Timebase.Denominator))
				if stream.Codec != "h264" || stream.Width != c.Width || stream.Height != c.Height || duration.Cmp(new(big.Rat).SetFrac(big.NewInt(c.Video.DurationMS), big.NewInt(1000))) != 0 {
					return seriesStepConflict("实际视频尺寸或完整时长与原候选不一致")
				}
			case "audio":
				audio++
				if stream.Codec != "aac" || stream.SampleRate != 48000 || stream.Channels != 2 {
					return seriesStepConflict("实际音轨与原固定输出不一致")
				}
			}
		}
		if video != 1 || audio != 1 || proof.Image != nil {
			return seriesStepConflict("实际视频原件流集合不一致")
		}
	}
	return nil
}
