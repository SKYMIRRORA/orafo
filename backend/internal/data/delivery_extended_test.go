package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"testing"
)

func TestDeliveryActualOrientationAndExplicitRole(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	f.doc.Deliverables = f.doc.Deliverables[:1]
	f.bindings = f.bindings[:1]
	req := &f.doc.Deliverables[0]
	req.Role = "video"
	req.Width = 720
	req.Height = 1280
	req.AspectRatio = "9:16"
	saveBriefTest(t, f.s, f.p, f.pr, f.doc)
	f.save(t, false)
	row, e := f.s.DeliveryContext(ctx, f.p, f.pr.ID, f.pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if row["preflight"].(domain.DeliveryPreflight).Ready {
		t.Fatal("landscape accepted as requested portrait")
	}
	// DB metadata fixtures test validation only; separate HTTP tests render actual bytes.
	f.s.Pool.Exec(ctx, `UPDATE assets SET width=720,height=1280 WHERE id=$1`, f.videoID)
	row, e = f.s.DeliveryContext(ctx, f.p, f.pr.ID, f.pr.BranchID)
	if e != nil || !row["preflight"].(domain.DeliveryPreflight).Ready {
		t.Fatalf("portrait rejected %v %+v", e, row["preflight"])
	}
	req.Width = 640
	req.Height = 640
	req.AspectRatio = "1:1"
	saveBriefTest(t, f.s, f.p, f.pr, f.doc)
	f.save(t, true)
	f.s.Pool.Exec(ctx, `UPDATE assets SET width=640,height=640 WHERE id=$1`, f.videoID)
	row, e = f.s.DeliveryContext(ctx, f.p, f.pr.ID, f.pr.BranchID)
	if e != nil || !row["preflight"].(domain.DeliveryPreflight).Ready {
		t.Fatalf("square rejected %v %+v", e, row["preflight"])
	}
	if _, e = deliveryBindings([]domain.DeliveryBinding{{RequirementID: domain.ID(), Kind: "source-project", AssetID: f.coverID}}); e == nil {
		t.Fatal("arbitrary uploaded ZIP accepted as source project")
	}
	if deliveryExpectedKind(domain.DeliverableRequirement{Format: "zip"}) != "" || deliveryExpectedKind(domain.DeliverableRequirement{Role: "video", Format: "png"}) != "" {
		t.Fatal("ambiguous/mismatched roles guessed")
	}
}

func TestDeliverySourceFixedGraphNotesAndProof(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	entity := createEntity(t, f.s, f.p, f.pr)
	_, e := f.s.Pool.Exec(ctx, `INSERT INTO takes(id,workspace_id,project_id,branch_id,entity_id,asset_id,label) VALUES($1,$2,$3,$4,$5,$6,'original')`, domain.ID(), f.p.WorkspaceID, f.pr.ID, f.pr.BranchID, entity, f.coverID)
	if e != nil {
		t.Fatal(e)
	}
	snap, e := f.s.Snapshot(ctx, f.p, f.pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	// This is the immutable render input. Later edits must not leak into the source package.
	raw, _ := json.Marshal(snap)
	f.s.Pool.Exec(ctx, `UPDATE media_exports SET snapshot=$2 WHERE id=$1`, f.renderID, raw)
	oldTitle := domain.String(snap.Entities[0], "title")
	_, e = f.s.Execute(ctx, f.p, envelope(f.p, f.pr, "entity.update", domain.Row{"id": entity, "title": "later edit"}, []string{entity}, map[string]int64{entity: 1}))
	if e != nil {
		t.Fatal(e)
	}
	src, sum, _, e := f.s.DeliverySourceSnapshot(ctx, f.p, f.pr.ID, f.pr.BranchID, f.renderID)
	if e != nil {
		t.Fatal(e)
	}
	if src.Entities[0]["title"] != oldTitle || len(src.Assets) != 1 || sum.Assets[0].ID != f.coverID {
		t.Fatalf("source is not frozen graph: %+v", sum)
	}
	originalSize := snap.Assets[0]["size"]
	for i, a := range snap.Assets {
		if domain.String(a, "id") == f.coverID {
			originalSize = a["size"]
			snap.Assets[i]["size"] = 101 * 1024 * 1024
		}
	}
	if _, _, e = DeliverySourceProject(snap); errorCode(e) != "file_too_large" {
		t.Fatalf("oversized dependency graph not rejected before collection: %v", e)
	}
	for i, a := range snap.Assets {
		if domain.String(a, "id") == f.coverID {
			snap.Assets[i]["size"] = originalSize
		}
	}
	// Old delivery auxiliaries are not recursively embedded. A real dependency blocks.
	aux := domain.Row{"id": domain.ID(), "workspaceId": f.p.WorkspaceID, "projectId": f.pr.ID, "mimeType": "application/zip", "metadata": domain.Row{"purpose": "delivery-source-project"}}
	snap.Assets = append(snap.Assets, aux)
	// Snapshot metadata is project-wide. A prior export's library label must
	// neither include its ZIP recursively nor leave a dangling archive row.
	snap.AssetMetadata = []domain.Row{
		{"id": domain.ID(), "assetId": f.coverID, "revision": 2, "displayName": "保留原件名称", "tags": []string{"封面原件"}, "purpose": "封面"},
		{"id": domain.ID(), "assetId": aux["id"], "revision": 1, "displayName": "上一版源工程.zip", "tags": []string{}, "purpose": "交付辅助文件"},
	}
	for _, metadata := range snap.AssetMetadata {
		metadata["workspaceId"], metadata["projectId"] = f.p.WorkspaceID, f.pr.ID
	}
	src, sum, e = DeliverySourceProject(snap)
	if e != nil || sum.ExcludedAuxiliaryCount != 1 {
		t.Fatalf("aux not excluded %v", e)
	}
	if len(src.AssetMetadata) != 1 || src.AssetMetadata[0]["assetId"] != f.coverID || src.AssetMetadata[0]["displayName"] != "保留原件名称" || domain.Number(src.AssetMetadata[0], "revision") != 2 || len(snap.AssetMetadata) != 2 {
		t.Fatalf("original labels lost or frozen input mutated: %+v", src.AssetMetadata)
	}
	// Intrinsic provenance on a used original remains a real dependency.
	for _, a := range snap.Assets {
		if domain.String(a, "id") == f.coverID {
			old := a["metadata"]
			a["metadata"] = domain.Row{"sourceAssetId": aux["id"]}
			if _, _, e = DeliverySourceProject(snap); errorCode(e) != "delivery_source_recursive" {
				t.Fatalf("recursive provenance dependency %v", e)
			}
			a["metadata"] = old
		}
	}
	snap.Takes[0]["assetId"] = aux["id"]
	if _, _, e = DeliverySourceProject(snap); errorCode(e) != "delivery_source_recursive" {
		t.Fatalf("recursive dependency %v", e)
	}
	f.doc.Deliverables = f.doc.Deliverables[:1]
	f.bindings = f.bindings[:1]
	sourceID, notesID := domain.ID(), domain.ID()
	f.doc.Deliverables = append(f.doc.Deliverables, domain.DeliverableRequirement{ID: sourceID, Title: "可编辑源工程", Format: "zip", Role: "source-project", Quantity: 1, Required: true, ApproverID: f.p.UserID}, domain.DeliverableRequirement{ID: notesID, Title: "交付说明", Format: "md", Role: "notes", Quantity: 1, Required: true, ApproverID: f.p.UserID})
	f.bindings = append(f.bindings, domain.DeliveryBinding{RequirementID: sourceID, Kind: "source-project", RenderID: f.renderID, Language: "不适用"}, domain.DeliveryBinding{RequirementID: notesID, Kind: "notes", Text: "# 固定版本\n保留中文与换行。", Language: "中文"})
	saveBriefTest(t, f.s, f.p, f.pr, f.doc)
	f.save(t, false)
	files, bodies, e := f.s.DeliveryPreparation(ctx, f.p, f.pr.ID, f.pr.BranchID, f.draftID)
	if e != nil {
		t.Fatal(e)
	}
	if string(bodies[notesID]) != f.bindings[2].Text || files[1].SHA256 != "" || files[1].Size != 0 || files[1].Source == nil {
		t.Fatal("preflight invented archive bytes or changed UTF8 notes")
	}
	c, proof := f.freezeCommand(t)
	proof[sourceID] = domain.Row{"name": "source.zip", "mime_type": "application/zip", "size": 50, "sha256": Hash("zip"), "storage_key": "fixture", "sourceRenderId": f.renderID, "sourceSnapshotSha256": "wrong"}
	proof[notesID] = domain.Row{"name": "notes.md", "mime_type": "text/plain; charset=utf-8", "size": len(bodies[notesID]), "sha256": Hash(string(bodies[notesID])), "storage_key": "fixture-notes"}
	if _, e = f.s.ExecuteDelivery(ctx, f.p, c, proof); errorCode(e) != "delivery_preparation_required" {
		t.Fatalf("foreign snapshot proof accepted: %v", e)
	}
	proof[sourceID]["sourceSnapshotSha256"] = files[1].Source.SnapshotSHA256
	proof[sourceID]["sourceUseRecordsDigest"] = files[1].Source.UseRecordsDigest
	result, e := f.s.ExecuteDelivery(ctx, f.p, c, proof)
	if e != nil {
		t.Fatal(e)
	}
	for _, ch := range result.Changes {
		if ch.ResourceType == "deliveryRevision" {
			fixed := deliveryFiles(ch.After["files"])
			if len(fixed) != 3 || !fixed[1].Prepared || fixed[1].AssetID == "" || fixed[2].Text != f.bindings[2].Text {
				t.Fatal("generated files not fixed")
			}
		}
	}
}

func TestDeliveryReceiptIsReadOnlyForViewerAndMissingIDs(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	save := f.save(t, false)
	d := f.freeze(t)
	roundID := domain.String(d, "round_id")
	review := envelope(f.p, f.pr, "review.decide", domain.Row{"roundId": roundID, "decision": "approved", "note": "fixed files"}, nil, map[string]int64{roundID: 1})
	if _, e := f.s.Execute(ctx, f.p, review); e != nil {
		t.Fatal(e)
	}
	ordinary, e := f.s.Execute(ctx, f.p, envelope(f.p, f.pr, "review.openRound", domain.Row{"title": "ordinary project review"}, nil, nil))
	if e != nil {
		t.Fatal(e)
	}
	var ordinaryRound string
	for _, ch := range ordinary.Changes {
		if ch.ResourceType == "review" {
			ordinaryRound = ch.ResourceID
		}
	}
	ordinaryDecision := envelope(f.p, f.pr, "review.decide", domain.Row{"roundId": ordinaryRound, "decision": "approved"}, nil, map[string]int64{ordinaryRound: 1})
	if _, e = f.s.Execute(ctx, f.p, ordinaryDecision); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.DeliveryCommandReceipt(ctx, f.p, f.pr.ID, f.pr.BranchID, ordinaryDecision.CommandID); errorCode(e) != "not_found" {
		t.Fatalf("unrelated review receipt is not a delivery receipt: %v", e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer',revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	viewer := f.p
	viewer.Role = "viewer"
	var before, after int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, f.pr.ID).Scan(&before)
	for _, c := range []domain.Command{save, review} {
		r, e := f.s.DeliveryCommandReceipt(ctx, viewer, f.pr.ID, f.pr.BranchID, c.CommandID)
		if e != nil || r["commandId"] != c.CommandID || r["actorId"] != f.p.UserID {
			t.Fatalf("viewer cannot read exact receipt: %v", e)
		}
	}
	if _, e := f.s.DeliveryCommandReceipt(ctx, viewer, f.pr.ID, f.pr.BranchID, domain.ID()); errorCode(e) != "not_found" {
		t.Fatalf("missing receipt must stay unknown: %v", e)
	}
	if _, e := f.s.DeliveryCommandReceipt(ctx, viewer, f.pr.ID, domain.ID(), save.CommandID); errorCode(e) != "not_found" {
		t.Fatalf("cross branch receipt leaked: %v", e)
	}
	other := viewer
	other.WorkspaceID = domain.ID()
	if _, e := f.s.DeliveryCommandReceipt(ctx, other, f.pr.ID, f.pr.BranchID, save.CommandID); errorCode(e) != "not_found" {
		t.Fatalf("cross workspace receipt leaked: %v", e)
	}
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, f.pr.ID).Scan(&after)
	if before != after {
		t.Fatal("GET receipt created command")
	}
	if _, e := f.s.Execute(ctx, viewer, save); errorCode(e) != "forbidden" {
		t.Fatalf("GET must not weaken POST write protection: %v", e)
	}
	f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, viewer.WorkspaceID, viewer.UserID)
	if _, e = f.s.DeliveryCommandReceipt(ctx, viewer, f.pr.ID, f.pr.BranchID, save.CommandID); errorCode(e) != "not_found" {
		t.Fatalf("disabled member still read receipt: %v", e)
	}
}
