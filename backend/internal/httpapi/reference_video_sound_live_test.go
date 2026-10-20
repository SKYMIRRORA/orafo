package httpapi

import (
	"context"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"google.golang.org/protobuf/types/known/durationpb"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"orafo/internal/transcription"
	"os"
	"testing"
	"time"
)

func TestReferenceVideoSoundRealTemporalOriginalDispatch(t *testing.T) {
	if os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS") == "" {
		t.Skip("isolated Temporal required")
	}
	f := referenceHTTPFixtureAudio(t, true)
	f.execute(t, f.admit(t))
	r := referenceSoundRequest(f, t)
	rec := f.soundApply(t, f.soundPreview(t, r))
	if rec.State != "accepted" {
		t.Fatal(rec)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	ns := "reference-sound-" + domain.ID()
	nc, e := client.NewNamespaceClient(client.Options{HostPort: os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")})
	if e != nil {
		t.Fatal(e)
	}
	e = nc.Register(ctx, &workflowservice.RegisterNamespaceRequest{Namespace: ns, WorkflowExecutionRetentionPeriod: durationpb.New(24 * time.Hour)})
	nc.Close()
	if e != nil {
		t.Fatal(e)
	}
	tc, e := client.DialContext(ctx, client.Options{HostPort: os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS"), Namespace: ns})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	if e = transcription.Dispatch(ctx, f.store, tc); e != nil {
		t.Fatal(e)
	}
	asr := &referenceASRFixture{}
	w := worker.New(tc, transcription.TaskQueue, worker.Options{WorkerStopTimeout: time.Second})
	transcription.Register(w, f.store, f.s.Assets, asr)
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	defer tc.CancelWorkflow(context.Background(), "orafo-transcription-"+r.CommandID, "")
	if e = tc.GetWorkflow(ctx, "orafo-transcription-"+r.CommandID, "").Get(ctx, nil); e != nil {
		t.Fatal(e)
	}
	if e = transcription.Dispatch(ctx, f.store, tc); e != nil {
		t.Fatal(e)
	}
	var view harness.ReferenceVideoSoundViewV1
	f.call(t, "GET", f.path()+"/sounds"+f.query(), nil, &view)
	if len(view.Jobs) != 1 || view.Jobs[0].State != "ready" || asr.calls.Load() != 1 {
		t.Fatal(view, asr.calls.Load())
	}
	referenceWire(t, "sound-temporal-ready", view)
}
