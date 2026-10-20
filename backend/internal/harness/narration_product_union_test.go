package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"sync"
	"testing"
)

func narrationUnionRequest(t *testing.T, f *productMethodFixture) NarrationMethodInvocationRequestV1 {
	t.Helper()
	f.a.Gateway.Speech = gateway.Channel{Endpoint: f.a.Gateway.Image.Endpoint, Model: "qwen3-tts-flash", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.SpeechProtocol = "dashscope"
	f.a.Gateway.ASR = gateway.Channel{Endpoint: f.a.Gateway.Image.Endpoint, Model: "asr-1.0", APIKey: "synthetic-only", AllowHTTP: true}
	skill := builtinNarrationCaptionV1()
	skill.ID = "test.narration-union"
	saved, e := f.a.Repo.SaveSkill(context.Background(), f.p.WorkspaceID, f.project.ID, f.p.UserID, skill, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	installed := methodEnabled(t, &promptFixture{a: f.a, s: f.store, p: f.p, project: f.project, scope: f.scope}, saved)
	return NarrationMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.project.BranchID, SkillRef: methodRef(saved), MethodSelection: MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: domain.NarrationMethodInputV1{Source: domain.NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &domain.NarrationManuscriptSourceV1{Text: "这是一段完整原文。"}}, OutputMode: "dub", OutputTitle: "旁白", Language: "zh"}, Budget: domain.NarrationMethodBudgetV1{MaxTTSOperations: 6, MaxASROperations: 6, MaxASRMilliseconds: 60000, MaxLocalMixes: 3, MaxCommands: 100, MaxDurationSeconds: 600}, MaxConcurrent: 2}
}

func TestNarrationProductUnionPGDurableIDOccupancyBothDirections(t *testing.T) {
	for _, first := range []string{"narration", "product"} {
		for _, state := range []string{"accepted", "rejected"} {
			t.Run(first+"/"+state, func(t *testing.T) {
				f := newProductMethodFixture(t)
				ctx := context.Background()
				n := narrationUnionRequest(t, f)
				n.InvocationID = f.request.InvocationID
				np, e := f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, n, f.a.Gateway)
				if e != nil {
					t.Fatal(e)
				}
				pp, e := f.a.ProductVisualLocal.PreviewProductVisualInvocation(ctx, f.scope, f.request, f.a.Gateway)
				if e != nil {
					t.Fatal(e)
				}
				nr := CreateNarrationMethodInvocationV1{Request: n, ExpectedPlanDigest: np.PlanDigest}
				pr := CreateProductVisualInvocationV1{Request: f.request, ExpectedPreviewDigest: pp.Digest}
				if state == "rejected" {
					if first == "narration" {
						nr.ExpectedPlanDigest = strings.Repeat("f", 64)
					} else {
						pr.ExpectedPreviewDigest = strings.Repeat("f", 64)
					}
				}
				var original []byte
				if first == "narration" {
					r, e := f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, nr, f.a.Gateway)
					if e != nil || r.State != state {
						t.Fatal(r, e)
					}
					original = marshal(r)
					if _, e = f.a.ProductVisualLocal.CreateProductVisualInvocation(ctx, f.scope, pr, f.a.Gateway); e == nil {
						t.Fatal("occupied narration identity entered product")
					}
					again, e := f.a.Repo.NarrationMethodAdmission(ctx, f.scope, n.InvocationID)
					if e != nil || string(marshal(again)) != string(original) {
						t.Fatal("original proof changed", e)
					}
				} else {
					r, e := f.a.ProductVisualLocal.CreateProductVisualInvocation(ctx, f.scope, pr, f.a.Gateway)
					if e != nil || r.State != state {
						t.Fatal(r, e)
					}
					original = marshal(r)
					if _, e = f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, nr, f.a.Gateway); e == nil {
						t.Fatal("occupied product identity entered narration")
					}
					again, e := f.a.ProductVisualLocal.ProductVisualAdmission(ctx, f.scope, n.InvocationID)
					if e != nil || string(marshal(again)) != string(original) {
						t.Fatal("original proof changed", e)
					}
				}
				var count int
				if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM narration_method_admissions)+(SELECT count(*) FROM product_visual_method_admissions)`).Scan(&count); e != nil || count != 1 {
					t.Fatal(count, e)
				}
				want := 0
				if state == "accepted" {
					want = 1
				}
				if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans`).Scan(&count); e != nil || count != want {
					t.Fatal(count, e)
				}
				if f.calls.Load() != 0 {
					t.Fatal("admission called provider")
				}
			})
		}
	}
}

func TestNarrationProductUnionPGConcurrentOneIdentityOneParent(t *testing.T) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	n := narrationUnionRequest(t, f)
	n.InvocationID = f.request.InvocationID
	np, e := f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, n, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	pp, e := f.a.ProductVisualLocal.PreviewProductVisualInvocation(ctx, f.scope, f.request, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	var states [2]string
	var errs [2]error
	start := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		r, e := f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, CreateNarrationMethodInvocationV1{Request: n, ExpectedPlanDigest: np.PlanDigest}, f.a.Gateway)
		states[0], errs[0] = r.State, e
	}()
	go func() {
		defer wg.Done()
		<-start
		r, e := f.a.ProductVisualLocal.CreateProductVisualInvocation(ctx, f.scope, CreateProductVisualInvocationV1{Request: f.request, ExpectedPreviewDigest: pp.Digest}, f.a.Gateway)
		states[1], errs[1] = r.State, e
	}()
	close(start)
	wg.Wait()
	accepted, conflict := 0, 0
	for i := range states {
		if states[i] == "accepted" && errs[i] == nil {
			accepted++
		}
		if errs[i] != nil && strings.Contains(errs[i].Error(), "身份") {
			conflict++
		}
	}
	if accepted != 1 || conflict != 1 {
		t.Fatal(states, errs)
	}
	var count int
	for _, q := range []string{`SELECT count(*) FROM production_plans`, `SELECT count(*) FROM production_outbox`, `SELECT (SELECT count(*) FROM narration_method_admissions)+(SELECT count(*) FROM product_visual_method_admissions)`} {
		if e = f.store.Pool.QueryRow(ctx, q).Scan(&count); e != nil || count != 1 {
			t.Fatal(q, count, e)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("admission called provider")
	}
}

func TestNarrationProductUnionStrictProfileAndRunInputs(t *testing.T) {
	n := builtinNarrationCaptionV1()
	p := builtinProductVisualV1()
	for _, kind := range []string{"narration-caption", "product-visual"} {
		v := domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: kind, Narration: n.DomainExecution.Narration, ProductVisual: p.DomainExecution.ProductVisual}
		if v.Validate() == nil {
			t.Fatal("two typed profiles accepted")
		}
		raw := `{"schemaVersion":1,"kind":"` + kind + `","narration":` + string(marshal(n.DomainExecution.Narration)) + `,"productVisual":` + string(marshal(p.DomainExecution.ProductVisual)) + `}`
		var parsed domain.MethodDomainExecutionV1
		if json.Unmarshal([]byte(raw), &parsed) == nil {
			t.Fatal("cross-profile wire accepted")
		}
	}
	f := productVisualBackgroundFixture(t)
	run, e := productVisualBackgroundRun(f)
	if e != nil {
		t.Fatal(e)
	}
	if e = validateProductVisualBackgroundRun(run); e != nil {
		t.Fatal(e)
	}
	run.NarrationMethodSound = &NarrationSoundSelectionV1{}
	if validateProductVisualBackgroundRun(run) == nil {
		t.Fatal("background run carried foreign narration input")
	}
	// Both selections must fail before any database access, not merely rely on absent fixture rows.
	if lockProductionDomainAttempt(context.Background(), nil, run) == nil {
		t.Fatal("mixed background dispatched")
	}
	run.ProductionDomain.Kind = domain.NarrationMethodProfileV1
	if lockProductionDomainAttempt(context.Background(), nil, run) == nil {
		t.Fatal("mixed narration dispatched")
	}
}
