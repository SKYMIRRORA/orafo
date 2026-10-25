package harness

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// The provider is the original Seedream adapter with an offline HTTP server.
// Assertions inspect real authorized source bytes on the wire and real stored
// candidates; this is a transport contract, not commercial likeness assessment.
type identityRuntimeFixture struct {
	v       *explicitImageFixture
	save    domain.CharacterIdentitySave
	persona domain.CharacterIdentity
	binding domain.CharacterIdentityBinding
}

func newIdentityRuntimeFixture(t *testing.T) *identityRuntimeFixture {
	t.Helper()
	v := newExplicitImageFixture(t)
	f, ctx := v.x.f, context.Background()
	var take string
	if e := f.s.Pool.QueryRow(ctx, `SELECT id::text FROM takes WHERE asset_id=$1`, v.x.assets[0]).Scan(&take); e != nil {
		t.Fatal(e)
	}
	in := domain.CharacterIdentitySave{RequestID: domain.ID(), IdentityID: domain.ID(), Name: "长期人物", SourceProjectID: f.project.ID, SourceBranchID: f.project.BranchID, SourceEntityID: v.x.robot, SourceTakeID: take, ReviewConfirmed: true, ReviewNote: "人工核对原图，固定脸与左侧标记", Invariants: domain.CharacterIdentityInvariants{Face: "两只圆眼", Hair: "蓝白头部", Body: "圆角体态", Marks: "左侧白色标记"}}
	fx := &identityRuntimeFixture{v: v, save: in}
	fx.persona = fx.saveVersion(t, in)
	project, e := f.s.PrepareCreativeTool(ctx, f.p, domain.CreativeToolRequest{OperationID: domain.ID(), Profile: "ai-influencer", Prompt: "介绍清晨花店", Subject: "长期人物", Ratio: "9:16"})
	if e != nil {
		t.Fatal(e)
	}
	fx.binding = fx.bindVersion(t, fx.persona.Versions[0], domain.CharacterIdentityBind{RequestID: domain.ID(), VersionID: fx.persona.LatestVersionID, ProjectID: project.ProjectID, BranchID: project.BranchID, TargetEntityID: domain.CreativeToolDerivedID(project.OperationID, "character")})
	return fx
}

func (x *identityRuntimeFixture) saveVersion(t *testing.T, in domain.CharacterIdentitySave) domain.CharacterIdentity {
	t.Helper()
	f, ctx := x.v.x.f, context.Background()
	source, e := f.s.CharacterIdentitySource(ctx, f.p, in)
	if e != nil {
		t.Fatal(e)
	}
	out, e := f.s.SaveCharacterIdentity(ctx, f.p, in, source)
	if e != nil {
		t.Fatal(e)
	}
	return out
}

func (x *identityRuntimeFixture) bindVersion(t *testing.T, version domain.CharacterIdentityVersion, in domain.CharacterIdentityBind) domain.CharacterIdentityBinding {
	t.Helper()
	f, ctx := x.v.x.f, context.Background()
	pin, e := f.s.AssetReuseSource(ctx, f.p, version.Source.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	reused, e := f.s.ReuseAsset(ctx, f.p, pin, data.AssetReuseInput{RequestID: domain.ID(), TargetProjectID: in.ProjectID, TargetBranchID: in.BranchID})
	if e != nil {
		t.Fatal(e)
	}
	local := version.Source
	local.ProjectID, local.BranchID, local.EntityID, local.TakeID, local.AssetID = reused.TargetProjectID, reused.TargetBranchID, reused.EntityID, reused.TakeID, reused.AssetID
	out, e := f.s.BindCharacterIdentity(ctx, f.p, version.IdentityID, in, local, reused.RequestID, reused.RegisteredBytes)
	if e != nil {
		t.Fatal(e)
	}
	return out
}

func identityRunRequest(binding domain.CharacterIdentityBinding) CreateRunRequest {
	return CreateRunRequest{ID: domain.ID(), SessionID: domain.ID(), ProjectID: binding.ProjectID, BranchID: binding.BranchID, TargetObjectID: binding.TargetEntityID, Goal: binding.GenerationPrefix + "本作品穿绿色围裙站在花店门前", Modality: "image", Mode: "delegate", Size: "1024x1024", Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1, MaxDurationSeconds: 600}, ImageCapabilityID: gateway.SeedreamReferenceCapability, ReferenceAssetIDs: []string{binding.ReferenceAssetID}}
}

func TestCharacterIdentityRuntimeActualOriginalBytesVersionsReplayAndCandidate(t *testing.T) {
	x := newIdentityRuntimeFixture(t)
	f, ctx := x.v.x.f, context.Background()
	in := identityRunRequest(x.binding)
	run := f.start(t, in)
	if run.CharacterIdentity == nil || string(marshal(*run.CharacterIdentity)) != string(marshal(x.binding)) {
		t.Fatal("Run did not freeze reviewed binding", run.CharacterIdentity)
	}
	// A new reviewed canonical version has distinct actual image bytes.
	next := x.save
	next.RequestID, next.ExpectedRevision = domain.ID(), 1
	next.SourceEntityID, next.Invariants.Hair, next.ReviewNote = x.v.x.girl, "新版明确蓝色短发", "人工核对第二版原图"
	if e := f.s.Pool.QueryRow(ctx, `SELECT id::text FROM takes WHERE asset_id=$1`, x.v.x.assets[1]).Scan(&next.SourceTakeID); e != nil {
		t.Fatal(e)
	}
	updated := x.saveVersion(t, next)
	if updated.Revision != 2 || updated.LatestVersionID == x.binding.VersionID {
		t.Fatal("version was overwritten", updated)
	}
	still, e := f.s.CharacterIdentityBinding(ctx, f.p, x.binding.ProjectID, x.binding.BranchID, x.binding.TargetEntityID)
	if e != nil || string(marshal(still)) != string(marshal(x.binding)) {
		t.Fatal("new baseline silently drifted old work", still, e)
	}
	b2 := x.bindVersion(t, updated.Versions[0], domain.CharacterIdentityBind{RequestID: domain.ID(), VersionID: updated.LatestVersionID, ProjectID: still.ProjectID, BranchID: still.BranchID, TargetEntityID: still.TargetEntityID, ExpectedBindingID: still.ID})
	if replay := f.send(in); replay.Code != 202 {
		t.Fatal("original Run cannot be recovered after explicit rebind", replay.Code, replay.Body.String())
	}
	original, e := f.a.Repo.Get(ctx, run.ID)
	if e != nil || !reflect.DeepEqual(original.CharacterIdentity, run.CharacterIdentity) {
		t.Fatal("replay changed frozen identity", original, e)
	}
	for _, pair := range []struct {
		run     Run
		binding domain.CharacterIdentityBinding
	}{{run, x.binding}, {f.start(t, identityRunRequest(b2)), b2}} {
		raw, e := f.a.LoadAsset(ctx, pair.run.Scope, pair.binding.ReferenceAssetID)
		if e != nil {
			t.Fatal(e)
		}
		refs, e := loadProjectReferenceImages(ctx, f.s.Pool, f.a.LoadAsset, pair.run.Scope, pair.run.ReferenceAssetIDs)
		if e != nil {
			t.Fatal(e)
		}
		req := gateway.Request{ImageReferences: refs, ImageReferencePlan: pair.run.ImageReferencePlan}
		if e = f.a.prepareCharacterIdentity(ctx, pair.run, &req); e != nil || req.ImageReferences.Images[0].Role != "identity" {
			t.Fatal("actual reference not explicitly identity", req.ImageReferences, e)
		}
		before := len(x.v.bodies)
		for i := 0; i < 2; i++ {
			step, e := f.a.ExecuteStep(ctx, StepInput{RunID: pair.run.ID, Step: 1})
			if e != nil || step.Outcome != "completed" {
				t.Fatal(step, e)
			}
		}
		if len(x.v.bodies) != before+1 || x.v.ordinary != 0 {
			t.Fatal("recovery dispatched more than once or used ordinary route", len(x.v.bodies), x.v.ordinary)
		}
		body := x.v.bodies[before]
		images, ok := body["image"].([]any)
		if !ok || len(images) != 1 || images[0] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(raw) {
			t.Fatal("original adapter did not receive exact canonical bytes")
		}
		prompt := domain.String(body, "prompt")
		for _, want := range []string{pair.binding.VersionID, pair.binding.Version.Invariants.Face, pair.binding.Version.Invariants.Hair, pair.binding.Version.Invariants.Body, pair.binding.Version.Invariants.Marks, "绿色围裙"} {
			if !strings.Contains(prompt, want) {
				t.Fatal("fixed identity or per-work scene missing from actual prompt", want)
			}
		}
		var count, selected int
		var proof []byte
		if e = f.s.Pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE selected) FROM takes WHERE provenance->>'runId'=$1`, pair.run.ID).Scan(&count, &selected); e != nil || count != 1 || selected != 0 {
			t.Fatal("candidate missing, duplicated or adopted", count, selected, e)
		}
		if e = f.s.Pool.QueryRow(ctx, `SELECT provenance FROM takes WHERE provenance->>'runId'=$1`, pair.run.ID).Scan(&proof); e != nil {
			t.Fatal(e)
		}
		var provenance domain.Row
		if e = json.Unmarshal(proof, &provenance); e != nil {
			t.Fatal(e)
		}
		identity := domain.DecodeRow(provenance["characterIdentity"])
		if identity["bindingId"] != pair.binding.ID || identity["versionId"] != pair.binding.VersionID || identity["adoption"] != "candidate_only" || identity["quality"] != "requires_human_review" {
			t.Fatal("candidate lost server-owned frozen identity", string(proof))
		}
	}
	if x.binding.Version.Source.SHA256 == b2.Version.Source.SHA256 {
		t.Fatal("test did not exercise distinct source bytes")
	}
}

func TestCharacterIdentityRuntimeWithdrawalStopsWorkerAndAlternateAdmission(t *testing.T) {
	x := newIdentityRuntimeFixture(t)
	f, ctx := x.v.x.f, context.Background()
	in := identityRunRequest(x.binding)
	// A normal image route cannot omit the fixed version after binding.
	bad := in
	bad.ID, bad.Goal, bad.ReferenceAssetIDs, bad.ImageCapabilityID = domain.ID(), "绕过固定人物", nil, imageGenerateCapability
	if response := f.send(bad); response.Code < 400 || !strings.Contains(response.Body.String(), "CHARACTER_IDENTITY_INVALID") {
		t.Fatal("ordinary route bypassed fixed identity", response.Code, response.Body.String())
	}
	run := f.start(t, in)
	// Model a different admission route that created a Run without the new hook.
	bypass := run
	bypass.ID, bypass.SessionID, bypass.CharacterIdentity = domain.ID(), domain.ID(), nil
	bypass.Goal = "无固定版本的其他入口"
	if e := f.a.Repo.Create(ctx, bypass); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.Repo.Transition(ctx, bypass.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	// Rebinding after this Run was created cannot turn the omission into a
	// pre-binding legacy Run. The first binding time remains authoritative.
	x.bindVersion(t, x.binding.Version, domain.CharacterIdentityBind{RequestID: domain.ID(), VersionID: x.binding.VersionID, ProjectID: x.binding.ProjectID, BranchID: x.binding.BranchID, TargetEntityID: x.binding.TargetEntityID, ExpectedBindingID: x.binding.ID})
	step, e := f.a.ExecuteStep(ctx, StepInput{RunID: bypass.ID, Step: 1})
	if e != nil || step.Outcome != "requires_input" || !strings.Contains(step.Reason, "CHARACTER_IDENTITY_INVALID") {
		t.Fatal("alternate admission dispatched without fixed identity", step, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `INSERT INTO asset_trash(asset_id,workspace_id,trashed,revision,updated_by)VALUES($1,$2,true,1,$3)`, x.binding.Version.Source.AssetID, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		step, e = f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if e != nil || step.Outcome != "requires_input" || !strings.Contains(step.Reason, "CHARACTER_IDENTITY_INVALID") {
			t.Fatal("withdrawn original dispatched", step, e)
		}
	}
	var attempts, runs int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=ANY($1::text[])),(SELECT count(*) FROM runtime_runs WHERE id=ANY($1::text[]))`, []string{run.ID, bypass.ID}).Scan(&attempts, &runs); e != nil || attempts != 0 || runs != 2 || len(x.v.bodies) != 0 || x.v.ordinary != 0 {
		t.Fatal("blocked tasks changed identity or dispatched", attempts, runs, len(x.v.bodies), x.v.ordinary, e)
	}
	if response := f.send(in); response.Code != 202 {
		t.Fatal("withdrawal lost original Run recovery", response.Code, response.Body.String())
	}
	newRun := in
	newRun.ID = domain.ID()
	if response := f.send(newRun); response.Code < 400 {
		t.Fatal("withdrawn source admitted new Run", response.Body.String())
	}
}

func TestCharacterIdentityProvenanceCannotBeForged(t *testing.T) {
	proof := characterIdentityProvenance(Run{}, map[string]any{"characterIdentity": domain.Row{"versionId": "forged"}, "other": "kept"})
	if _, exists := proof["characterIdentity"]; exists || proof["other"] != "kept" {
		t.Fatal("unbound generated artifact accepted provider persona claim", proof)
	}
}
