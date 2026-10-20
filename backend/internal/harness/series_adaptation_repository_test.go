package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func seriesAdaptationPGFixture(t *testing.T) (*promptFixture, SeriesAdaptationRequestV1) {
	t.Helper()
	f := newPromptFixture(t)
	ctx := context.Background()
	f.a.Gateway.Speech = gateway.Channel{Endpoint: f.a.Gateway.Text.Endpoint, Model: "qwen3-tts-flash", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.SpeechProtocol = "dashscope"
	f.a.Gateway.ASR = gateway.Channel{Endpoint: f.a.Gateway.Text.Endpoint, Model: "asr-1.0", APIKey: "synthetic-only", AllowHTTP: true}
	// This is an explicit project copy of the real immutable package, not a fake
	// catalog entry or method result. The complete profile is not registered yet.
	skill := builtinSeriesAdaptationV1()
	skill.ID = "test.series-adaptation"
	saved, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, skill, f.a.Gateway)
	if e != nil {
		t.Fatal(e, ValidateMethod(skill, f.a.Gateway.Capabilities()))
	}
	installed := methodEnabled(t, f, saved)
	original := domain.SeriesDesignDocumentV1{Width: 640, Height: 480, Background: "#ffffff", Elements: []domain.SeriesDesignLayerV1{{ID: domain.ID(), Type: "text", X: 20, Y: 20, Width: 600, Height: 400, Opacity: 1, Text: "作者原稿 ORAFO <>&\n🙂", FontFamily: "noto-sans-sc-v1", FontSize: 32, FontWeight: 400, LineHeight: 1.3, Color: "#111111"}}}
	id := domain.ID()
	if _, e = f.s.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,properties) VALUES($1,$2,$3,$4,'design','实际保存的合成原件',$5)`, id, f.p.WorkspaceID, f.project.ID, f.scope.BranchID, marshal(original)); e != nil {
		t.Fatal(e)
	}
	digest, e := domain.SeriesDesignDocumentDigestV1(original)
	if e != nil {
		t.Fatal(e)
	}
	f.a.Repo.SeriesFontVerifier = func(_ context.Context, id string) (domain.SeriesFontProofV1, error) {
		return domain.SeriesFontProofV1{FontID: id, SHA256: strings.Repeat("f", 64)}, nil
	}
	input := domain.SeriesAdaptationInputV1{SchemaVersion: 1, Goal: "保留原文与商标，按明确规格重新排版", SourceLanguage: "zh", Source: domain.SeriesMasterSelectionV1{Kind: "design", Design: &domain.SeriesDesignSelectionV1{EntityID: id, Revision: 1, DocumentSHA256: digest}}, Budget: domain.SeriesAdaptationBudgetV1{MaxBoardRenders: 4, MaxCommands: 40, MaxRedosPerVariant: 1, WallTimeSeconds: 600}, Variants: []domain.SeriesVariantSpecV1{
		{Key: domain.ID(), Title: "方形原文版", Kind: "graphic", Width: 640, Height: 640, TextLanguage: "zh", AudioPolicy: "none", Format: "png", SafeArea: domain.SeriesSafeAreaV1{MinFontPixels: 16}, Specification: domain.SeriesSpecificationV1{Kind: "project-custom", Label: "作者自定", Revision: "1"}},
		{Key: domain.ID(), Title: "竖版原文版", Kind: "graphic", Width: 480, Height: 640, TextLanguage: "zh", AudioPolicy: "none", Format: "png", SafeArea: domain.SeriesSafeAreaV1{MinFontPixels: 16}, Specification: domain.SeriesSpecificationV1{Kind: "project-custom", Label: "作者自定", Revision: "1"}},
	}}
	return f, SeriesAdaptationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.scope.BranchID, SkillRef: methodRef(saved), MethodSelection: MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: input, MaxConcurrent: 2}
}

func TestSeriesAdaptationPGActualPackageInstalledPreviewAtomicAdmissionAndGET(t *testing.T) {
	f, in := seriesAdaptationPGFixture(t)
	ctx := context.Background()
	p, e := f.a.Repo.PreviewSeriesAdaptationInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Plan.Variants) != 2 || len(p.Plan.TextUnits) != 1 || p.Plan.TextUnits[0].Unit.Text != "作者原稿 ORAFO <>&\n🙂" {
		t.Fatal("lost actual master/matrix", p.Plan)
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans`).Scan(&n); e != nil || n != 0 {
		t.Fatal("preview wrote production", n, e)
	}
	request := CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}
	var wg sync.WaitGroup
	values := make([]SeriesAdaptationAdmissionV1, 6)
	errs := make([]error, 6)
	for i := range values {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			values[i], errs[i] = f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, request, f.a.Gateway)
		}(i)
	}
	wg.Wait()
	for i := range values {
		if errs[i] != nil || values[i].State != "accepted" {
			t.Fatal(i, errs[i], values[i])
		}
	}
	for i := 0; i < 3; i++ {
		got, e := f.a.Repo.SeriesAdaptationAdmission(ctx, f.scope, in.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		for _, v := range values {
			if !reflect.DeepEqual(v, got) {
				t.Fatal("POST/replay/GET changed exact receipt")
			}
		}
	}
	for q, want := range map[string]int{`SELECT count(*) FROM production_plans`: 1, `SELECT count(*) FROM production_outbox`: 1, `SELECT count(*) FROM production_tasks`: 0, `SELECT count(*) FROM series_adaptation_invocations`: 1, `SELECT count(*) FROM series_adaptation_variants`: 2, `SELECT count(*) FROM series_adaptation_generations`: 0} {
		if e = f.s.Pool.QueryRow(ctx, q).Scan(&n); e != nil || n != want {
			t.Fatal(q, n, e)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("admission used external generation")
	}
	changed := request
	changed.Request.Input.Goal = "changed goal"
	if _, e = f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, changed, f.a.Gateway); e == nil {
		t.Fatal("same ID accepted different input")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.SeriesAdaptationAdmission(ctx, f.scope, in.InvocationID); e != nil {
		t.Fatal("viewer could not read original", e)
	}
	if _, e = f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, request, f.a.Gateway); e == nil {
		t.Fatal("viewer POST")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.SeriesAdaptationAdmission(ctx, f.scope, in.InvocationID); e == nil {
		t.Fatal("revoked actor read original")
	}
}

func TestSeriesAdaptationPGRejectedOriginalBlocksLegacyAndNarrationIdentity(t *testing.T) {
	f, in := seriesAdaptationPGFixture(t)
	ctx := context.Background()
	request := CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: strings.Repeat("f", 64)}
	rejected, e := f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, request, f.a.Gateway)
	if e != nil || rejected.State != "rejected" || rejected.Code != "SERIES_ADAPTATION_SOURCE_CHANGED" {
		t.Fatal(rejected, e)
	}
	got, e := f.a.Repo.SeriesAdaptationAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(got, rejected) {
		t.Fatal("durable rejection changed", e)
	}
	b := Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 100, MaxDurationSeconds: 60}
	spec := ProductionSpec{Goal: "occupied identity", MaxConcurrent: 1, Budget: b, Tasks: []ProductionTaskSpec{{LocalID: "one", Goal: "one", TargetObjectID: f.scope.ObjectIDs[0], RoleID: "media_producer", RoleRevision: 1, Recipe: "provider.image", Budget: b}}}
	_, e = f.a.Repo.CreateProduction(ctx, in.InvocationID, f.scope, spec)
	var re *RuntimeError
	if !errors.As(e, &re) || re.Code != "METHOD_INVOCATION_ID_CONFLICT" {
		t.Fatal("legacy escaped rejected identity", e)
	}
	nr := NarrationMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, SkillRef: in.SkillRef, MethodSelection: in.MethodSelection, Input: domain.NarrationMethodInputV1{Source: domain.NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &domain.NarrationManuscriptSourceV1{Text: "跨方法身份不应重新派发"}}, OutputMode: "dub", OutputTitle: "范围测试", Language: "zh"}, Budget: domain.NarrationMethodBudgetV1{MaxTTSOperations: 1, MaxASROperations: 1, MaxASRMilliseconds: 5000, MaxLocalMixes: 1, MaxCommands: 20, MaxDurationSeconds: 60}, MaxConcurrent: 1}
	_, e = f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, CreateNarrationMethodInvocationV1{Request: nr, ExpectedPlanDigest: strings.Repeat("a", 64)}, f.a.Gateway)
	if !errors.As(e, &re) || re.Code != "NARRATION_METHOD_ID_CONFLICT" {
		t.Fatal("narration escaped rejected identity", e)
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans`).Scan(&n); e != nil || n != 0 || f.calls.Load() != 0 {
		t.Fatal(n, e)
	}
}

func TestSeriesAdaptationPGCanonicalTamperAndReadNotFoundNeverDispatch(t *testing.T) {
	f, in := seriesAdaptationPGFixture(t)
	ctx := context.Background()
	none, e := f.a.Repo.SeriesAdaptationAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || none.State != "not_found" || none.Request != nil || none.Preview != nil || none.CanonicalRequest != "" {
		t.Fatal(none, e)
	}
	p, e := f.a.Repo.PreviewSeriesAdaptationInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	accepted, e := f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	accepted.Preview.Plan.Input.Variants[0].Width = 99
	raw, e := json.Marshal(accepted)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE series_adaptation_admissions SET receipt=$2 WHERE invocation_id=$1`, in.InvocationID, raw); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.SeriesAdaptationAdmission(ctx, f.scope, in.InvocationID); e == nil {
		t.Fatal("tampered accepted became usable")
	}
	if f.calls.Load() != 0 {
		t.Fatal("GET dispatched")
	}
}

func TestSeriesUnionPGReferenceRejectedIdentityCannotBeRebound(t *testing.T) {
	f, in := seriesAdaptationPGFixture(t)
	ctx := context.Background()
	p, e := f.a.Repo.PreviewSeriesAdaptationInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	// A durable rejection reserves an identity even though it has no run or plan.
	// Seed only that original namespace receipt, never a synthetic accepted output.
	if _, e = f.s.Pool.Exec(ctx, `INSERT INTO reference_video_admissions(operation_id,workspace_id,project_id,branch_id,actor_id,state,canonical_request,request_hash,receipt) VALUES($1,$2,$3,$4,$5,'rejected',$6,$7,'{}'::jsonb)`, in.InvocationID, f.scope.WorkspaceID, f.scope.ProjectID, f.scope.BranchID, f.scope.ActorID, "synthetic durable original reference reservation", strings.Repeat("a", 64)); e != nil {
		t.Fatal(e)
	}
	_, e = f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway)
	var re *RuntimeError
	if !errors.As(e, &re) || re.Code != "SERIES_ADAPTATION_ID_CONFLICT" {
		t.Fatal("reference rejection identity rebound to series", e)
	}
	for _, q := range []string{`SELECT count(*) FROM series_adaptation_admissions`, `SELECT count(*) FROM series_adaptation_invocations`, `SELECT count(*) FROM production_plans`, `SELECT count(*) FROM runtime_runs`} {
		var n int
		if e = f.s.Pool.QueryRow(ctx, q).Scan(&n); e != nil || n != 0 {
			t.Fatal("collision dispatched or wrote series", q, n, e)
		}
	}
	var state, canonical string
	if e = f.s.Pool.QueryRow(ctx, `SELECT state,canonical_request FROM reference_video_admissions WHERE operation_id=$1`, in.InvocationID).Scan(&state, &canonical); e != nil || state != "rejected" || canonical != "synthetic durable original reference reservation" || f.calls.Load() != 0 {
		t.Fatal("original reservation mutated or provider called", state, canonical, e)
	}
}
