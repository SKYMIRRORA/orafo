package harness

import (
	"context"
	"errors"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"sync"
	"testing"
)

func characterMethodPGFixture(t *testing.T) (*promptFixture, CharacterMethodInvocationRequestV1) {
	return characterMethodPGFixtureConfigured(t, nil)
}
func characterMethodPGFixtureConfigured(t *testing.T, configure func(*promptFixture)) (*promptFixture, CharacterMethodInvocationRequestV1) {
	t.Helper()
	f := newPromptFixture(t)
	ctx := context.Background()
	f.a.Gateway.Image = gateway.Channel{Endpoint: f.a.Gateway.Text.Endpoint, Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.ImageProtocol = "minimax"
	if configure != nil {
		configure(f)
	}
	definition := &domain.CharacterMethodExecutionV1{SchemaVersion: 1, Kind: "character-package", Adapter: "character-package-v1", PackageSHA256: domain.ScriptHash("test-only-character-contract"), MaxDirections: 3, MinViews: 5, MaxViews: 12, ImageSize: "1024x1024", Stages: domain.CharacterMethodStageDefinitionsV1()}
	skill := Skill{ID: "test.character-package", Version: "1.0.0", Title: "合成角色资产包验收", Description: "通过实际角色领域操作形成固定包", Instructions: "各阶段人工检查，未知保持未知", Outputs: []string{"confirmed-identity", "selected-direction", "reviewed-character-views", "fixed-character-package"}, Capabilities: characterMethodCapabilities, Tools: []string{}, Status: "published", WhenNotToUse: []string{"没有人工逐图检查"}, DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "character-package", Character: definition}}
	saved, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, skill, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	installed := methodEnabled(t, f, saved)
	entity := domain.ID()
	if _, e = f.s.Execute(ctx, f.p, domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: "entity.create", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Payload: marshal(domain.Row{"id": entity, "type": "character", "title": "虚构验收角色", "content": "左眉疤痕"})}); e != nil {
		t.Fatal(e)
	}
	sourceRequest := domain.CharacterMethodSourceRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, EntityID: entity, ExpectedRevision: 1, Description: "左眉疤痕的虚构青年，身份背景未设定", SourceNature: "creative"}
	source, e := f.s.PreviewCharacterMethodSource(ctx, f.p, f.project.ID, sourceRequest)
	if e != nil {
		t.Fatal(e)
	}
	input := domain.CharacterMethodInputV1{SchemaVersion: 1, Source: sourceRequest, SourceDigest: source.SourceDigest, Directions: []domain.CharacterMethodDirectionV1{{ID: domain.ID(), Title: "自然写实", Instructions: "保持身份中的识别特征和身体比例"}}, Size: "1024x1024", MaxRedoImages: 1, MaxConcurrent: 1, Budget: domain.CharacterMethodBudgetV1{MaxProviderOperations: 7, MaxImages: 7, MaxOutputTokens: 0, MaxLocalOperations: 30, MaxDurationSeconds: 3600}}
	for _, v := range []struct{ key, kind, view string }{{"front", "turnaround", "front"}, {"side", "turnaround", "side"}, {"back", "turnaround", "back"}, {"smile", "expression", ""}, {"walking", "pose", ""}} {
		input.Slots = append(input.Slots, domain.CharacterMethodViewSlotV1{Key: v.key, Kind: v.kind, View: v.view, Title: v.key, Intent: "明确对应视角、表情或姿态", ProtectedTraits: "保留原身份与方向"})
	}
	return f, CharacterMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.project.BranchID, SkillRef: methodRef(saved), MethodSelection: MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: input}
}
func TestCharacterMethodPGInstalledContractOriginalAdmissionAndGetRecovery(t *testing.T) {
	f, in := characterMethodPGFixture(t)
	ctx := context.Background()
	preview, e := f.a.Repo.PreviewCharacterMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	var before int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans`).Scan(&before); e != nil || before != 0 {
		t.Fatal("preview created production", e, before)
	}
	request := CreateCharacterMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	var wg sync.WaitGroup
	results := make([]CharacterMethodAdmissionV1, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = f.a.Repo.CreateCharacterMethodInvocation(ctx, f.scope, request, f.a.Gateway)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || results[i].State != "accepted" {
			t.Fatal(i, e, results[i])
		}
	}
	read, e := f.a.Repo.CharacterMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(read, results[0]) || !reflect.DeepEqual(read, results[1]) {
		t.Fatal("GET lost original admission", e)
	}
	var parents, tasks, outbox, children int
	for _, q := range []struct {
		sql  string
		dest *int
	}{{`SELECT count(*) FROM production_plans WHERE id=$1`, &parents}, {`SELECT count(*) FROM production_tasks WHERE plan_id=$1`, &tasks}, {`SELECT count(*) FROM production_outbox WHERE plan_id=$1`, &outbox}, {`SELECT count(*) FROM character_method_generations WHERE invocation_id=$1`, &children}} {
		if e = f.s.Pool.QueryRow(ctx, q.sql, in.InvocationID).Scan(q.dest); e != nil {
			t.Fatal(e)
		}
	}
	if parents != 1 || tasks != 0 || outbox != 1 || children != 0 || f.calls.Load() != 0 {
		t.Fatal("admission started/faked provider work or alternate scheduler", parents, tasks, outbox, children, f.calls.Load())
	}
	if n, e := f.a.Repo.methodHistoricalRuns(ctx, f.scope, "test.character-package"); e != nil || n != 1 {
		t.Fatal("accepted role invocation must count once", n, e)
	}
	request.Request.Input.Directions[0].Title = "同ID擅自换方向"
	if _, e = f.a.Repo.CreateCharacterMethodInvocation(ctx, f.scope, request, f.a.Gateway); e == nil {
		t.Fatal("same admission ID changed original meaning")
	}
	raw, e := f.a.Repo.Production(ctx, in.InvocationID)
	if e != nil || raw.DomainProfile == nil || raw.DomainProfile.Kind != "character-package-v1" {
		t.Fatal("original Production profile missing", raw, e)
	}
}
func TestCharacterMethodPGStalePreviewDurableRejectionAndSingleRunGuard(t *testing.T) {
	f, in := characterMethodPGFixture(t)
	ctx := context.Background()
	preview, e := f.a.Repo.PreviewCharacterMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Execute(ctx, f.p, domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: "entity.update", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{in.Input.Source.EntityID}}, ExpectedRevisions: map[string]int64{in.Input.Source.EntityID: 1}, Payload: marshal(domain.Row{"id": in.Input.Source.EntityID, "content": "原描述已明确修改"})}); e != nil {
		t.Fatal(e)
	}
	request := CreateCharacterMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	rejected, e := f.a.Repo.CreateCharacterMethodInvocation(ctx, f.scope, request, f.a.Gateway)
	if e != nil || rejected.State != "rejected" || rejected.Code != "CHARACTER_METHOD_SOURCE_CHANGED" {
		t.Fatal(rejected, e)
	}
	again, e := f.a.Repo.CreateCharacterMethodInvocation(ctx, f.scope, request, f.a.Gateway)
	if e != nil || !reflect.DeepEqual(again, rejected) {
		t.Fatal("rejected original admission changed", e)
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans WHERE id=$1`, in.InvocationID).Scan(&n); e != nil || n != 0 || f.calls.Load() != 0 {
		t.Fatal("rejected admission created work", n, e)
	}
	if n, e := f.a.Repo.methodHistoricalRuns(ctx, f.scope, "test.character-package"); e != nil || n != 0 {
		t.Fatal("rejected admission counted as production", n, e)
	}
	budget := Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 100, MaxDurationSeconds: 60}
	spec := ProductionSpec{Goal: "cross-entry rejected id", MaxConcurrent: 1, Budget: budget, Tasks: []ProductionTaskSpec{{LocalID: "one", Goal: "fixed single image", TargetObjectID: in.Input.Source.EntityID, RoleID: "media_producer", RoleRevision: 1, Recipe: "provider.image", Budget: budget}}}
	if _, err := f.a.Repo.CreateProduction(ctx, in.InvocationID, f.scope, spec); err == nil {
		t.Fatal("ordinary Production consumed character rejection identity")
	} else {
		var re *RuntimeError
		if !errors.As(err, &re) || re.Code != "METHOD_INVOCATION_ID_CONFLICT" {
			t.Fatal("wrong reservation guard", err)
		}
	}
	cross := CreateSkillInvocationV1{Request: SkillInvocationRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: f.scope.BranchID}, ExpectedPlanDigest: preview.PlanDigest}
	if _, err := f.a.Repo.CreateSkillInvocation(ctx, f.scope, cross, f.a.Gateway); err == nil {
		t.Fatal("G01 consumed character rejection identity")
	} else {
		var re *RuntimeError
		if !errors.As(err, &re) || re.Code != "METHOD_INVOCATION_IDEMPOTENCY_CONFLICT" {
			t.Fatal("wrong G01 reservation guard", err)
		}
	}
	run := Run{ID: domain.ID(), SessionID: domain.ID(), Scope: f.scope, SkillRef: in.SkillRef, Modality: "text", Goal: "试图绕过六阶段", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 100, MaxDurationSeconds: 60}}
	if _, e = f.a.Repo.PinMethodSelection(ctx, run, &in.MethodSelection, f.a.Gateway); e == nil {
		t.Fatal("domain method fell back to ordinary single Run")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CharacterMethodAdmission(ctx, f.scope, in.InvocationID); e == nil {
		t.Fatal("revoked actor read admission")
	}
}
