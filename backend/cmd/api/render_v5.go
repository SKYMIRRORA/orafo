package main

import (
	"context"
	"go.temporal.io/api/enums/v1"
	"orafo/internal/domain"
	"orafo/internal/httpapi"
	"time"
)

func configureRenderV5(api *httpapi.Server, queue audioDeliveryQueueProbe) {
	api.RenderV5Ready = func(ctx context.Context) error {
		return checkRenderV5Ready(ctx, queue, api.Media.Compiler.ProfileV5, time.Now)
	}
}
func checkRenderV5Ready(ctx context.Context, queue audioDeliveryQueueProbe, profile func(context.Context) (domain.RenderExecutionProfileV5, error), now func() time.Time) error {
	unavailable := func() error {
		return domain.E("capability_unavailable", "V5图片运动执行服务尚未就绪，请稍后核验原请求")
	}
	if queue == nil || profile == nil {
		return unavailable()
	}
	ctx, done := context.WithTimeout(ctx, 3*time.Second)
	defer done()
	for _, kind := range []enums.TaskQueueType{enums.TASK_QUEUE_TYPE_WORKFLOW, enums.TASK_QUEUE_TYPE_ACTIVITY} {
		r, e := queue.DescribeTaskQueue(ctx, "orafo-media-plan-v5", kind)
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
	if e != nil || p.ID != domain.RenderProfileIDV5 || p.RendererVersion != domain.RenderEngineVersionV5 || p.ProbeSchemaVersion != 5 || p.Digest != domain.RenderProfileDigestV5(p) || !domain.ValidSHA256(p.FFmpegBuildDigest) || !domain.ValidSHA256(p.FFprobeBuildDigest) || p.MotionSamplingPolicy != domain.PictureMotionSamplingPolicy || p.MotionExecutor != domain.PictureMotionExecutorV1 || p.MotionPixelPolicy != domain.PictureMotionPixelPolicyV1 || p.MaxMotionSamples != domain.MaxPictureMotionSamples || p.MaxMotionGraphBytes != domain.MaxPictureMotionGraphBytes {
		return unavailable()
	}
	return nil
}
