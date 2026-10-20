package main

import (
	"context"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/workflowservice/v1"
	"orafo/internal/domain"
	"orafo/internal/httpapi"
	"orafo/internal/media"
)

type audioDeliveryQueueProbe interface {
	DescribeTaskQueue(context.Context, string, enums.TaskQueueType) (*workflowservice.DescribeTaskQueueResponse, error)
}

func configureAudioDelivery(api *httpapi.Server, queue audioDeliveryQueueProbe) {
	api.AudioDeliveryReady = func(ctx context.Context) error {
		return checkAudioDeliveryReady(ctx, queue, media.AudioDeliveryProfileV1, time.Now)
	}
}

// A reachable Temporal server does not imply a worker is polling this queue.
// Require current workflow and activity pollers, then verify local tools that
// compile the exact profile accepted by the worker's execution fence.
func checkAudioDeliveryReady(ctx context.Context, queue audioDeliveryQueueProbe, profile func(context.Context) (domain.AudioRenderProfile, error), now func() time.Time) error {
	unavailable := func() error {
		return domain.E("capability_unavailable", "音频成品执行服务尚未就绪，请稍后重试原请求")
	}
	if queue == nil || profile == nil {
		return unavailable()
	}
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for _, kind := range []enums.TaskQueueType{enums.TASK_QUEUE_TYPE_WORKFLOW, enums.TASK_QUEUE_TYPE_ACTIVITY} {
		response, e := queue.DescribeTaskQueue(probe, media.AudioDeliveryTaskQueueV1, kind)
		if e != nil || response == nil {
			return unavailable()
		}
		fresh := false
		for _, poller := range response.Pollers {
			if poller == nil || poller.Identity == "" || poller.LastAccessTime == nil || poller.LastAccessTime.CheckValid() != nil {
				continue
			}
			age := now().Sub(poller.LastAccessTime.AsTime())
			fresh = fresh || age >= -5*time.Second && age <= 90*time.Second
		}
		if !fresh {
			return unavailable()
		}
	}
	actual, e := profile(ctx)
	if e != nil || domain.ValidateAudioRenderProfileV1(actual) != nil {
		return unavailable()
	}
	return nil
}
