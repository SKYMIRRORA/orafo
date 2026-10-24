package harness

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"image/color"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type shotPropFixture struct {
	referenceFenceFixture
	prop     string
	original []byte
}

func newShotPropFixture(t *testing.T) shotPropFixture {
	t.Helper()
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("unintended provider dispatch")
		w.WriteHeader(500)
	}))
	t.Cleanup(trap.Close)
	f := newReferenceFixture(t, seedreamLoopbackGateway(trap))
	shot, prop := uuid.NewString(), uuid.NewString()
	shotPropCommand(t, f, "entity.create", domain.Row{"id": shot, "type": "shot", "title": "道具所在镜", "properties": domain.Row{"durationSeconds": 5}}, nil, []string{shot})
	shotPropCommand(t, f, "entity.create", domain.Row{"id": prop, "type": "prop", "title": "红信封", "content": "保持封口蜡印"}, nil, []string{prop})
	f.target = shot
	original := coloredPNG(t, 32, 40, color.NRGBA{R: 202, G: 20, B: 31, A: 255})
	asset := f.upload(t, f.project, prop, "existing-original.png", original)
	var take string
	var er, tr int64
	var sha string
	err := f.store.Pool.QueryRow(context.Background(), `SELECT t.id::text,e.revision,t.revision,a.sha256 FROM takes t JOIN creative_entities e ON e.id=t.entity_id JOIN assets a ON a.id=t.asset_id WHERE t.entity_id=$1 AND a.id=$2`, prop, asset).Scan(&take, &er, &tr, &sha)
	if err != nil {
		t.Fatal(err)
	}
	shotPropCommand(t, f, "take.select", domain.Row{"id": take}, map[string]int64{prop: er, take: tr}, []string{prop})
	if err = f.store.Pool.QueryRow(context.Background(), `SELECT e.revision,t.revision FROM takes t JOIN creative_entities e ON e.id=t.entity_id WHERE t.id=$1`, take).Scan(&er, &tr); err != nil {
		t.Fatal(err)
	}
	binding := uuid.NewString()
	spec := domain.ReferenceSpec{SourceEntityID: prop, TargetEntityID: shot, TakeID: take, SourceRevision: er, Name: "本镜道具 · 红信封", Role: "object", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
	shotPropCommand(t, f, "reference.bind", domain.Row{"id": binding, "spec": spec}, map[string]int64{prop: er, shot: 1}, []string{prop, shot})
	fence := &ReferenceFence{References: []ProjectReferenceFence{{EntityID: prop, TakeID: take, AssetID: asset, SourceVersion: ReferenceSourceVersion{EntityRevision: er, TakeRevision: tr, SHA256: sha, BindingID: binding, BindingRevision: 1}}}, Target: &ShotReferenceTargetFence{EntityID: shot, EntityRevision: 1, PropBindings: []ShotPropBindingFence{{binding, 1}}}}
	body := referenceRunBody(f, "本镜使用红信封", "1536x656", []string{asset})
	body["referenceFence"] = fence
	return shotPropFixture{referenceFenceFixture: referenceFenceFixture{assetReferenceFixture: f, asset: asset, take: take, binding: binding, body: body, fence: fence}, prop: prop, original: original}
}
func shotPropCommand(t *testing.T, f assetReferenceFixture, kind string, payload domain.Row, expected map[string]int64, scope []string) {
	t.Helper()
	_, err := f.store.Execute(context.Background(), f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: kind, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: scope}, ExpectedRevisions: expected, Payload: marshal(payload)})
	if err != nil {
		t.Fatal(kind, err)
	}
}

func TestShotPropPGAdmissionCompleteCurrentAdoptedSet(t *testing.T) {
	for _, change := range []string{"missing-target", "missing-edge", "target-revision", "prop-revision", "take-revision", "unadopted", "candidate", "source-sha", "unbind", "proposed", "current", "region", "snapshot", "cross-scope", "no-edge-nil-target", "no-edge-asset-only", "no-edge-raw-unselected", "no-edge-raw-candidate"} {
		t.Run(change, func(t *testing.T) {
			f := newShotPropFixture(t)
			ctx := context.Background()
			var err error
			switch change {
			case "missing-target":
				f.fence.Target = nil
			case "missing-edge":
				f.fence.Target.PropBindings = []ShotPropBindingFence{}
			case "target-revision":
				_, err = f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, f.target)
			case "prop-revision":
				_, err = f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, f.prop)
			case "take-revision":
				_, err = f.store.Pool.Exec(ctx, `UPDATE takes SET revision=revision+1 WHERE id=$1`, f.take)
			case "unadopted":
				_, err = f.store.Pool.Exec(ctx, `UPDATE takes SET selected=false WHERE id=$1`, f.take)
			case "candidate":
				_, err = f.store.Pool.Exec(ctx, `UPDATE takes SET status='candidate' WHERE id=$1`, f.take)
			case "source-sha":
				_, err = f.store.Pool.Exec(ctx, `UPDATE assets SET sha256=$2 WHERE id=$1`, f.asset, strings.Repeat("c", 64))
			case "unbind":
				shotPropCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1}, []string{f.prop, f.target})
			case "proposed":
				_, err = f.store.Pool.Exec(ctx, `UPDATE reference_bindings SET spec=jsonb_set(spec,'{status}','"proposed"') WHERE id=$1`, f.binding)
			case "current":
				_, err = f.store.Pool.Exec(ctx, `UPDATE reference_bindings SET spec=jsonb_set(spec,'{versionPolicy}','"current"') WHERE id=$1`, f.binding)
			case "region":
				_, err = f.store.Pool.Exec(ctx, `UPDATE reference_bindings SET spec=jsonb_set(spec,'{range,kind}','"region"') WHERE id=$1`, f.binding)
			case "snapshot":
				_, err = f.store.Pool.Exec(ctx, `UPDATE reference_bindings SET source_snapshot=jsonb_set(source_snapshot,'{takeRevision}','999') WHERE id=$1`, f.binding)
			case "cross-scope":
				_, err = f.store.Pool.Exec(ctx, `UPDATE reference_bindings SET target_entity_id=source_entity_id WHERE id=$1`, f.binding)
			case "no-edge-nil-target", "no-edge-asset-only", "no-edge-raw-unselected", "no-edge-raw-candidate":
				shotPropCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1}, []string{f.prop, f.target})
				f.fence.Target = nil
				f.fence.References[0].SourceVersion.BindingID = ""
				f.fence.References[0].SourceVersion.BindingRevision = 0
				if change != "no-edge-nil-target" {
					delete(f.body, "referenceFence")
				}
				if change == "no-edge-raw-unselected" || change == "no-edge-raw-candidate" {
					_, err = f.store.Pool.Exec(ctx, `UPDATE takes SET selected=false WHERE id=$1`, f.take)
					if err == nil && change == "no-edge-raw-candidate" {
						_, err = f.store.Pool.Exec(ctx, `UPDATE takes SET status='candidate' WHERE id=$1`, f.take)
					}
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			w := f.postRun(t, f.body)
			if !(w.Code == 409 && strings.Contains(w.Body.String(), "REFERENCE_FENCE_CONFLICT")) && !(change == "source-sha" && w.Code == 400 && strings.Contains(w.Body.String(), "IMAGE_REFERENCE_INPUT_INVALID")) {
				t.Fatalf("%s: %d %s", change, w.Code, w.Body.String())
			}
			fenceNoAdmission(t, f.referenceFenceFixture)
		})
	}
}

func seedShotPropNovelPins(t *testing.T, f shotPropFixture) map[string]string {
	t.Helper()
	af := f.assetReferenceFixture
	ctx := context.Background()
	var raw []byte
	if err := f.store.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, f.prop).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var properties domain.Row
	_ = json.Unmarshal(raw, &properties)
	history := []domain.NovelPropSource{}
	if prior, present := properties["novelCanonSources"]; present {
		var err error
		history, err = domain.ParseNovelPropSources(prior)
		if err != nil {
			t.Fatal(err)
		}
	}
	script := uuid.NewString()
	shotPropCommand(t, af, "entity.create", domain.Row{"id": script, "type": "script", "title": "小说原稿", "content": "钥匙"}, nil, []string{script})
	source := domain.NovelPropSource{Scope: domain.NovelPropScope{ProjectID: f.project.ID, BranchID: f.project.BranchID, ScriptID: script}, SourceHash: strings.Repeat("a", 64), ChapterRevision: 1, CanonHash: strings.Repeat("b", 64), CanonEntityID: "chapter-1:e:key", Evidence: []domain.NovelPropEvidence{{Start: 0, End: 2, Quote: "钥匙"}}, BasisRevisions: map[string]int64{}}
	ids := map[string]string{}
	for _, kind := range []string{"source", "canon", "canon-review"} {
		id := uuid.NewString()
		value := domain.Row{"version": 1, "digest": source.CanonHash, "parts": []domain.Row{{"key": kind + ":part-0", "digest": strings.Repeat("c", 64)}}}
		if kind == "canon-review" {
			value = domain.Row{"hash": source.CanonHash, "reviewedAt": time.Now().UTC().Format(time.RFC3339Nano)}
		}
		content := string(marshal(domain.Row{"format": "orafo:novel:v1", "scope": source.Scope, "kind": kind, "key": "active", "value": value}))
		shotPropCommand(t, af, "entity.create", domain.Row{"id": id, "type": "note", "title": "小说来源 " + kind, "content": content, "properties": domain.Row{"tags": []string{"orafo:novel:v1"}}}, nil, []string{id})
		ids[kind] = id
		source.BasisRevisions[id] = 1
	}
	expected := map[string]int64{f.prop: f.fence.References[0].SourceVersion.EntityRevision, script: 1}
	scope := []string{f.prop, script}
	for id, revision := range source.BasisRevisions {
		expected[id] = revision
		scope = append(scope, id)
	}
	properties["novelCanonSources"] = append(history, source)
	shotPropCommand(t, af, "entity.update", domain.Row{"id": f.prop, "properties": properties}, expected, scope)
	var revision int64
	if err := f.store.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.prop).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	spec := domain.ReferenceSpec{SourceEntityID: f.prop, TargetEntityID: f.target, TakeID: f.take, SourceRevision: revision, Name: "本镜小说道具", Role: "object", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
	priorBindingRevision := f.fence.References[0].SourceVersion.BindingRevision
	shotPropCommand(t, af, "reference.update", domain.Row{"id": f.binding, "spec": spec}, map[string]int64{f.binding: priorBindingRevision, f.prop: revision, f.target: f.fence.Target.EntityRevision}, []string{f.prop, f.target})
	f.fence.References[0].SourceVersion.EntityRevision = revision
	f.fence.References[0].SourceVersion.BindingRevision = priorBindingRevision + 1
	f.fence.Target.PropBindings[0].BindingRevision = priorBindingRevision + 1
	return ids
}

func TestShotPropPGForkReusesOriginalAndNovelRequiresCurrentScopeRelink(t *testing.T) {
	for _, novel := range []bool{false, true} {
		name := "plain-prop"
		if novel {
			name = "novel-prop-explicit-relink"
		}
		t.Run(name, func(t *testing.T) {
			f := newShotPropFixture(t)
			ctx := context.Background()
			if novel {
				seedShotPropNovelPins(t, f)
			}
			snapshot, err := f.store.SnapshotBranch(ctx, f.p, f.project.ID, f.project.BranchID)
			if err != nil {
				t.Fatal(err)
			}
			scope := []string{}
			for _, e := range snapshot.Entities {
				scope = append(scope, domain.String(e, "id"))
			}
			branch := uuid.NewString()
			shotPropCommand(t, f.assetReferenceFixture, "branch.create", domain.Row{"id": branch, "name": "道具独立方案"}, map[string]int64{f.project.BranchID: snapshot.Project.BranchHeadRevision}, scope)
			var shot, prop, take, binding, asset, sha string
			var er, tr, br, sr int64
			if err := f.store.Pool.QueryRow(ctx, `SELECT e.id::text,e.revision FROM creative_entities e WHERE e.project_id=$1 AND e.branch_id=$2 AND e.type='shot' AND e.title='道具所在镜'`, f.project.ID, branch).Scan(&shot, &sr); err != nil {
				t.Fatal(err)
			}
			if err := f.store.Pool.QueryRow(ctx, `SELECT e.id::text,e.revision,t.id::text,t.revision,a.id::text,a.sha256,b.id::text,b.revision FROM reference_bindings b JOIN creative_entities e ON e.id=b.source_entity_id AND e.branch_id=b.branch_id JOIN takes t ON t.entity_id=e.id AND t.branch_id=e.branch_id AND t.selected JOIN assets a ON a.id=t.asset_id WHERE b.project_id=$1 AND b.branch_id=$2 AND b.target_entity_id=$3 AND e.type='prop'`, f.project.ID, branch, shot).Scan(&prop, &er, &take, &tr, &asset, &sha, &binding, &br); err != nil {
				t.Fatal(err)
			}
			if prop == f.prop || take == f.take || binding == f.binding || shot == f.target || asset != f.asset || sha != f.fence.References[0].SourceVersion.SHA256 {
				t.Fatal("fork copied bytes or kept old branch identities", prop, take, binding, asset, sha)
			}
			fork := f
			fork.project.BranchID = branch
			fork.target = shot
			fork.prop = prop
			fork.take = take
			fork.binding = binding
			fork.fence = &ReferenceFence{References: []ProjectReferenceFence{{EntityID: prop, TakeID: take, AssetID: asset, SourceVersion: ReferenceSourceVersion{EntityRevision: er, TakeRevision: tr, SHA256: sha, BindingID: binding, BindingRevision: br}}}, Target: &ShotReferenceTargetFence{EntityID: shot, EntityRevision: sr, PropBindings: []ShotPropBindingFence{{binding, br}}}}
			fork.body = referenceRunBody(fork.assetReferenceFixture, "分支本镜道具", "1536x656", []string{asset})
			fork.body["referenceFence"] = fork.fence
			if novel {
				if w := fork.postRun(t, fork.body); w.Code != 409 {
					t.Fatal("fork reused old source scope as fresh", w.Code, w.Body.String())
				}
				seedShotPropNovelPins(t, fork)
				fork.body["id"] = uuid.NewString()
			}
			if w := fork.postRun(t, fork.body); w.Code != 202 {
				t.Fatal("fork preparation did not use current-scope original", w.Code, w.Body.String())
			}
			var assetCount int
			if err := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE project_id=$1`, f.project.ID).Scan(&assetCount); err != nil || assetCount != 1 {
				t.Fatal("fork or relink created a new Asset", assetCount, err)
			}
		})
	}
}

func TestShotPropPGEmptyTargetConfirmationDoesNotSurviveNewBinding(t *testing.T) {
	f := newShotPropFixture(t)
	ctx := context.Background()
	shotPropCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1}, []string{f.prop, f.target})
	f.body["size"] = "1024x1024"
	f.body["referenceAssetIds"] = []string{}
	f.fence.References = []ProjectReferenceFence{}
	f.fence.Target.PropBindings = []ShotPropBindingFence{}
	run := referenceDispatchRun(t, f.referenceFenceFixture)
	if w := f.postRun(t, f.body); w.Code != 202 {
		t.Fatal("original explicit empty array replay changed identity", w.Code, w.Body.String())
	}
	var er int64
	if err := f.store.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.prop).Scan(&er); err != nil {
		t.Fatal(err)
	}
	binding := uuid.NewString()
	spec := domain.ReferenceSpec{SourceEntityID: f.prop, TargetEntityID: f.target, TakeID: f.take, SourceRevision: er, Name: "新加入的本镜道具", Role: "object", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
	shotPropCommand(t, f.assetReferenceFixture, "reference.bind", domain.Row{"id": binding, "spec": spec}, map[string]int64{f.prop: er, f.target: 1}, []string{f.prop, f.target})
	if owned, err := f.a.Repo.PrepareAttempt(ctx, run, Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1}); owned || err == nil {
		t.Fatal("new prop crossed original empty-set confirmation", owned, err)
	}
	if err := f.a.Repo.checkReferenceFenceDispatch(ctx, run); err == nil {
		t.Fatal("new prop crossed empty-set final send gate")
	}
	var attempts, holds int
	if err := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_budget)`).Scan(&attempts, &holds); err != nil || attempts != 0 || holds != 0 {
		t.Fatal(attempts, holds, err)
	}
}

func TestShotPropPGEmptyTargetMeterNewBindingNeverSends(t *testing.T) {
	f := newShotPropFixture(t)
	ctx := context.Background()
	shotPropCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1}, []string{f.prop, f.target})
	f.body["size"] = "1024x1024"
	f.body["referenceAssetIds"] = []string{}
	f.fence.References = []ProjectReferenceFence{}
	f.fence.Target.PropBindings = []ShotPropBindingFence{}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(500) }))
	t.Cleanup(provider.Close)
	f.a.Gateway = seedreamLoopbackGateway(provider)
	f.a.Gateway.Image = gateway.Channel{Endpoint: provider.URL, Model: "image-01", APIKey: "local-only", AllowHTTP: true}
	f.a.Gateway.ImageProtocol = "minimax"
	f.svc.Gateway = f.a.Gateway
	run := referenceDispatchRun(t, f.referenceFenceFixture)
	meter := &referenceDispatchMeter{wait: func(context.Context, string, string) error {
		var er int64
		if err := f.store.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.prop).Scan(&er); err != nil {
			return err
		}
		spec := domain.ReferenceSpec{SourceEntityID: f.prop, TargetEntityID: f.target, TakeID: f.take, SourceRevision: er, Name: "等待时新增本镜道具", Role: "object", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
		shotPropCommand(t, f.assetReferenceFixture, "reference.bind", domain.Row{"id": uuid.NewString(), "spec": spec}, map[string]int64{f.prop: er, f.target: 1}, []string{f.prop, f.target})
		return nil
	}}
	f.a.Meter = meter
	if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || step.Outcome != "failed" || calls.Load() != 0 {
		t.Fatal("new prop crossed empty-target Meter wait", step, err, calls.Load())
	}
	referenceDispatchOriginal(t, f.referenceFenceFixture, run, "failed", "settled")
	referenceDispatchMeterReceipt(t, meter, run, "released")
}

func TestShotPropPGNovelPinsFenceAllThreeDispatchMoments(t *testing.T) {
	for _, phase := range []string{"admission", "prepare", "meter"} {
		for _, kind := range []string{"source", "canon", "canon-review"} {
			t.Run(phase+"/"+kind, func(t *testing.T) {
				f := newShotPropFixture(t)
				ids := seedShotPropNovelPins(t, f)
				ctx := context.Background()
				var calls atomic.Int32
				provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(500) }))
				t.Cleanup(provider.Close)
				f.a.Gateway = seedreamLoopbackGateway(provider)
				f.svc.Gateway = f.a.Gateway
				change := func() error {
					_, err := f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, ids[kind])
					return err
				}
				if phase == "admission" {
					if err := change(); err != nil {
						t.Fatal(err)
					}
					if w := f.postRun(t, f.body); w.Code != 409 || !strings.Contains(w.Body.String(), "REFERENCE_FENCE_CONFLICT") {
						t.Fatal("stale novel pins admitted", w.Code, w.Body.String())
					}
					fenceNoAdmission(t, f.referenceFenceFixture)
					return
				}
				run := referenceDispatchRun(t, f.referenceFenceFixture)
				if phase == "prepare" {
					if err := change(); err != nil {
						t.Fatal(err)
					}
					if owned, err := f.a.Repo.PrepareAttempt(ctx, run, Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1}); owned || err == nil {
						t.Fatal("stale novel pins prepared", owned, err)
					}
					var n int
					if err := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts)+(SELECT count(*) FROM runtime_budget)`).Scan(&n); err != nil || n != 0 {
						t.Fatal(n, err)
					}
					return
				}
				meter := &referenceDispatchMeter{wait: func(context.Context, string, string) error { return change() }}
				f.a.Meter = meter
				if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || step.Outcome != "failed" || calls.Load() != 0 {
					t.Fatal("stale novel pins sent", step, err, calls.Load())
				}
				referenceDispatchOriginal(t, f.referenceFenceFixture, run, "failed", "settled")
				referenceDispatchMeterReceipt(t, meter, run, "released")
			})
		}
	}
}

func TestShotPropPGActualWireOrderAndScopeLocalDetach(t *testing.T) {
	f := newShotPropFixture(t)
	ctx := context.Background()
	output := coloredPNG(t, 1536, 656, color.NRGBA{B: 45, A: 255})
	var sends atomic.Int32
	var sent []string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sends.Add(1)
		var body struct {
			Image []string `json:"image"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		sent = body.Image
		json.NewEncoder(w).Encode(domain.Row{"data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(output)}}})
	}))
	t.Cleanup(provider.Close)
	f.a.Gateway = seedreamLoopbackGateway(provider)
	f.svc.Gateway = f.a.Gateway
	run := referenceDispatchRun(t, f.referenceFenceFixture)
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "completed" || sends.Load() != 1 || len(sent) != 1 {
		t.Fatal(step, err, sends.Load(), sent)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.SplitN(sent[0], ",", 2)[1])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != f.fence.References[0].SourceVersion.SHA256 {
		t.Fatal("provider did not receive original prop bytes")
	}
	// Same prop is local to A. B has an explicit empty set and stays usable.
	b := uuid.NewString()
	shotPropCommand(t, f.assetReferenceFixture, "entity.create", domain.Row{"id": b, "type": "shot", "title": "没有该道具的镜头", "properties": domain.Row{"durationSeconds": 5}}, nil, []string{b})
	other := referenceRunBody(f.assetReferenceFixture, "空镜", "1024x1024", []string{})
	other["targetObjectId"] = b
	other["referenceFence"] = &ReferenceFence{References: []ProjectReferenceFence{}, Target: &ShotReferenceTargetFence{EntityID: b, EntityRevision: 1, PropBindings: []ShotPropBindingFence{}}}
	if w := f.postRun(t, other); w.Code != 202 {
		t.Fatal("A prop contaminated B", w.Code, w.Body.String())
	}
	shotPropCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1}, []string{f.prop, f.target})
	f.body["id"] = uuid.NewString()
	if w := f.postRun(t, f.body); w.Code != 409 {
		t.Fatal("old A confirmation survived detach", w.Code, w.Body.String())
	}
	other["id"] = uuid.NewString()
	if w := f.postRun(t, other); w.Code != 202 {
		t.Fatal("detach on A invalidated B", w.Code, w.Body.String())
	}
	f.body["id"] = uuid.NewString()
	f.body["referenceAssetIds"] = []string{}
	f.body["size"] = "1024x1024"
	f.body["referenceFence"] = &ReferenceFence{References: []ProjectReferenceFence{}, Target: &ShotReferenceTargetFence{EntityID: f.target, EntityRevision: 1, PropBindings: []ShotPropBindingFence{}}}
	if w := f.postRun(t, f.body); w.Code != 202 {
		t.Fatal("explicit detached A cannot proceed", w.Code, w.Body.String())
	}
}

func TestShotPropPGRejectsChangesDuringMeterWait(t *testing.T) {
	for _, change := range []string{"unbind", "target-edit", "prop-edit", "revoke", "add-binding"} {
		t.Run(change, func(t *testing.T) {
			f := newShotPropFixture(t)
			ctx := context.Background()
			var sends atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { sends.Add(1); w.WriteHeader(500) }))
			t.Cleanup(provider.Close)
			f.a.Gateway = seedreamLoopbackGateway(provider)
			f.svc.Gateway = f.a.Gateway
			run := referenceDispatchRun(t, f.referenceFenceFixture)
			meter := &referenceDispatchMeter{wait: func(ctx context.Context, _, _ string) error {
				switch change {
				case "unbind":
					shotPropCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1}, []string{f.prop, f.target})
				case "target-edit":
					_, err := f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, f.target)
					return err
				case "prop-edit":
					_, err := f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, f.prop)
					return err
				case "revoke":
					_, err := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
					return err
				case "add-binding":
					_, err := f.store.Pool.Exec(ctx, `INSERT INTO reference_bindings(id,workspace_id,project_id,branch_id,source_entity_id,target_entity_id,spec,source_snapshot,confirmed_by) SELECT $2,workspace_id,project_id,branch_id,source_entity_id,target_entity_id,spec,source_snapshot,confirmed_by FROM reference_bindings WHERE id=$1`, f.binding, uuid.NewString())
					return err
				}
				return nil
			}}
			f.a.Meter = meter
			step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || step.Outcome != "failed" || sends.Load() != 0 {
				t.Fatal("stale prop crossed final gate", step, err, sends.Load())
			}
			attempt := referenceDispatchOriginal(t, f.referenceFenceFixture, run, "failed", "settled")
			if attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
				t.Fatal(attempt)
			}
			referenceDispatchMeterReceipt(t, meter, run, "released")
		})
	}
}

func TestShotPropPGTypedFilmConsumesMergedOrderedOriginals(t *testing.T) {
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	x := newFilmRuntimeFixture(t)
	f := x.f
	ctx := context.Background()
	// Keep one reviewed actor and one reviewed scene, leaving the third real
	// provider slot for an adopted and explicitly confirmed prop.
	for _, key := range []string{"startState", "endState"} {
		state := domain.DecodeRow(x.shotDesign[key])
		actors := []domain.Row{}
		for _, a := range filmRows(state["actors"]) {
			if domain.String(a, "actorId") != x.girl {
				actors = append(actors, a)
			}
		}
		state["actors"] = actors
		x.shotDesign[key] = state
	}
	action := domain.DecodeRow(x.shotDesign["action"])
	action["actorId"] = x.robot
	x.shotDesign["action"] = action
	x.updateDesign(t, x.shot, x.shotDesign)
	var relation string
	var relationRev int64
	if err := f.s.Pool.QueryRow(ctx, `SELECT id::text,revision FROM relations WHERE source_id=$1 AND target_id=$2`, x.girl, x.shot).Scan(&relation, &relationRev); err != nil {
		t.Fatal(err)
	}
	x.command(t, "relation.delete", domain.Row{"id": relation}, map[string]int64{relation: relationRev})
	af := assetReferenceFixture{svc: f.svc, a: f.a, store: f.s, p: f.p, project: f.project, target: x.shot, storage: f.assetStore}
	prop := uuid.NewString()
	shotPropCommand(t, af, "entity.create", domain.Row{"id": prop, "type": "prop", "title": "红信封", "content": "蜡封完整"}, nil, []string{prop})
	asset := af.upload(t, f.project, prop, "fixed-prop.png", coloredPNG(t, 48, 40, color.NRGBA{R: 220, A: 255}))
	var take string
	var er, tr int64
	if err := f.s.Pool.QueryRow(ctx, `SELECT id::text,revision FROM takes WHERE entity_id=$1`, prop).Scan(&take, &tr); err != nil {
		t.Fatal(err)
	}
	shotPropCommand(t, af, "take.select", domain.Row{"id": take}, map[string]int64{prop: 1, take: tr}, []string{prop})
	if err := f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, prop).Scan(&er); err != nil {
		t.Fatal(err)
	}
	br := uuid.NewString()
	spec := domain.ReferenceSpec{SourceEntityID: prop, TargetEntityID: x.shot, TakeID: take, SourceRevision: er, Name: "本镜红信封", Role: "object", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Priority: 60, Range: domain.ReferenceRange{Kind: "whole"}}
	shotPropCommand(t, af, "reference.bind", domain.Row{"id": br, "spec": spec}, map[string]int64{prop: er, x.shot: x.revision(t, "creative_entities", x.shot)}, []string{prop, x.shot})
	request := x.request()
	request.ReferenceAssetIDs = []string{asset, x.assets[2], x.assets[0]}
	request.ReferenceFence = &ReferenceFence{References: []ProjectReferenceFence{}, Target: &ShotReferenceTargetFence{EntityID: x.shot, EntityRevision: x.revision(t, "creative_entities", x.shot), PropBindings: []ShotPropBindingFence{{br, 1}}}}
	for _, id := range request.ReferenceAssetIDs {
		var r ProjectReferenceFence
		r.AssetID = id
		if err := f.s.Pool.QueryRow(ctx, `SELECT e.id::text,t.id::text,e.revision,t.revision,a.sha256 FROM takes t JOIN creative_entities e ON e.id=t.entity_id JOIN assets a ON a.id=t.asset_id WHERE a.id=$1 AND t.selected AND t.branch_id=$2`, id, f.project.BranchID).Scan(&r.EntityID, &r.TakeID, &r.SourceVersion.EntityRevision, &r.SourceVersion.TakeRevision, &r.SourceVersion.SHA256); err != nil {
			t.Fatal(err)
		}
		if id == asset {
			r.SourceVersion.BindingID = br
			r.SourceVersion.BindingRevision = 1
		}
		request.ReferenceFence.References = append(request.ReferenceFence.References, r)
	}
	output := coloredPNG(t, 1024, 1024, color.NRGBA{B: 200, A: 255})
	var calls atomic.Int32
	var wire struct {
		Prompt string   `json:"prompt"`
		Image  []string `json:"image"`
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if err := json.NewDecoder(r.Body).Decode(&wire); err != nil {
			t.Error(err)
		}
		json.NewEncoder(w).Encode(domain.Row{"data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(output)}}})
	}))
	t.Cleanup(provider.Close)
	f.a.Gateway = seedreamLoopbackGateway(provider)
	f.svc.Gateway = f.a.Gateway
	run := f.start(t, request)
	if run.FilmContinuity == nil || len(run.FilmContinuity.PropReferences) != 1 || len(run.FilmContinuity.ReviewedImages) != 2 || strings.Join(run.FilmContinuity.ReferenceOrder, ",") != strings.Join([]string{prop, x.scene, x.robot}, ",") {
		t.Fatalf("prop lost at typed admission: %+v", run.FilmContinuity)
	}
	if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || step.Outcome != "completed" || calls.Load() != 1 {
		t.Fatal(step, err, calls.Load())
	}
	if len(wire.Image) != 3 || !strings.Contains(wire.Prompt, "参考图1对应【红信封】") || !strings.Contains(wire.Prompt, "参考图2对应【门廊】") || !strings.Contains(wire.Prompt, "参考图3对应【送货机器人】") {
		t.Fatal(wire)
	}
	for i, encoded := range wire.Image {
		parts := strings.SplitN(encoded, ",", 2)
		if len(parts) != 2 {
			t.Fatal(encoded)
		}
		raw, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != request.ReferenceFence.References[i].SourceVersion.SHA256 {
			t.Fatal("typed wire original order changed", i)
		}
	}
	var selected bool
	var status string
	var proof []byte
	if err := f.s.Pool.QueryRow(ctx, `SELECT selected,status,provenance FROM takes WHERE entity_id=$1 ORDER BY created_at DESC LIMIT 1`, x.shot).Scan(&selected, &status, &proof); err != nil || selected || status != "candidate" {
		t.Fatal("prop preparation adopted a generated frame", selected, status, err)
	}
	var provenance domain.Row
	_ = json.Unmarshal(proof, &provenance)
	if domain.String(provenance, "filmStageSourceDigest") != run.FilmContinuity.SourceDigest || len(filmRows(domain.DecodeRow(provenance["filmStageSource"])["propReferences"])) != 1 {
		t.Fatal("original Take provenance lost prop source", string(proof))
	}
	var frameTake string
	if err := f.s.Pool.QueryRow(ctx, `SELECT id::text FROM takes WHERE entity_id=$1 ORDER BY created_at DESC LIMIT 1`, x.shot).Scan(&frameTake); err != nil {
		t.Fatal(err)
	}
	x.selectTake(t, x.shot, frameTake)
	x.reviewTake(t, x.shot, frameTake, "approved")
	firstFrame := uuid.NewString()
	shotRev := x.revision(t, "creative_entities", x.shot)
	x.command(t, "reference.bind", domain.Row{"id": firstFrame, "spec": domain.ReferenceSpec{SourceEntityID: x.shot, TargetEntityID: x.shot, TakeID: frameTake, SourceRevision: shotRev, Name: "本镜固定首帧", Role: "firstFrame", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Range: domain.ReferenceRange{Kind: "whole"}}}, map[string]int64{x.shot: shotRev})
	f.a.Gateway.Video = gateway.Channel{Endpoint: provider.URL, Model: "MiniMax-H3", APIKey: "local-only", AllowHTTP: true}
	f.a.Gateway.VideoProtocol = "minimax"
	preflight := func(want bool) {
		t.Helper()
		rec := httptest.NewRecorder()
		f.svc.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/reference-inputs?projectId="+f.project.ID+"&branchId="+f.project.BranchID+"&targetObjectId="+x.shot+"&modality=video", nil))
		var got struct {
			Ready       bool         `json:"ready"`
			References  []domain.Row `json:"references"`
			Unsupported []domain.Row `json:"unsupported"`
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Ready != want || want && (len(got.References) != 1 || len(got.Unsupported) != 0) || !want && len(got.Unsupported) == 0 {
			t.Fatal("typed prop/firstFrame actual GET preflight", want, rec.Code, rec.Body.String())
		}
	}
	preflight(true)
	x.reviewTake(t, x.shot, frameTake, "rejected")
	preflight(false)
	x.reviewTake(t, x.shot, frameTake, "approved")
	preflight(true)
	brief, err := f.a.Repo.LoadBrief(ctx, Scope{WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.p.UserID, ObjectIDs: []string{x.shot}})
	if err != nil {
		t.Fatal(err)
	}
	video := x.request()
	video.Modality = "video"
	video.Size = ""
	video.ReferenceAssetIDs = nil
	video.Budget.MaxImages = 0
	video.Budget.MaxVideos = 1
	video.Video = &gateway.VideoInput{DurationSeconds: 5, Resolution: "768P", Ratio: "adaptive"}
	video.ReferenceInputs = []ReferenceInputSelection{{BindingID: firstFrame, ExpectedRevision: 1}}
	video.ExpectedReferenceModel = "MiniMax-H3"
	video.ExpectedBriefDigest = ReferenceBriefDigest(brief)
	vRun := f.start(t, video)
	if vRun.FilmContinuity == nil || len(vRun.FilmContinuity.PropReferences) != 1 || len(vRun.ReferenceInputs) != 1 || vRun.ReferenceInputs[0].Role != "firstFrame" || len(vRun.ReferenceAssetIDs) != 0 {
		t.Fatal("props expanded legacy video controls", vRun)
	}
	// A provider reservation can wait after PrepareAttempt. Deleting the fixed
	// first-frame binding at that point must release this original hold and
	// never send the otherwise still valid frozen image to the video provider.
	meter := &referenceDispatchMeter{wait: func(context.Context, string, string) error {
		x.command(t, "reference.delete", domain.Row{"id": firstFrame}, map[string]int64{firstFrame: 1})
		return nil
	}}
	f.a.Meter = meter
	if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: vRun.ID, Step: 1}); err != nil || step.Outcome != "failed" || calls.Load() != 1 {
		t.Fatal("removed firstFrame crossed post-Meter video gate", step, err, calls.Load())
	}
	attempt, err := f.a.Repo.Attempt(ctx, vRun.ID+"-step-0001")
	if err != nil || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
		t.Fatal("lost video no-send proof", attempt, err)
	}
	referenceDispatchMeterReceipt(t, meter, vRun, "released")
	preflight(false)
	shotPropCommand(t, af, "reference.delete", domain.Row{"id": br}, map[string]int64{br: 1}, []string{prop, x.shot})
	if owned, err := f.a.Repo.PrepareAttempt(ctx, vRun, Attempt{RunID: vRun.ID, OperationID: vRun.ID + "-step-0001", Step: 1}); owned || err == nil {
		t.Fatal("withdrawn prop left video first-frame current", owned, err)
	}
	if err := f.a.Repo.checkReferenceFenceDispatch(ctx, vRun); err == nil {
		t.Fatal("withdrawn prop passed video final send gate")
	}
	if calls.Load() != 1 {
		t.Fatal("video freshness check dispatched provider", calls.Load())
	}
}

func TestShotPropPGHistoricalNovelSourceRelinkRestoresPreparation(t *testing.T) {
	f := newShotPropFixture(t)
	ids := seedShotPropNovelPins(t, f)
	ctx := context.Background()
	var propsRaw []byte
	if err := f.store.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, f.prop).Scan(&propsRaw); err != nil {
		t.Fatal(err)
	}
	var properties domain.Row
	_ = json.Unmarshal(propsRaw, &properties)
	sources, err := domain.ParseNovelPropSources(properties["novelCanonSources"])
	if err != nil || len(sources) != 1 {
		t.Fatal(sources, err)
	}
	next := sources[0]
	next.SourceHash = strings.Repeat("d", 64)
	next.CanonHash = strings.Repeat("e", 64)
	next.ChapterRevision = 2
	next.BasisRevisions = map[string]int64{}
	for kind, id := range ids {
		value := domain.Row{"version": 1, "digest": next.CanonHash, "parts": []domain.Row{{"key": kind + ":part-0", "digest": strings.Repeat("f", 64)}}}
		if kind == "canon-review" {
			value = domain.Row{"hash": next.CanonHash, "reviewedAt": time.Now().UTC().Format(time.RFC3339Nano)}
		}
		content := string(marshal(domain.Row{"format": "orafo:novel:v1", "scope": next.Scope, "kind": kind, "key": "active", "value": value}))
		shotPropCommand(t, f.assetReferenceFixture, "entity.update", domain.Row{"id": id, "content": content}, map[string]int64{id: 1}, []string{id})
		next.BasisRevisions[id] = 2
	}
	if w := f.postRun(t, f.body); w.Code != 409 {
		t.Fatal("old source stayed current after note updates", w.Code, w.Body.String())
	}
	fenceNoAdmission(t, f.referenceFenceFixture)
	history := append(sources, next)
	properties["novelCanonSources"] = history
	er := f.fence.References[0].SourceVersion.EntityRevision
	expected := map[string]int64{f.prop: er, next.Scope.ScriptID: 1}
	scope := []string{f.prop, next.Scope.ScriptID}
	for id, rev := range next.BasisRevisions {
		expected[id] = rev
		scope = append(scope, id)
	}
	shotPropCommand(t, f.assetReferenceFixture, "entity.update", domain.Row{"id": f.prop, "properties": properties}, expected, scope)
	er++
	spec := domain.ReferenceSpec{SourceEntityID: f.prop, TargetEntityID: f.target, TakeID: f.take, SourceRevision: er, Name: "重新核对的小说道具", Role: "object", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
	shotPropCommand(t, f.assetReferenceFixture, "reference.update", domain.Row{"id": f.binding, "spec": spec}, map[string]int64{f.binding: 2, f.prop: er, f.target: 1}, []string{f.prop, f.target})
	f.fence.References[0].SourceVersion.EntityRevision = er
	f.fence.References[0].SourceVersion.BindingRevision = 3
	f.fence.Target.PropBindings[0].BindingRevision = 3
	f.body["id"] = uuid.NewString()
	if w := f.postRun(t, f.body); w.Code != 202 {
		t.Fatal("historical old pins permanently blocked explicit current relink", w.Code, w.Body.String())
	}
	if err := f.store.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, f.prop).Scan(&propsRaw); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(propsRaw, &properties)
	kept, err := domain.ParseNovelPropSources(properties["novelCanonSources"])
	if err != nil || len(kept) != 2 || kept[0].SourceHash != sources[0].SourceHash || kept[1].SourceHash != next.SourceHash {
		t.Fatal("relink rewrote historical source", kept, err)
	}
}

func TestShotPropPGUnknownKeepsOriginalAttemptAfterDetach(t *testing.T) {
	f := newShotPropFixture(t)
	ctx := context.Background()
	var sends atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sends.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(provider.Close)
	f.a.Gateway = seedreamLoopbackGateway(provider)
	f.svc.Gateway = f.a.Gateway
	run := referenceDispatchRun(t, f.referenceFenceFixture)
	meter := &referenceDispatchMeter{}
	f.a.Meter = meter
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "unknown_outcome" || sends.Load() != 1 {
		t.Fatal(step, err, sends.Load())
	}
	original := referenceDispatchOriginal(t, f.referenceFenceFixture, run, "unknown_outcome", "pending_reconciliation")
	shotPropCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1}, []string{f.prop, f.target})
	for i := 0; i < 2; i++ {
		step, err = f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || step.Outcome != "unknown_outcome" || sends.Load() != 1 {
			t.Fatal("unknown prop was resent after detach", step, err, sends.Load())
		}
	}
	stored := referenceDispatchOriginal(t, f.referenceFenceFixture, run, "unknown_outcome", "pending_reconciliation")
	if string(marshal(stored)) != string(marshal(original)) {
		t.Fatal("unknown attempt replaced")
	}
	referenceDispatchMeterReceipt(t, meter, run, "held")
}

func TestShotPropPGFirstAttemptGateCreatesNoAttemptOrHold(t *testing.T) {
	for _, change := range []string{"unbind", "target-revision", "unadopted"} {
		t.Run(change, func(t *testing.T) {
			f := newShotPropFixture(t)
			ctx := context.Background()
			run := referenceDispatchRun(t, f.referenceFenceFixture)
			switch change {
			case "unbind":
				shotPropCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1}, []string{f.prop, f.target})
			case "target-revision":
				if _, err := f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, f.target); err != nil {
					t.Fatal(err)
				}
			case "unadopted":
				if _, err := f.store.Pool.Exec(ctx, `UPDATE takes SET selected=false WHERE id=$1`, f.take); err != nil {
					t.Fatal(err)
				}
			}
			attempt := Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1}
			if owned, err := f.a.Repo.PrepareAttempt(ctx, run, attempt); owned || err == nil {
				t.Fatal("stale props crossed first dispatch", owned, err)
			}
			var attempts, holds, runs int
			if err := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_budget),(SELECT count(*) FROM runtime_runs)`).Scan(&attempts, &holds, &runs); err != nil || attempts != 0 || holds != 0 || runs != 1 {
				t.Fatal(attempts, holds, runs, err)
			}
		})
	}
}

func TestShotPropPGGlobalReferenceAndPropActualBriefWireAndLateDetach(t *testing.T) {
	f := newShotPropFixture(t)
	ctx := context.Background()
	f.a.Repo.LoadBrief = func(ctx context.Context, scope Scope) (domain.BriefInputSnapshot, error) {
		return f.store.ResolveBriefInputs(ctx, f.p, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	}
	reference := uuid.NewString()
	shotPropCommand(t, f.assetReferenceFixture, "entity.create", domain.Row{"id": reference, "type": "reference", "title": "项目原件", "properties": domain.Row{"tags": []string{"orafo:reference"}}}, nil, []string{reference})
	asset := f.upload(t, f.project, reference, "global-original.png", coloredPNG(t, 40, 48, color.NRGBA{G: 160, B: 70, A: 255}))
	var take, sha string
	var er, tr int64
	if err := f.store.Pool.QueryRow(ctx, `SELECT t.id::text,e.revision,t.revision,a.sha256 FROM takes t JOIN creative_entities e ON e.id=t.entity_id JOIN assets a ON a.id=t.asset_id WHERE t.entity_id=$1 AND a.id=$2`, reference, asset).Scan(&take, &er, &tr, &sha); err != nil {
		t.Fatal(err)
	}
	binding := uuid.NewString()
	spec := domain.ReferenceSpec{SourceEntityID: reference, TakeID: take, SourceRevision: er, Name: "项目参考 · 全局原件", Role: "object", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
	shotPropCommand(t, f.assetReferenceFixture, "reference.bind", domain.Row{"id": binding, "spec": spec}, map[string]int64{reference: er}, []string{reference})
	global := ProjectReferenceFence{EntityID: reference, TakeID: take, AssetID: asset, SourceVersion: ReferenceSourceVersion{EntityRevision: er, TakeRevision: tr, SHA256: sha, BindingID: binding, BindingRevision: 1}}
	f.fence.References = append([]ProjectReferenceFence{global}, f.fence.References...)
	f.body["referenceAssetIds"] = []string{asset, f.asset}
	output := coloredPNG(t, 1536, 656, color.NRGBA{R: 60, B: 80, A: 255})
	var calls atomic.Int32
	var sent []string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Image []string `json:"image"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		sent = body.Image
		json.NewEncoder(w).Encode(domain.Row{"data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(output)}}})
	}))
	t.Cleanup(provider.Close)
	f.a.Gateway = seedreamLoopbackGateway(provider)
	f.svc.Gateway = f.a.Gateway
	run := referenceDispatchRun(t, f.referenceFenceFixture)
	if run.Brief == nil || len(run.Brief.References) != 2 {
		t.Fatal("fixture did not use real scoped Brief", run.Brief)
	}
	if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || step.Outcome != "completed" || calls.Load() != 1 || len(sent) != 2 {
		t.Fatal("real Brief did not consume both actual images", step, err, calls.Load(), sent)
	}
	for i, value := range sent {
		parts := strings.SplitN(value, ",", 2)
		if len(parts) != 2 {
			t.Fatal(value)
		}
		raw, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != f.fence.References[i].SourceVersion.SHA256 {
			t.Fatal("global/prop actual order or bytes changed", i)
		}
	}
	var selected bool
	if err := f.store.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, take).Scan(&selected); err != nil || selected {
		t.Fatal("global control silently adopted original upload", selected, err)
	}
	f.body["id"] = uuid.NewString()
	second := referenceDispatchRun(t, f.referenceFenceFixture)
	meter := &referenceDispatchMeter{wait: func(context.Context, string, string) error {
		shotPropCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": binding}, map[string]int64{binding: 1}, []string{reference})
		return nil
	}}
	f.a.Meter = meter
	if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: second.ID, Step: 1}); err != nil || step.Outcome != "failed" || calls.Load() != 1 {
		t.Fatal("global detach crossed mixed-input final gate", step, err, calls.Load())
	}
	attempt, err := f.a.Repo.Attempt(ctx, second.ID+"-step-0001")
	if err != nil || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" || attempt.Status != "failed" {
		t.Fatal("global detach lost original no-send receipt", attempt, err)
	}
	referenceDispatchMeterReceipt(t, meter, second, "released")
	if stored, err := f.a.Repo.Get(ctx, run.ID); err != nil || string(marshal(stored.ReferenceFence)) != string(marshal(run.ReferenceFence)) {
		t.Fatal("global detach rewrote historical mixed input", stored, err)
	}
}
