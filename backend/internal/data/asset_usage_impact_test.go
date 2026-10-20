package data

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

// These are actual PostgreSQL domain records, not real media/ASR fixtures. The
// projection is metadata-only; original-byte upload/download has separate HTTP
// integration coverage and is not claimed by these data tests.
func impactRead(t *testing.T, s *Store, p Principal, asset string, limit int, cursor string) domain.AssetUsageImpactResult {
	t.Helper()
	v, err := s.AssetUsageImpact(context.Background(), p, asset, limit, cursor)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func impactAll(t *testing.T, s *Store, p Principal, asset string, limit int) domain.AssetUsageImpactResult {
	t.Helper()
	first := impactRead(t, s, p, asset, limit, "")
	out := first
	seen := map[string]bool{}
	for _, v := range out.Items {
		seen[v.Key] = true
	}
	for cursor := first.NextCursor; cursor != ""; {
		page := impactRead(t, s, p, asset, limit, cursor)
		if page.Digest != first.Digest || page.Counts != first.Counts {
			t.Fatal("stable pagination mixed result versions")
		}
		for _, v := range page.Items {
			if seen[v.Key] {
				t.Fatal("pagination repeated a stable identity")
			}
			seen[v.Key] = true
			out.Items = append(out.Items, v)
		}
		cursor = page.NextCursor
	}
	if len(out.Items) != out.Counts.Items {
		t.Fatalf("missing items %d/%d", len(out.Items), out.Counts.Items)
	}
	return out
}
func impactSelect(t *testing.T, s *Store, p Principal, pr domain.Project, take, entity string) {
	t.Helper()
	var tr, er int64
	if err := s.Pool.QueryRow(context.Background(), `SELECT k.revision,e.revision FROM takes k JOIN creative_entities e ON e.id=k.entity_id WHERE k.id=$1`, take).Scan(&tr, &er); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Execute(context.Background(), p, envelope(p, pr, "take.select", domain.Row{"id": take}, []string{entity}, map[string]int64{take: tr, entity: er})); err != nil {
		t.Fatal(err)
	}
}
func impactClip(t *testing.T, s *Store, p Principal, pr domain.Project, entity, take string, start int) string {
	t.Helper()
	snap, err := s.SnapshotBranch(context.Background(), p, pr.ID, pr.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	track := ""
	for _, v := range snap.Tracks {
		if v["kind"] == "video" {
			track = domain.String(v, "id")
			break
		}
	}
	id := domain.ID()
	body := domain.Row{"id": id, "entityId": entity, "takeId": take, "kind": "media", "trackId": track, "startTick": start, "sourceInTick": 1000, "durationTick": 2000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 0.7}
	if _, err = executeWithEditLeases(t, s, context.Background(), p, envelope(p, pr, "clip.upsert", body, []string{entity}, nil)); err != nil {
		t.Fatal(err)
	}
	return id
}
func impactDesign(t *testing.T, s *Store, p Principal, pr domain.Project, kind, asset string) string {
	t.Helper()
	id := domain.ID()
	props := domain.Row{"elements": []domain.Row{{"id": domain.ID(), "type": "image", "assetId": asset, "x": 0, "y": 0, "width": 80, "height": 80}, {"id": domain.ID(), "type": "image", "assetId": asset, "x": 90, "y": 0, "width": 80, "height": 80}}}
	if _, err := s.Execute(context.Background(), p, envelope(p, pr, "entity.create", domain.Row{"id": id, "type": kind, "title": "独立图片层", "properties": props}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	return id
}
func impactPart(v domain.AssetUsageImpactResult, kind string) domain.AssetUsageImpactCoveragePart {
	for _, p := range v.Coverage.Parts {
		if p.Kind == kind {
			return p
		}
	}
	return domain.AssetUsageImpactCoveragePart{}
}

func TestAssetUsageImpactTwoProjectsBranchesAndExactLocations(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, take, entity := assetSearchImport(t, s, p, pr, "", "same-original.png", "image/png")
	impactSelect(t, s, p, pr, take, entity)
	c1 := impactClip(t, s, p, pr, entity, take, 0)
	c2 := impactClip(t, s, p, pr, entity, take, 4000)
	design := impactDesign(t, s, p, pr, "design", a)
	panel := impactDesign(t, s, p, pr, "panel", a)
	other, err := s.CreateProject(ctx, p, "项目二同字节独立原件", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	b, t2, e2 := assetSearchImport(t, s, p, other, "", "same-original.png", "image/png")
	c3 := impactClip(t, s, p, other, e2, t2, 8000)
	// Same visible filename, genuinely different saved byte identity.
	different, _, _ := assetSearchImport(t, s, p, other, "", "different-bytes.png", "image/png")
	if _, err = s.Pool.Exec(ctx, `UPDATE assets SET name='same-original.png' WHERE id=$1`, different); err != nil {
		t.Fatal(err)
	}
	fork, _ := forkFixture(t, s, p, pr)
	before := assetSearchReadState(t, s, p, pr)
	otherBefore := assetSearchReadState(t, s, p, other)
	forkBefore := assetSearchReadState(t, s, p, fork.Project)
	v := impactAll(t, s, p, a, 3)
	if !v.Coverage.Complete || !v.Counts.Complete || v.Counts.Assets != 2 || v.Counts.Projects != 2 || v.Counts.Branches != 3 || len(v.Coverage.NotScanned) == 0 {
		t.Fatalf("scope/count/coverage wrong: %+v", v)
	}
	clips, boards, layers := map[string]domain.AssetUsageImpactItem{}, 0, 0
	for _, item := range v.Items {
		if item.Asset.ID == different {
			t.Fatal("same name substituted for byte identity")
		}
		if item.Asset.ID != a && item.Asset.ID != b {
			t.Fatal("unknown asset escaped projection")
		}
		if item.Asset.ID == a && item.Asset.Identity != "exact" || item.Asset.ID == b && item.Asset.Identity != "same_bytes" {
			t.Fatal("independent byte match collapsed logical identity")
		}
		if item.Kind == "clip" {
			clips[item.ResourceID] = item
			if item.Clip == nil || item.Clip.DurationTick != 2000 || item.Clip.SourceInTick != 1000 || item.Clip.SourceOutNumerator != "3000" || item.Clip.SourceOutDenominator != "1" || item.VersionPolicy != "fixed" {
				t.Fatalf("clip lost exact frozen source range %+v", item)
			}
		}
		if item.Kind == "board" {
			boards++
			if item.VersionPolicy != "current" || item.Take == nil || !item.Take.Selected {
				t.Fatal("board did not resolve actual current adoption")
			}
		}
		if item.Kind == "layer" {
			layers++
			if item.LayerID == "" || item.Entity == nil {
				t.Fatal("layer cannot be located")
			}
			if item.Branch.ID == pr.BranchID && item.Entity.ID != design && item.Entity.ID != panel {
				t.Fatal("layer in wrong entity")
			}
		}
	}
	if len(clips) != 5 || boards != 2 || layers != 8 || clips[c1].Project.ID != pr.ID || clips[c2].Branch.ID != pr.BranchID || clips[c3].Project.ID != other.ID {
		t.Fatalf("specific locations/branch clones lost: clip=%d board=%d layer=%d", len(clips), boards, layers)
	}
	if !bytes.Equal(before, assetSearchReadState(t, s, p, pr)) || !bytes.Equal(otherBefore, assetSearchReadState(t, s, p, other)) || !bytes.Equal(forkBefore, assetSearchReadState(t, s, p, fork.Project)) {
		t.Fatal("read-only cross-project scan mutated snapshot/jobs")
	}
}

func TestAssetUsageImpactFixedAndCurrentBindingsAndTranscript(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, old, entity := assetSearchImport(t, s, p, pr, "", "fixed-source.mp4", "video/mp4")
	impactSelect(t, s, p, pr, old, entity)
	clip := impactClip(t, s, p, pr, entity, old, 0)
	var er int64
	if err := s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity).Scan(&er); err != nil {
		t.Fatal(err)
	}
	bind := func(policy, status string) string {
		t.Helper()
		id := domain.ID()
		spec := domain.ReferenceSpec{SourceEntityID: entity, SourceRevision: er, Name: "固定与跟随分离", Role: "motion", VersionPolicy: policy, Status: status, Origin: "manual", Polarity: "include", Range: domain.ReferenceRange{Kind: "whole"}}
		if policy == "fixed" {
			spec.TakeID = old
		}
		if _, err := s.Execute(ctx, p, envelope(p, pr, "reference.bind", domain.Row{"id": id, "spec": spec}, []string{entity}, map[string]int64{entity: er})); err != nil {
			t.Fatal(err)
		}
		return id
	}
	fixed, current := bind("fixed", "confirmed"), bind("current", "confirmed")
	proposed := bind("fixed", "proposed")
	source := assetSearchSource(a, old, entity, "fixed-source.mp4")
	source.EntityRevision = er
	transcript, _ := assetSearchTranscript(t, s, p, pr, source, "仅保存的转录正文，没有运行ASR", 3)
	newAsset, newTake, _ := assetSearchImport(t, s, p, pr, entity, "new-selected-source.mp4", "video/mp4")
	impactSelect(t, s, p, pr, newTake, entity)
	before := assetSearchReadState(t, s, p, pr)
	v := impactAll(t, s, p, a, 2)
	found := map[string]domain.AssetUsageImpactItem{}
	for _, item := range v.Items {
		found[item.ResourceID] = item
		if item.ResourceID == current || item.ResourceID == proposed || item.Kind == "board" {
			t.Fatal("current/proposed use followed old fixed original")
		}
	}
	if !v.Coverage.Complete || found[fixed].Kind != "binding" || found[fixed].Status != "fixed_older" || found[fixed].Take.ID != old || found[transcript].Kind != "transcript" || found[transcript].Take.ID != old || found[transcript].SourceRange.StartTick != 1000 || found[clip].Kind != "clip" {
		t.Fatalf("fixed source vanished after adoption: %+v", v)
	}
	newResult := impactAll(t, s, p, newAsset, 50)
	hasCurrent, hasBoard := false, false
	for _, item := range newResult.Items {
		if item.ResourceID == current {
			hasCurrent = item.VersionPolicy == "current" && item.Status == "current_changed"
		}
		if item.Kind == "board" {
			hasBoard = true
		}
		if item.ResourceID == fixed || item.ResourceID == transcript || item.ResourceID == clip {
			t.Fatal("fixed use redirected to selected asset")
		}
	}
	if !hasCurrent || !hasBoard {
		t.Fatal("actual current adopted dependencies not visible")
	}
	if !bytes.Equal(before, assetSearchReadState(t, s, p, pr)) {
		t.Fatal("reading current/fixed dependencies rewrote sources")
	}
}

func TestAssetUsageImpactAuthorityArchiveAndStrictCursor(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, _, _ := assetSearchImport(t, s, p, pr, "", "same.png", "image/png")
	workspace := domain.ID()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'other workspace')`, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), workspace, p.UserID); err != nil {
		t.Fatal(err)
	}
	foreignActor := p
	foreignActor.WorkspaceID = workspace
	foreign, err := s.CreateProject(ctx, foreignActor, "secret project", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	foreignAsset, _, _ := assetSearchImport(t, s, foreignActor, foreign, "", "same.png", "image/png")
	if _, err = s.AssetUsageImpact(ctx, p, foreignAsset, 50, ""); errorCode(err) != "not_found" {
		t.Fatalf("foreign workspace anchor accepted %v", err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE projects SET status='archived',revision=revision+1 WHERE id=$1`, pr.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.GrantTier(ctx, p.WorkspaceID, "yuhua"); err != nil {
		t.Fatal(err)
	}
	inv, err := s.CreateInvitation(ctx, p, "viewer", 1)
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := s.AcceptInvitation(ctx, domain.String(inv, "token"), "usage-viewer", "usage-viewer-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	v := impactRead(t, s, viewer.Principal, a, 1, "")
	if v.Counts.Assets != 1 || v.Counts.Projects != 1 || v.Items[0].Project.Status != "archived" || v.NextCursor == "" {
		t.Fatal("viewer/archived scope returned wrong records")
	}
	for _, tc := range []struct {
		limit  int
		cursor string
	}{{-1, ""}, {101, ""}, {1, "bad"}, {2, v.NextCursor}, {1, base64.RawURLEncoding.EncodeToString([]byte(`{ "schema":1}`))}} {
		if _, err = s.AssetUsageImpact(ctx, p, a, tc.limit, tc.cursor); errorCode(err) != "invalid_argument" {
			t.Fatalf("invalid cursor/limit accepted %+v %v", tc, err)
		}
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, viewer.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AssetUsageImpact(ctx, viewer.Principal, a, 1, v.NextCursor); errorCode(err) != "not_found" {
		t.Fatalf("revoked membership retained read access: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = s.AssetUsageImpact(cancelled, p, a, 50, ""); errorCode(err) != "usage_impact_unavailable" {
		t.Fatalf("cancelled context ignored: %v", err)
	}
}

func TestAssetUsageImpactMalformedRecordsAndNonmatchingChangesStale(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, _, _ := assetSearchImport(t, s, p, pr, "", "anchor.png", "image/png")
	design := impactDesign(t, s, p, pr, "design", a)
	b, _, _ := assetSearchImport(t, s, p, pr, "", "nonmatching.png", "image/png")
	otherDesign := impactDesign(t, s, p, pr, "panel", b)
	if _, err := s.Pool.Exec(ctx, `UPDATE creative_entities SET properties='{"elements":"bad-A"}' WHERE id=$1`, otherDesign); err != nil {
		t.Fatal(err)
	}
	before := assetSearchReadState(t, s, p, pr)
	first := impactRead(t, s, p, a, 1, "")
	if first.Coverage.Complete || impactPart(first, "layer").Invalid != 1 || first.Counts.Locations != 2 || first.NextCursor == "" {
		t.Fatalf("bad JSON suppressed legal layers or complete flag: %+v", first)
	}
	all := impactAll(t, s, p, a, 2)
	for _, item := range all.Items {
		if item.Kind == "layer" && item.Entity.ID != design {
			t.Fatal("bad/nonmatching layer leaked")
		}
	}
	if !bytes.Equal(before, assetSearchReadState(t, s, p, pr)) {
		t.Fatal("malformed record read mutated data")
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE creative_entities SET properties='{"elements":"bad-B"}' WHERE id=$1`, otherDesign); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssetUsageImpact(ctx, p, a, 1, first.NextCursor); errorCode(err) != "usage_impact_stale" {
		t.Fatalf("bad raw bytes absent from cursor digest: %v", err)
	}
	fresh := impactRead(t, s, p, a, 1, "")
	// A nonmatching take can become a matching location without changing the
	// project revision if damaged/imported records were edited independently.
	if _, err := s.Pool.Exec(ctx, `UPDATE takes SET revision=revision+1 WHERE asset_id=$1`, b); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssetUsageImpact(ctx, p, a, 1, fresh.NextCursor); errorCode(err) != "usage_impact_stale" {
		t.Fatalf("nonmatching relation change not covered: %v", err)
	}
}

func TestAssetUsageImpactOversizedRecordIsPartialAndHashed(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, _, _ := assetSearchImport(t, s, p, pr, "", "bounded.png", "image/png")
	design := impactDesign(t, s, p, pr, "design", a)
	large := domain.Row{"elements": []any{}, "large": strings.Repeat("A", 600<<10)}
	body, _ := json.Marshal(large)
	if _, err := s.Pool.Exec(ctx, `UPDATE creative_entities SET properties=$2 WHERE id=$1`, design, string(body)); err != nil {
		t.Fatal(err)
	}
	first := impactRead(t, s, p, a, 1, "")
	if first.Coverage.Complete || impactPart(first, "layer").Invalid != 1 || first.Coverage.ScannedBytes > first.Limits.Bytes || first.NextCursor == "" {
		t.Fatalf("oversized record did not count bounded partial: %+v", first)
	}
	large["large"] = strings.Repeat("B", 600<<10)
	body, _ = json.Marshal(large)
	if _, err := s.Pool.Exec(ctx, `UPDATE creative_entities SET properties=$2 WHERE id=$1`, design, string(body)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssetUsageImpact(ctx, p, a, 1, first.NextCursor); errorCode(err) != "usage_impact_stale" {
		t.Fatalf("oversized omitted bytes did not expire old cursor: %v", err)
	}
}

func TestAssetUsageImpactAssetAndRecordCapsAreExplicit(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, take, entity := assetSearchImport(t, s, p, pr, "", "limits.png", "image/png")
	clip := impactClip(t, s, p, pr, entity, take, 0)
	if _, err := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) SELECT md5('usage-cap-asset-'||n)::uuid,$1,$2,'same original','image/png',17,$3,'fixture-only/'||n FROM generate_series(1,2001) n`, p.WorkspaceID, pr.ID, Hash("limits.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO takes(id,workspace_id,project_id,branch_id,entity_id,asset_id,label) SELECT md5('usage-cap-take-'||n)::uuid,$1,$2,$3,$4,$5,'inventory' FROM generate_series(1,10001) n`, p.WorkspaceID, pr.ID, pr.BranchID, entity, a); err != nil {
		t.Fatal(err)
	}
	v := impactRead(t, s, p, a, 3, "")
	if v.Coverage.Complete || v.Counts.Complete || v.Counts.Assets != v.Limits.Assets || !impactPart(v, "asset").LimitReached || !impactPart(v, "take").LimitReached || len(v.Items) != 3 || v.Coverage.ScannedBytes > v.Limits.Bytes {
		t.Fatalf("caps concealed truncation: %+v", v)
	}
	if v.Items[0].Kind != "clip" || v.Items[0].ResourceID != clip || v.Counts.Locations != 1 || impactPart(v, "clip").Scanned != 1 {
		t.Fatal("candidate/original inventory exhausted budget or hid actual first-page location")
	}
	encoded, _ := json.Marshal(v)
	if len(encoded) > 20000 {
		t.Fatal("page retains whole scanned inventory")
	}
}

func TestAssetUsageImpactDamagedScopeIsPartialWithoutForeignRowDigest(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, take, entity := assetSearchImport(t, s, p, pr, "", "scope.png", "image/png")
	clean := impactRead(t, s, p, a, 50, "")
	if !clean.Coverage.Complete || clean.Counts.Locations != 0 {
		t.Fatal("unselected board is legal and not a display location")
	}
	clip := impactClip(t, s, p, pr, entity, take, 0)
	workspace := domain.ID()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'hidden workspace')`, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'owner')`, domain.ID(), workspace, p.UserID); err != nil {
		t.Fatal(err)
	}
	otherActor := p
	otherActor.WorkspaceID = workspace
	other, err := s.CreateProject(ctx, otherActor, "hidden project", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	_, foreignTake, foreignEntity := assetSearchImport(t, s, otherActor, other, "", "scope.png", "image/png")
	// Existing FKs permit corrupt cross-scope identities. The projector must
	// report uncertainty, while never joining foreign row contents into digest.
	if _, err = s.Pool.Exec(ctx, `UPDATE clips SET take_id=$2 WHERE id=$1`, clip, foreignTake); err != nil {
		t.Fatal(err)
	}
	first := impactRead(t, s, p, a, 1, "")
	if first.Coverage.Complete || impactPart(first, "clip").Invalid != 1 || first.Counts.Locations != 0 {
		t.Fatalf("damaged media clip became zero uses: %+v", first)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE takes SET label='private change',revision=revision+1 WHERE id=$1`, foreignTake); err != nil {
		t.Fatal(err)
	}
	unchanged := impactRead(t, s, p, a, 1, first.NextCursor)
	if first.Digest != unchanged.Digest {
		t.Fatal("foreign row contents leaked into read digest")
	}
	encoded, _ := json.Marshal(first)
	for _, secret := range []string{workspace, other.ID, foreignEntity, foreignTake, "private change"} {
		if bytes.Contains(encoded, []byte(secret)) {
			t.Fatal("foreign scope disclosed in projection")
		}
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE clips SET take_id=$2 WHERE id=$1`, clip, take); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE takes SET entity_id=$2 WHERE id=$1`, take, foreignEntity); err != nil {
		t.Fatal(err)
	}
	brokenTake := impactRead(t, s, p, a, 50, "")
	if brokenTake.Coverage.Complete || impactPart(brokenTake, "take").Invalid != 1 || impactPart(brokenTake, "clip").Invalid != 1 {
		t.Fatalf("missing scoped entity was silently omitted: %+v", brokenTake)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE takes SET entity_id=$2 WHERE id=$1`, take, entity); err != nil {
		t.Fatal(err)
	}
	var rev int64
	if err = s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity).Scan(&rev); err != nil {
		t.Fatal(err)
	}
	bindingID := domain.ID()
	spec := domain.ReferenceSpec{SourceEntityID: entity, SourceRevision: rev, TakeID: take, Name: "fixed reference", Role: "style", VersionPolicy: "fixed", Status: "confirmed", Origin: "manual", Polarity: "include", Range: domain.ReferenceRange{Kind: "whole"}}
	if _, err = s.Execute(ctx, p, envelope(p, pr, "reference.bind", domain.Row{"id": bindingID, "spec": spec}, []string{entity}, map[string]int64{entity: rev})); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE reference_bindings SET target_entity_id=$2::uuid,spec=jsonb_set(spec,'{targetEntityId}',to_jsonb($2::uuid::text)) WHERE id=$1`, bindingID, foreignEntity); err != nil {
		t.Fatal(err)
	}
	brokenTarget := impactRead(t, s, p, a, 50, "")
	if brokenTarget.Coverage.Complete || impactPart(brokenTarget, "binding").Invalid != 1 {
		t.Fatal("confirmed reference with foreign target claimed complete")
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE reference_bindings SET target_entity_id=NULL,spec=spec-'targetEntityId' WHERE id=$1`, bindingID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE reference_bindings SET source_entity_id=$2 WHERE id=$1`, bindingID, foreignEntity); err != nil {
		t.Fatal(err)
	}
	brokenBinding := impactRead(t, s, p, a, 50, "")
	if brokenBinding.Coverage.Complete || impactPart(brokenBinding, "binding").Invalid != 1 || brokenBinding.Counts.Locations != 1 {
		t.Fatalf("bad confirmed binding hid valid clip: %+v", brokenBinding)
	}
}

func TestAssetUsageImpactFixedTextOnlyBindingIsLegal(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, _, _ := assetSearchImport(t, s, p, pr, "", "text-ref.png", "image/png")
	entity := createEntity(t, s, p, pr)
	id := domain.ID()
	spec := domain.ReferenceSpec{SourceEntityID: entity, SourceRevision: 1, Name: "文字来源", Role: "text", VersionPolicy: "fixed", Status: "confirmed", Origin: "manual", Polarity: "include", Range: domain.ReferenceRange{Kind: "whole"}}
	if _, err := s.Execute(ctx, p, envelope(p, pr, "reference.bind", domain.Row{"id": id, "spec": spec}, []string{entity}, map[string]int64{entity: 1})); err != nil {
		t.Fatal(err)
	}
	v := impactRead(t, s, p, a, 50, "")
	if !v.Coverage.Complete || v.Counts.Dependencies != 0 || impactPart(v, "binding").Scanned != 1 {
		t.Fatalf("legal asset-free text reference marked broken: %+v", v)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE reference_bindings SET source_snapshot=jsonb_set(source_snapshot,'{entityRevision}','999') WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	v = impactRead(t, s, p, a, 50, "")
	if v.Coverage.Complete || impactPart(v, "binding").Invalid != 1 {
		t.Fatal("damaged text-only frozen identity not reported")
	}
}

func TestAssetUsageImpactRevokedWhileReadingPublishesNothing(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, _, _ := assetSearchImport(t, s, p, pr, "", "revoked.png", "image/png")
	if err := s.GrantTier(ctx, p.WorkspaceID, "yuhua"); err != nil {
		t.Fatal(err)
	}
	inv, err := s.CreateInvitation(ctx, p, "viewer", 1)
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := s.AcceptInvitation(ctx, domain.String(inv, "token"), "impact-revoked-reader", "impact-reader-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.Pool.Config()
	cfg.MaxConns = 1
	readerPool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer readerPool.Close()
	conn, err := readerPool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pid := conn.Conn().PgConn().PID()
	conn.Release()
	blocker, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(ctx)
	if _, err = blocker.Exec(ctx, `LOCK TABLE clips IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	type reply struct {
		v   domain.AssetUsageImpactResult
		err error
	}
	done := make(chan reply, 1)
	go func() {
		v, e := (&Store{Pool: readerPool}).AssetUsageImpact(ctx, viewer.Principal, a, 50, "")
		done <- reply{v, e}
	}()
	// Block precisely the first relation query after the read snapshot and
	// per-project authority checks. This is synchronization, not a timing guess.
	locked := false
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if err = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$1 AND wait_event_type='Lock' AND query LIKE '%FROM clips r%')`, pid).Scan(&locked); err != nil {
			t.Fatal(err)
		}
		if locked {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !locked {
		t.Fatal("reader never reached the controlled post-authority relation query")
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, viewer.Principal.UserID); err != nil {
		t.Fatal(err)
	}
	if err = blocker.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-done:
		if errorCode(got.err) != "forbidden" || !reflect.DeepEqual(got.v, domain.AssetUsageImpactResult{}) {
			t.Fatalf("revoked read published old snapshot: %v %+v", got.err, got.v)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("bounded reader did not finish")
	}
}

func TestAssetUsageImpactProjectAndBranchCapsAreExplicit(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a, _, _ := assetSearchImport(t, s, p, pr, "", "many-projects.png", "image/png")
	addProjects := func(start, end int) {
		t.Helper()
		if _, err := s.Pool.Exec(ctx, `INSERT INTO projects(id,workspace_id,branch_id,board_id,timeline_id,name,kind) SELECT md5('impact-project-'||n)::uuid,$1,md5('impact-branch-'||n)::uuid,md5('impact-board-'||n)::uuid,md5('impact-timeline-'||n)::uuid,'project '||n,'blank' FROM generate_series($2::int,$3::int) n`, p.WorkspaceID, start, end); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Pool.Exec(ctx, `INSERT INTO branches(id,workspace_id,project_id,name,board_id,timeline_id) SELECT md5('impact-branch-'||n)::uuid,$1,md5('impact-project-'||n)::uuid,'main',md5('impact-board-'||n)::uuid,md5('impact-timeline-'||n)::uuid FROM generate_series($2::int,$3::int) n`, p.WorkspaceID, start, end); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) SELECT md5('impact-manyasset-'||n)::uuid,$1,md5('impact-project-'||n)::uuid,'same original','image/png',17,$4,'fixture/'||n FROM generate_series($2::int,$3::int) n`, p.WorkspaceID, start, end, Hash("many-projects.png")); err != nil {
			t.Fatal(err)
		}
	}
	addProjects(1, 101)
	v := impactRead(t, s, p, a, 3, "")
	if !v.Coverage.Complete || v.Counts.Projects != 102 {
		t.Fatalf("legacy 100 project limit silently truncated scope: %+v", v)
	}
	addProjects(102, 210)
	v = impactRead(t, s, p, a, 3, "")
	if v.Coverage.Complete || v.Counts.Projects != 200 || !strings.Contains(strings.Join(v.Coverage.Reasons, ","), "project_limit") {
		t.Fatalf("project cap hidden: %+v", v)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO branches(id,workspace_id,project_id,name,board_id,timeline_id) SELECT md5('impact-extra-branch-'||n)::uuid,$1,$2,'branch '||n,md5('impact-extra-board-'||n)::uuid,md5('impact-extra-timeline-'||n)::uuid FROM generate_series(1,1001) n`, p.WorkspaceID, pr.ID); err != nil {
		t.Fatal(err)
	}
	v = impactRead(t, s, p, a, 3, "")
	if v.Coverage.Complete || v.Counts.Branches != 1000 || !impactPart(v, "branch").LimitReached {
		t.Fatalf("branch cap hidden: %+v", v)
	}
}

func TestAssetUsageImpactStrictCursorCanonicalIdentity(t *testing.T) {
	v := usageImpactCursor{Schema: 1, Version: domain.AssetUsageImpactVersion, Workspace: domain.ID(), Anchor: domain.ID(), SHA: strings.Repeat("a", 64), Size: 1, Limit: 50, Offset: 4, Digest: strings.Repeat("b", 64)}
	got, err := usageImpactDecode(usageImpactEncode(v))
	if err != nil || !reflect.DeepEqual(got, v) {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	for _, raw := range [][]byte{append(b, byte(' ')), append(append([]byte{}, b...), b...), []byte(`{"schema":1,"schema":1}`), {0xff}} {
		if _, err = usageImpactDecode(base64.RawURLEncoding.EncodeToString(raw)); errorCode(err) != "invalid_argument" {
			t.Fatalf("noncanonical cursor accepted %q", raw)
		}
	}
}
