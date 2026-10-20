package harness

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func creativeEditor(t *testing.T, f *promptFixture) string {
	t.Helper()
	id := uuid.NewString()
	ctx := context.Background()
	if _, e := f.s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) SELECT $2,'decision-editor',password_hash FROM users WHERE id=$1`, f.p.UserID, id); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), f.p.WorkspaceID, id); e != nil {
		t.Fatal(e)
	}
	return id
}

func TestCreativeDecisionPGDifferentMessagesCASAndDelegation(t *testing.T) {
	f, p := creativeFixture(t, 1)
	ctx := context.Background()
	task := p.Tasks[0]
	v := creativeOK(t, f, creativeCreateCommand(f, p, task))
	editor := creativeEditor(t, f)
	c := creativeAction(f, p, task, v, "delegate")
	c.DeciderID = editor
	c.Reason = "明确交给合作者"
	v = creativeOK(t, f, c)
	wrong := creativeAction(f, p, task, v, "choose")
	wrong.OptionID = v.Options[0].ID
	if _, e := f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, wrong); e == nil || !strings.Contains(e.Error(), "DECISION_FORBIDDEN") {
		t.Fatal("creator answered for designated decider", e)
	}
	missing, _ := f.a.Repo.CreativeReceipt(ctx, f.scope, wrong.MessageID)
	if missing.State != "not_found" {
		t.Fatal("authority failure persisted")
	}
	scope := f.scope
	scope.ActorID = editor
	choices := []CreativeCommandV1{creativeAction(f, p, task, v, "choose"), creativeAction(f, p, task, v, "choose")}
	choices[0].OptionID = v.Options[0].ID
	choices[1].OptionID = v.Options[1].ID
	var wg sync.WaitGroup
	results := make(chan CreativeReceiptV1, 2)
	errs := make(chan error, 2)
	for _, in := range choices {
		wg.Add(1)
		go func(c CreativeCommandV1) {
			defer wg.Done()
			r, e := f.a.Repo.ExecuteCreativeCommand(ctx, scope, c)
			results <- r
			errs <- e
		}(in)
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	accepted, rejected := 0, 0
	var winner CreativeReceiptV1
	for r := range results {
		if r.State == "accepted" {
			accepted++
			winner = r
		} else if r.State == "rejected" && r.Code == "DECISION_REVISION_CONFLICT" {
			rejected++
		} else {
			t.Fatal(r)
		}
	}
	if accepted != 1 || rejected != 1 {
		t.Fatal(accepted, rejected)
	}
	private, _ := f.a.Repo.CreativeReceipt(ctx, f.scope, winner.MessageID)
	if private.State != "not_found" || private.Command != nil {
		t.Fatal("other actor canonical leaked")
	}
	read, e := f.a.Repo.CreativeDecision(ctx, f.scope, v.ID)
	if e != nil || read.ResolutionActorID != editor || read.Revision != 3 {
		t.Fatal(read, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, editor); e != nil {
		t.Fatal(e)
	}
	read, e = f.a.Repo.CreativeDecision(ctx, f.scope, v.ID)
	if e != nil || read.EffectiveState != "invalidated" || read.InvalidationCode != "DECISION_DECIDER_REVOKED" {
		t.Fatal(read, e)
	}
	old, e := f.a.Repo.CreativeReceipt(ctx, scope, winner.MessageID)
	if e != nil || old.State != "accepted" || old.Record.EffectiveState != "resolved" {
		t.Fatal("historical receipt changed with current invalidation", old, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal(tick, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, editor); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreativeReceipt(ctx, scope, winner.MessageID); e == nil {
		t.Fatal("revoked actor read receipt")
	}
	creativeWire(t, "resolved-original", winner)
	creativeWire(t, "decider-revoked-current", read)
}

func TestCreativeDecisionPGSourceEvidenceU2AndSupersededPlan(t *testing.T) {
	f, p := creativeFixture(t, 2)
	ctx := context.Background()
	t1, t2 := p.Tasks[0], p.Tasks[1]
	run, _ := f.a.Repo.Get(ctx, t1.RunID)
	ref, e := f.a.Sink(ctx, run, uuid.NewString(), gateway.Artifact{Name: "作者原件.md", MIME: "text/markdown", Data: []byte("这是实际存储候选")})
	if e != nil {
		t.Fatal(e)
	}
	// Candidate registration legitimately touches its entity; create a fresh
	// plan whose source is actually current rather than silently raising CAS.
	p, e = f.a.Repo.CreateProduction(ctx, uuid.NewString(), f.scope, p.Spec)
	if e != nil {
		t.Fatal(e)
	}
	firstEntity, secondEntity := t1.Spec.TargetObjectID, t2.Spec.TargetObjectID
	for _, task := range p.Tasks {
		if task.Spec.TargetObjectID == firstEntity {
			t1 = task
		}
		if task.Spec.TargetObjectID == secondEntity {
			t2 = task
		}
	}
	bad := creativeCreateCommand(f, p, t2)
	bad.Create.Options[0].EvidenceTakeIDs = []string{strings.TrimPrefix(ref, "take:")}
	r, e := f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, bad)
	if e != nil || r.State != "rejected" || r.Code != "DECISION_SOURCE_CHANGED" {
		t.Fatal("cross-target reference accepted", r, e)
	}
	c := creativeCreateCommand(f, p, t1)
	c.Create.Options[0].EvidenceTakeIDs = []string{strings.TrimPrefix(ref, "take:")}
	v1 := creativeOK(t, f, c)
	v2 := creativeOK(t, f, creativeCreateCommand(f, p, t2))
	_, e = f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.update", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{t2.Spec.TargetObjectID}}, ExpectedRevisions: map[string]int64{t2.Spec.TargetObjectID: 1}, Payload: marshal(domain.Row{"id": t2.Spec.TargetObjectID, "content": "另一对象的真实更改"})})
	if e != nil {
		t.Fatal(e)
	}
	current1, e := f.a.Repo.CreativeDecision(ctx, f.scope, v1.ID)
	if e != nil || current1.EffectiveState != "pending" {
		t.Fatal("U2 invalidated unrelated U1", current1, e)
	}
	current2, e := f.a.Repo.CreativeDecision(ctx, f.scope, v2.ID)
	if e != nil || current2.InvalidationCode != "DECISION_SOURCE_CHANGED" {
		t.Fatal(current2, e)
	}
	// A real correction advances the original plan/generation; all old-plan
	// decisions remain readable but cannot be reused for the revised plan.
	// Allocate correction headroom on the original spec before making a second
	// plan, not by editing the already-admitted plan's budget.
	spec := p.Spec
	spec.Budget.MaxSteps = 4
	spec.Budget.MaxOutputTokens = 2048
	p2, e := f.a.Repo.CreateProduction(ctx, uuid.NewString(), f.scope, spec)
	if e != nil {
		t.Fatal(e)
	}
	v := creativeOK(t, f, creativeCreateCommand(f, p2, p2.Tasks[0]))
	pt := p2.Tasks[0]
	in := ProductionInput{MessageID: uuid.NewString(), PlanID: p2.ID, ActorID: f.p.UserID, Kind: "correct", TaskIDs: []string{pt.ID}, ExpectedPlanRevision: p2.Revision, ExpectedTaskRevisions: map[string]int64{pt.ID: pt.Revision}, Changes: map[string]ProductionTaskChange{pt.ID: {Goal: "新的明确方向", ExpectedObjectRevision: pt.Frozen.ObjectRevision}}}
	if _, e = f.a.Repo.AcceptProductionInput(ctx, in); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p2.ID}); e != nil {
		t.Fatal(e)
	}
	superseded, e := f.a.Repo.CreativeDecision(ctx, f.scope, v.ID)
	if e != nil || superseded.EffectiveState != "superseded" {
		t.Fatal(superseded, e)
	}
	write := creativeAction(f, p2, pt, v, "choose")
	write.OptionID = v.Options[0].ID
	r, e = f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, write)
	if e != nil || r.State != "rejected" || r.Code != "DECISION_PLAN_SUPERSEDED" {
		t.Fatal(r, e)
	}
	creativeWire(t, "superseded-original", superseded)
}

func TestCreativeDecisionPGStrictMalformedAndCorruptReceipt(t *testing.T) {
	f, p := creativeFixture(t, 1)
	ctx := context.Background()
	c := creativeCreateCommand(f, p, p.Tasks[0])
	raw := string(marshal(c))
	for name, b := range map[string]string{"missing-zero-revision": strings.Replace(raw, `"expectedRevision":0,`, "", 1), "wrong-branch-empty-extra": strings.Replace(raw, `"action":"create"`, `"action":"create","reason":""`, 1), "missing-description": strings.Replace(raw, `"description":"作者声明，尚无模型推荐",`, "", 1), "null-profile": strings.Replace(raw, `"selector":null`, `"selector":{"kind":"declared-default","optionSetDigest":"x","optionId":"x"}`, 1)} {
		t.Run(name, func(t *testing.T) {
			var out CreativeCommandV1
			if json.Unmarshal([]byte(b), &out) == nil {
				t.Fatal("malformed union accepted")
			}
		})
	}
	v := creativeOK(t, f, c)
	invalid := creativeAction(f, p, p.Tasks[0], v, "configure")
	invalid.Reason = "无效模式不应永久绑定消息"
	invalid.Profile = &CreativeProfileV1{Mode: "provider-approval", DeciderID: f.p.UserID}
	if _, e := f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, invalid); e == nil {
		t.Fatal("invalid profile shape accepted")
	}
	missing, e := f.a.Repo.CreativeReceipt(ctx, f.scope, invalid.MessageID)
	if e != nil || missing.State != "not_found" {
		t.Fatal("syntax failure became durable rejection", missing, e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE creative_decision_receipts SET receipt=jsonb_set(receipt,'{command,create,question}','"tampered"'::jsonb) WHERE message_id=$1`, c.MessageID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.Repo.CreativeReceipt(ctx, f.scope, c.MessageID); e == nil {
		t.Fatal("valid hash on unrelated canonical concealed changed command")
	}
	if _, e := f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, c); e == nil {
		t.Fatal("replay returned corrupt full receipt")
	}
}

func TestCreativeDecisionNoImplicitG01OrG06OrOtherRecipeAuthority(t *testing.T) {
	for _, spec := range []ProductionTaskSpec{{Recipe: "text.prepare", CreativeMatters: []string{"visual.palette"}}, {Recipe: "provider.text", CreativeMatters: []string{"visual.palette", "visual.palette"}}, {Recipe: "provider.image", CreativeMatters: []string{"provider.budget"}}} {
		if validateCreativeMatters(spec) == nil {
			t.Fatal("unsupported matter/recipe accepted")
		}
	}
	run := Run{ProductionTaskID: uuid.NewString(), Modality: "text", ContextPolicy: &ContextPolicyV1{1, contextAlgorithm}, Budget: Budget{MaxSteps: 2}, Scope: Scope{BranchID: uuid.NewString()}}
	if validateContextPolicy(run) == nil {
		t.Fatal("production decision bypassed G06 supported profile")
	}
	f, _, in := invocationPGFixture(t)
	ctx := context.Background()
	preview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	p, e := f.a.Repo.Production(ctx, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	r, e := f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, creativeCreateCommand(f, p, p.Tasks[0]))
	if e != nil || r.State != "rejected" || r.Code != "DECISION_INVOCATION_IMMUTABLE" {
		t.Fatal(r, e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("profile called provider")
	}
}

func TestCreativeDecisionPGTemporarySourceReadDoesNotPoisonIdentity(t *testing.T) {
	f, p := creativeFixture(t, 1)
	ctx := context.Background()
	target := p.Tasks[0]
	run, e := f.a.Repo.Get(ctx, target.RunID)
	if e != nil {
		t.Fatal(e)
	}
	ref, e := f.a.Sink(ctx, run, uuid.NewString(), gateway.Artifact{Name: "来源.md", MIME: "text/markdown", Data: []byte("固定实际来源")})
	if e != nil {
		t.Fatal(e)
	}
	var assetID string
	if e = f.s.Pool.QueryRow(ctx, `SELECT asset_id FROM takes WHERE id::text=$1`, strings.TrimPrefix(ref, "take:")).Scan(&assetID); e != nil {
		t.Fatal(e)
	}
	spec := p.Spec
	spec.Tasks[0].SourceAssetID = assetID
	p, e = f.a.Repo.CreateProduction(ctx, uuid.NewString(), f.scope, spec)
	if e != nil {
		t.Fatal(e)
	}
	c := creativeCreateCommand(f, p, p.Tasks[0])
	if _, e = f.s.Pool.Exec(ctx, `ALTER TABLE assets RENAME TO test_assets_unavailable`); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, c); e == nil {
		t.Fatal("temporary query error became a receipt")
	}
	r, e := f.a.Repo.CreativeReceipt(ctx, f.scope, c.MessageID)
	if e != nil || r.State != "not_found" {
		t.Fatal("temporary error poisoned message identity", r, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `ALTER TABLE test_assets_unavailable RENAME TO assets`); e != nil {
		t.Fatal(e)
	}
	r, e = f.a.Repo.ExecuteCreativeCommand(ctx, f.scope, c)
	if e != nil || r.State != "accepted" {
		t.Fatal("original identity could not recover after temporary error", r, e)
	}
}
