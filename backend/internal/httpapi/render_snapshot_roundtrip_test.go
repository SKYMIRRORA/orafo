package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

// Real commands make snapshot() derive []ScriptCoverageState, reproducing the
// native UI failure that image-only fixtures could not expose.
func addRenderScriptCoverage(t *testing.T, f assetSearchHTTPFixture) {
	t.Helper()
	entity, script, block := domain.ID(), domain.ID(), domain.ID()
	send := func(kind string, payload domain.Row, revisions map[string]int64) {
		t.Helper()
		b, e := json.Marshal(payload)
		if e != nil {
			t.Fatal(e)
		}
		c := domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: revisions, Payload: b, CorrelationID: domain.ID()}
		asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	}
	send("entity.create", domain.Row{"id": entity, "type": "script", "title": "JSONB 回归剧本", "content": "明确合成画面。"}, nil)
	send("script.initialize", domain.Row{"id": script, "entityId": entity, "blocks": []domain.ScriptBlock{{ID: block, Kind: "action", Text: "明确合成画面。"}}, "scenes": []domain.ScriptScene{}}, map[string]int64{entity: 1})
	send("coverage.requirement.upsert", domain.Row{"id": script, "requirementId": domain.ID(), "text": "显示合成画面", "blockId": block, "start": 0, "end": 6}, map[string]int64{script: 1})
}

func TestRenderSnapshotRealJSONBExactNumericRoundtrip(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	t.Cleanup(f.api.Media.Close)
	s := domain.Snapshot{Scripts: []domain.Row{{"coverageStates": []domain.ScriptCoverageState{{RequirementID: domain.ID(), Planning: "unplanned", Material: "none", Review: "unconfirmed", SourceCurrent: true}}}}, Brief: domain.Row{"big": int64(9007199254740993), "scaled": json.Number("9007199254740993.000"), "exponent": json.Number("1e10"), "negativeZero": json.Number("-0.00"), "decimal": json.Number("0.00000000000000000001")}}
	original, e := json.Marshal(s)
	if e != nil {
		t.Fatal(e)
	}
	var returned []byte
	if e = f.store.Pool.QueryRow(context.Background(), `SELECT $1::jsonb`, original).Scan(&returned); e != nil {
		t.Fatal(e)
	}
	if string(original) == string(returned) {
		t.Fatal("fixture did not traverse PostgreSQL JSONB serialization")
	}
	round, e := domain.DecodeRenderSnapshot(returned)
	if e != nil {
		t.Fatal(e)
	}
	if round.Brief["big"] != json.Number("9007199254740993") {
		t.Fatal("JSONB worker decode lost integer precision")
	}
	before, e := domain.RenderSnapshotDigest(s)
	if e != nil {
		t.Fatal(e)
	}
	after, e := domain.RenderSnapshotDigest(round)
	if e != nil || before != after {
		t.Fatal("JSONB changed canonical identity", before, after, e)
	}
	round.Brief["big"] = json.Number("9007199254740992")
	changed, e := domain.RenderSnapshotDigest(round)
	if e != nil || changed == before {
		t.Fatal("adjacent large integer collision", e)
	}
}

func TestRenderSnapshotActualScriptAdmissionJSONBAndV2Activity(t *testing.T) {
	f := planHTTPFixture(t)
	addRenderScriptCoverage(t, f)
	ctx := context.Background()
	snap, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if len(snap.Scripts) != 1 {
		t.Fatal("missing actual script snapshot")
	}
	states, ok := snap.Scripts[0]["coverageStates"].([]domain.ScriptCoverageState)
	if !ok || len(states) != 1 {
		t.Fatal("snapshot did not produce typed nonempty coverage states")
	}
	p := getPlanHTTP(t, f).Plan
	digest, e := domain.RenderSnapshotDigest(snap)
	if e != nil || p.Scope.SnapshotDigest != digest {
		t.Fatal("compiler not bound to canonical snapshot", e)
	}
	legacyDigest := domain.RenderDigest(snap)
	identity := data.RenderRequestIdentity{BranchID: f.project.BranchID, Mode: "final", Width: 160, Height: 160}
	id := domain.ID()
	if _, e = f.store.AcceptRenderPlan(ctx, f.actor, id, snap, p, identity); e != nil {
		t.Fatal("real admission", e)
	}
	var sb, ob []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT snapshot,options FROM media_exports WHERE id=$1`, id).Scan(&sb, &ob); e != nil {
		t.Fatal(e)
	}
	stored, e := domain.DecodeRenderSnapshot(sb)
	if e != nil {
		t.Fatal(e)
	}
	if legacyDigest == domain.RenderDigest(stored) {
		t.Fatal("fixture did not reproduce old native digest defect")
	}
	storedDigest, e := domain.RenderSnapshotDigest(stored)
	if e != nil || storedDigest != digest {
		t.Fatal("fixed snapshot identity changed after PostgreSQL", e)
	}
	var options data.StoredRenderOptions
	if e = json.Unmarshal(ob, &options); e != nil || domain.ValidateRenderPlanIdentity(options.RenderPlan) != nil {
		t.Fatal("persisted plan invalid", e)
	}
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	activity := &media.PlanActivities{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}
	env.RegisterActivity(activity.Execute)
	if _, e = env.ExecuteActivity(activity.Execute, id); e != nil {
		t.Fatal("actual fixed v2 worker activity after JSONB", e)
	}
	var state string
	var asset *string
	if e = f.store.Pool.QueryRow(ctx, `SELECT state,asset_id::text FROM media_exports WHERE id=$1`, id).Scan(&state, &asset); e != nil || state != "succeeded" || asset == nil {
		t.Fatal("no actual output candidate", state, e)
	}

	// The unpublished, order-dependent v2 algorithm is rejected, not upgraded
	// inside an old request or failed history entry. No request is resubmitted.
	oldPlan := p
	oldPlan.Scope.SnapshotDigest = legacyDigest
	oldPlan.PlanDigest = domain.RenderPlanDigest(oldPlan)
	oldID := domain.ID()
	if _, e = f.store.AcceptRenderPlan(ctx, f.actor, oldID, snap, oldPlan, identity); e == nil {
		t.Fatal("old algorithm silently rebound at admission")
	}
	var count int
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM media_exports WHERE id=$1`, oldID).Scan(&count); e != nil || count != 0 {
		t.Fatal("rejected identity created a row", e)
	}
	oldOptions, _ := json.Marshal(data.StoredRenderOptions{SchemaVersion: 2, Mode: identity.Mode, Width: identity.Width, Height: identity.Height, RequestIdentity: identity, RenderPlan: oldPlan})
	for _, oldState := range []string{"queued", "failed"} {
		t.Run("old-algorithm-"+oldState, func(t *testing.T) {
			oldID := domain.ID()
			if _, e = f.store.Pool.Exec(ctx, `INSERT INTO media_exports(id,workspace_id,project_id,actor_id,request_hash,snapshot,options,state) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, oldID, f.actor.WorkspaceID, f.project.ID, f.actor.UserID, domain.RenderDigest("old-test-request"), sb, oldOptions, oldState); e != nil {
				t.Fatal(e)
			}
			var originalRow, afterRow string
			if e = f.store.Pool.QueryRow(ctx, `SELECT row_to_json(m)::text FROM media_exports m WHERE id=$1`, oldID).Scan(&originalRow); e != nil {
				t.Fatal(e)
			}
			e = activity.Execute(ctx, oldID)
			var app *temporal.ApplicationError
			if !errors.As(e, &app) || app.Type() != "MediaInvalid" || !strings.Contains(app.Error(), "fixed plan identity invalid") {
				t.Fatal("old algorithm not rejected by identity guard", e)
			}
			if e = f.store.Pool.QueryRow(ctx, `SELECT row_to_json(m)::text FROM media_exports m WHERE id=$1`, oldID).Scan(&afterRow); e != nil || afterRow != originalRow {
				t.Fatal("old row/claim/report changed", e)
			}
		})
	}
	queue, name, e := media.ExportRoute([]byte(`{"mode":"final","width":160,"height":160}`))
	if e != nil || queue != media.TaskQueue || name != media.WorkflowName {
		t.Fatal("legacy route changed", e)
	}
}
