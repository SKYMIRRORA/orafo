package harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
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

type crossProjectPropFixture struct {
	shotPropFixture
	parent                          shotPropFixture
	link, handoff, script, document string
	notes                           map[string]string
}

func crossNovelID(scope domain.NovelPropScope, kind, key string) string {
	sum := sha256.Sum256(marshal([]string{"orafo:novel:v1", scope.ProjectID, scope.BranchID, scope.ScriptID, kind, key}))
	var id uuid.UUID
	copy(id[:], sum[:16])
	id[6], id[8] = id[6]&15|80, id[8]&63|128
	return id.String()
}

func crossPropCommand(t *testing.T, f assetReferenceFixture, id, kind string, payload domain.Row, expected map[string]int64, scope []string) domain.Result {
	t.Helper()
	result, err := f.store.Execute(context.Background(), f.p, domain.Command{CommandID: id, CorrelationID: id, SchemaVersion: 1, Type: kind, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: scope}, ExpectedRevisions: expected, Payload: marshal(payload)})
	if err != nil {
		t.Fatalf("%s: %v (%s)", kind, err, marshal(err))
	}
	return result
}

// Every grant in this fixture is produced by the real project, canonical script,
// note, episode-link and reuse commands. No SQL inserts manufacture its authority.
func newCrossProjectPropFixture(t *testing.T) crossProjectPropFixture {
	return newCrossProjectPropFixtureWithSource(t, false)
}

func newCrossProjectPropFixtureWithSource(t *testing.T, unselectedCandidate bool) crossProjectPropFixture {
	t.Helper()
	parent := newShotPropFixture(t)
	notes := seedShotPropNovelPins(t, parent)
	ctx := context.Background()
	if unselectedCandidate {
		parent.original = coloredPNG(t, 38, 44, color.NRGBA{R: 185, G: 20, A: 255})
		parent.asset = parent.upload(t, parent.project, parent.prop, "unselected-parent-candidate.png", parent.original)
		var status string
		var selected bool
		if err := parent.store.Pool.QueryRow(ctx, `SELECT id::text,status,selected FROM takes WHERE entity_id=$1 AND asset_id=$2`, parent.prop, parent.asset).Scan(&parent.take, &status, &selected); err != nil || status != "candidate" || selected {
			t.Fatal("original upload must remain unselected candidate", status, selected, err)
		}
		sum := sha256.Sum256(parent.original)
		parent.fence.References[0].SourceVersion.SHA256 = hex.EncodeToString(sum[:])
	}
	var props []byte
	if err := parent.store.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, parent.prop).Scan(&props); err != nil {
		t.Fatal(err)
	}
	var properties domain.Row
	_ = json.Unmarshal(props, &properties)
	sources, err := domain.ParseNovelPropSources(properties["novelCanonSources"])
	if err != nil || len(sources) != 1 {
		t.Fatal(sources, err)
	}
	scope := sources[0].Scope
	operation := uuid.NewString()
	name := "第1集 · 门廊交接"
	description := fmt.Sprintf("小说改编第1集；来源工程 %s；全文来源 %s。正文保存于本集剧本。", parent.project.ID, sources[0].SourceHash)
	child, err := parent.store.CreateProjectOperation(ctx, parent.p, name, "narrative", description, operation)
	if err != nil {
		t.Fatal(err)
	}
	f := parent.assetReferenceFixture
	f.project = child
	// Use one real asset service for original reads and candidate publication,
	// as the ordinary worker does. The generic fixture has a separate root.
	f.a.Sink = func(c context.Context, run Run, operation string, file gateway.Artifact) (string, error) {
		principal := f.p
		if err := f.store.Pool.QueryRow(c, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, principal.WorkspaceID, principal.UserID).Scan(&principal.Role); err != nil {
			return "", err
		}
		if principal.Role != "owner" && principal.Role != "editor" {
			return "", &RuntimeError{Code: "AUTH_REVOKED", Message: "current writer required"}
		}
		if err := f.store.CheckProject(c, principal, run.Scope.ProjectID); err != nil {
			return "", err
		}
		_, take, err := f.storage.RegisterOperationInBranchWithProvenance(c, principal, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], operation, file.Name, file.MIME, bytes.NewReader(file.Data), ArtifactProvenance(run, file.Provenance))
		return "take:" + take.ID, err
	}
	var script string
	var scriptRevision int64
	if err := f.store.Pool.QueryRow(ctx, `SELECT id::text,revision FROM creative_entities WHERE project_id=$1 AND branch_id=$2 AND type='script'`, child.ID, child.BranchID).Scan(&script, &scriptRevision); err != nil {
		t.Fatal(err)
	}
	sourceHash, outlineHash := strings.Repeat("a", 64), strings.Repeat("b", 64)
	key := fmt.Sprintf("source-%s:outline-%s:episode-1", sourceHash, outlineHash)
	document, block := crossNovelID(scope, "episode-document", key), crossNovelID(scope, "episode-block", key)
	body := "门廊的雨声中，红信封封蜡完整，来人把它交给机器人。"
	bodySum := sha256.Sum256([]byte(body))
	initialize := uuid.NewString()
	crossPropCommand(t, f, initialize, "script.initialize", domain.Row{"id": document, "entityId": script, "blocks": []domain.ScriptBlock{{ID: block, Kind: "raw", Text: body, ContentRevision: 1}}, "scenes": []domain.ScriptScene{}}, map[string]int64{script: scriptRevision, document: 0}, []string{script})
	// A lawful current edit must not invalidate the original handoff receipts.
	crossPropCommand(t, f, uuid.NewString(), "script.save", domain.Row{"id": document, "blocks": []domain.ScriptBlock{{ID: block, Kind: "raw", Text: body + "\n人工续改，不覆盖原交接。", ContentRevision: 2}}, "scenes": []domain.ScriptScene{}}, map[string]int64{script: scriptRevision + 1, document: 1}, []string{script})
	handoff := crossNovelID(scope, "handoff", key)
	journal := domain.Row{"version": 1, "operationId": operation, "actorId": f.p.UserID, "workspaceId": f.p.WorkspaceID, "number": 1, "sourceHash": sourceHash, "outlineHash": outlineHash, "bodyHash": hex.EncodeToString(bodySum[:]), "inputHash": strings.Repeat("d", 64), "request": domain.Row{"name": name, "kind": "narrative", "description": description}, "phase": "complete", "projectId": child.ID, "branchId": child.BranchID, "scriptId": script, "documentId": document, "briefCommandId": uuid.NewString(), "scriptCommandId": initialize}
	shotPropCommand(t, parent.assetReferenceFixture, "entity.create", domain.Row{"id": handoff, "type": "note", "title": "小说原交接", "content": string(marshal(domain.Row{"format": "orafo:novel:v1", "scope": scope, "kind": "handoff", "key": key, "value": journal})), "properties": domain.Row{"tags": []string{"orafo:novel:v1"}}}, nil, []string{handoff})
	link := uuid.NewString()
	crossPropCommand(t, f, uuid.NewString(), "novel.episode.link", domain.Row{"id": link, "parentProjectId": parent.project.ID, "parentBranchId": parent.project.BranchID, "parentScriptId": scope.ScriptID, "handoffNoteId": handoff}, map[string]int64{handoff: 1, link: 0}, []string{handoff, script})
	prop, take, shot := uuid.NewString(), uuid.NewString(), uuid.NewString()
	var sourceRevision, sourceTakeRevision int64
	if err := f.store.Pool.QueryRow(ctx, `SELECT e.revision,t.revision FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE e.id=$1 AND t.id=$2`, parent.prop, parent.take).Scan(&sourceRevision, &sourceTakeRevision); err != nil {
		t.Fatal(err)
	}
	crossPropCommand(t, f, uuid.NewString(), "novel.episode.prop.reuse", domain.Row{"id": take, "entityId": prop, "linkId": link, "sourceEntityId": parent.prop, "sourceTakeId": parent.take, "assetId": parent.asset, "sha256": parent.fence.References[0].SourceVersion.SHA256}, map[string]int64{link: 1, parent.prop: sourceRevision, parent.take: sourceTakeRevision, prop: 0}, []string{prop, parent.prop})
	var selected bool
	var status, asset string
	if err := f.store.Pool.QueryRow(ctx, `SELECT asset_id::text,status,selected FROM takes WHERE id=$1`, take).Scan(&asset, &status, &selected); err != nil || asset != parent.asset || status != "candidate" || selected {
		t.Fatal("reuse must retain original asset and require human adoption", asset, status, selected, err)
	}
	shotPropCommand(t, f, "entity.create", domain.Row{"id": shot, "type": "shot", "title": "本集镜头", "properties": domain.Row{"durationSeconds": 5}}, nil, []string{shot})
	shotPropCommand(t, f, "take.select", domain.Row{"id": take}, map[string]int64{prop: 1, take: 1}, []string{prop})
	var er, tr int64
	if err := f.store.Pool.QueryRow(ctx, `SELECT e.revision,t.revision FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE e.id=$1 AND t.id=$2`, prop, take).Scan(&er, &tr); err != nil {
		t.Fatal(err)
	}
	binding := uuid.NewString()
	shotPropCommand(t, f, "reference.bind", domain.Row{"id": binding, "spec": domain.ReferenceSpec{SourceEntityID: prop, TargetEntityID: shot, TakeID: take, SourceRevision: er, Name: "本镜道具 · 红信封", Role: "object", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}}, map[string]int64{prop: er, shot: 1}, []string{prop, shot})
	f.target = shot
	f.a.Repo.LoadBrief = func(c context.Context, scope Scope) (domain.BriefInputSnapshot, error) {
		return f.store.ResolveBriefInputs(c, f.p, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	}
	f.svc.SetBriefLoader(f.a.Repo.LoadBrief)
	fence := &ReferenceFence{References: []ProjectReferenceFence{{EntityID: prop, TakeID: take, AssetID: asset, SourceVersion: ReferenceSourceVersion{EntityRevision: er, TakeRevision: tr, SHA256: parent.fence.References[0].SourceVersion.SHA256, BindingID: binding, BindingRevision: 1}}}, Target: &ShotReferenceTargetFence{EntityID: shot, EntityRevision: 1, PropBindings: []ShotPropBindingFence{{binding, 1}}}}
	request := referenceRunBody(f, "沿原著的红信封制作本集镜头", "1536x656", []string{asset})
	request["referenceFence"] = fence
	return crossProjectPropFixture{shotPropFixture: shotPropFixture{referenceFenceFixture: referenceFenceFixture{assetReferenceFixture: f, asset: asset, take: take, binding: binding, body: request, fence: fence}, prop: prop, original: parent.original}, parent: parent, link: link, handoff: handoff, script: script, document: document, notes: notes}
}

func (f crossProjectPropFixture) change(t *testing.T, kind string) {
	t.Helper()
	ctx := context.Background()
	var err error
	switch kind {
	case "source", "canon", "canon-review":
		_, err = f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, f.notes[kind])
	case "handoff":
		_, err = f.store.Pool.Exec(ctx, `UPDATE creative_entities SET content=jsonb_set(content::jsonb,'{value,phase}','"created"')::text,revision=revision+1 WHERE id=$1`, f.handoff)
	case "source-prop":
		_, err = f.store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, f.parent.prop)
	case "source-take":
		_, err = f.store.Pool.Exec(ctx, `UPDATE takes SET revision=revision+1 WHERE id=$1`, f.parent.take)
	case "source-sha":
		_, err = f.store.Pool.Exec(ctx, `UPDATE assets SET sha256=$2 WHERE id=$1`, f.asset, strings.Repeat("c", 64))
	case "parent-archive":
		_, err = f.store.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, f.parent.project.ID)
	case "link":
		_, err = f.store.Pool.Exec(ctx, `UPDATE novel_episode_links SET active=false WHERE id=$1`, f.link)
	case "unbind":
		shotPropCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1}, []string{f.prop, f.target})
	case "revoke":
		_, err = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
	default:
		t.Fatal("unknown mutation", kind)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestCrossProjectPropPGOriginalWireAndUnadoptedOutput(t *testing.T) {
	for _, unselected := range []bool{false, true} {
		name := "adopted-parent"
		if unselected {
			name = "unselected-parent-candidate"
		}
		t.Run(name, func(t *testing.T) { crossProjectPropWire(t, newCrossProjectPropFixtureWithSource(t, unselected)) })
	}
}

func crossProjectPropWire(t *testing.T, f crossProjectPropFixture) {
	t.Helper()
	ctx := context.Background()
	var sourceBefore []byte
	if err := f.store.Pool.QueryRow(ctx, `SELECT to_jsonb(t) FROM takes t WHERE id=$1`, f.parent.take).Scan(&sourceBefore); err != nil {
		t.Fatal(err)
	}
	localSource := uuid.NewString()
	shotPropCommand(t, f.assetReferenceFixture, "entity.create", domain.Row{"id": localSource, "type": "reference", "title": "本地全局辅助图", "properties": domain.Row{"tags": []string{"orafo:reference"}}}, nil, []string{localSource})
	localRaw := coloredPNG(t, 40, 48, color.NRGBA{G: 190, A: 255})
	localAsset := f.upload(t, f.project, localSource, "local-global.png", localRaw)
	var local ProjectReferenceFence
	local.AssetID = localAsset
	if err := f.store.Pool.QueryRow(ctx, `SELECT e.id::text,t.id::text,e.revision,t.revision,a.sha256 FROM creative_entities e JOIN takes t ON t.entity_id=e.id JOIN assets a ON a.id=t.asset_id WHERE e.id=$1 AND a.id=$2`, localSource, localAsset).Scan(&local.EntityID, &local.TakeID, &local.SourceVersion.EntityRevision, &local.SourceVersion.TakeRevision, &local.SourceVersion.SHA256); err != nil {
		t.Fatal(err)
	}
	global := uuid.NewString()
	local.SourceVersion.BindingID, local.SourceVersion.BindingRevision = global, 1
	shotPropCommand(t, f.assetReferenceFixture, "reference.bind", domain.Row{"id": global, "spec": domain.ReferenceSpec{SourceEntityID: localSource, TakeID: local.TakeID, SourceRevision: local.SourceVersion.EntityRevision, Name: "项目参考 · 本地辅助图", Role: "object", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Priority: 40, Range: domain.ReferenceRange{Kind: "whole"}}}, map[string]int64{localSource: local.SourceVersion.EntityRevision}, []string{localSource})
	f.fence.References = append(f.fence.References, local)
	f.body["referenceAssetIds"] = []string{f.asset, localAsset}
	output := coloredPNG(t, 1536, 656, color.NRGBA{B: 200, A: 255})
	var sends atomic.Int32
	var images []string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sends.Add(1)
		var body struct {
			Image []string `json:"image"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		images = body.Image
		_ = json.NewEncoder(w).Encode(domain.Row{"data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(output)}}})
	}))
	t.Cleanup(provider.Close)
	f.a.Gateway, f.svc.Gateway = seedreamLoopbackGateway(provider), seedreamLoopbackGateway(provider)
	f.body["imageCapabilityId"] = gateway.SeedreamReferenceCapability
	run := referenceDispatchRun(t, f.referenceFenceFixture)
	if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || step.Outcome != "completed" || sends.Load() != 1 || len(images) != 2 || images[0] != dataURI(f.original) || images[1] != dataURI(localRaw) {
		t.Fatal("foreign original never reached original wire", step, err, sends.Load(), len(images))
	}
	var assetProject, status string
	var selected bool
	if err := f.store.Pool.QueryRow(ctx, `SELECT a.project_id::text,t.status,t.selected FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.entity_id=$1 ORDER BY t.created_at DESC LIMIT 1`, f.target).Scan(&assetProject, &status, &selected); err != nil || assetProject != f.project.ID || status != "candidate" || selected {
		t.Fatal("output escaped original child target or adopted itself", assetProject, status, selected, err)
	}
	var n int
	if err := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE id=$1 AND project_id=$2`, f.asset, f.parent.project.ID).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if origin, err := AuthorizeShotPropAsset(ctx, f.store.Pool, run.Scope, f.asset); err != nil || origin != f.parent.project.ID {
		t.Fatal(origin, err)
	}
	if err := f.store.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, f.target).Scan(&f.fence.Target.EntityRevision); err != nil {
		t.Fatal(err)
	}
	f.body["id"] = uuid.NewString()
	second := referenceDispatchRun(t, f.referenceFenceFixture)
	meter := &referenceDispatchMeter{wait: func(context.Context, string, string) error {
		shotPropCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": global}, map[string]int64{global: 1}, []string{localSource})
		return nil
	}}
	f.a.Meter = meter
	if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: second.ID, Step: 1}); err != nil || step.Outcome != "failed" || sends.Load() != 1 {
		t.Fatal("removed local global reference crossed foreign-prop mixed wire gate", step, err, sends.Load())
	}
	referenceDispatchMeterReceipt(t, meter, second, "released")
	var sourceAfter []byte
	if err := f.store.Pool.QueryRow(ctx, `SELECT to_jsonb(t) FROM takes t WHERE id=$1`, f.parent.take).Scan(&sourceAfter); err != nil || !bytes.Equal(sourceBefore, sourceAfter) {
		t.Fatal("child adoption/execution changed original parent Take", string(sourceBefore), string(sourceAfter), err)
	}
}

func TestCrossProjectPropPGFreshnessAtEveryDispatchMoment(t *testing.T) {
	for _, moment := range []string{"admission", "prepare", "meter"} {
		for _, kind := range []string{"source", "canon", "canon-review", "handoff", "source-prop", "source-take", "source-sha", "parent-archive", "link", "unbind", "revoke"} {
			t.Run(moment+"/"+kind, func(t *testing.T) {
				f := newCrossProjectPropFixture(t)
				ctx := context.Background()
				if moment == "admission" {
					f.change(t, kind)
					if w := f.postRun(t, f.body); w.Code == http.StatusAccepted {
						t.Fatal("stale original admitted", w.Body.String())
					}
					fenceNoAdmission(t, f.referenceFenceFixture)
					return
				}
				run := referenceDispatchRun(t, f.referenceFenceFixture)
				if moment == "prepare" {
					f.change(t, kind)
					if owned, err := f.a.Repo.PrepareAttempt(ctx, run, Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1}); owned || err == nil {
						t.Fatal("stale original owned a new attempt", owned, err)
					}
					var attempts, holds int
					if err := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_budget)`).Scan(&attempts, &holds); err != nil || attempts != 0 || holds != 0 {
						t.Fatal(attempts, holds, err)
					}
					return
				}
				meter := &referenceDispatchMeter{wait: func(context.Context, string, string) error { f.change(t, kind); return nil }}
				f.a.Meter = meter
				if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || step.Outcome != "failed" {
					t.Fatal("post-Meter source change crossed final gate", step, err)
				}
				attempt, err := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
				if err != nil || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
					t.Fatal("lost original no-send receipt", attempt, err)
				}
				referenceDispatchMeterReceipt(t, meter, run, "released")
			})
		}
	}
}

func TestCrossProjectPropPGUnknownKeepsOriginalReceiptAfterParentWithdrawn(t *testing.T) {
	f := newCrossProjectPropFixture(t)
	var sends atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sends.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(provider.Close)
	f.a.Gateway, f.svc.Gateway = seedreamLoopbackGateway(provider), seedreamLoopbackGateway(provider)
	run := referenceDispatchRun(t, f.referenceFenceFixture)
	meter := &referenceDispatchMeter{}
	f.a.Meter = meter
	ctx := context.Background()
	if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || step.Outcome != "unknown_outcome" || sends.Load() != 1 {
		t.Fatal(step, err, sends.Load())
	}
	original := referenceDispatchOriginal(t, f.referenceFenceFixture, run, "unknown_outcome", "pending_reconciliation")
	f.change(t, "link")
	for i := 0; i < 2; i++ {
		if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || step.Outcome != "unknown_outcome" || sends.Load() != 1 {
			t.Fatal("withdrawn parent caused resend", step, err, sends.Load())
		}
	}
	stored := referenceDispatchOriginal(t, f.referenceFenceFixture, run, "unknown_outcome", "pending_reconciliation")
	if string(marshal(original)) != string(marshal(stored)) {
		t.Fatal("original receipt changed")
	}
	referenceDispatchMeterReceipt(t, meter, run, "held")
}

func TestCrossProjectPropPGForeignGrantIsNotAnUnboundAssetPermission(t *testing.T) {
	for _, kind := range []string{"no-edge", "unadopted", "candidate", "different-shot", "no-target", "global-only"} {
		t.Run(kind, func(t *testing.T) {
			f := newCrossProjectPropFixture(t)
			f.change(t, "unbind")
			delete(f.body, "referenceFence")
			switch kind {
			case "unadopted", "candidate":
				status := "accepted"
				if kind == "candidate" {
					status = "candidate"
				}
				if _, err := f.store.Pool.Exec(context.Background(), `UPDATE takes SET selected=false,status=$2 WHERE id=$1`, f.take, status); err != nil {
					t.Fatal(err)
				}
			case "different-shot":
				other := uuid.NewString()
				shotPropCommand(t, f.assetReferenceFixture, "entity.create", domain.Row{"id": other, "type": "shot", "title": "没有使用该道具的另一镜"}, nil, []string{other})
				f.body["targetObjectId"] = other
			case "no-target":
				f.body["targetObjectId"] = ""
			case "global-only":
				global := uuid.NewString()
				ref := f.fence.References[0]
				_, err := f.store.Execute(context.Background(), f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "reference.bind", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{f.prop}}, ExpectedRevisions: map[string]int64{f.prop: ref.SourceVersion.EntityRevision}, Payload: marshal(domain.Row{"id": global, "spec": domain.ReferenceSpec{SourceEntityID: f.prop, TakeID: f.take, SourceRevision: ref.SourceVersion.EntityRevision, Name: "项目参考 · 原著道具", Role: "object", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Range: domain.ReferenceRange{Kind: "whole"}}})})
				if err == nil {
					t.Fatal("foreign original was saved as an unsupported global image binding")
				}
				ref.SourceVersion.BindingID = global
				f.body["referenceFence"] = &ReferenceFence{References: []ProjectReferenceFence{ref}}
			}
			if w := f.postRun(t, f.body); w.Code == http.StatusAccepted {
				t.Fatal("raw foreign grant bypassed actual confirmed shot edge", w.Body.String())
			}
			fenceNoAdmission(t, f.referenceFenceFixture)
		})
	}
}

func TestCrossProjectPropPGLockedParentFailsClosedWithoutWaiting(t *testing.T) {
	f := newCrossProjectPropFixture(t)
	ctx := context.Background()
	run := referenceDispatchRun(t, f.referenceFenceFixture)
	tx, err := f.store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT id FROM projects WHERE id=$1 FOR UPDATE`, f.parent.project.ID); err != nil {
		t.Fatal(err)
	}
	bounded, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	started := time.Now()
	owned, err := f.a.Repo.PrepareAttempt(bounded, run, Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1})
	if owned || err == nil || bounded.Err() != nil || time.Since(started) > time.Second {
		t.Fatal("parent contention waited or became an admitted/unknown dispatch", owned, err, bounded.Err())
	}
}

func TestCrossProjectPropPGStaleParentOnlyBlocksTheUsingShot(t *testing.T) {
	f := newCrossProjectPropFixture(t)
	other := uuid.NewString()
	shotPropCommand(t, f.assetReferenceFixture, "entity.create", domain.Row{"id": other, "type": "shot", "title": "不使用原著道具的空镜"}, nil, []string{other})
	f.change(t, "canon")
	if w := f.postRun(t, f.body); w.Code == http.StatusAccepted {
		t.Fatal("using shot accepted stale original", w.Body.String())
	}
	fenceNoAdmission(t, f.referenceFenceFixture)
	// ResolveBriefInputs reads the complete child snapshot, including A's stale
	// grant projection. That read must not turn an unrelated B into a dependency.
	body := referenceRunBody(f.assetReferenceFixture, "本集另一个空镜", "1024x1024", []string{})
	body["targetObjectId"] = other
	body["referenceFence"] = &ReferenceFence{References: []ProjectReferenceFence{}, Target: &ShotReferenceTargetFence{EntityID: other, EntityRevision: 1, PropBindings: []ShotPropBindingFence{}}}
	w := f.postRun(t, body)
	var run Run
	if w.Code != http.StatusAccepted || json.Unmarshal(w.Body.Bytes(), &run) != nil {
		t.Fatal("stale A grant blocked unrelated B", w.Code, w.Body.String())
	}
	run, err := f.a.Repo.Transition(context.Background(), run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = f.a.Repo.checkReferenceFenceDispatch(context.Background(), run); err != nil {
		t.Fatal("unrelated B inherited A source pins at final gate", err)
	}
}

func TestCrossProjectPropPGTypedFilmOriginalsAndVideoLastGate(t *testing.T) {
	for _, late := range []string{"parent-take", "first-frame-binding"} {
		t.Run(late, func(t *testing.T) {
			f := newCrossProjectPropFixture(t)
			ctx := context.Background()
			x := &filmRuntimeFixture{f: &refRuntimeFixture{a: f.a, s: f.store, p: f.p, project: f.project, svc: f.svc, assetStore: f.storage, target: f.target}, robot: uuid.NewString(), girl: uuid.NewString(), scene: uuid.NewString(), shot: f.target}
			for _, entity := range []struct {
				id, kind, title string
				design          domain.Row
			}{{x.robot, "character", "送货机器人", filmRuntimeCharacter("机器人")}, {x.scene, "location", "门廊", filmRuntimeScene()}} {
				x.command(t, "entity.create", domain.Row{"id": entity.id, "type": entity.kind, "title": entity.title, "properties": domain.Row{"filmContinuity": entity.design}}, nil)
				material, _, err := filmStageMaterial(filmContinuityEntity{ID: entity.id, Kind: entity.kind, Title: entity.title, Design: entity.design}, nil, "image")
				if err != nil {
					t.Fatal(err)
				}
				raw := coloredPNG(t, 36+len(x.assets), 42, color.NRGBA{G: uint8(60 + len(x.assets)*50), A: 255})
				asset, take, err := f.storage.RegisterOperationInBranchWithProvenance(ctx, f.p, f.project.ID, f.project.BranchID, entity.id, uuid.NewString(), "adopted-local.png", "image/png", bytes.NewReader(raw), domain.Row{"filmStageSourceDigest": filmStageDigest(material), "filmProjectionVersion": 2})
				if err != nil {
					t.Fatal(err)
				}
				x.selectTake(t, entity.id, take.ID)
				x.reviewTake(t, entity.id, take.ID, "approved")
				x.assets = append(x.assets, asset.ID)
			}
			x.shotDesign = filmRuntimeShot(x.robot, x.girl, x.scene)
			for _, key := range []string{"startState", "endState"} {
				state := domain.DecodeRow(x.shotDesign[key])
				actors := []domain.Row{}
				for _, actor := range filmRows(state["actors"]) {
					if domain.String(actor, "actorId") == x.robot {
						actors = append(actors, actor)
					}
				}
				state["actors"] = actors
				x.shotDesign[key] = state
			}
			action := domain.DecodeRow(x.shotDesign["action"])
			action["actorId"] = x.robot
			x.shotDesign["action"] = action
			x.updateDesign(t, x.shot, x.shotDesign)
			for _, pair := range []struct{ id, kind string }{{x.robot, "character_in_shot"}, {x.scene, "location_in_shot"}} {
				x.command(t, "relation.create", domain.Row{"id": uuid.NewString(), "sourceId": pair.id, "targetId": x.shot, "type": pair.kind}, nil)
			}
			f.fence.Target.EntityRevision = x.revision(t, "creative_entities", x.shot)
			ordered := []string{f.asset, x.assets[1], x.assets[0]}
			for _, asset := range ordered[1:] {
				ref := ProjectReferenceFence{AssetID: asset}
				if err := f.store.Pool.QueryRow(ctx, `SELECT e.id::text,t.id::text,e.revision,t.revision,a.sha256 FROM takes t JOIN creative_entities e ON e.id=t.entity_id JOIN assets a ON a.id=t.asset_id WHERE t.project_id=$1 AND t.branch_id=$2 AND t.asset_id=$3 AND t.selected`, f.project.ID, f.project.BranchID, asset).Scan(&ref.EntityID, &ref.TakeID, &ref.SourceVersion.EntityRevision, &ref.SourceVersion.TakeRevision, &ref.SourceVersion.SHA256); err != nil {
					t.Fatal(err)
				}
				f.fence.References = append(f.fence.References, ref)
			}
			f.body["referenceAssetIds"], f.body["size"], f.body["imageCapabilityId"] = ordered, "1024x1024", gateway.SeedreamReferenceCapability
			output := coloredPNG(t, 1024, 1024, color.NRGBA{B: 180, A: 255})
			var sends atomic.Int32
			var wire struct {
				Image  []string `json:"image"`
				Prompt string   `json:"prompt"`
			}
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sends.Add(1)
				if err := json.NewDecoder(r.Body).Decode(&wire); err != nil {
					t.Error(err)
				}
				_ = json.NewEncoder(w).Encode(domain.Row{"data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(output)}}})
			}))
			t.Cleanup(provider.Close)
			f.a.Gateway, f.svc.Gateway = seedreamLoopbackGateway(provider), seedreamLoopbackGateway(provider)
			run := referenceDispatchRun(t, f.referenceFenceFixture)
			if run.FilmContinuity == nil || len(run.FilmContinuity.PropReferences) != 1 || len(run.FilmContinuity.ReviewedImages) != 2 || run.FilmContinuity.PropReferences[0].AssetOrigin == nil || run.FilmContinuity.PropReferences[0].AssetOrigin.SourceProjectID != f.parent.project.ID {
				t.Fatal("typed original source audit missing", run.FilmContinuity)
			}
			if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || step.Outcome != "completed" || sends.Load() != 1 || len(wire.Image) != 3 {
				t.Fatal(step, err, sends.Load(), wire)
			}
			for i, encoded := range wire.Image {
				parts := strings.SplitN(encoded, ",", 2)
				if len(parts) != 2 {
					t.Fatal(encoded)
				}
				raw, err := base64.StdEncoding.DecodeString(parts[1])
				sum := sha256.Sum256(raw)
				if err != nil || hex.EncodeToString(sum[:]) != f.fence.References[i].SourceVersion.SHA256 {
					t.Fatal("typed three-image original SHA/order changed", i, err)
				}
			}
			var frame, status string
			var selected bool
			if err := f.store.Pool.QueryRow(ctx, `SELECT id::text,status,selected FROM takes WHERE entity_id=$1 ORDER BY created_at DESC LIMIT 1`, x.shot).Scan(&frame, &status, &selected); err != nil || selected || status != "candidate" {
				t.Fatal(frame, status, selected, err)
			}
			x.selectTake(t, x.shot, frame)
			x.reviewTake(t, x.shot, frame, "approved")
			first := uuid.NewString()
			shotRevision := x.revision(t, "creative_entities", x.shot)
			x.command(t, "reference.bind", domain.Row{"id": first, "spec": domain.ReferenceSpec{SourceEntityID: x.shot, TargetEntityID: x.shot, TakeID: frame, SourceRevision: shotRevision, Name: "本镜固定首帧", Role: "firstFrame", VersionPolicy: "fixed", Polarity: "include", Status: "confirmed", Origin: "manual", Range: domain.ReferenceRange{Kind: "whole"}}}, map[string]int64{x.shot: shotRevision})
			f.a.Gateway.Video = gateway.Channel{Endpoint: provider.URL, Model: "MiniMax-H3", APIKey: "local-only", AllowHTTP: true}
			f.a.Gateway.VideoProtocol = "minimax"
			f.svc.Gateway = f.a.Gateway
			preflight := func(want bool) {
				t.Helper()
				rec := httptest.NewRecorder()
				f.svc.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/reference-inputs?projectId="+f.project.ID+"&branchId="+f.project.BranchID+"&targetObjectId="+x.shot+"&modality=video", nil))
				var got struct {
					Ready bool `json:"ready"`
				}
				if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Ready != want {
					t.Fatal("cross-project typed video GET", want, rec.Code, rec.Body.String())
				}
			}
			preflight(true)
			brief, err := f.a.Repo.LoadBrief(ctx, Scope{WorkspaceID: f.p.WorkspaceID, ActorID: f.p.UserID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ObjectIDs: []string{x.shot}})
			if err != nil {
				t.Fatal(err)
			}
			video := CreateRunRequest{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: x.shot, Goal: "按已审首帧制作", Modality: "video", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxVideos: 1, MaxOutputTokens: 128, MaxDurationSeconds: 600}, Video: &gateway.VideoInput{DurationSeconds: 5, Resolution: "768P", Ratio: "adaptive"}, ReferenceInputs: []ReferenceInputSelection{{BindingID: first, ExpectedRevision: 1}}, ExpectedReferenceModel: "MiniMax-H3", ExpectedBriefDigest: ReferenceBriefDigest(brief)}
			vRun := x.f.start(t, video)
			meter := &referenceDispatchMeter{wait: func(context.Context, string, string) error {
				if late == "parent-take" {
					f.change(t, "source-take")
				} else {
					x.command(t, "reference.delete", domain.Row{"id": first}, map[string]int64{first: 1})
				}
				return nil
			}}
			f.a.Meter = meter
			if step, err := f.a.ExecuteStep(ctx, StepInput{RunID: vRun.ID, Step: 1}); err != nil || step.Outcome != "failed" || sends.Load() != 1 {
				t.Fatal("video crossed original parent/frame final gate", step, err, sends.Load())
			}
			attempt, err := f.a.Repo.Attempt(ctx, vRun.ID+"-step-0001")
			if err != nil || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
				t.Fatal(attempt, err)
			}
			referenceDispatchMeterReceipt(t, meter, vRun, "released")
			preflight(false)
		})
	}
}
