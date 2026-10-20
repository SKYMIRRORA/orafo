package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/taskqueue/v1"
	"go.temporal.io/api/workflowservice/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
	"orafo/internal/domain"
	"orafo/internal/media"
)

func TestRenderV5ReadinessRequiresBothRecentPollersAndProfile(t *testing.T) {
	now := time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC)
	valid := domain.RenderExecutionProfileV5{RenderExecutionProfile: domain.RenderExecutionProfile{ID: domain.RenderProfileIDV5, RendererVersion: domain.RenderEngineVersionV5, ProbeSchemaVersion: 5, FFmpegBuildDigest: strings.Repeat("a", 64), FFprobeBuildDigest: strings.Repeat("b", 64)}, MotionSamplingPolicy: domain.PictureMotionSamplingPolicy, MotionExecutor: domain.PictureMotionExecutorV1, MotionPixelPolicy: domain.PictureMotionPixelPolicyV1, MaxMotionSamples: domain.MaxPictureMotionSamples, MaxMotionGraphBytes: domain.MaxPictureMotionGraphBytes}
	valid.Digest = domain.RenderProfileDigestV5(valid)
	for _, scenario := range []string{"ready", "missing-client", "queue-down", "workflow-missing", "activity-missing", "stale", "future", "missing-identity", "bad-timestamp", "profile-down", "profile-invalid"} {
		t.Run(scenario, func(t *testing.T) {
			var calls []enums.TaskQueueType
			profileCalls := 0
			var queue audioDeliveryQueueProbe = audioQueueProbeFunc(func(ctx context.Context, queue string, kind enums.TaskQueueType) (*workflowservice.DescribeTaskQueueResponse, error) {
				if queue != media.PlanTaskQueueV5 {
					t.Fatal("probed a legacy queue", queue)
				}
				if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 3*time.Second {
					t.Fatal("queue probe is unbounded")
				}
				calls = append(calls, kind)
				if scenario == "queue-down" {
					return nil, errors.New("offline")
				}
				if scenario == "workflow-missing" && kind == enums.TASK_QUEUE_TYPE_WORKFLOW || scenario == "activity-missing" && kind == enums.TASK_QUEUE_TYPE_ACTIVITY {
					return &workflowservice.DescribeTaskQueueResponse{}, nil
				}
				poller := &taskqueue.PollerInfo{Identity: "audio-worker", LastAccessTime: timestamppb.New(now.Add(-time.Second))}
				switch scenario {
				case "stale":
					poller.LastAccessTime = timestamppb.New(now.Add(-91 * time.Second))
				case "future":
					poller.LastAccessTime = timestamppb.New(now.Add(6 * time.Second))
				case "missing-identity":
					poller.Identity = ""
				case "bad-timestamp":
					poller.LastAccessTime = &timestamppb.Timestamp{Seconds: 253402300800}
				}
				return &workflowservice.DescribeTaskQueueResponse{Pollers: []*taskqueue.PollerInfo{nil, poller}}, nil
			})
			if scenario == "missing-client" {
				queue = nil
			}
			profile := func(context.Context) (domain.RenderExecutionProfileV5, error) {
				profileCalls++
				if scenario == "profile-down" {
					return domain.RenderExecutionProfileV5{}, errors.New("offline")
				}
				if scenario == "profile-invalid" {
					return domain.RenderExecutionProfileV5{}, nil
				}
				return valid, nil
			}
			err := checkRenderV5Ready(context.Background(), queue, profile, func() time.Time { return now })
			if (err == nil) != (scenario == "ready") {
				t.Fatal("readiness", err)
			}
			if scenario == "ready" && (len(calls) != 2 || calls[0] != enums.TASK_QUEUE_TYPE_WORKFLOW || calls[1] != enums.TASK_QUEUE_TYPE_ACTIVITY || profileCalls != 1) {
				t.Fatal("incomplete runtime verification")
			}
			if strings.Contains(scenario, "missing") || scenario == "stale" || scenario == "future" || scenario == "queue-down" || scenario == "bad-timestamp" {
				if profileCalls != 0 {
					t.Fatal("profile called before queue was ready")
				}
			}
		})
	}
}
