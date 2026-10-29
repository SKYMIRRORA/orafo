package transcription

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type fakeASR struct {
	calls   atomic.Int32
	unknown bool
	after   func()
	input   gateway.TranscriptionInput
}

func (f *fakeASR) ValidateTranscription(gateway.TranscriptionInput) error { return nil }
func (f *fakeASR) TranscriptionModelIdentity() (string, string)           { return "audio.asr", "asr-1.0" }
func (f *fakeASR) Transcribe(_ context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	f.calls.Add(1)
	f.input = in
	if f.after != nil {
		f.after()
	}
	if f.unknown {
		return gateway.Transcript{}, &gateway.Error{Code: "PROVIDER_OUTCOME_UNKNOWN", Message: "fixture response lost", Certainty: "unknown_outcome"}
	}
	return gateway.Transcript{Text: "真实时间映射测试", Duration: 2, Speakers: 1, ProviderRequestID: "fake-adapter-receipt", Segments: []gateway.TranscriptSegment{{ID: 0, Start: .25, End: 1.5, Speaker: "speaker0", Text: "真实时间映射测试"}}}, nil
}
func setup(t *testing.T) (*Activities, Job) {
	t.Helper()
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("real PostgreSQL required")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "test_asr_" + domain.ID()[:8]
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	s := &data.Store{Pool: pool}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	if e = s.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	session, e := s.Setup(ctx, "ASR test owner", "test-password-123")
	if e != nil {
		t.Fatal(e)
	}
	pr, e := s.CreateProject(ctx, session.Principal, "ASR workflow fixture", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	a := &assets.Service{Store: s, Root: root}
	audio := filepath.Join(root, "source.wav")
	if b, e := exec.Command("ffmpeg", "-nostdin", "-y", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=4", "-ar", "16000", "-ac", "1", audio).CombinedOutput(); e != nil {
		t.Fatalf("actual WAV preparation %s %v", b, e)
	}
	file, e := os.Open(audio)
	if e != nil {
		t.Fatal(e)
	}
	asset, take, e := a.RegisterOperationInBranch(ctx, session.Principal, pr.ID, pr.BranchID, "", "fixture-operation", "source.wav", "audio/wav", file)
	file.Close()
	if e != nil {
		t.Fatal(e)
	}
	snap, e := s.Snapshot(ctx, session.Principal, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	entityRev := int64(0)
	for _, en := range snap.Entities {
		if en["id"] == take.EntityID {
			entityRev = int64(domain.Number(en, "revision"))
		}
	}
	payload, _ := json.Marshal(domain.Row{"entityId": take.EntityID, "takeId": take.ID, "startTick": 1000, "endTick": 3000, "language": "zh", "granularity": "sentence"})
	c := domain.Command{CommandID: domain.ID(), Type: "transcript.start", SchemaVersion: 1, WorkspaceID: pr.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: session.Principal.UserID}, Scope: domain.Scope{EntityIDs: []string{take.EntityID}}, ExpectedRevisions: map[string]int64{take.EntityID: entityRev, take.ID: take.Revision}, Payload: payload, CorrelationID: domain.ID()}
	if _, e = s.Execute(ctx, session.Principal, c); e != nil {
		t.Fatal(e)
	}
	act := &Activities{Store: s, Assets: a, Gateway: &fakeASR{}, SpoolRoot: filepath.Join(root, "spool")}
	j, e := act.job(ctx, c.CommandID)
	if e != nil {
		t.Fatal(e)
	}
	if j.Source.AssetID != asset.ID {
		t.Fatal("source identity")
	}
	return act, j
}
func TestTranscriptionActualMediaReceiptRecovery(t *testing.T) {
	a, j := setup(t)
	ctx := context.Background()
	f := a.Gateway.(*fakeASR)
	if e := a.Execute(ctx, j.ID); e != nil {
		t.Fatal(e)
	}
	if e := a.Execute(ctx, j.ID); e != nil {
		t.Fatal(e)
	}
	if f.calls.Load() != 1 || f.input.DurationMillis != 2000 {
		t.Fatal("duplicate request or untrimmed source")
	}
	var bytes []byte
	if e := a.Store.Pool.QueryRow(ctx, `SELECT document FROM transcripts WHERE id=$1`, j.ID).Scan(&bytes); e != nil {
		t.Fatal(e)
	}
	var d domain.TranscriptDocument
	json.Unmarshal(bytes, &d)
	if d.Segments[0].StartTick != 1250 || d.Segments[0].EndTick != 2500 || d.Segments[0].Confidence != nil {
		t.Fatalf("source offset or invented confidence %+v", d)
	}
	// A saved receipt can be rebuilt without any second provider request.
	a.Store.Pool.Exec(ctx, `DELETE FROM transcript_revisions WHERE transcript_id=$1`, j.ID)
	a.Store.Pool.Exec(ctx, `DELETE FROM transcripts WHERE id=$1`, j.ID)
	a.Store.Pool.Exec(ctx, `UPDATE transcription_jobs SET state='unknown_outcome',receipt=NULL WHERE id=$1`, j.ID)
	if e := a.Execute(ctx, j.ID); e != nil {
		t.Fatal(e)
	}
	if f.calls.Load() != 1 {
		t.Fatal("recovery re-dispatched paid request")
	}
}
func TestTranscriptionUnknownAndRevocation(t *testing.T) {
	t.Run("unknown never retries POST", func(t *testing.T) {
		a, j := setup(t)
		f := a.Gateway.(*fakeASR)
		f.unknown = true
		for i := 0; i < 3; i++ {
			if e := a.Execute(context.Background(), j.ID); e != nil {
				t.Fatal(e)
			}
		}
		now, _ := a.job(context.Background(), j.ID)
		if f.calls.Load() != 1 || now.State != "unknown_outcome" {
			t.Fatalf("calls%d state%s", f.calls.Load(), now.State)
		}
	})
	t.Run("source CAS before dispatch", func(t *testing.T) {
		a, j := setup(t)
		a.Store.Pool.Exec(context.Background(), `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, j.Source.EntityID)
		if e := a.Execute(context.Background(), j.ID); e != nil {
			t.Fatal(e)
		}
		if a.Gateway.(*fakeASR).calls.Load() != 0 {
			t.Fatal("changed source submitted")
		}
	})
	t.Run("late receipt preserves revoked candidate", func(t *testing.T) {
		a, j := setup(t)
		f := a.Gateway.(*fakeASR)
		f.after = func() {
			a.Store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, j.ActorID)
		}
		if e := a.Execute(context.Background(), j.ID); e != nil {
			t.Fatal(e)
		}
		now, _ := a.job(context.Background(), j.ID)
		if now.State != "receipt_saved" || now.Receipt == nil {
			t.Fatal("late paid receipt lost")
		}
		var n int
		a.Store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM transcripts WHERE id=$1`, j.ID).Scan(&n)
		if n != 0 {
			t.Fatal("revoked user published result")
		}
	})
}
func TestTranscriptionRealTemporalWorkflow(t *testing.T) {
	address := os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if address == "" {
		t.Skip("set ORAFO_TEST_TEMPORAL_ADDRESS for real Temporal acceptance")
	}
	a, j := setup(t)
	tc, e := client.Dial(client.Options{HostPort: address, Namespace: "default"})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	queue := "asr-test-" + domain.ID()
	w := worker.New(tc, queue, worker.Options{})
	w.RegisterWorkflowWithOptions(Workflow, workflow.RegisterOptions{Name: WorkflowName})
	w.RegisterActivityWithOptions(a.Execute, activity.RegisterOptions{Name: "TranscriptionExecute"})
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	run, e := tc.ExecuteWorkflow(context.Background(), client.StartWorkflowOptions{ID: queue, TaskQueue: queue}, WorkflowName, j.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = run.Get(context.Background(), nil); e != nil {
		t.Fatal(e)
	}
	now, e := a.job(context.Background(), j.ID)
	if e != nil || now.State != "ready" || a.Gateway.(*fakeASR).calls.Load() != 1 {
		t.Fatalf("real Temporal failed %+v %v", now, e)
	}
}
