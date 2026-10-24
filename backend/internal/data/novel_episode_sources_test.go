package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"orafo/internal/domain"
)

type novelEpisodeFixture struct {
	s                                                             *Store
	p                                                             Principal
	parent, child                                                 domain.Project
	parentScript, childScript, doc, note, link, prop, take, asset string
	source                                                        domain.NovelPropSource
	noteValue                                                     domain.Row
	linkCommand                                                   domain.Command
	body                                                          string
}

func novelRejectionCode(err error) string {
	if errorCode(err) != "command_rejected" {
		return errorCode(err)
	}
	var de *domain.Error
	if errors.As(err, &de) {
		return domain.String(domain.DecodeRow(domain.DecodeRow(de.Details)["commandAdmission"]), "code")
	}
	return ""
}

func TestNovelEpisodeRecordIDMatchesOriginalFrontendProtocol(t *testing.T) {
	scope := domain.NovelPropScope{ProjectID: "11111111-1111-4111-8111-111111111111", BranchID: "22222222-2222-4222-8222-222222222222", ScriptID: "33333333-3333-4333-8333-333333333333"}
	if got := novelRecordUUID(scope, "handoff", "source-x:outline-y:episode-1"); got != "d45d0294-d712-54d4-a129-132dc26ae5cb" {
		t.Fatal("original JS array/SHA256/version-bit identity changed", got)
	}
}

func TestNovelEpisodeSourceReadBudgetIsCumulative(t *testing.T) {
	t.Run("rows-across-props", func(t *testing.T) {
		b := novelEpisodeReadBudget{}
		for i := 0; i < novelEpisodeReadMaxRows; i++ {
			if err := b.admit([]byte(`{}`)); err != nil {
				t.Fatal(i, err)
			}
		}
		if err := b.admit([]byte(`{}`)); errorCode(err) != "source_unavailable" || b.rows != novelEpisodeReadMaxRows {
			t.Fatal("combined source/candidate/asset rows silently truncated", b, err)
		}
	})
	t.Run("bytes-across-props", func(t *testing.T) {
		b := novelEpisodeReadBudget{}
		one := []byte(strings.Repeat("x", novelEpisodeReadMaxBytes/2))
		if err := b.admit(one); err != nil {
			t.Fatal(err)
		}
		if err := b.admit(one); err != nil {
			t.Fatal(err)
		}
		if err := b.admit([]byte(`{}`)); errorCode(err) != "source_unavailable" || b.bytes != novelEpisodeReadMaxBytes {
			t.Fatal("per-prop caps multiplied byte budget", b, err)
		}
	})
}

func newNovelEpisodeFixture(t *testing.T) novelEpisodeFixture {
	t.Helper()
	ctx := context.Background()
	s, p, parent := fixture(t)
	f := novelEpisodeFixture{s: s, p: p, parent: parent, parentScript: domain.ID(), doc: domain.ID(), link: domain.ID(), prop: domain.ID(), take: domain.ID(), asset: domain.ID(), body: "原始分集正文。"}
	run := func(project domain.Project, kind string, payload domain.Row, ids []string, revs map[string]int64) domain.Command {
		t.Helper()
		c := envelope(p, project, kind, payload, ids, revs)
		if _, e := s.Execute(ctx, p, c); e != nil {
			t.Fatalf("fixture %s: %v", kind, e)
		}
		return c
	}
	run(parent, "entity.create", domain.Row{"id": f.parentScript, "type": "script", "title": "原著"}, []string{f.parentScript}, nil)
	scope := domain.NovelPropScope{ProjectID: parent.ID, BranchID: parent.BranchID, ScriptID: f.parentScript}
	f.source = domain.NovelPropSource{Scope: scope, SourceHash: strings.Repeat("a", 64), ChapterRevision: 1, CanonHash: strings.Repeat("b", 64), CanonEntityID: "chapter:e:key", Evidence: []domain.NovelPropEvidence{{Start: 0, End: 2, Quote: "钥匙"}}, BasisRevisions: map[string]int64{}}
	for _, kind := range []string{"source", "canon", "canon-review"} {
		id := novelRecordUUID(scope, kind, "active")
		value := domain.Row{"version": 1, "digest": f.source.CanonHash, "parts": []any{domain.Row{"key": kind + ":part", "digest": strings.Repeat("c", 64)}}}
		if kind == "canon-review" {
			value = domain.Row{"hash": f.source.CanonHash, "reviewedAt": time.Now().UTC().Format(time.RFC3339Nano)}
		}
		content := string(marshalJSON(domain.Row{"format": "orafo:novel:v1", "scope": scope, "kind": kind, "key": "active", "value": value}))
		run(parent, "entity.create", domain.Row{"id": id, "type": "note", "title": kind, "content": content, "properties": domain.Row{"tags": []string{"orafo:novel:v1"}}}, []string{id}, nil)
		f.source.BasisRevisions[id] = 1
	}
	ids := []string{f.prop}
	for id := range f.source.BasisRevisions {
		ids = append(ids, id)
	}
	run(parent, "entity.create", domain.Row{"id": f.prop, "type": "prop", "title": "铜钥匙", "content": "弯柄原著钥匙", "properties": domain.Row{"novelCanonSources": []domain.NovelPropSource{f.source}}}, ids, f.source.BasisRevisions)
	run(parent, "asset.import", domain.Row{"asset": domain.Row{"id": f.asset, "name": "key.png", "mime_type": "image/png", "size": 24, "sha256": strings.Repeat("d", 64), "storage_key": "original/key.png", "width": 32, "height": 32}, "take": domain.Row{"id": f.take, "entity_id": f.prop, "asset_id": f.asset, "label": "未采用的原候选", "provenance": domain.Row{"runId": domain.ID(), "approved": true}}}, []string{f.prop}, nil)
	request := ProjectCreationRequest{Name: "第1集 · 渡口", Kind: "narrative", Description: fmt.Sprintf("小说改编第1集；来源工程 %s；全文来源 %s。正文保存于本集剧本。", parent.ID, f.source.SourceHash)}
	operation := domain.ID()
	var e error
	f.child, e = s.CreateProjectOperation(ctx, p, request.Name, request.Kind, request.Description, operation)
	if e != nil {
		t.Fatal(e)
	}
	snap, e := s.SnapshotBranch(ctx, p, f.child.ID, f.child.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for _, entity := range snap.Entities {
		if domain.String(entity, "type") == "script" {
			f.childScript = domain.String(entity, "id")
		}
	}
	init := run(f.child, "script.initialize", domain.Row{"id": f.doc, "entityId": f.childScript, "blocks": []domain.ScriptBlock{{ID: domain.ID(), Kind: "raw", Text: f.body, ContentRevision: 1}}, "scenes": []domain.ScriptScene{}}, []string{f.childScript}, map[string]int64{f.childScript: 1, f.doc: 0})
	// The current child is deliberately a later, multi-block editable script.
	run(f.child, "script.save", domain.Row{"id": f.doc, "blocks": []domain.ScriptBlock{{ID: domain.ID(), Kind: "action", Text: "作者后续正文。", ContentRevision: 1}, {ID: domain.ID(), Kind: "action", Text: "新一段。", ContentRevision: 1}}, "scenes": []domain.ScriptScene{}}, []string{f.childScript}, map[string]int64{f.doc: 1, f.childScript: 2})
	key := fmt.Sprintf("source-%s:outline-%s:episode-1", f.source.SourceHash, strings.Repeat("e", 64))
	f.note = novelRecordUUID(scope, "handoff", key)
	f.noteValue = domain.Row{"version": 1, "operationId": operation, "actorId": p.UserID, "workspaceId": p.WorkspaceID, "number": 1, "sourceHash": f.source.SourceHash, "outlineHash": strings.Repeat("e", 64), "bodyHash": Hash(f.body), "inputHash": strings.Repeat("f", 64), "request": request, "phase": "complete", "projectId": f.child.ID, "branchId": f.child.BranchID, "scriptId": f.childScript, "documentId": f.doc, "briefCommandId": domain.ID(), "scriptCommandId": init.CommandID}
	run(parent, "entity.create", domain.Row{"id": f.note, "type": "note", "title": "原分集交接", "content": string(marshalJSON(domain.Row{"format": "orafo:novel:v1", "scope": scope, "kind": "handoff", "key": key, "value": f.noteValue})), "properties": domain.Row{"tags": []string{"orafo:novel:v1"}}}, []string{f.note}, nil)
	f.linkCommand = envelope(p, f.child, domain.NovelEpisodeLinkCommand, domain.Row{"id": f.link, "parentProjectId": parent.ID, "parentBranchId": parent.BranchID, "parentScriptId": f.parentScript, "handoffNoteId": f.note}, []string{f.note, f.childScript}, map[string]int64{f.note: 1, f.link: 0})
	return f
}
func (f novelEpisodeFixture) linkSource(t *testing.T) {
	t.Helper()
	if _, e := f.s.Execute(context.Background(), f.p, f.linkCommand); e != nil {
		t.Fatal("link original proof", e)
	}
}
func (f novelEpisodeFixture) reuse(t *testing.T, target string) domain.Command {
	t.Helper()
	revs := map[string]int64{f.link: 1, target: 0}
	for id, table := range map[string]string{f.prop: "creative_entities", f.take: "takes"} {
		var revision int64
		if e := f.s.Pool.QueryRow(context.Background(), `SELECT revision FROM `+table+` WHERE id=$1`, id).Scan(&revision); e != nil {
			t.Fatal(e)
		}
		revs[id] = revision
	}
	return envelope(f.p, f.child, domain.NovelEpisodePropReuseCommand, domain.Row{"id": domain.ID(), "entityId": target, "linkId": f.link, "sourceEntityId": f.prop, "sourceTakeId": f.take, "assetId": f.asset, "sha256": strings.Repeat("d", 64)}, []string{target, f.prop}, revs)
}

func TestNovelEpisodePGOriginalProofSameAssetReceiptAndChildEditing(t *testing.T) {
	f := newNovelEpisodeFixture(t)
	ctx := context.Background()
	f.linkSource(t)
	before, e := f.s.SnapshotBranch(ctx, f.p, f.child.ID, f.child.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	target := domain.ID()
	c := f.reuse(t, target)
	var wg sync.WaitGroup
	results := make([]domain.Result, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) { defer wg.Done(); results[i], errs[i] = f.s.Execute(ctx, f.p, c) }(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0].Replayed == results[1].Replayed {
		t.Fatal("same-ID atomic reuse", results, errs)
	}
	var payload domain.NovelEpisodePropReuseInput
	json.Unmarshal(c.Payload, &payload)
	verified, e := VerifyPropAssetOrigin(ctx, f.s.Pool, f.p, f.child.ID, f.child.BranchID, target, payload.ID, f.asset, false)
	if e != nil || verified.Origin == nil || verified.Origin.SourceTakeStatus != "candidate" {
		t.Fatal("real origin", verified, e)
	}
	var assetCount int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM assets`).Scan(&assetCount); e != nil || assetCount != 1 {
		t.Fatal("original duplicated", assetCount, e)
	}
	after, e := f.s.SnapshotBranch(ctx, f.p, f.child.ID, f.child.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if len(after.Assets) != 1 || domain.String(after.Assets[0], "id") != f.asset || domain.String(after.Assets[0], "projectId") != f.parent.ID || len(after.PropAssetReferences) != 1 {
		t.Fatal("verified snapshot projection", after.Assets, after.PropAssetReferences)
	}
	if raw := string(marshalJSON(after)); strings.Contains(raw, "storage_key") || strings.Contains(raw, "storageKey") || strings.Contains(raw, "original/key.png") {
		t.Fatal("child snapshot exposed original storage key")
	}
	for _, entity := range after.Entities {
		if domain.String(entity, "id") == f.childScript && !strings.Contains(domain.String(entity, "content"), "作者后续正文") {
			t.Fatal("child current draft overwritten")
		}
	}
	if len(before.Scripts) != len(after.Scripts) || domain.RenderDigest(before.Scripts) != domain.RenderDigest(after.Scripts) {
		t.Fatal("child document changed")
	}
	for _, take := range after.Takes {
		if domain.String(take, "id") == payload.ID {
			if take["selected"] != false || domain.String(take, "status") != "candidate" || domain.DecodeRow(take["provenance"])["approved"] != nil {
				t.Fatal("adoption or approval copied", take)
			}
		}
	}
	receipt, e := f.s.CommandReceipt(ctx, f.p, f.child.ID, f.child.BranchID, c.CommandID)
	if e != nil || receipt.State != "accepted" || receipt.Result == nil {
		t.Fatal("original receipt", receipt, e)
	}
	c.Payload = marshalJSON(domain.Row{"id": payload.ID, "entityId": target, "linkId": f.link, "sourceEntityId": f.prop, "sourceTakeId": f.take, "assetId": f.asset, "sha256": strings.Repeat("a", 64)})
	if _, e = f.s.Execute(ctx, f.p, c); errorCode(e) != "idempotency_conflict" {
		t.Fatal("same ID different intent", e)
	}
	c.Payload = marshalJSON(domain.Row{"id": payload.ID, "entityId": target, "linkId": domain.ID(), "sourceEntityId": f.prop, "sourceTakeId": f.take, "assetId": f.asset, "sha256": strings.Repeat("d", 64)})
	if _, e = f.s.Execute(ctx, f.p, c); errorCode(e) != "idempotency_conflict" {
		t.Fatal("altered unavailable link preempted original ID conflict", e)
	}
	otherLink := f.linkCommand
	var linkPayload domain.Row
	json.Unmarshal(otherLink.Payload, &linkPayload)
	linkPayload["parentProjectId"] = domain.ID()
	otherLink.Payload = marshalJSON(linkPayload)
	if _, e = f.s.Execute(ctx, f.p, otherLink); errorCode(e) != "idempotency_conflict" {
		t.Fatal("altered unavailable parent preempted original ID conflict", e)
	}
	adopt := envelope(f.p, f.child, "take.select", domain.Row{"id": payload.ID}, []string{target}, map[string]int64{target: 1, payload.ID: 1})
	if _, e = f.s.Execute(ctx, f.p, adopt); e != nil {
		t.Fatal("explicit child adoption", e)
	}
	impact, e := f.s.AssetUsageImpact(ctx, f.p, f.asset, 100, "")
	if e != nil {
		t.Fatal("same-original cross-project impact", e)
	}
	found := false
	for _, item := range impact.Items {
		if item.Project.ID == f.child.ID && item.Asset.ID == f.asset {
			found = true
		}
	}
	if !found {
		t.Fatal("child usage omitted", impact)
	}
	view, e := f.s.NovelEpisodeProps(ctx, f.p, f.child.ID, f.child.BranchID)
	if e != nil || len(view.Links) != 1 || len(view.Props) != 1 || !view.Props[0].Fresh || len(view.Props[0].ChildEntityIDs) != 1 {
		t.Fatal("verified origin listing", view, e)
	}
	if raw := string(marshalJSON(view)); strings.Contains(raw, "storage_key") || strings.Contains(raw, "storageKey") || strings.Contains(raw, "original/key.png") {
		t.Fatal("source listing exposed original storage key")
	}
}

func TestNovelEpisodePGRejectsForgedAndStaleSources(t *testing.T) {
	f := newNovelEpisodeFixture(t)
	ctx := context.Background()
	bad := f.linkCommand
	bad.CommandID = domain.ID()
	bad.ExpectedRevisions = map[string]int64{f.note: 2}
	if _, e := f.s.Execute(ctx, f.p, bad); e == nil {
		t.Fatal("stale handoff accepted")
	}
	f.linkSource(t)
	target := domain.ID()
	c := f.reuse(t, target)
	for _, change := range []string{"link-CAS", "source-CAS", "take-CAS", "missing-scope", "bad-SHA"} {
		t.Run(change, func(t *testing.T) {
			b := c
			b.CommandID = domain.ID()
			b.ExpectedRevisions = map[string]int64{f.link: 1, f.prop: 1, f.take: 1, target: 0}
			if change == "link-CAS" {
				b.ExpectedRevisions[f.link] = 2
			}
			if change == "source-CAS" {
				b.ExpectedRevisions[f.prop] = 2
			}
			if change == "take-CAS" {
				b.ExpectedRevisions[f.take] = 2
			}
			if change == "missing-scope" {
				b.Scope.EntityIDs = []string{target}
			}
			if change == "bad-SHA" {
				var r domain.Row
				json.Unmarshal(b.Payload, &r)
				r["sha256"] = strings.Repeat("a", 64)
				b.Payload = marshalJSON(r)
			}
			if _, e := f.s.Execute(ctx, f.p, b); e == nil {
				t.Fatal("forged source accepted")
			}
			receipt, e := f.s.CommandReceipt(ctx, f.p, f.child.ID, f.child.BranchID, b.CommandID)
			if e != nil || receipt.State != "rejected" {
				t.Fatal("immutable refusal missing", receipt, e)
			}
		})
	}
	if _, e := f.s.Execute(ctx, f.p, c); e != nil {
		t.Fatal(e)
	}
	var in domain.NovelEpisodePropReuseInput
	json.Unmarshal(c.Payload, &in)
	before, e := LoadNovelEpisodeProjection(ctx, f.s.Pool, f.p.WorkspaceID, f.child.ID, f.child.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for id := range f.source.BasisRevisions {
		if _, e = f.s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, id); e != nil {
			t.Fatal(e)
		}
		break
	}
	if _, e = VerifyPropAssetOrigin(ctx, f.s.Pool, f.p, f.child.ID, f.child.BranchID, target, in.ID, f.asset, false); e == nil {
		t.Fatal("old original note pins accepted")
	}
	after, e := LoadNovelEpisodeProjection(ctx, f.s.Pool, f.p.WorkspaceID, f.child.ID, f.child.BranchID)
	if e != nil || after.References[0]["fresh"] != false || before.References[0]["currentDigest"] == after.References[0]["currentDigest"] {
		t.Fatal("actual source change not projected", before, after, e)
	}
	if receipt, e := f.s.CommandReceipt(ctx, f.p, f.child.ID, f.child.BranchID, c.CommandID); e != nil || receipt.State != "accepted" {
		t.Fatal("later source change rewrote original receipt", receipt, e)
	}
}

func TestNovelEpisodePGExistingTargetAndForeignReferenceBoundary(t *testing.T) {
	f := newNovelEpisodeFixture(t)
	ctx := context.Background()
	f.linkSource(t)
	target, localAsset, localTake, shot := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	execute := func(c domain.Command) domain.Result {
		t.Helper()
		r, err := f.s.Execute(ctx, f.p, c)
		if err != nil {
			t.Fatal(c.Type, err)
		}
		return r
	}
	execute(envelope(f.p, f.child, "entity.create", domain.Row{"id": target, "type": "prop", "title": "子工程自定标题", "content": "保留人工修改的描述", "properties": domain.Row{"notes": "保留子工程资料"}}, []string{target}, nil))
	execute(envelope(f.p, f.child, "asset.import", domain.Row{"asset": domain.Row{"id": localAsset, "name": "child.png", "mime_type": "image/png", "size": 2, "sha256": strings.Repeat("1", 64), "storage_key": "child/local.png"}, "take": domain.Row{"id": localTake, "entity_id": target, "asset_id": localAsset, "label": "原已采用画面"}}, []string{target}, nil))
	execute(envelope(f.p, f.child, "take.select", domain.Row{"id": localTake}, []string{target}, map[string]int64{target: 1, localTake: 1}))
	var revision int64
	if err := f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, target).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	c := f.reuse(t, target)
	c.ExpectedRevisions[target] = revision
	execute(c)
	var in domain.NovelEpisodePropReuseInput
	if err := json.Unmarshal(c.Payload, &in); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := f.s.Pool.QueryRow(ctx, `SELECT to_jsonb(e) FROM creative_entities e WHERE id=$1`, target).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var entity domain.Row
	if err := json.Unmarshal(raw, &entity); err != nil {
		t.Fatal(err)
	}
	if domain.String(entity, "title") != "子工程自定标题" || domain.String(entity, "content") != "保留人工修改的描述" || domain.String(domain.DecodeRow(entity["properties"]), "notes") != "保留子工程资料" {
		t.Fatal("existing target draft overwritten", entity)
	}
	var selected bool
	if err := f.s.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, localTake).Scan(&selected); err != nil || !selected {
		t.Fatal("new candidate silently replaced adoption", selected, err)
	}
	if err := f.s.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, in.ID).Scan(&selected); err != nil || selected {
		t.Fatal("cross candidate auto adopted", selected, err)
	}
	for _, original := range []domain.Command{f.linkCommand, c} {
		undo := envelope(f.p, f.child, "command.undo", domain.Row{"commandId": original.CommandID}, []string{target}, nil)
		if _, err := f.s.Execute(ctx, f.p, undo); errorCode(err) != "not_undoable" {
			t.Fatal("generic undo partially changed server source authority", err)
		}
	}
	revision = int64(domain.Number(entity, "revision"))
	execute(envelope(f.p, f.child, "take.select", domain.Row{"id": in.ID}, []string{target}, map[string]int64{target: revision, in.ID: 1}))
	execute(envelope(f.p, f.child, "entity.create", domain.Row{"id": shot, "type": "shot", "title": "本集镜头"}, []string{shot}, nil))
	if err := f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, target).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	base := domain.ReferenceSpec{SourceEntityID: target, TargetEntityID: shot, Name: "原著道具完整参考", Role: "object", VersionPolicy: "fixed", TakeID: in.ID, SourceRevision: revision, Polarity: "include", Origin: "manual", Status: "confirmed", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
	for _, name := range []string{"global", "identity-role", "current-policy", "region", "exclude", "non-shot-target"} {
		t.Run(name, func(t *testing.T) {
			spec := base
			switch name {
			case "global":
				spec.TargetEntityID = ""
			case "identity-role":
				spec.Role = "identity"
			case "current-policy":
				spec.VersionPolicy = "current"
				spec.TakeID = ""
			case "region":
				spec.Range = domain.ReferenceRange{Kind: "region", Width: 0.5, Height: 0.5}
			case "exclude":
				spec.Polarity = "exclude"
			case "non-shot-target":
				spec.TargetEntityID = f.childScript
			}
			b := envelope(f.p, f.child, "reference.bind", domain.Row{"id": domain.ID(), "spec": spec}, []string{target, shot, f.childScript}, map[string]int64{target: revision})
			if _, err := f.s.Execute(ctx, f.p, b); novelRejectionCode(err) != "control_unsupported" {
				t.Fatal("unconsumable foreign binding admitted", err)
			}
		})
	}
	binding := domain.ID()
	execute(envelope(f.p, f.child, "reference.bind", domain.Row{"id": binding, "spec": base}, []string{target, shot}, map[string]int64{target: revision}))
	if err := f.s.Pool.QueryRow(ctx, `SELECT source_snapshot FROM reference_bindings WHERE id=$1`, binding).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "propAssetOrigin") || strings.Contains(string(raw), "storage_key") || strings.Contains(string(raw), "storageKey") || strings.Contains(string(raw), "original/key.png") {
		t.Fatal("fixed binding lost origin or exposed storage key", string(raw))
	}
	impact, err := f.s.AssetUsageImpact(ctx, f.p, f.asset, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range impact.Items {
		if item.Kind == "binding" && item.Project.ID == f.child.ID && item.TargetEntityID == shot {
			found = true
		}
	}
	if !found {
		t.Fatal("original impact omitted actual child shot binding", impact)
	}
	if _, err = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyPropAssetOrigin(ctx, f.s.Pool, f.p, f.child.ID, f.child.BranchID, target, in.ID, f.asset, false); err == nil {
		t.Fatal("revoked member retained foreign source access")
	}
	if _, err = f.s.CommandReceipt(ctx, f.p, f.child.ID, f.child.BranchID, c.CommandID); err == nil {
		t.Fatal("revoked member could read original source receipt")
	}
}

func TestNovelEpisodePGLinkProofCannotBeReplacedByJSON(t *testing.T) {
	f := newNovelEpisodeFixture(t)
	ctx := context.Background()
	// The note is ordinary editable data. A forged initialize identity is never a server link.
	f.noteValue["scriptCommandId"] = domain.ID()
	var original string
	if err := f.s.Pool.QueryRow(ctx, `SELECT content FROM creative_entities WHERE id=$1`, f.note).Scan(&original); err != nil {
		t.Fatal(err)
	}
	var record domain.Row
	if err := json.Unmarshal([]byte(original), &record); err != nil {
		t.Fatal(err)
	}
	record["value"] = f.noteValue
	if _, err := f.s.Pool.Exec(ctx, `UPDATE creative_entities SET content=$2 WHERE id=$1`, f.note, string(marshalJSON(record))); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Execute(ctx, f.p, f.linkCommand); err == nil {
		t.Fatal("JSON-only parent claim accepted")
	}
	receipt, err := f.s.CommandReceipt(ctx, f.p, f.child.ID, f.child.BranchID, f.linkCommand.CommandID)
	if err != nil || receipt.State != "rejected" {
		t.Fatal("original forged request refusal not recoverable", receipt, err)
	}
	if _, err = f.s.Pool.Exec(ctx, `UPDATE creative_entities SET content=$2 WHERE id=$1`, f.note, original); err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.Execute(ctx, f.p, f.linkCommand); err == nil {
		t.Fatal("same refused ID silently became fresh mutation")
	}
	var count int
	if err = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM novel_episode_links`).Scan(&count); err != nil || count != 0 {
		t.Fatal("forged or replayed claim left authority", count, err)
	}
	f.linkCommand.CommandID = domain.ID()
	f.linkSource(t)
	if _, err = f.s.CommandReceipt(ctx, f.p, f.child.ID, f.parent.BranchID, f.linkCommand.CommandID); err == nil {
		t.Fatal("wrong-scope original receipt returned")
	}
}
