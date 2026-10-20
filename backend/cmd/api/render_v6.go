package main

import (
	"context"
	"go.temporal.io/api/enums/v1"
	"orafo/internal/domain"
	"orafo/internal/httpapi"
	"time"
)

func configureRenderV6(api *httpapi.Server, queue audioDeliveryQueueProbe) {
	api.RenderV6Ready = func(ctx context.Context) error {
		return checkRenderV6Ready(ctx, queue, api.Media.Compiler.ProfileV6, time.Now)
	}
}
func checkRenderV6Ready(ctx context.Context, queue audioDeliveryQueueProbe, profile func(context.Context) (domain.RenderExecutionProfileV6, error), now func() time.Time) error {
	unavailable := func() error {
		return domain.E("capability_unavailable", "V6动态包装执行服务尚未就绪，请稍后核验原请求")
	}
	if queue == nil || profile == nil {
		return unavailable()
	}
	ctx, done := context.WithTimeout(ctx, 3*time.Second)
	defer done()
	for _, kind := range []enums.TaskQueueType{enums.TASK_QUEUE_TYPE_WORKFLOW, enums.TASK_QUEUE_TYPE_ACTIVITY} {
		r, e := queue.DescribeTaskQueue(ctx, "orafo-media-plan-v6", kind)
		if e != nil || r == nil {
			return unavailable()
		}
		fresh := false
		for _, p := range r.Pollers {
			if p == nil || p.Identity == "" || p.LastAccessTime == nil || p.LastAccessTime.CheckValid() != nil {
				continue
			}
			age := now().Sub(p.LastAccessTime.AsTime())
			fresh = fresh || age >= -5*time.Second && age <= 90*time.Second
		}
		if !fresh {
			return unavailable()
		}
	}
	p, e := profile(ctx)
	if e != nil || p.ID != domain.RenderProfileIDV6 || p.RendererVersion != domain.RenderEngineVersionV6 || p.ProbeSchemaVersion != 6 || p.Digest != domain.RenderProfileDigestV6(p) || !domain.ValidSHA256(p.FFmpegBuildDigest) || !domain.ValidSHA256(p.FFprobeBuildDigest) || p.MotionSamplingPolicy != domain.PictureMotionSamplingPolicy || p.MotionExecutor != domain.PictureMotionExecutorV1 || p.MotionPixelPolicy != domain.PictureMotionPixelPolicyV1 || p.MaxMotionSamples != domain.MaxPictureMotionSamples || p.MaxMotionGraphBytes != domain.MaxPictureMotionGraphBytes || p.GraphicMotionModel != domain.GraphicMotionModelV1 || p.GraphicPixelPolicy != domain.GraphicPixelPolicyV6 || !domain.ValidSHA256(p.GraphicCanvas.Digest) || !domain.ValidSHA256(p.GraphicCanvas.BaseProfileDigest) {
		return unavailable()
	}
	return nil
}
