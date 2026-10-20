package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/assets"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type seriesTranslationTestState struct {
	calls    atomic.Int32
	mu       sync.Mutex
	body     string
	messages []gateway.Message
}

func seriesTranslationFixture(t *testing.T) (*promptFixture, SeriesAdaptationInvocationV1, *seriesTranslationTestState) {
	t.Helper()
	ctx := context.Background()
	f, in := seriesAdaptationPGFixture(t)
	state := &seriesTranslationTestState{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state.calls.Add(1)
		var req gateway.Request
		var request struct {
			Messages []gateway.Message `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&request); e != nil {
			t.Error(e)
		}
		_ = req
		state.mu.Lock()
		state.messages = request.Messages
		body := state.body
		state.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"finish_reason": "stop", "message": domain.Row{"role": "assistant", "content": body}}}, "usage": domain.Row{"prompt_tokens": 18, "completion_tokens": 35}})
	}))
	t.Cleanup(server.Close)
	f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "local-series-translation", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.Client = server.Client()
	skill := builtinSeriesAdaptationV1()
	skill.ID = "test.series-translation"
	saved, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, skill, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	installed := methodEnabled(t, f, saved)
	in.SkillRef = methodRef(saved)
	in.MethodSelection = MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}
	in.Input.Budget.MaxTextRequests = 3
	in.Input.Budget.MaxOutputTokens = 3072
	in.Input.Budget.MaxRedosPerVariant = 2
	in.Input.Variants[0].TextLanguage = "en"
	p, e := f.a.Repo.PreviewSeriesAdaptationInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	literal := domain.SeriesProtectionV1{ID: domain.ID(), Kind: "literal-text", VariantKeys: []string{v.Variants[0].Key}, Reason: "明确保留原名", Literal: &domain.SeriesLiteralProtectionV1{ID: domain.ID(), SourceUnitID: v.Plan.TextUnits[0].Unit.ID, Literal: "ORAFO"}}
	literal.Literal.ID = literal.ID
	v = seriesMatrixTest(t, f, v, []domain.SeriesProtectionV1{literal})
	state.body = string(marshal(domain.SeriesTranslationOutputV1{SchemaVersion: 1, Segments: []domain.SeriesTranslationSegmentV1{{SourceIDs: []string{v.Plan.TextUnits[0].Unit.ID}, Texts: []string{"The author's original ORAFO <>&", "🙂"}}}}))
	// Exercise the real asset writer/reader with the same no-target behavior as
	// the production worker; no test-only fake asset reference can pass Finish.
	store := &assets.Service{Store: f.s, Root: t.TempDir()}
	f.a.Sink = func(ctx context.Context, run Run, op string, file gateway.Artifact) (string, error) {
		if len(run.Scope.ObjectIDs) != 0 {
			t.Fatal("translation wrote output target")
		}
		_, take, e := store.RegisterOperationInBranchWithProvenance(ctx, f.p, run.Scope.ProjectID, run.Scope.BranchID, "", op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row{"runId": run.ID, "branchId": run.Scope.BranchID})
		if take.Selected {
			t.Fatal("proposal adopted Take")
		}
		return "take:" + take.ID, e
	}
	f.a.LoadAsset = func(ctx context.Context, scope Scope, id string) ([]byte, error) {
		p, e := store.Resolve(ctx, f.p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(p)
	}
	f.a.SeriesLocal = &SeriesLocal{Repo: f.a.Repo}
	f.svc.Repo = f.a.Repo
	return f, v, state
}
func seriesTranslationRequest(v SeriesAdaptationInvocationV1, generation int) SeriesTranslationRequestV1 {
	return SeriesTranslationRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: v.Plan.Master.Scope.BranchID, SessionID: domain.ID(), ExpectedRevision: v.Revision, VariantKey: v.Variants[0].Key, ExpectedVariantRevision: v.Variants[0].Revision, MasterDigest: v.Plan.MasterDigest, Generation: generation, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 300}}
}
func seriesCreateTranslationTest(t *testing.T, f *promptFixture, v SeriesAdaptationInvocationV1, generation int) SeriesTranslationReceiptV1 {
	t.Helper()
	ctx := context.Background()
	p, e := f.svc.PreviewSeriesTranslation(ctx, f.scope, seriesTranslationRequest(v, generation))
	if e != nil {
		t.Fatal(e)
	}
	got, e := f.svc.CreateSeriesTranslation(ctx, f.scope, CreateSeriesTranslationV1{Preview: p})
	if e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	read, e := f.a.Repo.SeriesTranslationReceipt(ctx, f.scope, v.InvocationID, got.OperationID)
	if e != nil || !reflect.DeepEqual(read, got) {
		t.Fatal("original GET differs", e)
	}
	return got
}
func seriesTranslationWriteWire(t *testing.T, name string, v any) {
	t.Helper()
	if root := os.Getenv("ORAFO_SERIES_TRANSLATION_WIRE"); root != "" {
		dir := filepath.Join(root, t.Name())
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, name+".json"), append(marshal(v), '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func TestSeriesTranslationPGOriginalRunActualAssetCandidateHumanGateAndSameID(t *testing.T) {
	f, v, server := seriesTranslationFixture(t)
	ctx := context.Background()
	req := seriesTranslationRequest(v, 1)
	preview, e := f.svc.PreviewSeriesTranslation(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	var commands int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands`).Scan(&commands); e != nil {
		t.Fatal(e)
	}
	in := CreateSeriesTranslationV1{Preview: preview}
	var wg sync.WaitGroup
	values := make([]SeriesTranslationReceiptV1, 4)
	errs := make([]error, 4)
	for i := range values {
		wg.Add(1)
		go func(i int) { defer wg.Done(); values[i], errs[i] = f.svc.CreateSeriesTranslation(ctx, f.scope, in) }(i)
	}
	wg.Wait()
	get, e := f.a.Repo.SeriesTranslationReceipt(ctx, f.scope, v.InvocationID, req.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	for i := range values {
		if errs[i] != nil || !reflect.DeepEqual(get, values[i]) {
			t.Fatal("concurrent full receipt mismatch", i, errs[i])
		}
	}
	seriesTranslationWriteWire(t, "preview", preview)
	seriesTranslationWriteWire(t, "created", get)
	if server.calls.Load() != 0 {
		t.Fatal("preview/admission dispatched")
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].ExecutionKind != "creative-run" {
		t.Fatal(tick, e)
	}
	d := tick.Dispatch[0]
	saved, e := f.a.Repo.Get(ctx, d.RunID)
	if e != nil || saved.SeriesTranslation == nil || !reflect.DeepEqual(saved.SeriesTranslation, &preview) {
		t.Fatal("scan lost fixed source", e)
	}
	done, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || done.Outcome != "completed" {
		t.Fatal(done, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	after, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || len(after.TranslationGenerations) != 1 {
		t.Fatal(after, e)
	}
	g := after.TranslationGenerations[0]
	if g.State != "delivered" || g.Result == nil || g.Result.Proposal == nil || g.Result.Bytes <= 0 || g.Result.Proposal.Alignment[0].MeaningConfirmed || len(g.Result.Proposal.TargetText) != 2 || after.Variants[0].Draft != nil || after.Variants[0].Adopted != nil {
		t.Fatal("candidate bypassed human gate", g)
	}
	if server.calls.Load() != 1 || !reflect.DeepEqual(server.messages, preview.Render.Messages) {
		t.Fatal("not exact original material", server.calls.Load())
	}
	// Replayed finish and late child failure cannot revoke the original candidate.
	before := string(marshal(after))
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	if e = f.a.ProductionChildFailed(ctx, d); e != nil {
		t.Fatal(e)
	}
	after, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || string(marshal(after)) != before {
		t.Fatal("late callback changed candidate", e)
	}
	if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1}); e != nil || server.calls.Load() != 1 {
		t.Fatal("same original repeated model", e)
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands`).Scan(&count); e != nil || count != commands+1 {
		t.Fatal("generation must save exactly one original asset", e)
	}
	if after.Usage.TextRequests != 1 || after.Usage.OutputTokens != 1024 {
		t.Fatal(after.Usage)
	}
	seriesTranslationWriteWire(t, "projection", after)
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.SeriesTranslationReceipt(ctx, f.scope, v.InvocationID, req.OperationID); e != nil {
		t.Fatal("viewer original GET", e)
	}
	if _, e = f.svc.CreateSeriesTranslation(ctx, f.scope, in); e == nil {
		t.Fatal("viewer admitted mutation")
	}
}
func TestSeriesTranslationPGMalformedSuccessfulOutputKeepsRunSucceededAndExplicitRedoOnly(t *testing.T) {
	f, v, server := seriesTranslationFixture(t)
	ctx := context.Background()
	server.body = "model gave plain text without complete mapping"
	first := seriesCreateTranslationTest(t, f, v, 1)
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	d := tick.Dispatch[0]
	done, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || done.Outcome != "completed" {
		t.Fatal(done, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	after, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	g := after.TranslationGenerations[0]
	if g.RunState != Succeeded || g.State != "delivered" || g.Result == nil || g.Result.Proposal != nil || g.Result.AssetID == "" || !strings.Contains(g.Reason, "未通过") {
		t.Fatal("quality failure overwrote successful Run", g)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || server.calls.Load() != 1 {
		t.Fatal("automatic retry", tick, e)
	}
	second := seriesCreateTranslationTest(t, f, after, 2)
	if second.RunID == first.RunID || server.calls.Load() != 1 {
		t.Fatal("explicit new generation identity invalid")
	}
	old, e := f.a.Repo.SeriesTranslationReceipt(ctx, f.scope, v.InvocationID, first.OperationID)
	if e != nil || !reflect.DeepEqual(old, first) {
		t.Fatal("old original receipt changed", e)
	}
	seriesTranslationWriteWire(t, "quality-unconfirmed", after)
}
func TestSeriesTranslationPGOriginalPauseResumeUnknownCannotResendAndEndAfterRevocation(t *testing.T) {
	f, v, server := seriesTranslationFixture(t)
	ctx := context.Background()
	r := seriesCreateTranslationTest(t, f, v, 1)
	seriesControlTest(t, f, v.InvocationID, "pause", "")
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal("paused dispatch", tick, e)
	}
	seriesControlTest(t, f, v.InvocationID, "resume", "")
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != r.RunID {
		t.Fatal("resume changed original", tick, e)
	}
	// A real original Attempt reservation is then marked uncertain as if its
	// transport was interrupted; this is not a synthetic successful receipt.
	run, e := f.a.Repo.Get(ctx, r.RunID)
	if e != nil {
		t.Fatal(e)
	}
	p := run.SeriesTranslation
	attempt := Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Status: "dispatching", Render: p.Render, Request: gateway.Request{OperationID: run.ID + "-step-0001", Modality: "text", Messages: p.Render.Messages, Count: 1, MaxOutputTokens: run.Budget.MaxOutputTokens}, MethodConfigurationID: p.ConfigurationID}
	if ok, e := f.a.Repo.PrepareAttempt(ctx, run, attempt); e != nil || !ok {
		t.Fatal("original reservation", ok, e)
	}
	attempt.Status = "unknown_outcome"
	attempt.Error = &gateway.Error{Code: "TRANSPORT_UNKNOWN", Message: "Synthetic interrupted transport", Certainty: "unknown_outcome"}
	if e = f.a.Repo.Settle(ctx, attempt); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: run.ID, State: WaitingExternal}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	seriesControlTest(t, f, v.InvocationID, "pause", "")
	current, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	resume := SeriesControlV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: current.Revision, MasterDigest: current.Plan.MasterDigest, Kind: "resume", Reason: "作者明确继续"}
	if _, e = f.a.Repo.ControlSeriesAdaptation(ctx, f.scope, resume); e == nil {
		t.Fatal("unknown resumed")
	}
	req := seriesTranslationRequest(current, 2)
	if _, e = f.svc.PreviewSeriesTranslation(ctx, f.scope, req); e == nil {
		t.Fatal("unknown allowed new translation")
	}
	seriesControlTest(t, f, v.InvocationID, "end", "")
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal("ending erased original unknown", tick, e)
	}
	current, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || current.Control != "ending" || current.TranslationGenerations[0].State != "unknown" || server.calls.Load() != 0 {
		t.Fatal("unknown lost after downgrade", current, e)
	}
	seriesTranslationWriteWire(t, "unknown-ending", current)
}
