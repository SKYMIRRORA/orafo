package harness

import (
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func narrationPGFixture(t *testing.T) (*promptFixture, NarrationMethodInvocationRequestV1) {
	t.Helper()
	f := newPromptFixture(t)
	ctx := context.Background()
	f.a.Gateway.Speech = gateway.Channel{Endpoint: f.a.Gateway.Text.Endpoint, Model: "qwen3-tts-flash", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.SpeechProtocol = "dashscope"
	f.a.Gateway.ASR = gateway.Channel{Endpoint: f.a.Gateway.Text.Endpoint, Model: "asr-1.0", APIKey: "synthetic-only", AllowHTTP: true}
	definition := &domain.NarrationMethodExecutionV1{SchemaVersion: 1, Kind: "narration-caption", Adapter: domain.NarrationMethodProfileV1, PackageSHA256: domain.ScriptHash("explicit test-only narration definition"), MaxSentences: 120, MaxSourceMilliseconds: 500000, OutputKind: "audio-subtitle", Stages: domain.NarrationMethodStageDefinitionsV1()}
	skill := Skill{ID: "test.narration-caption", Version: "1.0.0", Title: "合成旁白合同验收", Status: "published", Description: "完整声音与字幕链路", Instructions: "实际原件与逐句检查，未知只核对原记录", WhenNotToUse: []string{"视频成片"}, Inputs: []Variable{}, RequiredInputs: []string{}, Tools: []string{}, Steps: []MethodStep{}, Outputs: append([]string{}, narrationMethodOutputs...), Capabilities: append([]string{}, narrationMethodCapabilities...), DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "narration-caption", Narration: definition}}
	saved, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, skill, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	installed := methodEnabled(t, f, saved)
	return f, NarrationMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.scope.BranchID, SkillRef: methodRef(saved), MethodSelection: MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: domain.NarrationMethodInputV1{Source: domain.NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &domain.NarrationManuscriptSourceV1{Text: "清晨 <>&\n店门打开。🙂"}}, OutputMode: "dub", OutputTitle: "街角旁白", Language: "zh"}, Budget: domain.NarrationMethodBudgetV1{MaxTTSOperations: 6, MaxASROperations: 6, MaxASRMilliseconds: 60000, MaxLocalMixes: 3, MaxCommands: 100, MaxDurationSeconds: 600}, MaxConcurrent: 2}
}
func TestNarrationMethodPGInstalledPreviewConcurrentAdmissionAndReadOnlyRecovery(t *testing.T) {
	f, in := narrationPGFixture(t)
	ctx := context.Background()
	p, e := f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans`).Scan(&count); e != nil || count != 0 {
		t.Fatal("preview wrote parent", count, e)
	}
	request := CreateNarrationMethodInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}
	var wg sync.WaitGroup
	values := make([]NarrationMethodAdmissionV1, 6)
	errs := make([]error, 6)
	for i := range values {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			values[i], errs[i] = f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, request, f.a.Gateway)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || values[i].State != "accepted" {
			t.Fatal(i, values[i], e)
		}
	}
	for i := 0; i < 3; i++ {
		v, e := f.a.Repo.NarrationMethodAdmission(ctx, f.scope, in.InvocationID)
		if e != nil || !reflect.DeepEqual(v, values[0]) {
			t.Fatal("original GET differs", e)
		}
		for _, other := range values {
			if !reflect.DeepEqual(v, other) {
				t.Fatal("same identity got different receipts")
			}
		}
	}
	for q, want := range map[string]int{`SELECT count(*) FROM production_plans`: 1, `SELECT count(*) FROM production_tasks`: 0, `SELECT count(*) FROM production_outbox`: 1, `SELECT count(*) FROM narration_method_invocations`: 1, `SELECT count(*) FROM narration_method_generations`: 0, `SELECT count(*) FROM transcription_jobs`: 0} {
		if e = f.s.Pool.QueryRow(ctx, q).Scan(&count); e != nil || count != want {
			t.Fatal(q, count, e)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("admission dispatched provider")
	}
	changed := request
	changed.Request.Input.OutputTitle = "changed"
	if _, e = f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, changed, f.a.Gateway); e == nil {
		t.Fatal("same identity changed contents")
	}
	// Current editor downgrade permits original proof inspection, never a POST.
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.NarrationMethodAdmission(ctx, f.scope, in.InvocationID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, request, f.a.Gateway); e == nil {
		t.Fatal("viewer POST accepted")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.NarrationMethodAdmission(ctx, f.scope, in.InvocationID); e == nil {
		t.Fatal("revoked original actor read proof")
	}
}
func TestNarrationMethodPGRejectedIdentityCannotBecomeGenericProduction(t *testing.T) {
	f, in := narrationPGFixture(t)
	ctx := context.Background()
	p, e := f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	request := CreateNarrationMethodInvocationV1{Request: in, ExpectedPlanDigest: strings.Repeat("f", 64)}
	r, e := f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, request, f.a.Gateway)
	if e != nil || r.State != "rejected" || r.Code != "NARRATION_METHOD_SOURCE_CHANGED" {
		t.Fatal(r, e)
	}
	got, e := f.a.Repo.NarrationMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(r, got) {
		t.Fatal("rejection lost", e)
	}
	b := Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 100, MaxDurationSeconds: 60}
	spec := ProductionSpec{Goal: "occupied original id", MaxConcurrent: 1, Budget: b, Tasks: []ProductionTaskSpec{{LocalID: "one", Goal: "one", TargetObjectID: f.scope.ObjectIDs[0], RoleID: "media_producer", RoleRevision: 1, Recipe: "provider.image", Budget: b}}}
	_, e = f.a.Repo.CreateProduction(ctx, in.InvocationID, f.scope, spec)
	var re *RuntimeError
	if !errors.As(e, &re) || re.Code != "METHOD_INVOCATION_ID_CONFLICT" {
		t.Fatal("rejected original admitted elsewhere", e)
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans`).Scan(&n); e != nil || n != 0 || f.calls.Load() != 0 {
		t.Fatal(n, e)
	}
	request.ExpectedPlanDigest = p.PlanDigest
	if _, e = f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, request, f.a.Gateway); e == nil {
		t.Fatal("rejected same id replaced original plan")
	}
}
func TestNarrationMethodPGTamperedReceiptRejectedAndUnknownGETStaysReadOnly(t *testing.T) {
	f, in := narrationPGFixture(t)
	ctx := context.Background()
	none, e := f.a.Repo.NarrationMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || none.State != "not_found" || none.Request != nil || none.CanonicalRequest != "" {
		t.Fatal(none, e)
	}
	p, e := f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	r, e := f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, CreateNarrationMethodInvocationV1{in, p.PlanDigest}, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	r.Preview.Plan.Source.Selection.Manuscript.Text = "tampered source"
	raw, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE narration_method_admissions SET receipt=$2 WHERE invocation_id=$1`, in.InvocationID, raw); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.NarrationMethodAdmission(ctx, f.scope, in.InvocationID); e == nil {
		t.Fatal("corrupt semantic proof became accepted")
	}
	if f.calls.Load() != 0 {
		t.Fatal("GET dispatched work")
	}
}
