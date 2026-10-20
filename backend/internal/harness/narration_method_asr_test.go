package harness

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/media"
	"orafo/internal/transcription"
	"reflect"
	"testing"
)

type narrationASRProvider struct {
	t       *testing.T
	calls   int
	unknown bool
}

func (p *narrationASRProvider) ValidateTranscription(gateway.TranscriptionInput) error { return nil }
func (p *narrationASRProvider) Transcribe(ctx context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	p.calls++
	if in.DurationMillis != 4000 || len(in.Data) < 128000 || string(in.Data[:4]) != "RIFF" {
		p.t.Fatal("ASR did not receive actual fixed four seconds")
	}
	if p.unknown {
		return gateway.Transcript{}, &gateway.Error{Code: "SYNTHETIC_REPLY_LOST", Message: "明确合成测试：请求已发出但未读到结果", Certainty: "unknown_outcome"}
	}
	return gateway.Transcript{Text: "打开书店。迎接读者。", Duration: 4, ProviderRequestID: "synthetic-narration-asr", Speakers: 1, Segments: []gateway.TranscriptSegment{{ID: 0, Start: 0.1, End: 1.8, Speaker: "narrator", Text: "打开书店。"}, {ID: 1, Start: 1.9, End: 3.8, Speaker: "narrator", Text: "迎接读者。"}}}, nil
}
func narrationMediaASRFixture(t *testing.T) (*promptFixture, NarrationMethodInvocationV1, *assets.Service, domain.NarrationStepReceiptV1, context.Context) {
	t.Helper()
	f, in := narrationPGFixture(t)
	ctx := context.Background()
	entity := domain.ID()
	command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.scope.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "entity.create", Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Payload: marshal(domain.Row{"id": entity, "type": "audio", "title": "原始录音", "content": "", "x": 0, "y": 0})}
	if _, e := f.s.Execute(ctx, f.p, command); e != nil {
		t.Fatal(e)
	}
	wav := make([]byte, 44+6000*48)
	copy(wav, mediaTestWAV()[:44])
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(wav)-44))
	for i := 44; i < len(wav)-1; i += 2 {
		binary.LittleEndian.PutUint16(wav[i:i+2], uint16((i*37)%12000))
	}
	service := &assets.Service{Store: f.s, Root: t.TempDir()}
	asset, take, e := service.RegisterOperationInBranch(ctx, f.p, f.project.ID, f.scope.BranchID, entity, domain.ID(), "真实合成六秒音轨.wav", "audio/wav", bytes.NewReader(wav))
	if e != nil {
		t.Fatal(e)
	}
	var revision int64
	if e = f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	f.a.Repo.NarrationAudioVerifier = media.NarrationSourceVerifier(service)
	ctx = data.WithNarrationMethodAudioVerifier(ctx, f.a.Repo.NarrationAudioVerifier)
	in.Input.Source = domain.NarrationMethodSourceV1{Kind: "media", Media: &domain.NarrationMediaSourceV1{EntityID: entity, EntityRevision: revision, TakeID: take.ID, TakeRevision: take.Revision, AssetID: asset.ID, SHA256: asset.SHA256, StartTick: 1000, EndTick: 5000, Timebase: 1000}}
	in.Input.OutputMode = "preserve-audio"
	preview, e := f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, CreateNarrationMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	req := narrationStepRequest(v, domain.NarrationStepOperationV1{Kind: "source-transcribe"})
	plan, e := f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, req)
	if e != nil {
		t.Fatal(e)
	}
	proof := storyEditLeaseProofs(t, f, v.InvocationID, plan.RequiredEditLeases)
	receipt, e := f.s.ExecuteNarrationMethodStep(ctx, f.p, f.project.ID, domain.NarrationExecuteStepV1{Plan: plan, EditLeases: proof})
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt.State, e)
	}
	v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	return f, v, service, receipt, ctx
}
func TestNarrationMethodPGOriginalASRActualAudioHeadAdvanceAndNoDuplicateRequest(t *testing.T) {
	f, v, files, receipt, ctx := narrationMediaASRFixture(t)
	job := receipt.Result.CommandID
	if _, e := f.s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1,title='另一个当前名称' WHERE id=$1`, v.Plan.Source.Media.EntityID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE takes SET revision=revision+1,status='rejected' WHERE id=$1`, v.Plan.Source.Media.TakeID); e != nil {
		t.Fatal(e)
	}
	provider := &narrationASRProvider{t: t}
	worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	if e := worker.Execute(ctx, job); e != nil {
		t.Fatal(e)
	}
	if e := worker.Execute(ctx, job); e != nil {
		t.Fatal(e)
	}
	var state string
	if e := f.s.Pool.QueryRow(ctx, `SELECT state FROM transcription_jobs WHERE id=$1`, job).Scan(&state); e != nil || state != "ready" || provider.calls != 1 {
		t.Fatal(state, provider.calls, e)
	}
	before, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || before.Workspace.Text != nil {
		t.Fatal("GET invented transcript", e)
	}
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
	after, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || after.Workspace.OriginalTranscript == nil || after.Workspace.Text == nil || len(after.Workspace.Text.Sentences) != 2 {
		t.Fatal(after, e)
	}
	if after.Workspace.Text.Sentences[0].Source[0].StartMS != 1100 || after.Workspace.Text.Sentences[1].Source[0].EndMS != 4800 || after.Workspace.Text.Sentences[0].TextConfirmed || after.Workspace.Text.Speakers[0].Confirmed || after.Workspace.TextAcceptedDigest != "" {
		t.Fatal("source times or human gate invented", after.Workspace)
	}
	fixed := marshal(after.Workspace)
	rev := after.Revision
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
	again, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || again.Revision != rev || !bytes.Equal(fixed, marshal(again.Workspace)) {
		t.Fatal("settlement replay changed original text", e)
	}
	got, e := f.s.NarrationMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, receipt.MessageID)
	if e != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatal("ASR result rewrote original command receipt", e)
	}
	var calls int
	var millis int64
	if e = f.s.Pool.QueryRow(ctx, `SELECT asr_spent,asr_milliseconds_spent FROM narration_method_invocations WHERE invocation_id=$1`, v.InvocationID).Scan(&calls, &millis); e != nil || calls != 1 || millis != 4000 {
		t.Fatal(calls, millis, e)
	}
}
func TestNarrationMethodPGASRUnknownRetainsOriginalAndBlocksReplacement(t *testing.T) {
	f, v, files, receipt, ctx := narrationMediaASRFixture(t)
	provider := &narrationASRProvider{t: t, unknown: true}
	worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	if e := worker.Execute(ctx, receipt.Result.CommandID); e != nil {
		t.Fatal(e)
	}
	if e := worker.Execute(ctx, receipt.Result.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
	current, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || current.RunState != WaitingExternal || current.Workspace.Text != nil || provider.calls != 1 {
		t.Fatal(current.RunState, provider.calls, e)
	}
	if _, e = f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, narrationStepRequest(current, domain.NarrationStepOperationV1{Kind: "source-transcribe"})); e == nil {
		t.Fatal("unknown ASR replaced by another job")
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM transcription_jobs WHERE project_id=$1`, f.project.ID).Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
}
func TestNarrationMethodPGASRProofPermissionsAndOriginalAvailability(t *testing.T) {
	for _, variant := range []string{"revoked", "deleted-original", "wrong-source", "fake-parent", "expired-budget"} {
		t.Run(variant, func(t *testing.T) {
			f, v, files, receipt, ctx := narrationMediaASRFixture(t)
			job := receipt.Result.CommandID
			var e error
			switch variant {
			case "revoked":
				_, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID)
			case "deleted-original":
				_, e = f.s.Pool.Exec(ctx, `DELETE FROM takes WHERE id=$1`, v.Plan.Source.Media.TakeID)
			case "wrong-source":
				_, e = f.s.Pool.Exec(ctx, `UPDATE transcription_jobs SET source=jsonb_set(source,'{startTick}','0') WHERE id=$1`, job)
			case "fake-parent":
				_, e = f.s.Pool.Exec(ctx, `UPDATE production_plans SET spec=jsonb_set(spec,'{domainProfile,invocationId}',to_jsonb($2::text)) WHERE id=$1`, v.InvocationID, domain.ID())
			case "expired-budget":
				_, e = f.s.Pool.Exec(ctx, `UPDATE narration_method_invocations SET created_at=now()-interval '2 days' WHERE invocation_id=$1`, v.InvocationID)
			}
			if e != nil {
				t.Fatal(e)
			}
			provider := &narrationASRProvider{t: t}
			worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
			if e = worker.Execute(ctx, job); e != nil {
				t.Fatal(e)
			}
			var state string
			if e = f.s.Pool.QueryRow(ctx, `SELECT state FROM transcription_jobs WHERE id=$1`, job).Scan(&state); e != nil || state != "failed" || provider.calls != 0 {
				t.Fatal(variant, state, provider.calls, e)
			}
		})
	}
}
func TestNarrationMethodPGOrdinaryASRStillUsesOriginalHeadGuard(t *testing.T) {
	f, v, files, receipt, ctx := narrationMediaASRFixture(t)
	// Complete isolation: the ordinary task uses a different source range and no
	// method reservation. It must not acquire fixed-version privileges by shape.
	command := receipt.Request.Command
	command.CommandID = domain.ID()
	command.CorrelationID = domain.ID()
	var body domain.Row
	if e := json.Unmarshal(command.Payload, &body); e != nil {
		t.Fatal(e)
	}
	body["startTick"] = 0
	body["endTick"] = 4000
	command.Payload = marshal(body)
	command.EditLeases = storyEditLeaseProofs(t, f, v.InvocationID, receipt.Request.RequiredEditLeases)
	if _, e := f.s.Execute(ctx, f.p, command); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, v.Plan.Source.Media.EntityID); e != nil {
		t.Fatal(e)
	}
	provider := &narrationASRProvider{t: t}
	worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	if e := worker.Execute(ctx, command.CommandID); e != nil {
		t.Fatal(e)
	}
	var state string
	if e := f.s.Pool.QueryRow(ctx, `SELECT state FROM transcription_jobs WHERE id=$1`, command.CommandID).Scan(&state); e != nil || state != "failed" || provider.calls != 0 {
		t.Fatal(state, provider.calls, e)
	}
}
