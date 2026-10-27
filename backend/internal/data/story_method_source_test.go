package data

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// These hashes cover source admission itself, not fixture authoring. The bridge
// may write only story_method_sources, never a legacy command, Run or media row.
func storySourceBusiness(t *testing.T, s *Store) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range []string{"projects", "branches", "briefs", "creative_entities", "script_documents", "script_revisions", "takes", "assets", "board_items", "relations", "clips", "captions", "commands", "domain_events", "outbox", "runtime_runs", "runtime_attempts", "runtime_outbox", "production_plans", "production_tasks"} {
		var raw string
		e := s.Pool.QueryRow(context.Background(), `SELECT COALESCE(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text),'[]'::jsonb)::text FROM `+table+` t`).Scan(&raw)
		if e != nil {
			t.Fatal(table, e)
		}
		out[table] = Hash(raw)
	}
	return out
}
func storySourceWire(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("ORAFO_STORY_SOURCE_WIRE")
	if dir == "" {
		return
	}
	dir = filepath.Join(dir, t.Name())
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0644); e != nil {
		t.Fatal(e)
	}
}
func manualStorySource(t *testing.T) (*Store, Principal, domain.Project, domain.StoryMethodSourceSelectionV1) {
	t.Helper()
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity, id := domain.ID(), domain.ID()
	text := "外景·渡口\n\n阿岚🙂交出钥匙。<>&\n她等待回应。"
	blocks := domain.ParseScript(text, false)
	for _, cmd := range []domain.Command{
		envelope(p, pr, "entity.create", domain.Row{"id": entity, "type": "script", "title": "手工原稿", "content": text}, nil, nil),
		envelope(p, pr, "script.initialize", domain.Row{"id": id, "entityId": entity, "blocks": blocks.Blocks, "scenes": blocks.Scenes}, []string{entity}, map[string]int64{entity: 1}),
	} {
		if _, e := s.Execute(ctx, p, cmd); e != nil {
			t.Fatal(e)
		}
	}
	return s, p, pr, domain.StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: id, ScriptRevision: 1}
}
func TestStoryMethodSourcePGManualProofMissingShotsAndImmutableRecovery(t *testing.T) {
	s, p, pr, source := manualStorySource(t)
	ctx := context.Background()
	before := storySourceBusiness(t, s)
	preview, e := s.PreviewStoryMethodSource(ctx, p, pr.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: pr.BranchID, Source: source})
	if e != nil {
		t.Fatal(e)
	}
	if preview.Snapshot.ReadyForShotWork || len(preview.Snapshot.OrderedShots) != 0 || len(preview.Snapshot.MissingItems) < 2 || preview.Snapshot.OutlineProof != nil || preview.Snapshot.RevisionProof.CommandID == "" {
		t.Fatalf("manual source falsely ready %+v", preview.Snapshot)
	}
	if preview.Snapshot.Original.Content != "外景·渡口\n\n阿岚🙂交出钥匙。<>&\n她等待回应。" {
		t.Fatal("original changed", preview.Snapshot.Original)
	}
	request := domain.StoryMethodSourceCaptureRequestV1{SchemaVersion: 1, SourceID: domain.ID(), BranchID: pr.BranchID, Source: source, ExpectedSnapshotDigest: preview.SnapshotDigest}
	first, e := s.CaptureStoryMethodSource(ctx, p, pr.ID, request)
	if e != nil || first.State != "accepted" {
		t.Fatal(first, e)
	}
	again, e := s.CaptureStoryMethodSource(ctx, p, pr.ID, request)
	if e != nil || !reflect.DeepEqual(first, again) {
		t.Fatal("same identity replay changed", e)
	}
	recovered, e := s.StoryMethodSourceReceipt(ctx, p, pr.ID, pr.BranchID, request.SourceID)
	if e != nil || !reflect.DeepEqual(first, recovered) {
		t.Fatal("GET recovery changed", e)
	}
	if !reflect.DeepEqual(before, storySourceBusiness(t, s)) {
		t.Fatal("source bridge mutated original business")
	}
	changed := request
	changed.ExpectedSnapshotDigest = strings.Repeat("f", 64)
	if _, e = s.CaptureStoryMethodSource(ctx, p, pr.ID, changed); errorCode(e) != "idempotency_conflict" {
		t.Fatal("same ID changed payload", e)
	}
	// An ordinary later script.save changes current content, never this source proof.
	d := preview.Snapshot.Document
	d.Blocks[len(d.Blocks)-1].Text = "她决定离开。"
	cmd := envelope(p, pr, "script.save", domain.Row{"id": source.ScriptDocumentID, "blocks": d.Blocks, "scenes": d.Scenes}, []string{preview.Snapshot.ScriptEntity.ID}, map[string]int64{source.ScriptDocumentID: 1, preview.Snapshot.ScriptEntity.ID: preview.Snapshot.ScriptEntity.Revision})
	if _, e = executeWithEditLeases(t, s, ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	afterEdit := storySourceBusiness(t, s)
	stale := request
	stale.SourceID = domain.ID()
	rejected, e := s.CaptureStoryMethodSource(ctx, p, pr.ID, stale)
	if e != nil || rejected.State != "rejected" || rejected.Code != "story_method_source_changed" {
		t.Fatal(rejected, e)
	}
	recovered, e = s.StoryMethodSourceReceipt(ctx, p, pr.ID, pr.BranchID, request.SourceID)
	if e != nil || !reflect.DeepEqual(first, recovered) {
		t.Fatal("history rewritten", e)
	}
	if !reflect.DeepEqual(afterEdit, storySourceBusiness(t, s)) {
		t.Fatal("rejection mutated original business")
	}
	storySourceWire(t, "manual-preview", preview)
	storySourceWire(t, "manual-request", request)
	storySourceWire(t, "accepted", first)
	storySourceWire(t, "stale-rejected", rejected)
}
func TestStoryMethodSourcePGOrderedOutlineAndExplicitSavedUnion(t *testing.T) {
	f := storyPG(t)
	f.request.Draft.SelectedSceneKeys = []string{"s1", "s2"}
	f.request.Draft.SelectedShotKeys = []string{"k1", "k2"}
	c, p := f.command(t)
	if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	source := domain.StoryMethodSourceSelectionV1{Kind: "outline-script", ScriptDocumentID: p.Plan.ScriptDocumentID, ScriptRevision: 1, OriginOutlineCommandID: c.CommandID}
	before := storySourceBusiness(t, f.store)
	v, e := f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Source: source})
	if e != nil {
		t.Fatal(e)
	}
	if !v.Snapshot.ReadyForShotWork || !v.Snapshot.CoverageReviewRequired || len(v.Snapshot.OrderedShots) != 2 || v.Snapshot.OrderedShots[0].Entity.Title != "旧表" || v.Snapshot.OrderedShots[1].Entity.Title != "归人" || v.Snapshot.OutlineProof.CommandID != c.CommandID {
		t.Fatalf("wrong actual order or proof %+v", v.Snapshot)
	}
	if v.Snapshot.OrderedShots[0].Links[0].TakeID != "" {
		t.Fatal("invented candidate")
	}
	saved := source
	saved.Kind = "saved-script"
	saved.OriginOutlineCommandID = ""
	sv, e := f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Source: saved})
	if e != nil || sv.Snapshot.OutlineProof != nil {
		t.Fatal("saved selection invented outline", e)
	}
	if !reflect.DeepEqual(before, storySourceBusiness(t, f.store)) {
		t.Fatal("source preview mutated business")
	}
	storySourceWire(t, "outline-preview", v)
	storySourceWire(t, "same-original-explicit-saved-preview", sv)
}
func TestStoryMethodSourcePGActorProofProjectionRevocationAndConcurrency(t *testing.T) {
	s, p, pr, source := manualStorySource(t)
	ctx := context.Background()
	preview, e := s.PreviewStoryMethodSource(ctx, p, pr.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: pr.BranchID, Source: source})
	if e != nil {
		t.Fatal(e)
	}
	r := domain.StoryMethodSourceCaptureRequestV1{SchemaVersion: 1, SourceID: domain.ID(), BranchID: pr.BranchID, Source: source, ExpectedSnapshotDigest: preview.SnapshotDigest}
	errors := make(chan error, 8)
	wg := sync.WaitGroup{}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := s.CaptureStoryMethodSource(ctx, p, pr.ID, r)
			if e == nil && v.State != "accepted" {
				e = fmt.Errorf("not accepted")
			}
			errors <- e
		}()
	}
	wg.Wait()
	close(errors)
	for e := range errors {
		if e != nil {
			t.Fatal(e)
		}
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM story_method_sources`).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	viewer := collabMember(t, s, p, "viewer")
	if _, e = s.StoryMethodSourceReceipt(ctx, viewer, pr.ID, pr.BranchID, r.SourceID); errorCode(e) != "not_found" {
		t.Fatal("other actor proof exposed", e)
	}
	projection, e := s.StoryMethodSourceProjection(ctx, viewer, pr.ID, pr.BranchID, r.SourceID)
	if e != nil || projection.SnapshotDigest != preview.SnapshotDigest {
		t.Fatal("collaborator result", e)
	}
	raw, _ := json.Marshal(projection)
	if strings.Contains(string(raw), "canonicalRequest") || strings.Contains(string(raw), "expectedSnapshotDigest") {
		t.Fatal("projection contains actor request")
	}
	if _, e = s.CaptureStoryMethodSource(ctx, viewer, pr.ID, r); errorCode(e) != "forbidden" {
		t.Fatal("viewer wrote", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, p.UserID); e != nil {
		t.Fatal(e)
	}
	// Stale in-memory owner role must not override actual membership. Same actor
	// can recover an original receipt after demotion, but cannot submit again.
	if _, e = s.StoryMethodSourceReceipt(ctx, p, pr.ID, pr.BranchID, r.SourceID); e != nil {
		t.Fatal("demoted actor read", e)
	}
	if _, e = s.CaptureStoryMethodSource(ctx, p, pr.ID, r); errorCode(e) != "forbidden" {
		t.Fatal("demoted owner wrote", e)
	}
	missing, e := s.StoryMethodSourceReceipt(ctx, p, pr.ID, pr.BranchID, domain.ID())
	if e != nil || missing.State != "not_found" || missing.Request != nil || missing.CanonicalRequest != "" {
		t.Fatal(missing, e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id IN ($1,$2)`, p.UserID, viewer.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.StoryMethodSourceReceipt(ctx, p, pr.ID, pr.BranchID, r.SourceID); errorCode(e) != "not_found" {
		t.Fatal("revoked actor read proof", e)
	}
	if _, e = s.StoryMethodSourceProjection(ctx, viewer, pr.ID, pr.BranchID, r.SourceID); errorCode(e) != "not_found" {
		t.Fatal("revoked collaborator read projection", e)
	}
	storySourceWire(t, "collaborator-projection", projection)
	storySourceWire(t, "not-found", missing)
}

func TestStoryMethodSourcePGDynamicSelectedTakePinsOnlyConsumedAsset(t *testing.T) {
	for _, change := range []string{"selected-asset-sha", "selected-take", "unrelated-candidate-asset"} {
		t.Run(change, func(t *testing.T) {
			f := filmPG(t)
			selected, other := f.take(t), f.take(t)
			get := func(table, id string) domain.Row {
				t.Helper()
				r, e := one(f.ctx, f.store.Pool, table, id, f.project.ID, false)
				if e != nil {
					t.Fatal(e)
				}
				return r
			}
			adopt := func(id string) {
				t.Helper()
				entity := get("creative_entities", f.source.Shot.EntityID)
				revs := map[string]int64{f.source.Shot.EntityID: int64(domain.Number(entity, "revision"))}
				for _, candidate := range []string{selected, other} {
					revs[candidate] = int64(domain.Number(get("takes", candidate), "revision"))
				}
				c := envelope(f.actor, f.project, "take.select", domain.Row{"id": id}, []string{f.source.Shot.EntityID}, revs)
				if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, c); e != nil {
					t.Fatal(e)
				}
			}
			adopt(selected)
			r := get("script_documents", f.source.ScriptDocumentID)
			d, e := decodeScript(r)
			if e != nil {
				t.Fatal(e)
			}
			link := d.Links[0]
			if link.TakeID != "" {
				t.Fatal("fixture must use the real dynamic selected-Take link")
			}
			snap := f.snapshot(t)
			states := domain.ScriptCoverageStates(d, snap.Entities, snap.Takes, snap.Assets)
			if len(states) != 1 || states[0].Material != "available" || states[0].Review != "unconfirmed" {
				t.Fatalf("actual dynamic selected material is not available: %+v", states)
			}
			source := domain.StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: f.source.ScriptDocumentID, ScriptRevision: int64(domain.Number(r, "revision"))}
			request := domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Source: source}
			before := storySourceBusiness(t, f.store)
			preview, e := f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, request)
			if e != nil {
				t.Fatal(e)
			}
			if !preview.Snapshot.CoverageReviewRequired || len(preview.Snapshot.OrderedShots) != 1 || !preview.Snapshot.OrderedShots[0].CoverageReviewRequired {
				t.Fatal("dynamic selected Take falsely marked reviewed", preview.Snapshot.MissingItems)
			}
			selectedAsset := domain.String(get("takes", selected), "asset_id")
			otherAsset := domain.String(get("takes", other), "asset_id")
			linked := preview.Snapshot.OrderedShots[0].LinkedTakes
			if len(linked) != 1 || linked[0].TakeID != selected || linked[0].AssetID != selectedAsset || linked[0].SHA256 != strings.Repeat("a", 64) || preview.Snapshot.OrderedShots[0].Links[0].TakeID != "" {
				t.Fatalf("actual selected asset not pinned or fixed link invented: %+v", linked)
			}
			assets := []string{}
			for _, read := range preview.Snapshot.ReadResources {
				if read.ResourceType == "asset" {
					assets = append(assets, read.ResourceID)
				}
			}
			if !reflect.DeepEqual(assets, []string{selectedAsset}) {
				t.Fatal("must pin only the consumed asset", assets)
			}
			capture := domain.StoryMethodSourceCaptureRequestV1{SchemaVersion: 1, SourceID: domain.ID(), BranchID: f.project.BranchID, Source: source, ExpectedSnapshotDigest: preview.SnapshotDigest}
			accepted, e := f.store.CaptureStoryMethodSource(f.ctx, f.actor, f.project.ID, capture)
			if e != nil || accepted.State != "accepted" {
				t.Fatal(accepted, e)
			}
			if !reflect.DeepEqual(before, storySourceBusiness(t, f.store)) {
				t.Fatal("source preview/capture mutated legacy business")
			}
			switch change {
			case "selected-take":
				adopt(other)
			case "selected-asset-sha", "unrelated-candidate-asset":
				asset := selectedAsset
				if change == "unrelated-candidate-asset" {
					asset = otherAsset
				}
				// Deliberate fixture-only metadata mutation tests source integrity;
				// no user asset-edit API or real provider/media is claimed.
				if _, e = f.store.Pool.Exec(f.ctx, `UPDATE assets SET sha256=$2 WHERE id=$1`, asset, strings.Repeat("b", 64)); e != nil {
					t.Fatal(e)
				}
			}
			afterMutation := storySourceBusiness(t, f.store)
			current, e := f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, request)
			if e != nil {
				t.Fatal(e)
			}
			capture.SourceID = domain.ID()
			checked, e := f.store.CaptureStoryMethodSource(f.ctx, f.actor, f.project.ID, capture)
			if e != nil {
				t.Fatal(e)
			}
			if change == "unrelated-candidate-asset" {
				if !reflect.DeepEqual(preview, current) || checked.State != "accepted" {
					t.Fatal("unconsumed candidate changed checked source", checked)
				}
			} else if current.SnapshotDigest == preview.SnapshotDigest || checked.State != "rejected" || checked.Code != "story_method_source_changed" {
				t.Fatal("changed selected source reused old digest", checked)
			}
			recovered, e := f.store.StoryMethodSourceReceipt(f.ctx, f.actor, f.project.ID, f.project.BranchID, accepted.SourceID)
			if e != nil || !reflect.DeepEqual(accepted, recovered) {
				t.Fatal("accepted original proof changed", e)
			}
			if !reflect.DeepEqual(afterMutation, storySourceBusiness(t, f.store)) {
				t.Fatal("source check/GET changed legacy business")
			}
			storySourceWire(t, "dynamic-selected-preview", preview)
			storySourceWire(t, "after-change-preview", current)
			storySourceWire(t, "old-digest-capture", checked)
		})
	}
}

func TestStoryMethodSourcePGFixedConfirmedTakeExcludesOtherSelectedAsset(t *testing.T) {
	f := filmPG(t)
	fixed, other := f.take(t), f.take(t)
	get := func(table, id string) domain.Row {
		t.Helper()
		r, e := one(f.ctx, f.store.Pool, table, id, f.project.ID, false)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	adopt := envelope(f.actor, f.project, "take.select", domain.Row{"id": other}, []string{f.source.Shot.EntityID}, map[string]int64{other: 1, f.source.Shot.EntityID: int64(domain.Number(get("creative_entities", f.source.Shot.EntityID), "revision"))})
	if _, e := executeWithEditLeases(t, f.store, f.ctx, f.actor, adopt); e != nil {
		t.Fatal(e)
	}
	r := get("script_documents", f.source.ScriptDocumentID)
	d, e := decodeScript(r)
	if e != nil {
		t.Fatal(e)
	}
	link := d.Links[0]
	scope := []string{domain.String(r, "entity_id"), link.TargetEntityID}
	bind := envelope(f.actor, f.project, "coverage.link.upsert", domain.Row{"id": f.source.ScriptDocumentID, "linkId": link.ID, "requirementId": link.RequirementID, "targetEntityId": link.TargetEntityID, "takeId": fixed}, scope, map[string]int64{f.source.ScriptDocumentID: int64(domain.Number(r, "revision"))})
	if _, e = executeWithEditLeases(t, f.store, f.ctx, f.actor, bind); e != nil {
		t.Fatal(e)
	}
	confirm := envelope(f.actor, f.project, "coverage.confirm", domain.Row{"id": f.source.ScriptDocumentID, "linkId": link.ID, "reason": "已回看明确关联的原素材"}, scope, map[string]int64{
		f.source.ScriptDocumentID: int64(domain.Number(get("script_documents", f.source.ScriptDocumentID), "revision")),
		link.TargetEntityID:       int64(domain.Number(get("creative_entities", link.TargetEntityID), "revision")),
		fixed:                     int64(domain.Number(get("takes", fixed), "revision")),
	})
	if _, e = executeWithEditLeases(t, f.store, f.ctx, f.actor, confirm); e != nil {
		t.Fatal(e)
	}
	r = get("script_documents", f.source.ScriptDocumentID)
	d, e = decodeScript(r)
	if e != nil {
		t.Fatal(e)
	}
	snap := f.snapshot(t)
	states := domain.ScriptCoverageStates(d, snap.Entities, snap.Takes, snap.Assets)
	if len(states) != 1 || states[0].Review != "confirmed" {
		t.Fatal("actual confirmation failed", states)
	}
	source := domain.StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: f.source.ScriptDocumentID, ScriptRevision: int64(domain.Number(r, "revision"))}
	request := domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Source: source}
	preview, e := f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, request)
	if e != nil {
		t.Fatal(e)
	}
	if preview.Snapshot.CoverageReviewRequired || preview.Snapshot.OrderedShots[0].CoverageReviewRequired {
		t.Fatal("confirmed fixed candidate falsely needs review")
	}
	fixedAsset, otherAsset := domain.String(get("takes", fixed), "asset_id"), domain.String(get("takes", other), "asset_id")
	assets := []string{}
	for _, read := range preview.Snapshot.ReadResources {
		if read.ResourceType == "asset" {
			assets = append(assets, read.ResourceID)
		}
	}
	if !reflect.DeepEqual(assets, []string{fixedAsset}) {
		t.Fatal("fixed link must not consume other selected asset", assets)
	}
	if _, e = f.store.Pool.Exec(f.ctx, `UPDATE assets SET sha256=$2 WHERE id=$1`, otherAsset, strings.Repeat("b", 64)); e != nil {
		t.Fatal(e)
	}
	current, e := f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, request)
	if e != nil || !reflect.DeepEqual(preview, current) {
		t.Fatal("unused selected asset changed fixed source", e)
	}
	if _, e = f.store.Pool.Exec(f.ctx, `UPDATE assets SET sha256=$2 WHERE id=$1`, fixedAsset, strings.Repeat("c", 64)); e != nil {
		t.Fatal(e)
	}
	current, e = f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, request)
	if e != nil || current.SnapshotDigest == preview.SnapshotDigest || !current.Snapshot.CoverageReviewRequired {
		t.Fatal("changed fixed asset did not invalidate its confirmation", e)
	}
	storySourceWire(t, "confirmed-fixed-preview", preview)
	storySourceWire(t, "changed-fixed-asset-preview", current)
}

func TestStoryMethodSourcePGSparseMappingAndFixedTakeChange(t *testing.T) {
	f := filmPG(t)
	take := f.take(t)
	row, e := one(f.ctx, f.store.Pool, "script_documents", f.source.ScriptDocumentID, f.project.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	d, e := decodeScript(row)
	if e != nil {
		t.Fatal(e)
	}
	link := d.Links[0]
	cmd := envelope(f.actor, f.project, "coverage.link.upsert", domain.Row{"id": f.source.ScriptDocumentID, "linkId": link.ID, "requirementId": link.RequirementID, "targetEntityId": link.TargetEntityID, "takeId": take}, []string{domain.String(row, "entity_id"), link.TargetEntityID}, map[string]int64{f.source.ScriptDocumentID: 1})
	if _, e = executeWithEditLeases(t, f.store, f.ctx, f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	source := domain.StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: f.source.ScriptDocumentID, ScriptRevision: 2}
	preview, e := f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Source: source})
	if e != nil {
		t.Fatal(e)
	}
	if len(preview.Snapshot.OrderedShots) != 1 || len(preview.Snapshot.OrderedShots[0].LinkedTakes) != 1 || preview.Snapshot.OrderedShots[0].LinkedTakes[0].TakeID != take || preview.Snapshot.OrderedShots[0].LinkedTakes[0].SHA256 != strings.Repeat("a", 64) {
		t.Fatalf("wrong fixed media metadata %+v", preview.Snapshot.OrderedShots)
	}
	request := domain.StoryMethodSourceCaptureRequestV1{SchemaVersion: 1, SourceID: domain.ID(), BranchID: f.project.BranchID, Source: source, ExpectedSnapshotDigest: preview.SnapshotDigest}
	// An actual selected Take changes dependency rows even without a script save.
	adopt := envelope(f.actor, f.project, "take.select", domain.Row{"id": take}, []string{link.TargetEntityID}, map[string]int64{take: 1, link.TargetEntityID: 1})
	if _, e = executeWithEditLeases(t, f.store, f.ctx, f.actor, adopt); e != nil {
		t.Fatal(e)
	}
	v, e := f.store.CaptureStoryMethodSource(f.ctx, f.actor, f.project.ID, request)
	if e != nil || v.State != "rejected" || v.Code != "story_method_source_changed" {
		t.Fatal("changed media accepted", v, e)
	}
	// One real shot cannot make a second uncovered requirement disappear.
	req := domain.ID()
	anchor := d.Requirements[0].Anchor
	extra := envelope(f.actor, f.project, "coverage.requirement.upsert", domain.Row{"id": f.source.ScriptDocumentID, "requirementId": req, "text": "另一项必须明确覆盖的剧情要求", "blockId": anchor.BlockID, "start": anchor.Start, "end": anchor.End}, []string{domain.String(row, "entity_id")}, map[string]int64{f.source.ScriptDocumentID: 2})
	if _, e = executeWithEditLeases(t, f.store, f.ctx, f.actor, extra); e != nil {
		t.Fatal(e)
	}
	source.ScriptRevision = 3
	sparse, e := f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Source: source})
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, i := range sparse.Snapshot.MissingItems {
		found = found || i.Code == "unmapped_requirement" && i.RequirementID == req
	}
	if sparse.Snapshot.ReadyForShotWork || len(sparse.Snapshot.OrderedShots) != 1 || !found {
		t.Fatal("sparse coverage incorrectly complete", sparse.Snapshot)
	}
	storySourceWire(t, "fixed-take-preview", preview)
	storySourceWire(t, "take-changed-rejected", v)
	storySourceWire(t, "sparse-mapping-preview", sparse)
	mapSecond := envelope(f.actor, f.project, "coverage.link.upsert", domain.Row{"id": source.ScriptDocumentID, "linkId": domain.ID(), "requirementId": req, "targetEntityId": link.TargetEntityID}, []string{domain.String(row, "entity_id"), link.TargetEntityID}, map[string]int64{source.ScriptDocumentID: 3})
	if _, e = executeWithEditLeases(t, f.store, f.ctx, f.actor, mapSecond); e != nil {
		t.Fatal(e)
	}
	source.ScriptRevision = 4
	merged, e := f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Source: source})
	if e != nil {
		t.Fatal(e)
	}
	if !merged.Snapshot.ReadyForShotWork || len(merged.Snapshot.OrderedShots) != 1 || len(merged.Snapshot.OrderedShots[0].Requirements) != 2 || len(merged.Snapshot.OrderedShots[0].Links) != 2 {
		t.Fatal("same shot lost second coverage mapping", merged.Snapshot)
	}
}

func TestStoryMethodSourcePGActualImportAndForkProof(t *testing.T) {
	s, p, pr, _ := manualStorySource(t)
	ctx := context.Background()
	original, e := s.SnapshotBranch(ctx, p, pr.ID, pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	imported, e := s.ImportProject(ctx, p, domain.ID(), Hash("story-method-actual-source-roundtrip"), "导入的实际原稿", original, map[string]domain.Row{}, nil)
	if e != nil {
		t.Fatal(e)
	}
	importedSnapshot, e := s.Snapshot(ctx, p, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	fork, _ := forkFixture(t, s, p, pr)
	before := storySourceBusiness(t, s)
	for _, snapshot := range []domain.Snapshot{importedSnapshot, fork} {
		row := snapshot.Scripts[0]
		source := domain.StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: domain.String(row, "id"), ScriptRevision: int64(domain.Number(row, "revision"))}
		v, e := s.PreviewStoryMethodSource(ctx, p, snapshot.Project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: snapshot.Project.BranchID, Source: source})
		if e != nil {
			t.Fatal(e)
		}
		r := domain.StoryMethodSourceCaptureRequestV1{SchemaVersion: 1, SourceID: domain.ID(), BranchID: snapshot.Project.BranchID, Source: source, ExpectedSnapshotDigest: v.SnapshotDigest}
		receipt, e := s.CaptureStoryMethodSource(ctx, p, snapshot.Project.ID, r)
		if e != nil || receipt.State != "accepted" || receipt.Snapshot.OutlineProof != nil || receipt.Snapshot.RevisionProof.CommandID == "" {
			t.Fatal("real import/fork proof missing", e, receipt)
		}
		if receipt.Snapshot.ReadyForShotWork {
			t.Fatal("imported unstructured coverage falsely ready")
		}
	}
	if !reflect.DeepEqual(before, storySourceBusiness(t, s)) {
		t.Fatal("proof capture altered imported or forked business")
	}
}

func TestStoryMethodSourcePGThirtySixShotsAndThirtySeventhMissingItem(t *testing.T) {
	f := storyPG(t)
	suggestion := f.source.Proposal.Suggestion
	suggestion.Shots = nil
	keys := []string{}
	for i := 0; i < 36; i++ {
		key := fmt.Sprintf("shot_%d", i)
		keys = append(keys, key)
		suggestion.Shots = append(suggestion.Shots, domain.StoryOutlineShot{LocalKey: key, SceneKey: "s1", SourceKey: "a1", Title: fmt.Sprintf("镜头%02d", i+1), Description: "同一句原文的明确镜头设计", DurationSeconds: 1})
	}
	f.source.Proposal.Suggestion = suggestion
	if _, e := f.store.Pool.Exec(f.ctx, `UPDATE test_story_sources SET scope=$2 WHERE id=$1`, f.source.Proposal.ID, asRow(f.source)); e != nil {
		t.Fatal(e)
	}
	f.request.Draft.Suggestion = suggestion
	f.request.Draft.SelectedShotKeys = keys
	c, plan := f.command(t)
	if _, e := f.store.Execute(f.ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	source := domain.StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: plan.Plan.ScriptDocumentID, ScriptRevision: 1}
	v, e := f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Source: source})
	if e != nil || !v.Snapshot.ReadyForShotWork || len(v.Snapshot.OrderedShots) != 36 {
		t.Fatal("36 actual shots not supported", e, len(v.Snapshot.OrderedShots))
	}
	shot := domain.ID()
	create := envelope(f.actor, f.project, "entity.create", domain.Row{"id": shot, "type": "shot", "title": "第37镜", "content": "额外分镜"}, nil, nil)
	if _, e = f.store.Execute(f.ctx, f.actor, create); e != nil {
		t.Fatal(e)
	}
	link := envelope(f.actor, f.project, "coverage.link.upsert", domain.Row{"id": source.ScriptDocumentID, "linkId": domain.ID(), "requirementId": v.Snapshot.Document.Requirements[0].ID, "targetEntityId": shot}, []string{v.Snapshot.ScriptEntity.ID, shot}, map[string]int64{source.ScriptDocumentID: 1})
	if _, e = executeWithEditLeases(t, f.store, f.ctx, f.actor, link); e != nil {
		t.Fatal(e)
	}
	source.ScriptRevision = 2
	v, e = f.store.PreviewStoryMethodSource(f.ctx, f.actor, f.project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Source: source})
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, i := range v.Snapshot.MissingItems {
		found = found || i.Code == "too_many_shots" && i.BlocksShotWork
	}
	if len(v.Snapshot.OrderedShots) != 37 || v.Snapshot.ReadyForShotWork || !found {
		t.Fatal("37th shot silently discarded or allowed")
	}
}

func TestStoryMethodSourcePGWrongBranchAndStoredProofTamper(t *testing.T) {
	s, p, pr, source := manualStorySource(t)
	ctx := context.Background()
	preview, e := s.PreviewStoryMethodSource(ctx, p, pr.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: pr.BranchID, Source: source})
	if e != nil {
		t.Fatal(e)
	}
	r := domain.StoryMethodSourceCaptureRequestV1{SchemaVersion: 1, SourceID: domain.ID(), BranchID: pr.BranchID, Source: source, ExpectedSnapshotDigest: preview.SnapshotDigest}
	if _, e = s.CaptureStoryMethodSource(ctx, p, pr.ID, r); e != nil {
		t.Fatal(e)
	}
	fork, _ := forkFixture(t, s, p, pr)
	if _, e = s.PreviewStoryMethodSource(ctx, p, pr.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: fork.Project.BranchID, Source: source}); errorCode(e) != "story_method_source_changed" {
		t.Fatal("foreign branch source accepted", e)
	}
	if _, e = s.StoryMethodSourceReceipt(ctx, p, pr.ID, fork.Project.BranchID, r.SourceID); errorCode(e) != "not_found" {
		t.Fatal("foreign branch original exposed", e)
	}
	before := storySourceBusiness(t, s)
	// A stored receipt cannot be accepted from columns alone when its body is damaged.
	if _, e = s.Pool.Exec(ctx, `UPDATE story_method_sources SET receipt=jsonb_set(receipt,'{snapshot,readyForShotWork}','true') WHERE source_id=$1`, r.SourceID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.StoryMethodSourceReceipt(ctx, p, pr.ID, pr.BranchID, r.SourceID); errorCode(e) != "story_method_receipt_unverifiable" {
		t.Fatal("tampered snapshot trusted", e)
	}
	if _, e = s.CaptureStoryMethodSource(ctx, p, pr.ID, r); errorCode(e) != "story_method_receipt_unverifiable" {
		t.Fatal("tampered replay trusted", e)
	}
	if !reflect.DeepEqual(before, storySourceBusiness(t, s)) {
		t.Fatal("corrupt recovery changed business")
	}
}
