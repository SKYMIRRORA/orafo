package media

import (
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"
)

func TestAudioDeliveryJobRoutesPreserveLegacy(t *testing.T) {
	for _, v := range []struct{ raw, q, w string }{
		{`{}`, TaskQueue, WorkflowName}, {`{"schemaVersion":2}`, PlanTaskQueue, PlanWorkflowName}, {`{"schemaVersion":3}`, PlanTaskQueueV3, PlanWorkflowNameV3}, {`{"schemaVersion":4}`, PlanTaskQueueV4, PlanWorkflowNameV4}, {`{"kind":"audio-render","schemaVersion":1,"mode":"final"}`, AudioDeliveryTaskQueueV1, AudioDeliveryWorkflowNameV1},
	} {
		q, w, e := ExportRoute([]byte(v.raw))
		if e != nil || q != v.q || w != v.w {
			t.Fatal(v, q, w, e)
		}
	}
	for _, raw := range []string{`{"kind":"audio-render","schemaVersion":4,"mode":"final"}`, `{"kind":"audio-render","schemaVersion":1}`, `{"kind":"audio-render","schemaVersion":1,"mode":"draft"}`, `{"kind":"unknown"}`, `{"kind":"audio-render"}`, `{"schemaVersion":1}`} {
		if _, _, e := ExportRoute([]byte(raw)); e == nil {
			t.Fatal("wrong route accepted", raw)
		}
	}
}
func audioJobReportFixtureV1(t *testing.T) (domain.AudioRenderPlanV1, AudioDeliveryReportV1) {
	s, p, f := audioDeliveryFixtureV1()
	plan := mustAudioDeliveryV1(t, s, p, f)
	value := func(v float64) *float64 { return &v }
	r := AudioDeliveryReportV1{Kind: "audio-delivery-report", SchemaVersion: 1, PlanDigest: plan.PlanDigest, SnapshotDigest: plan.Scope.SnapshotDigest, Profile: plan.ExecutionProfile, Output: PlanOutputProof{SHA256: strings.Repeat("e", 64), Size: plan.Output.AudioSampleCount*6 + 68, Codec: "pcm_s24le", Container: "wav"}, SampleRate: 48000, Channels: 2, ChannelLayout: "stereo", BitsPerSample: 24, IntendedSamples: plan.Output.AudioSampleCount, DecodedSamples: plan.Output.AudioSampleCount, DurationTick: plan.Output.ProgramDurationTick, Timebase: 1000, SourceStreams: []domain.Row{}, Loudness: AudioDeliveryLoudnessV1{Version: p.MeasurementVersion, State: "measured", IntegratedLUFS: value(-23), SamplePeakDBFS: value(-20), TruePeakDBTP: value(-20), IntegratedStatus: "measured", RangeStatus: "too-short", PeakStatus: "measured"}}
	for _, c := range plan.Audio.Contributors {
		r.SourceStreams = append(r.SourceStreams, domain.Row{"usageId": c.UsageID, "assetId": c.SourceAssetID, "streamIndex": c.StreamIndex, "muted": c.Muted, "gainLinear": c.GainLinear})
	}
	return plan, r
}
func TestAudioDeliveryJobReportStrictPublication(t *testing.T) {
	p, r := audioJobReportFixtureV1(t)
	raw, _ := json.Marshal(r)
	if e := data.ValidateAudioDeliveryReportV1(p, raw, r.Output.SHA256, r.Output.Size); e != nil {
		t.Fatal(e)
	}
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(raw, &keys)
	for k := range keys {
		t.Run("missing-"+k, func(t *testing.T) {
			var v map[string]json.RawMessage
			_ = json.Unmarshal(raw, &v)
			delete(v, k)
			b, _ := json.Marshal(v)
			if data.ValidateAudioDeliveryReportV1(p, b, r.Output.SHA256, r.Output.Size) == nil {
				t.Fatal("incomplete report accepted")
			}
		})
	}
	for _, change := range []domain.Row{{"decodedSamples": 48000}, {"sourceStreams": []any{}}, {"profile": domain.Row{}}, {"snapshotDigest": strings.Repeat("f", 64)}, {"extra": true}, {"paddingSamples": 1}, {"channelLayout": "mono"}} {
		var v domain.Row
		_ = json.Unmarshal(raw, &v)
		for k, x := range change {
			v[k] = x
		}
		b, _ := json.Marshal(v)
		if data.ValidateAudioDeliveryReportV1(p, b, r.Output.SHA256, r.Output.Size) == nil {
			t.Fatal("forged report accepted", change)
		}
	}
	for _, state := range []string{"silent", "below-gate"} {
		v := r
		v.Loudness.IntegratedLUFS = nil
		v.Loudness.IntegratedStatus = state
		v.Loudness.State = state
		if state == "silent" {
			v.Loudness.SamplePeakDBFS = nil
			v.Loudness.TruePeakDBTP = nil
			v.Loudness.PeakStatus = "silent"
			v.Loudness.RangeStatus = "silent"
		}
		b, _ := json.Marshal(v)
		if e := data.ValidateAudioDeliveryReportV1(p, b, r.Output.SHA256, r.Output.Size); e != nil {
			t.Fatal(state, e)
		}
	}
}
func TestAudioDeliveryJobWorkflowRetriesHaveDistinctFencedIDs(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetWorkerOptions(worker.Options{DeadlockDetectionTimeout: 10 * time.Second})
	execute := func(context.Context, string, string) error { return nil }
	finalize := func(context.Context, string, string, string, string) error { return nil }
	env.RegisterActivityWithOptions(execute, activity.RegisterOptions{Name: audioDeliveryActivityV1})
	env.RegisterActivityWithOptions(finalize, activity.RegisterOptions{Name: audioDeliveryFinalizeV1})
	attempts := []string{}
	env.OnActivity(audioDeliveryActivityV1, mock.Anything, mock.Anything, mock.Anything).Return(func(_ context.Context, _, attempt string) error {
		attempts = append(attempts, attempt)
		return errors.New("transient storage error")
	})
	env.OnActivity(audioDeliveryFinalizeV1, mock.Anything, mock.Anything, mock.Anything, "failed", mock.Anything).Return(func(_ context.Context, _, attempt, _, _ string) error {
		if len(attempts) != 3 || attempt != attempts[2] {
			t.Fatal("wrong failure fence", attempts, attempt)
		}
		return nil
	})
	env.ExecuteWorkflow(AudioDeliveryWorkflowV1, domain.ID())
	if env.GetWorkflowError() == nil || len(attempts) != 3 {
		t.Fatalf("missing retries: attempts=%v workflow=%v", attempts, env.GetWorkflowError())
	}
	seen := map[string]bool{}
	for _, a := range attempts {
		if !domain.ValidID(a) || seen[a] {
			t.Fatal("retry attempt reused", attempts)
		}
		seen[a] = true
	}
	env.AssertExpectations(t)
}
func TestAudioDeliveryJobWorkflowInvalidDoesNotRetry(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.SetWorkerOptions(worker.Options{DeadlockDetectionTimeout: 10 * time.Second})
	execute := func(context.Context, string, string) error { return nil }
	finalize := func(context.Context, string, string, string, string) error { return nil }
	env.RegisterActivityWithOptions(execute, activity.RegisterOptions{Name: audioDeliveryActivityV1})
	env.RegisterActivityWithOptions(finalize, activity.RegisterOptions{Name: audioDeliveryFinalizeV1})
	env.OnActivity(audioDeliveryActivityV1, mock.Anything, mock.Anything, mock.Anything).Return(temporal.NewNonRetryableApplicationError("bad accepted identity", "AudioInvalid", nil)).Once()
	env.OnActivity(audioDeliveryFinalizeV1, mock.Anything, mock.Anything, mock.Anything, "failed", mock.Anything).Return(nil).Once()
	env.ExecuteWorkflow(AudioDeliveryWorkflowV1, domain.ID())
	if env.GetWorkflowError() == nil {
		t.Fatal("invalid job succeeded")
	}
	env.AssertExpectations(t)
}
