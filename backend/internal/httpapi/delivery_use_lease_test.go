package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"

	"orafo/internal/domain"
)

// Exercise the actual browser sequence. Mocking prepareCommandLeases misses the
// private deliveryPrepared proof which only the real freeze handler can create.
func TestDeliveryUseHTTPLeaseInspectionThenInlineFreeze(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var original bytes.Buffer
	if e := png.Encode(&original, image.NewRGBA(image.Rect(0, 0, 128, 72))); e != nil {
		t.Fatal(e)
	}
	a := f.upload(t, "需逐项核对的固定封面.png", original.String())
	r := useHTTPRead(t, f, a.ID)
	values := domain.UnknownAssetUseValues()
	values.RestrictionsText = "本次两个封面用途均须核对用户提供的文字条件"
	asRow(t, request(f.api, "POST", useHTTPURL(f, a.ID)+"/commands", useHTTPCommand(f, r, values), f.cookie, f.csrf), 200)
	snap, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	briefID := domain.String(snap.Brief, "id")
	reqA, reqB, reqNotes, draftID, fixedID, decisionID := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	command := func(kind string, payload any, revisions map[string]int64) domain.Command {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: revisions, Payload: b, CorrelationID: domain.ID()}
	}
	cp := "/api/v1/projects/" + f.project.ID + "/commands"
	base := "/api/v1/projects/" + f.project.ID + "/delivery"
	query := "?branchId=" + f.project.BranchID
	doc := domain.BriefDocument{SchemaVersion: 1, Goal: "租约试运行不物化交付文件", Deliverables: []domain.DeliverableRequirement{
		{ID: reqA, Title: "封面甲", Format: "png", Required: true, Quantity: 1, ApproverID: f.actor.UserID},
		{ID: reqB, Title: "封面乙", Format: "png", Required: true, Quantity: 1, ApproverID: f.actor.UserID},
		{ID: reqNotes, Title: "固定说明", Role: "notes", Format: "txt", Required: true, Quantity: 1, ApproverID: f.actor.UserID},
	}}
	asRow(t, request(f.api, "POST", cp, command("brief.updateDocument", domain.Row{"id": briefID, "document": doc, "source": "隔离 HTTP 租约回归"}, map[string]int64{briefID: 1}), f.cookie, f.csrf), 200)
	asRow(t, request(f.api, "POST", cp, command("delivery.saveDraft", domain.Row{"id": draftID, "briefId": briefID, "useContext": domain.AssetUseContext{Purpose: "internal_review", Commercial: "no"}, "bindings": []domain.DeliveryBinding{
		{RequirementID: reqA, Kind: "cover", AssetID: a.ID, Language: "不适用"},
		{RequirementID: reqB, Kind: "cover", AssetID: a.ID, Language: "不适用"},
		{RequirementID: reqNotes, Kind: "notes", Text: "本次固定说明原文🙂", Language: "中文"},
	}}, map[string]int64{draftID: 0, briefID: 2}), f.cookie, f.csrf), 200)
	preflight := asRow(t, request(f.api, "GET", base+query, nil, f.cookie, ""), 200)
	var check domain.DeliveryUseCheck
	checkBytes, _ := json.Marshal(domain.DecodeRow(preflight["preflight"])["useCheck"])
	if e = json.Unmarshal(checkBytes, &check); e != nil {
		t.Fatal(e)
	}
	keys := []string{}
	for _, finding := range check.Findings {
		if finding.Status == "manual_review" {
			keys = append(keys, finding.Key)
		}
	}
	if len(keys) != 2 || check.Ready {
		t.Fatalf("expected two exact manual findings, got %+v", check)
	}
	freezePayload := domain.Row{"id": fixedID, "draftId": draftID, "useCheckDigest": check.CheckDigest, "useDecision": domain.Row{"id": decisionID, "kind": "manual_review", "checkDigest": check.CheckDigest, "findingKeys": keys, "reason": "逐项核对本次两处封面文字要求", "actions": []string{"freeze"}}}
	freeze := command("delivery.freeze", freezePayload, map[string]int64{f.project.ID: int64(domain.Number(preflight, "projectRevision")), draftID: 1, briefID: 2})
	state := func() []byte {
		t.Helper()
		var counts [7]int64
		err := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM assets),(SELECT count(*) FROM asset_use_records),(SELECT count(*) FROM review_rounds),(SELECT count(*) FROM reviewer_requirements),(SELECT count(*) FROM delivery_revisions),(SELECT count(*) FROM delivery_use_decisions),(SELECT count(*) FROM delivery_packages)`).Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4], &counts[5], &counts[6])
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(struct {
			Snapshot json.RawMessage
			Counts   [7]int64
		}{f.state(t), counts})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before := state()
	assertUnchanged := func(label string) {
		t.Helper()
		if !bytes.Equal(before, state()) {
			t.Fatal(label + " left project/history/assets/review/decisions/tasks behind")
		}
	}
	// Do not bypass CAS or the exact current check while discovering zero leases.
	stale := freeze
	stale.CommandID = domain.ID()
	stale.ExpectedRevisions = map[string]int64{f.project.ID: freeze.ExpectedRevisions[f.project.ID] - 1, draftID: 1, briefID: 2}
	asRow(t, request(f.api, "POST", cp+"/lease-requirements", stale, f.cookie, f.csrf), 409)
	assertUnchanged("stale CAS trial")
	badDigest := command("delivery.freeze", domain.Row{"id": fixedID, "draftId": draftID, "useCheckDigest": strings.Repeat("0", 64)}, freeze.ExpectedRevisions)
	asRow(t, request(f.api, "POST", cp+"/lease-requirements", badDigest, f.cookie, f.csrf), 409)
	assertUnchanged("stale use check trial")
	withoutDecision := command("delivery.freeze", domain.Row{"id": fixedID, "draftId": draftID, "useCheckDigest": check.CheckDigest}, freeze.ExpectedRevisions)
	w := request(f.api, "POST", cp+"/lease-requirements", withoutDecision, f.cookie, f.csrf)
	if domain.String(asRow(t, w, 409), "code") != "delivery_use_blocked" {
		t.Fatal("trial bypassed manual review", w.Body.String())
	}
	assertUnchanged("blocked use trial")
	for i := 0; i < 2; i++ {
		trial := asRow(t, request(f.api, "POST", cp+"/lease-requirements", freeze, f.cookie, f.csrf), 200)
		required, ok := trial["required"].([]any)
		if !ok || len(required) != 0 || trial["commandId"] != freeze.CommandID || trial["branchId"] != f.project.BranchID || trial["replayed"] != false {
			t.Fatal("wrong real lease response", trial)
		}
		assertUnchanged("successful rollback trial")
		asRow(t, request(f.api, "GET", base+"/commands/"+freeze.CommandID+query, nil, f.cookie, ""), 404)
	}
	// Public /commands has no private file proof and must remain blocked.
	w = request(f.api, "POST", cp, freeze, f.cookie, f.csrf)
	if domain.String(asRow(t, w, 422), "code") != "delivery_preparation_required" {
		t.Fatal("ordinary command bypassed file preparation", w.Body.String())
	}
	assertUnchanged("unprepared real command")
	// Even after a successful trial the real handler must check the actual bytes.
	file, e := f.api.Assets.Resolve(ctx, f.actor, a.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(file, []byte("changed after lease inspection"), 0600); e != nil {
		t.Fatal(e)
	}
	w = request(f.api, "POST", base+"/freeze", freeze, f.cookie, f.csrf)
	if domain.String(asRow(t, w, 409), "code") != "checksum_mismatch" {
		t.Fatal("actual freeze did not verify bytes", w.Body.String())
	}
	if e = os.WriteFile(file, original.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	assertUnchanged("failed actual byte check")
	result := asRow(t, request(f.api, "POST", base+"/freeze", freeze, f.cookie, f.csrf), 200)
	if domain.String(result, "commandId") != freeze.CommandID || domain.Number(domain.DecodeRow(result["revisions"]), fixedID) != 1 || domain.Number(domain.DecodeRow(result["revisions"]), decisionID) != 1 {
		t.Fatal("freeze did not commit exact fixed version and inline decision", result)
	}
	var assetCount, decisionCount, fixedCount int
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM assets),(SELECT count(*) FROM delivery_use_decisions),(SELECT count(*) FROM delivery_revisions)`).Scan(&assetCount, &decisionCount, &fixedCount); e != nil {
		t.Fatal(e)
	}
	if assetCount != 2 || decisionCount != 1 || fixedCount != 1 {
		t.Fatal("expected one prepared notes asset and one exact decision", assetCount, decisionCount, fixedCount)
	}
	asRow(t, request(f.api, "GET", base+"/commands/"+freeze.CommandID+query, nil, f.cookie, ""), 200)
	after := state()
	replayed := asRow(t, request(f.api, "POST", cp+"/lease-requirements", freeze, f.cookie, f.csrf), 200)
	if replayed["replayed"] != true {
		t.Fatal("lease trial lost committed identity")
	}
	asRow(t, request(f.api, "POST", base+"/freeze", freeze, f.cookie, f.csrf), 200)
	if !bytes.Equal(after, state()) {
		t.Fatal("replay created another auxiliary asset/decision")
	}
}
