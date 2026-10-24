package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestNovelEpisodePortableScopePartitionAndStableHistory(t *testing.T) {
	workspace, parent, child, branch, prop, asset, take, sourceTake := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	entry := func(project, branch string) domain.NovelPropSource {
		return domain.NovelPropSource{Scope: domain.NovelPropScope{ProjectID: project, BranchID: branch, ScriptID: domain.ID()}, SourceHash: strings.Repeat("a", 64), ChapterRevision: 1, CanonHash: strings.Repeat("b", 64), CanonEntityID: "chapter:e:key", Evidence: []domain.NovelPropEvidence{{Start: 0, End: 1, Quote: "钥"}}, BasisRevisions: map[string]int64{domain.ID(): 1, domain.ID(): 1, domain.ID(): 1}}
	}
	local, external := entry(child, branch), entry(parent, domain.ID())
	record := domain.AssetUseRecord{ID: domain.ID(), WorkspaceID: workspace, ProjectID: parent, AssetID: asset, SHA256: strings.Repeat("c", 64), Size: 1, Revision: 1, Values: domain.UnknownAssetUseValues(), UpdatedAt: "2026-01-01T00:00:00Z", SourceAudit: []domain.AssetUseSourceAudit{}}
	record.ValuesDigest = domain.AssetUseValuesDigest(record.Values)
	v := domain.Snapshot{Project: domain.Project{ID: child, WorkspaceID: workspace, BranchID: branch}, Entities: []domain.Row{{"id": prop, "type": "prop", "properties": domain.Row{"novelCanonSources": []domain.NovelPropSource{local, external}}}}, Assets: []domain.Row{{"id": asset, "workspaceId": workspace, "projectId": parent, "sha256": record.SHA256, "size": 1}}, Takes: []domain.Row{{"id": take, "entityId": prop, "assetId": asset, "selected": true, "status": "accepted"}}, AssetUseRecords: []domain.AssetUseRecord{record}, PropAssetReferences: []domain.Row{{"id": domain.ID(), "linkId": domain.ID(), "assetId": asset, "takeId": take, "entityId": prop, "origin": domain.Row{"sourceProjectId": parent, "sourceTakeId": sourceTake, "sha256": record.SHA256}}}}
	before := domain.RenderDigest(v)
	missing := v
	missing.Assets = nil
	if _, err := PortableArchiveSnapshot(missing); errorCode(err) != "source_unavailable" {
		t.Fatal("missing registered original produced a residual archive", err)
	}
	out, err := PortableArchiveSnapshot(v)
	if err != nil {
		t.Fatal(err)
	}
	again, err := PortableArchiveSnapshot(v)
	if err != nil || domain.RenderDigest(out) != domain.RenderDigest(again) || domain.RenderDigest(v) != before {
		t.Fatal("portable projection mutated live source or minted nondeterministic identity", err)
	}
	current, err := domain.ParseNovelPropSources(domain.DecodeRow(out.Entities[0]["properties"])["novelCanonSources"])
	if err != nil || len(current) != 1 || current[0].Scope != local.Scope {
		t.Fatal("local canon washed away or parent canon kept executable", current, err)
	}
	origin, err := archiveForeignOrigin(out.Assets[0])
	if err != nil || origin.SourceProjectID != parent || origin.AssetUseRecord.ProjectID != parent || len(origin.NovelCanonSources) != 1 {
		t.Fatal("original owner or canon history lost", origin, err)
	}
	marker := domain.DecodeRow(out.Assets[0]["metadata"])[foreignArchiveKey]
	remapped := domain.DecodeRow(remapArchive(domain.Row{foreignArchiveKey: marker}, map[string]string{parent: domain.ID(), child: domain.ID(), prop: domain.ID(), asset: domain.ID(), sourceTake: domain.ID()}))
	if domain.RenderDigest(marker) != domain.RenderDigest(remapped[foreignArchiveKey]) {
		t.Fatal("historical IDs passed through executable ID remapping")
	}
	if out.Takes[0]["selected"] != false || domain.String(out.Takes[0], "status") != "candidate" || len(out.PropAssetReferences) != 0 {
		t.Fatal("portable copy retained current adoption or grant")
	}
}

func TestNovelEpisodeArchivePGMixedCandidateReopenAndBranchGuard(t *testing.T) {
	f := newNovelEpisodeFixture(t)
	ctx := context.Background()
	f.linkSource(t)
	command := func(c domain.Command) domain.Result {
		t.Helper()
		r, err := f.s.Execute(ctx, f.p, c)
		if err != nil {
			t.Fatal(c.Type, err)
		}
		return r
	}
	// Early unadmitted malformed scope has no durable receipt and cannot grant a retry.
	missing := f.reuse(t, domain.ID())
	var missingBody domain.Row
	json.Unmarshal(missing.Payload, &missingBody)
	missingBody["linkId"] = domain.ID()
	missing.Payload = marshalJSON(missingBody)
	if _, err := f.s.Execute(ctx, f.p, missing); err == nil {
		t.Fatal("missing source link admitted")
	}
	if receipt, err := f.s.CommandReceipt(ctx, f.p, f.child.ID, f.child.BranchID, missing.CommandID); err != nil || receipt.State != "not_found" {
		t.Fatal("unadmitted identity must remain not found, not invented refusal/success", receipt, err)
	}
	target, localAsset, localTake, shot := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	c := f.reuse(t, target)
	command(c)
	var reused domain.NovelEpisodePropReuseInput
	json.Unmarshal(c.Payload, &reused)
	command(envelope(f.p, f.child, "entity.update", domain.Row{"id": target, "title": "保留本地标题", "content": "不改本地人工正文"}, []string{target}, map[string]int64{target: 1}))
	command(envelope(f.p, f.child, "asset.import", domain.Row{"asset": domain.Row{"id": localAsset, "name": "local.png", "mime_type": "image/png", "size": 2, "sha256": strings.Repeat("1", 64), "storage_key": "metadata/local.png"}, "take": domain.Row{"id": localTake, "entity_id": target, "asset_id": localAsset, "label": "本地已采用"}}, []string{target}, nil))
	command(envelope(f.p, f.child, "take.select", domain.Row{"id": localTake}, []string{target}, map[string]int64{target: 2, localTake: 1}))
	command(envelope(f.p, f.child, "entity.create", domain.Row{"id": shot, "type": "shot", "title": "待继续编辑镜头"}, []string{shot}, nil))
	var revision int64
	if err := f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, target).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	foreignBinding, localBinding := domain.ID(), domain.ID()
	for binding, tid := range map[string]string{foreignBinding: reused.ID, localBinding: localTake} {
		spec := domain.ReferenceSpec{SourceEntityID: target, TargetEntityID: shot, Name: "固定对象参考", Role: "object", VersionPolicy: "fixed", TakeID: tid, SourceRevision: revision, Polarity: "include", Origin: "manual", Status: "confirmed", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
		command(envelope(f.p, f.child, "reference.bind", domain.Row{"id": binding, "spec": spec}, []string{target, shot}, map[string]int64{target: revision}))
	}
	record := useRead(t, f.s, f.p, f.parent, f.asset)
	values := domain.UnknownAssetUseValues()
	values.CommercialUse = "forbidden"
	values.OriginalDistribution = "forbidden"
	values.RestrictionsText = "原父许可限制必须保留"
	values.Expiry = domain.AssetUseExpiry{Mode: "at", At: "2025-01-01T00:00:00Z"}
	values.TimeZone = "UTC"
	useSave(t, f.s, f.p, f.parent, record, values)
	live, err := f.s.SnapshotBranch(ctx, f.p, f.child.ID, f.child.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	// Branch cloning must fail atomically instead of silently losing the original Asset.
	var branchRev int64
	if err = f.s.Pool.QueryRow(ctx, `SELECT revision FROM branches WHERE id=$1`, f.child.BranchID).Scan(&branchRev); err != nil {
		t.Fatal(err)
	}
	var branchesBefore int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM branches`).Scan(&branchesBefore)
	if _, err = f.s.Execute(ctx, f.p, envelope(f.p, f.child, "branch.create", domain.Row{"id": domain.ID(), "name": "不能复制119授权"}, nil, map[string]int64{f.child.BranchID: branchRev})); errorCode(err) != "source_unavailable" {
		t.Fatal("foreign branch copy did not fail before mutation", err)
	}
	var branchesAfter int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM branches`).Scan(&branchesAfter)
	if branchesAfter != branchesBefore {
		t.Fatal("rejected branch left a partial clone")
	}
	portable, audit, err := f.s.ArchiveSnapshot(ctx, f.p, f.child.ID, f.child.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ValidateArchiveGraph(portable); err != nil {
		t.Fatal("export no longer reopens", err)
	}
	for _, b := range portable.ReferenceBindings {
		status := domain.String(domain.DecodeRow(b["spec"]), "status")
		if b["id"] == foreignBinding && status != "proposed" || b["id"] == localBinding && status != "confirmed" {
			t.Fatal("portable projection changed unrelated local reference", b)
		}
	}
	prepared := func(v domain.Snapshot) map[string]domain.Row {
		m := map[string]domain.Row{}
		for _, a := range v.Assets {
			r := fromAPI(a)
			r["storage_key"] = "metadata/portable/" + domain.String(a, "id")
			m[domain.String(a, "id")] = r
		}
		return m
	}
	operation := domain.ID()
	result, err := f.s.ImportProject(ctx, f.p, operation, Hash("foreign-portable"), "可继续编辑便携副本", portable, prepared(portable), marshalJSON(audit))
	if err != nil {
		t.Fatal(err)
	}
	copy, err := f.s.SnapshotBranch(ctx, f.p, result.Project.ID, result.Project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	if len(copy.Assets) != 2 || len(copy.PropAssetReferences) != 0 || len(copy.NovelEpisodeLinks) != 0 {
		t.Fatal("copy lost bytes or inherited source grants", copy.Assets, copy.PropAssetReferences)
	}
	for _, take := range copy.Takes {
		switch take["id"] {
		case result.IDMap[reused.ID]:
			if take["selected"] != false || take["status"] != "candidate" || domain.DecodeRow(take["provenance"])["requiresManualReview"] != true {
				t.Fatal("foreign adoption inherited", take)
			}
		case result.IDMap[localTake]:
			if take["selected"] != true || take["status"] != "accepted" {
				t.Fatal("unrelated local adoption lost", take)
			}
		}
	}
	for _, entity := range copy.Entities {
		if entity["id"] == result.IDMap[target] {
			if entity["title"] != "保留本地标题" || entity["content"] != "不改本地人工正文" || domain.DecodeRow(entity["properties"])["novelCanonSources"] != nil {
				t.Fatal("copy lost draft or retained parent strong sources", entity)
			}
		}
	}
	policy := useRead(t, f.s, f.p, result.Project, result.IDMap[f.asset])
	if !policy.ImportedPending || policy.ValuesDigest != domain.AssetUseValuesDigest(values) || len(policy.SourceAudit) != 1 || policy.SourceAudit[0].SourceProjectID != f.parent.ID || policy.SourceAudit[0].SourceAssetID != f.asset {
		t.Fatal("portable import laundered owner or restrictions", policy)
	}
	findings := domain.EvaluateAssetUse(policy, domain.AssetUseContext{Purpose: "public_distribution", Commercial: "yes"}, true, time.Now())
	if len(findings.Findings) < 2 {
		t.Fatal("restrictions no longer enforced", findings)
	}
	for _, asset := range copy.Assets {
		if asset["id"] == result.IDMap[f.asset] {
			origin, err := archiveForeignOrigin(asset)
			if err != nil || !origin.Imported || origin.SourceAssetID != f.asset || origin.SourceProjectID != f.parent.ID || origin.NovelCanonSources[target] == nil || origin.NovelCanonSources[result.IDMap[target]] != nil {
				t.Fatal("source namespace was remapped", origin, err)
			}
		}
	}
	replayed, err := f.s.ImportProject(ctx, f.p, operation, Hash("foreign-portable"), "可继续编辑便携副本", portable, nil, marshalJSON(audit))
	if err != nil || !replayed.Replayed || replayed.Project.ID != result.Project.ID {
		t.Fatal("original import replay duplicated lineage", replayed, err)
	}
	second, secondAudit, err := f.s.ArchiveSnapshot(ctx, f.p, result.Project.ID)
	if err != nil {
		t.Fatal("portable copy cannot be exported again", err)
	}
	if _, err = ValidateArchiveGraph(second); err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.ImportProject(ctx, f.p, domain.ID(), Hash("foreign-portable-second"), "再次回开", second, prepared(second), marshalJSON(secondAudit)); err != nil {
		t.Fatal("portable copy cannot reopen again", err)
	}
	after, err := f.s.SnapshotBranch(ctx, f.p, f.child.ID, f.child.BranchID)
	if err != nil || domain.RenderDigest(live.Entities) != domain.RenderDigest(after.Entities) || domain.RenderDigest(live.Takes) != domain.RenderDigest(after.Takes) || domain.RenderDigest(live.Assets) != domain.RenderDigest(after.Assets) {
		t.Fatal("archive/import mutated original child", err)
	}
	var grants, runs int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM project_asset_references`).Scan(&grants)
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs)
	if grants != 1 || runs != 0 {
		t.Fatal("portable copy created new authority or Run", grants, runs)
	}
	if _, err = f.s.Pool.Exec(ctx, `UPDATE assets SET sha256=$2 WHERE id=$1`, f.asset, strings.Repeat("e", 64)); err != nil {
		t.Fatal(err)
	}
	if _, _, err = f.s.ArchiveSnapshot(ctx, f.p, f.child.ID, f.child.BranchID); errorCode(err) != "source_unavailable" {
		t.Fatal("changed original SHA exported a residual graph", err)
	}
}
