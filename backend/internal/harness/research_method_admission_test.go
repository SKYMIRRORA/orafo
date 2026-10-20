package harness

import (
	"context"
	"encoding/json"
	"errors"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func researchAdmissionFixture(t *testing.T) (*promptFixture, ResearchMethodInvocationRequestV1) {
	t.Helper()
	return researchAdmissionFixtureConfigured(t, nil)
}
func researchAdmissionFixtureConfigured(t *testing.T, configure func(*promptFixture)) (*promptFixture, ResearchMethodInvocationRequestV1) {
	t.Helper()
	f := newPromptFixture(t)
	if configure != nil {
		configure(f)
	}
	p, _, _ := researchPromptFixture(t)
	definition := &domain.ResearchMethodExecutionV1{SchemaVersion: 1, Kind: "research-writing", Adapter: domain.ResearchMethodProfileV1, PackageSHA256: domain.ScriptHash("synthetic-research-complete-contract"), MaxSources: 16, MaxSections: 24, Stages: domain.ResearchMethodStagesV1()}
	skill := Skill{ID: "test.research-writing", Version: "2.0.0", Title: "合成资料写作方法验收", Description: "从固定实际资料到作者核对的原稿", Instructions: "模型只给提议，原件与未知不可改写成已核真", WhenNotToUse: []string{"自动事实核真"}, Capabilities: researchMethodCapabilities, Outputs: researchMethodOutputs, Tools: []string{}, Status: "published", DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "research-writing", Research: definition}}
	saved, e := f.a.Repo.SaveSkill(context.Background(), f.p.WorkspaceID, f.project.ID, f.p.UserID, skill, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	installed := methodEnabled(t, f, saved)
	return f, ResearchMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.scope.BranchID, SkillRef: methodRef(saved), MethodSelection: MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: p.Input}
}

func TestResearchMethodAdmissionPGConcurrentOriginalProofReadOnlyAndSingleParent(t *testing.T) {
	f, in := researchAdmissionFixture(t)
	ctx := context.Background()
	preview, e := f.a.Repo.PreviewResearchMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	var parents int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans`).Scan(&parents); e != nil || parents != 0 {
		t.Fatal("preview wrote plan", e, parents)
	}
	request := CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	var wg sync.WaitGroup
	results := make([]ResearchMethodAdmissionV1, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = f.a.Repo.CreateResearchMethodInvocation(ctx, f.scope, request, f.a.Gateway)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || results[i].State != "accepted" {
			t.Fatal(i, e, results[i])
		}
	}
	read, e := f.a.Repo.ResearchMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(read, results[0]) || !reflect.DeepEqual(read, results[1]) || string(marshal(read)) != string(marshal(results[0])) {
		t.Fatal("POST/concurrent replay/GET complete original proof differs", e)
	}
	for _, q := range []struct {
		sql  string
		want int
	}{{`SELECT count(*) FROM production_plans WHERE id=$1`, 1}, {`SELECT count(*) FROM production_tasks WHERE plan_id=$1`, 0}, {`SELECT count(*) FROM production_outbox WHERE plan_id=$1`, 1}, {`SELECT count(*) FROM research_method_generations WHERE invocation_id=$1`, 0}, {`SELECT count(*) FROM research_method_budget_allocations WHERE invocation_id=$1`, 1}} {
		var n int
		if e = f.s.Pool.QueryRow(ctx, q.sql, in.InvocationID).Scan(&n); e != nil || n != q.want {
			t.Fatal(q, e, n)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("admission sent a provider request")
	}
	if n, e := f.a.Repo.methodHistoricalRuns(ctx, f.scope, "test.research-writing"); e != nil || n != 1 {
		t.Fatal("history counts admitted parent once", n, e)
	}
	before := researchAdmissionTableHashes(t, f)
	missing, e := f.a.Repo.ResearchMethodAdmission(ctx, f.scope, domain.ID())
	if e != nil || missing.State != "not_found" {
		t.Fatal(missing, e)
	}
	if _, e = f.a.Repo.ResearchMethodAdmission(ctx, f.scope, in.InvocationID); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, researchAdmissionTableHashes(t, f)) {
		t.Fatal("GET mutated a business record")
	}
	request.Request.Input.Goal += "changed"
	if _, e = f.a.Repo.CreateResearchMethodInvocation(ctx, f.scope, request, f.a.Gateway); e == nil {
		t.Fatal("same ID replaced goal")
	}
	other := f.scope
	other.ActorID = domain.ID()
	if _, e = f.a.Repo.ResearchMethodAdmission(ctx, other, in.InvocationID); e == nil {
		t.Fatal("unrelated actor read proof")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.ResearchMethodAdmission(ctx, f.scope, in.InvocationID); e == nil {
		t.Fatal("revoked actor read proof")
	}
}

func researchAdmissionTableHashes(t *testing.T, f *promptFixture) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range []string{"production_plans", "production_outbox", "runtime_runs", "research_method_admissions", "research_method_invocations", "research_method_actions", "research_method_budget_allocations"} {
		var h string
		if e := f.s.Pool.QueryRow(context.Background(), `SELECT md5(COALESCE(string_agg(to_jsonb(t)::text,'|' ORDER BY to_jsonb(t)::text),'')) FROM `+table+` t`).Scan(&h); e != nil {
			t.Fatal(e)
		}
		out[table] = h
	}
	return out
}

func TestResearchMethodAdmissionPGDurableRejectCrossEntryAndManualZeroBudget(t *testing.T) {
	f, in := researchAdmissionFixture(t)
	ctx := context.Background()
	p, e := f.a.Repo.PreviewResearchMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	in.Input.Goal += " changed after preview"
	r := CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}
	rejected, e := f.a.Repo.CreateResearchMethodInvocation(ctx, f.scope, r, f.a.Gateway)
	if e != nil || rejected.State != "rejected" || rejected.Code != "RESEARCH_METHOD_SOURCE_CHANGED" {
		t.Fatal(rejected, e)
	}
	again, e := f.a.Repo.CreateResearchMethodInvocation(ctx, f.scope, r, f.a.Gateway)
	if e != nil || !reflect.DeepEqual(again, rejected) {
		t.Fatal(e, "durable rejection changed")
	}
	budget := Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 60}
	spec := ProductionSpec{Goal: "another entry", MaxConcurrent: 1, Budget: budget, Tasks: []ProductionTaskSpec{{LocalID: "one", Goal: "text", TargetObjectID: domain.ID(), RoleID: "media_producer", RoleRevision: 1, Recipe: "provider.image", Budget: budget}}}
	if _, e = f.a.Repo.CreateProduction(ctx, in.InvocationID, f.scope, spec); e == nil {
		t.Fatal("generic production reused rejected research identity")
	} else {
		var re *RuntimeError
		if !errors.As(e, &re) || re.Code != "METHOD_INVOCATION_ID_CONFLICT" {
			t.Fatal(e)
		}
	}
	if _, e = f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{Request: SkillInvocationRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: f.scope.BranchID}, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway); e == nil {
		t.Fatal("G01 reused rejected research identity")
	} else {
		var re *RuntimeError
		if !errors.As(e, &re) || re.Code != "METHOD_INVOCATION_IDEMPOTENCY_CONFLICT" {
			t.Fatal(e)
		}
	}
	in.InvocationID = domain.ID()
	in.Input.ModelLimits = domain.ResearchMethodModelLimitsV1{}
	in.Input.Budget.MaxProviderOperations = 0
	in.Input.Budget.MaxOutputTokens = 0
	manual, e := f.a.Repo.PreviewResearchMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if manual.Plan.Cost.ProviderOperations != 0 || manual.Plan.Cost.OutputTokens != 0 || len(manual.Plan.Tasks) != 0 {
		t.Fatal("manual route grew provider budget")
	}
	accepted, e := f.a.Repo.CreateResearchMethodInvocation(ctx, f.scope, CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: manual.PlanDigest}, f.a.Gateway)
	if e != nil || accepted.State != "accepted" || f.calls.Load() != 0 {
		t.Fatal(e, accepted)
	}
	if n, e := f.a.Repo.methodHistoricalRuns(ctx, f.scope, "test.research-writing"); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	ordinary := Run{ID: domain.ID(), SessionID: domain.ID(), Scope: f.scope, SkillRef: in.SkillRef, Modality: "text", Goal: "bypass", Budget: budget}
	if _, e = f.a.Repo.PinMethodSelection(ctx, ordinary, &in.MethodSelection, f.a.Gateway); e == nil {
		t.Fatal("domain method fell through ordinary Run")
	}
}

func TestResearchMethodDomainStrictUnionAndLegacyNilBytes(t *testing.T) {
	def := &domain.ResearchMethodExecutionV1{SchemaVersion: 1, Kind: "research-writing", Adapter: domain.ResearchMethodProfileV1, PackageSHA256: domain.ScriptHash("contract"), MaxSources: 16, MaxSections: 24, Stages: domain.ResearchMethodStagesV1()}
	v := domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "research-writing", Research: def}
	raw := marshal(v)
	var got domain.MethodDomainExecutionV1
	if e := json.Unmarshal(raw, &got); e != nil || !reflect.DeepEqual(v, got) {
		t.Fatal(e)
	}
	var extra map[string]any
	if e := json.Unmarshal(raw, &extra); e != nil {
		t.Fatal(e)
	}
	extra["story"] = nil
	if e := json.Unmarshal(marshal(extra), &got); e == nil {
		t.Fatal("cross kind null accepted")
	}
	v.Story = &domain.StoryMethodExecutionV1{}
	if _, e := json.Marshal(v); e == nil {
		t.Fatal("in process cross kind accepted")
	}
	legacy := Skill{ID: "old", Version: "1.0.0"}
	var object map[string]any
	if e := json.Unmarshal(marshal(legacy), &object); e != nil {
		t.Fatal(e)
	}
	if _, exists := object["domainExecution"]; exists {
		t.Fatal("legacy nil canonical changed")
	}
}
