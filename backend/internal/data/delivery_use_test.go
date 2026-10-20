package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
	"time"
)

func deliveryUsePreview(t *testing.T, f *deliveryFixture) domain.DeliveryUseCheck {
	t.Helper()
	v, e := f.s.DeliveryContext(context.Background(), f.p, f.pr.ID, f.pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	p := v["preflight"].(domain.DeliveryPreflight)
	if p.UseCheck == nil {
		t.Fatalf("missing use check: %+v", p)
	}
	return *p.UseCheck
}
func deliveryCurrentUse(t *testing.T, f *deliveryFixture, id string) (domain.Row, domain.DeliveryUseCheck) {
	t.Helper()
	v, e := f.s.FixedDelivery(context.Background(), f.p, f.pr.ID, f.pr.BranchID, id)
	if e != nil {
		t.Fatal(e)
	}
	return v, v["currentUseCheck"].(domain.DeliveryUseCheck)
}
func deliveryUsePayload(c domain.Command, r domain.Row) domain.Command {
	c.Payload, _ = json.Marshal(r)
	return c
}
func deliveryException(check domain.DeliveryUseCheck, layer string) domain.DeliveryUseDecisionInput {
	keys := []string{}
	for _, f := range check.Findings {
		if deliveryUseBlocks(f.Status) && (layer == "" || f.Layer == layer) {
			keys = append(keys, f.Key)
		}
	}
	return domain.DeliveryUseDecisionInput{ID: domain.ID(), Kind: "exception", CheckDigest: check.CheckDigest, FindingKeys: keys, Reason: "隔离测试中针对当前精确条件的决定", Basis: "测试 owner 明确记录其决定依据，不推导法律许可", ExpiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339), Actions: []string{"freeze", "seal", "download"}}
}
func deliveryUseFreeze(t *testing.T, f *deliveryFixture, decision *domain.DeliveryUseDecisionInput) (domain.Row, domain.Command) {
	t.Helper()
	c, proof := f.freezeCommand(t)
	r := domain.Row{}
	json.Unmarshal(c.Payload, &r)
	r["useCheckDigest"] = deliveryUsePreview(t, f).CheckDigest
	if decision != nil {
		r["useDecision"] = decision
	}
	c = deliveryUsePayload(c, r)
	result, e := f.s.ExecuteDelivery(context.Background(), f.p, c, proof)
	if e != nil {
		t.Fatal(e)
	}
	for _, ch := range result.Changes {
		if ch.ResourceType == "deliveryRevision" {
			return ch.After, c
		}
	}
	t.Fatal("missing fixed revision")
	return nil, c
}
func deliveryUseSeal(t *testing.T, f *deliveryFixture, d domain.Row) (domain.Row, map[string]domain.Row) {
	t.Helper()
	ctx := context.Background()
	round := domain.String(d, "round_id")
	if _, e := f.s.Execute(ctx, f.p, envelope(f.p, f.pr, "review.decide", domain.Row{"roundId": round, "decision": "approved", "note": "隔离真实 PG 固定文件审核"}, nil, map[string]int64{round: 1})); e != nil {
		t.Fatal(e)
	}
	proof := map[string]domain.Row{}
	for _, file := range deliveryFiles(d["files"]) {
		proof["asset:"+file.AssetID] = domain.Row{"sha256": file.SHA256, "size": file.Size}
	}
	c := envelope(f.p, f.pr, "delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": d["id"]}, nil, map[string]int64{domain.String(d, "id"): 1, round: 2})
	result, e := f.s.ExecuteDelivery(ctx, f.p, c, proof)
	if e != nil {
		t.Fatal(e)
	}
	for _, ch := range result.Changes {
		if ch.ResourceType == "deliveryPackage" {
			return ch.After, proof
		}
	}
	t.Fatal("missing package")
	return nil, nil
}

func TestDeliveryUseTwoLayersExactExceptionsAndImmutableHistory(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	f.save(t, false)
	record := useRead(t, f.s, f.p, f.pr, f.coverID)
	values := record.Values
	values.OriginalDistribution = "forbidden"
	useSave(t, f.s, f.p, f.pr, record, values)
	preview := deliveryUsePreview(t, f)
	if preview.Ready {
		t.Fatal("direct cover prohibition bypass")
	}
	c, proof := f.freezeCommand(t)
	if _, e := f.s.ExecuteDelivery(ctx, f.p, c, proof); errorCode(e) != "revision_conflict" {
		t.Fatal("known declaration accepted missing digest", e)
	}
	decision := deliveryException(preview, "")
	d, freeze := deliveryUseFreeze(t, f, &decision)
	id := domain.String(d, "id")
	pack, _ := deliveryUseSeal(t, f, d)
	sha := domain.String(pack, "manifest_sha256")
	manifest := domain.String(pack, "manifest_json")
	if _, e := f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); e != nil {
		t.Fatal("unregistered generated output invalidated exact source exception", e)
	}
	var generated string
	for _, file := range deliveryFiles(d["files"]) {
		if file.Kind == "subtitles" {
			generated = file.AssetID
		}
	}
	r := useRead(t, f.s, f.p, f.pr, generated)
	v := r.Values
	v.OriginalDistribution = "forbidden"
	useSave(t, f.s, f.p, f.pr, r, v)
	fixed, current := deliveryCurrentUse(t, f, id)
	if current.Ready || current.DependencyDigest != preview.DependencyDigest || current.FileAssetCount != 1 {
		t.Fatal("two-layer identity/coverage mismatch", current)
	}
	if _, e := f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); errorCode(e) != "delivery_use_blocked" {
		t.Fatal("old source exception covered new SRT condition", e)
	}
	for _, finding := range current.Findings {
		if finding.Layer == "package_file" && finding.Status == "conflict" && finding.DecisionID != "" {
			t.Fatal("new file inherited old exception")
		}
	}
	if domain.String(domain.DecodeRow(fixed["package"]), "manifestJson") != manifest {
		t.Fatal("current GET rewrote fixed manifest")
	}
	extra := deliveryException(current, "package_file")
	cmd := envelope(f.p, f.pr, "delivery.useDecision", domain.Row{"deliveryRevisionId": id, "useDecision": extra}, nil, map[string]int64{id: 1})
	if _, e := f.s.Execute(ctx, f.p, cmd); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); e != nil {
		t.Fatal("new exact file decision did not apply", e)
	}
	if _, e := f.s.Execute(ctx, f.p, envelope(f.p, f.pr, "command.undo", domain.Row{"commandId": cmd.CommandID}, nil, nil)); errorCode(e) != "not_undoable" {
		t.Fatal("generic undo bypass", e)
	}
	// A same-value policy save increments revision and invalidates this file's decision.
	changed := useRead(t, f.s, f.p, f.pr, generated)
	useSave(t, f.s, f.p, f.pr, changed, changed.Values)
	if _, e := f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); errorCode(e) != "delivery_use_blocked" {
		t.Fatal("file ABA kept exception", e)
	}
	if replay, ok, e := f.s.DeliveryReplay(ctx, f.p, freeze); e != nil || !ok || !replay.Replayed {
		t.Fatal("past successful freeze lost after policy change", e)
	}
	// New declaration with unknown facts is not silently converted into permission.
	changed = useRead(t, f.s, f.p, f.pr, generated)
	useSave(t, f.s, f.p, f.pr, changed, domain.UnknownAssetUseValues())
	_, current = deliveryCurrentUse(t, f, id)
	if !current.Ready {
		t.Fatal("unknown declaration treated as prohibition")
	}
	found := false
	for _, finding := range current.Findings {
		if finding.Layer == "package_file" && finding.Status == "unknown" {
			found = true
		}
	}
	if !found {
		t.Fatal("unknown was relabeled satisfied")
	}
	revoke := envelope(f.p, f.pr, "delivery.revokeUseDecision", domain.Row{"id": domain.ID(), "deliveryRevisionId": id, "decisionId": decision.ID, "reason": "撤销本次源原件例外"}, nil, map[string]int64{id: 1, decision.ID: 1})
	if _, e := f.s.Execute(ctx, f.p, revoke); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); errorCode(e) != "delivery_use_blocked" {
		t.Fatal("revoked source decision still admitted", e)
	}
	var before, after int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, f.pr.ID).Scan(&before)
	if _, e := f.s.DeliveryCommandReceipt(ctx, f.p, f.pr.ID, f.pr.BranchID, cmd.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.DeliveryCommandReceipt(ctx, f.p, f.pr.ID, f.pr.BranchID, domain.ID()); errorCode(e) != "not_found" {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		fixed, _ = deliveryCurrentUse(t, f, id)
		if domain.String(domain.DecodeRow(fixed["package"]), "manifestJson") != manifest {
			t.Fatal("historical manifest changed")
		}
	}
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1`, f.pr.ID).Scan(&after)
	if before != after {
		t.Fatal("GET executed writes")
	}
	source, audit, e := f.s.ArchiveSnapshot(ctx, f.p, f.pr.ID, f.pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	ledger, ok := audit["deliveryUseDecisions"].([]domain.Row)
	if !ok || len(ledger) != 3 {
		t.Fatal("archive dropped decision/revocation audit", audit["deliveryUseDecisions"])
	}
	prepared := map[string]domain.Row{}
	for _, asset := range source.Assets {
		row := fromAPI(asset)
		row["storage_key"] = "metadata-fixture-only"
		prepared[domain.String(asset, "id")] = row
	}
	auditBytes, _ := json.Marshal(audit)
	imported, e := f.s.ImportProject(ctx, f.p, domain.ID(), Hash("delivery-use-audit-fixture"), "保留历史而不继承例外", source, prepared, auditBytes)
	if e != nil {
		t.Fatal(e)
	}
	var active int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM delivery_use_decisions WHERE project_id=$1`, imported.Project.ID).Scan(&active); e != nil || active != 0 {
		t.Fatal("import activated historical decisions", active, e)
	}
	var stored []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT source_audit FROM project_imports WHERE project_id=$1`, imported.Project.ID).Scan(&stored); e != nil {
		t.Fatal(e)
	}
	var importedAudit domain.Row
	if e = json.Unmarshal(stored, &importedAudit); e != nil {
		t.Fatal(e)
	}
	if len(importedAudit["deliveryUseDecisions"].([]any)) != 3 {
		t.Fatal("import erased historical decision evidence")
	}
}

func TestDeliveryUseContextMissingCannotExceptionAndDraftChange(t *testing.T) {
	f := newDeliveryFixture(t)
	f.save(t, false)
	guarded, proof := f.freezeCommand(t)
	r := useRead(t, f.s, f.p, f.pr, f.coverID)
	v := r.Values
	v.CommercialUse = "forbidden"
	useSave(t, f.s, f.p, f.pr, r, v)
	check := deliveryUsePreview(t, f)
	if check.Ready {
		t.Fatal("missing commercial context allowed")
	}
	if _, _, e := f.s.DeliveryPreparation(context.Background(), f.p, f.pr.ID, f.pr.BranchID, f.draftID); errorCode(e) != "delivery_use_blocked" {
		t.Fatal("hard context gap staged", e)
	}
	current, e := f.s.Snapshot(context.Background(), f.p, f.pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	guarded.ExpectedRevisions[f.pr.ID] = current.Project.Revision
	guarded = deliveryUsePayload(guarded, domain.Row{"id": domain.ID(), "draftId": f.draftID, "useCheckDigest": check.CheckDigest, "useDecision": deliveryException(check, "")})
	if _, e = f.s.ExecuteDelivery(context.Background(), f.p, guarded, proof); errorCode(e) != "delivery_use_incomplete" {
		t.Fatal("owner exception bypassed missing context", e)
	}
	c := f.save(t, false)
	body := domain.Row{}
	json.Unmarshal(c.Payload, &body)
	body["useContext"] = domain.DeliveryUseContext{Purpose: "internal_review", Commercial: "no"}
	c.CommandID = domain.ID()
	c.ExpectedRevisions[f.draftID]++
	c = deliveryUsePayload(c, body)
	if _, e := f.s.Execute(context.Background(), f.p, c); e != nil {
		t.Fatal(e)
	}
	check = deliveryUsePreview(t, f)
	if !check.Ready {
		t.Fatal("explicit noncommercial context rejected")
	}
	d, _ := deliveryUseFreeze(t, f, nil)
	draft, e := one(context.Background(), f.s.Pool, "delivery_drafts", f.draftID, f.pr.ID, false)
	if e != nil {
		t.Fatal(e)
	}
	if !lifecycleBindingsMatch(draft, d) {
		t.Fatal("same context mismatched")
	}
	draft["use_context"] = domain.Row{"purpose": "client_delivery", "commercial": "no"}
	if lifecycleBindingsMatch(draft, d) {
		t.Fatal("changed use context kept old fixed baseline")
	}
}

func TestDeliveryUseDatabaseClockOwnerABAAndProvidedFact(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	f.save(t, false)
	d, _ := deliveryUseFreeze(t, f, nil)
	pack, proof := deliveryUseSeal(t, f, d)
	id := domain.String(d, "id")
	sha := domain.String(pack, "manifest_sha256")
	r := useRead(t, f.s, f.p, f.pr, f.coverID)
	v := r.Values
	v.Expiry = domain.AssetUseExpiry{Mode: "at", At: time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)}
	v.TimeZone = "UTC"
	useSave(t, f.s, f.p, f.pr, r, v)
	if _, e := f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); errorCode(e) != "delivery_use_blocked" {
		t.Fatal("new expired download allowed", e)
	}
	view := lifecycleView(t, f.s, f.p, f.pr)
	info := domain.Row{"recipient": "隔离测试接收者", "method": "provided_elsewhere", "providedAt": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), "evidence": "人工记录过去事实，未发送任何文件", "confirmed": true}
	provide := lifecycleCommand(t, f.s, f.p, f.pr, "provide", domain.Row{"baseDigest": view["basisDigest"], "deliveryRevisionId": id, "manifestSha256": sha, "information": info})
	result, e := f.s.ExecuteDelivery(ctx, f.p, provide, proof)
	if e != nil {
		t.Fatal("current expiry prevented recording historical fact", e)
	}
	found := false
	for _, change := range result.Changes {
		if change.ResourceType == "projectLifecycleEvent" {
			details := domain.DecodeRow(change.After["data"])
			var saved domain.DeliveryUseCheck
			strictValue(details["currentUseCheck"], &saved)
			if saved.Ready || domain.String(details, "recordedAt") == "" {
				t.Fatal("fact misstated current compliance", details)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("no fact event")
	}
	_, check := deliveryCurrentUse(t, f, id)
	exception := deliveryException(check, "")
	cmd := envelope(f.p, f.pr, "delivery.useDecision", domain.Row{"deliveryRevisionId": id, "useDecision": exception}, nil, map[string]int64{id: 1})
	if _, e = f.s.Execute(ctx, f.p, cmd); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); e != nil {
		t.Fatal(e)
	}
	f.s.Pool.Exec(ctx, `UPDATE memberships SET role='editor',revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
	if _, e = f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); errorCode(e) != "delivery_use_blocked" {
		t.Fatal("former owner decision stayed active", e)
	}
	f.s.Pool.Exec(ctx, `UPDATE memberships SET role='owner',revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
	if _, e = f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); errorCode(e) != "delivery_use_blocked" {
		t.Fatal("role ABA revived old decision", e)
	}
	// A transaction's start time must not admit a decision after wall-clock expiry.
	_, check = deliveryCurrentUse(t, f, id)
	exception = deliveryException(check, "")
	exception.ExpiresAt = time.Now().Add(500 * time.Millisecond).UTC().Format(time.RFC3339Nano)
	cmd = envelope(f.p, f.pr, "delivery.useDecision", domain.Row{"deliveryRevisionId": id, "useDecision": exception}, nil, map[string]int64{id: 1})
	if _, e = f.s.Execute(ctx, f.p, cmd); e != nil {
		t.Fatal(e)
	}
	tx, e := f.s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	var start time.Time
	tx.QueryRow(ctx, `SELECT now()`).Scan(&start)
	if _, e = tx.Exec(ctx, `SELECT pg_sleep(0.6)`); e != nil {
		t.Fatal(e)
	}
	g, _, e := fixedDeliveryUseGraph(ctx, tx, f.pr.ID, f.pr.BranchID, d)
	if e != nil {
		t.Fatal(e)
	}
	current, _, e := evaluateDeliveryUse(ctx, tx, f.p, f.pr.ID, f.pr.BranchID, id, g, domain.DeliveryUseContext{Purpose: "unspecified", Commercial: "unspecified"}, "download", false)
	if e != nil {
		t.Fatal(e)
	}
	checked, _ := time.Parse(time.RFC3339Nano, current.CheckedAt)
	if current.Ready || !checked.After(start.Add(500*time.Millisecond)) {
		t.Fatal("transaction-start now used for admission", current)
	}
}

func TestDeliveryUseSourceProjectionDoesNotGrowProofDependencies(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	before, summary, _, e := f.s.DeliverySourceSnapshot(ctx, f.p, f.pr.ID, f.pr.BranchID, f.renderID)
	if e != nil {
		t.Fatal(e)
	}
	r := useRead(t, f.s, f.p, f.pr, f.coverID)
	v := r.Values
	v.SourceNotes = "用户资料含另一个原件身份 " + f.videoID
	v.Proofs = []domain.AssetUseProof{{ID: domain.ID(), Title: "用户来源", Text: f.videoID, URL: "https://example.invalid/no-fetch"}}
	v.OriginalDistribution = "forbidden"
	useSave(t, f.s, f.p, f.pr, r, v)
	after, newSummary, _, e := f.s.DeliverySourceSnapshot(ctx, f.p, f.pr.ID, f.pr.BranchID, f.renderID)
	if e != nil {
		t.Fatal(e)
	}
	if summary.SnapshotSHA256 != newSummary.SnapshotSHA256 || summary.UseRecordsDigest == newSummary.UseRecordsDigest || !reflect.DeepEqual(before.Assets, after.Assets) || len(after.Assets) != 1 || len(after.AssetUseRecords) != 1 || after.AssetUseRecords[0].Values.OriginalDistribution != "forbidden" {
		t.Fatal("policy projection altered source graph or lost condition")
	}
	_, frozen, e := deliveryRender(ctx, f.s.Pool, f.pr.ID, f.pr.BranchID, f.renderID)
	if e != nil {
		t.Fatal(e)
	}
	for _, record := range frozen.AssetUseRecords {
		if record.AssetID == f.coverID && record.RegisteredBy != "" {
			t.Fatal("old render was rewritten")
		}
	}
	// The exact same image contributes to a video, but an unrelated candidate is not a rendered dependency.
	g, e := collectDeliveryUseDependencies(ctx, f.s.Pool, f.pr.ID, f.pr.BranchID, []domain.DeliveryFile{{RequirementID: domain.ID(), Kind: "video", RenderID: f.renderID}})
	if e != nil {
		t.Fatal(e)
	}
	for _, dep := range g.Dependencies {
		if dep.Kind == "render_clip" && dep.OriginalDistribution {
			t.Fatal("embedding treated as original distribution")
		}
	}
}

func TestDeliveryUseZIPDirectPolicyRequiresNewExactDecision(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	sourceID := domain.ID()
	f.doc.Deliverables = append(f.doc.Deliverables, domain.DeliverableRequirement{ID: sourceID, Title: "源工程", Format: "zip", Role: "source-project", Quantity: 1, Required: true, ApproverID: f.p.UserID})
	f.bindings = append(f.bindings, domain.DeliveryBinding{RequirementID: sourceID, Kind: "source-project", RenderID: f.renderID, Language: "不适用"})
	saveBriefTest(t, f.s, f.p, f.pr, f.doc)
	f.save(t, false)
	r := useRead(t, f.s, f.p, f.pr, f.coverID)
	v := r.Values
	v.OriginalDistribution = "forbidden"
	useSave(t, f.s, f.p, f.pr, r, v)
	decision := deliveryException(deliveryUsePreview(t, f), "")
	d, _ := deliveryUseFreeze(t, f, &decision)
	pack, _ := deliveryUseSeal(t, f, d)
	id := domain.String(d, "id")
	sha := domain.String(pack, "manifest_sha256")
	zipID := ""
	for _, file := range deliveryFiles(d["files"]) {
		if file.Kind == "source-project" {
			zipID = file.AssetID
		}
	}
	r = useRead(t, f.s, f.p, f.pr, zipID)
	v = r.Values
	v.OriginalDistribution = "forbidden"
	useSave(t, f.s, f.p, f.pr, r, v)
	if _, e := f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); errorCode(e) != "delivery_use_blocked" {
		t.Fatal("source exception covered generated ZIP", e)
	}
	_, check := deliveryCurrentUse(t, f, id)
	extra := deliveryException(check, "package_file")
	if len(extra.FindingKeys) != 1 {
		t.Fatal("unexpected generated-file target", check)
	}
	if _, e := f.s.Execute(ctx, f.p, envelope(f.p, f.pr, "delivery.useDecision", domain.Row{"deliveryRevisionId": id, "useDecision": extra}, nil, map[string]int64{id: 1})); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); e != nil {
		t.Fatal(e)
	}
	// Direct bytes are an exact identity; a corrupt stored asset is never an
	// unknown default and is not covered by a still-active decision.
	f.s.Pool.Exec(ctx, `UPDATE assets SET sha256=$2 WHERE id=$1`, zipID, Hash("changed bytes"))
	if _, e := f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); errorCode(e) != "delivery_use_unavailable" {
		t.Fatal("changed ZIP identity admitted", e)
	}
}

func TestDeliveryUseFrozenTakeAndCandidateScope(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	_, frozen, e := deliveryRender(ctx, f.s.Pool, f.pr.ID, f.pr.BranchID, f.renderID)
	if e != nil {
		t.Fatal(e)
	}
	candidate, take := domain.ID(), domain.ID()
	entity := domain.String(frozen.Clips[0], "entityId")
	if _, e = f.s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height) VALUES($1,$2,$3,'unused candidate','image/png',100,$4,'fixture',1280,720)`, candidate, f.p.WorkspaceID, f.pr.ID, Hash(candidate)); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, `INSERT INTO takes(id,workspace_id,project_id,branch_id,entity_id,asset_id,label) VALUES($1,$2,$3,$4,$5,$6,'candidate')`, take, f.p.WorkspaceID, f.pr.ID, f.pr.BranchID, entity, candidate); e != nil {
		t.Fatal(e)
	}
	withCandidate, e := f.s.Snapshot(ctx, f.p, f.pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(withCandidate)
	if _, e = f.s.Pool.Exec(ctx, `UPDATE media_exports SET snapshot=$2 WHERE id=$1`, f.renderID, raw); e != nil {
		t.Fatal(e)
	}
	r := useRead(t, f.s, f.p, f.pr, candidate)
	v := r.Values
	v.OriginalDistribution = "forbidden"
	useSave(t, f.s, f.p, f.pr, r, v)
	// Later adoption/usage is deliberately different from the frozen render.
	f.s.Pool.Exec(ctx, `UPDATE entities SET selected_take_id=$2,revision=revision+1 WHERE id=$1`, entity, take)
	f.s.Pool.Exec(ctx, `UPDATE clips SET take_id=$2,revision=revision+1 WHERE id=$1`, frozen.Clips[0]["id"], take)
	file := domain.DeliveryFile{RequirementID: domain.ID(), Kind: "video", RenderID: f.renderID}
	g, e := collectDeliveryUseDependencies(ctx, f.s.Pool, f.pr.ID, f.pr.BranchID, []domain.DeliveryFile{file})
	if e != nil {
		t.Fatal(e)
	}
	for _, dep := range g.Dependencies {
		if dep.AssetID == candidate {
			t.Fatal("today's selected/candidate entered historical video")
		}
	}
	check, _, e := evaluateDeliveryUse(ctx, f.s.Pool, f.p, f.pr.ID, f.pr.BranchID, "", g, domain.DeliveryUseContext{Purpose: "unspecified", Commercial: "unspecified"}, "freeze", false)
	if e != nil || !check.Ready {
		t.Fatal("unused candidate blocked video", e, check)
	}
	_, sum, _, e := f.s.DeliverySourceSnapshot(ctx, f.p, f.pr.ID, f.pr.BranchID, f.renderID)
	if e != nil {
		t.Fatal(e)
	}
	file.Kind = "source-project"
	file.Source = &sum
	g, e = collectDeliveryUseDependencies(ctx, f.s.Pool, f.pr.ID, f.pr.BranchID, []domain.DeliveryFile{file})
	if e != nil {
		t.Fatal(e)
	}
	check, _, e = evaluateDeliveryUse(ctx, f.s.Pool, f.p, f.pr.ID, f.pr.BranchID, "", g, domain.DeliveryUseContext{Purpose: "unspecified", Commercial: "unspecified"}, "freeze", false)
	if e != nil || check.Ready {
		t.Fatal("source ZIP dropped candidate original restriction", e, check)
	}
	if _, e = collectDeliveryUseDependencies(ctx, f.s.Pool, f.pr.ID, domain.ID(), []domain.DeliveryFile{file}); e == nil {
		t.Fatal("foreign branch used render")
	}
	withCandidate.Clips[0]["branchId"] = domain.ID()
	raw, _ = json.Marshal(withCandidate)
	f.s.Pool.Exec(ctx, `UPDATE media_exports SET snapshot=$2 WHERE id=$1`, f.renderID, raw)
	file.Kind = "video"
	if _, e = collectDeliveryUseDependencies(ctx, f.s.Pool, f.pr.ID, f.pr.BranchID, []domain.DeliveryFile{file}); errorCode(e) != "delivery_use_unavailable" {
		t.Fatal("foreign scoped frozen clip accepted", e)
	}
}

func TestDeliveryUseReadsRecheckRevocationAfterBlockedQuery(t *testing.T) {
	for _, which := range []string{"context", "fixed", "receipt"} {
		t.Run(which, func(t *testing.T) {
			f := newDeliveryFixture(t)
			f.save(t, false)
			d, command := deliveryUseFreeze(t, f, nil)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			lock, e := f.s.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer lock.Rollback(context.Background())
			table := "asset_use_records"
			if which == "receipt" {
				table = "commands"
			}
			if _, e = lock.Exec(ctx, "LOCK TABLE "+table+" IN ACCESS EXCLUSIVE MODE"); e != nil {
				t.Fatal(e)
			}
			pid := int64(lock.Conn().PgConn().PID())
			type response struct {
				row domain.Row
				err error
			}
			done := make(chan response, 1)
			go func() {
				var row domain.Row
				var err error
				switch which {
				case "context":
					row, err = f.s.DeliveryContext(ctx, f.p, f.pr.ID, f.pr.BranchID)
				case "fixed":
					row, err = f.s.FixedDelivery(ctx, f.p, f.pr.ID, f.pr.BranchID, domain.String(d, "id"))
				case "receipt":
					row, err = f.s.DeliveryCommandReceipt(ctx, f.p, f.pr.ID, f.pr.BranchID, command.CommandID)
				}
				done <- response{row, err}
			}()
			blocked := false
			deadline := time.Now().Add(4 * time.Second)
			for time.Now().Before(deadline) {
				if e = f.s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid)))`, pid).Scan(&blocked); e != nil {
					t.Fatal(e)
				}
				if blocked {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if !blocked {
				t.Fatal("read did not reach real lock")
			}
			if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp(),revision=revision+1 WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
				t.Fatal(e)
			}
			if e = lock.Commit(ctx); e != nil {
				t.Fatal(e)
			}
			select {
			case r := <-done:
				if r.row != nil || errorCode(r.err) != "forbidden" {
					t.Fatal("revoked result published", r)
				}
			case <-ctx.Done():
				t.Fatal("read did not finish")
			}
		})
	}
}

func TestDeliveryUseUnavailablePolicyStillRecordsProvidedFact(t *testing.T) {
	f := newDeliveryFixture(t)
	ctx := context.Background()
	f.save(t, false)
	d, _ := deliveryUseFreeze(t, f, nil)
	pack, proof := deliveryUseSeal(t, f, d)
	id := domain.String(d, "id")
	sha := domain.String(pack, "manifest_sha256")
	forced, forcedProof := f.freezeCommand(t)
	// Corruption is deliberately isolated test data, never a permissive default.
	if _, e := f.s.Pool.Exec(ctx, `UPDATE asset_use_records SET body=jsonb_set(body,'{commercialUse}','"invalid-enum"') WHERE asset_id=$1`, f.coverID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Snapshot(ctx, f.p, f.pr.ID); errorCode(e) != "asset_use_unavailable" {
		t.Fatal("normal snapshot silently discarded unreadable record", e)
	}
	view := lifecycleView(t, f.s, f.p, f.pr)
	pf := view["preflight"].(domain.DeliveryPreflight)
	if !pf.TechnicalReady || pf.Ready || pf.UseCheck == nil || pf.UseCheck.Ready {
		t.Fatal("technical and unavailable policy not separated", pf)
	}
	if _, _, e := f.s.DeliveryPreparation(ctx, f.p, f.pr.ID, f.pr.BranchID, f.draftID); errorCode(e) != "delivery_use_blocked" {
		t.Fatal("unavailable policy allowed new freeze preparation", e)
	}
	if _, e := f.s.ExecuteDelivery(ctx, f.p, forced, forcedProof); errorCode(e) != "asset_use_unavailable" {
		t.Fatal("private prepared proof bypassed unavailable policy", e)
	}
	if _, e := f.s.AdmitDeliveryDownload(ctx, f.p, f.pr.ID, f.pr.BranchID, id, sha); errorCode(e) != "asset_use_unavailable" {
		t.Fatal("unavailable policy allowed download", e)
	}
	info := domain.Row{"recipient": "历史事实测试接收人", "method": "provided_elsewhere", "providedAt": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), "evidence": "用户陈述的既有提供，当前记录已不可读", "confirmed": true}
	c := lifecycleCommand(t, f.s, f.p, f.pr, "provide", domain.Row{"baseDigest": view["basisDigest"], "deliveryRevisionId": id, "manifestSha256": sha, "information": info})
	result, e := f.s.ExecuteDelivery(ctx, f.p, c, proof)
	if e != nil {
		t.Fatal("independent check prevented historical fact", e)
	}
	found := false
	for _, change := range result.Changes {
		if change.ResourceType == "projectLifecycleEvent" {
			var check domain.DeliveryUseCheck
			details := domain.DecodeRow(change.After["data"])
			if e = strictValue(details["currentUseCheck"], &check); e != nil {
				t.Fatal(e)
			}
			if check.Ready || len(check.Coverage.Notes) != 1 || check.Coverage.Notes[0].Code != "unavailable" || !check.Coverage.Notes[0].Blocking || check.Coverage.Notes[0].Message == "" {
				t.Fatal("unavailable check became unknown/pass", check)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("missing provided event")
	}
}
