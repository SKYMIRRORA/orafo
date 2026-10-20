package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"orafo/internal/data"
	"orafo/internal/domain"
	"testing"
)

func characterReferenceIdentityFixture(t *testing.T, v *characterImageFixture) {
	t.Helper()
	f, ctx := v.f, context.Background()
	var raw bytes.Buffer
	if e := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 1024, 1024))); e != nil {
		t.Fatal(e)
	}
	_, take, e := v.store.RegisterOperationInBranch(ctx, f.p, f.project.ID, f.project.BranchID, v.in.Input.Source.EntityID, domain.ID(), "synthetic-source-plate.png", "image/png", &raw)
	if e != nil {
		t.Fatal(e)
	}
	id := domain.ID()
	body := domain.DetailBody{SchemaVersion: 1, Name: "Synthetic original identity plate", SourceNature: "creative", SourceNote: "Explicit local synthetic fixture, no real model quality claim", SourceTakeID: take.ID, Fields: map[string]domain.DetailValue{"distinctiveTraits": {Value: "左眉疤痕", Knowledge: "known"}, "bodyDescription": {Knowledge: "unknown"}, "identityDescription": {Knowledge: "unknown"}}}
	command := func(kind string, payload domain.Row, rev map[string]int64) {
		t.Helper()
		_, e := f.s.Execute(ctx, f.p, domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: kind, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{v.in.Input.Source.EntityID}}, ExpectedRevisions: rev, Payload: marshal(payload)})
		if e != nil {
			t.Fatal(e)
		}
	}
	command("entityDetails.save", domain.Row{"id": id, "entityId": v.in.Input.Source.EntityID, "kind": "identity", "body": body}, nil)
	var version string
	var revision int64
	if e = f.s.Pool.QueryRow(ctx, `SELECT draft_version_id::text,revision FROM entity_detail_documents WHERE id=$1`, id).Scan(&version, &revision); e != nil {
		t.Fatal(e)
	}
	command("entityDetails.confirm", domain.Row{"id": id, "versionId": version, "reason": "Read actual original plate and explicit fictional fields"}, map[string]int64{id: revision})
	v.in.Input.Source.IdentityVersionID = version
	if e = f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, v.in.Input.Source.EntityID).Scan(&v.in.Input.Source.ExpectedRevision); e != nil {
		t.Fatal(e)
	}
	p, e := f.s.PreviewCharacterMethodSource(data.WithCharacterMethodImageVerifier(ctx, v.store.VerifyCharacterMethodImage), f.p, f.project.ID, v.in.Input.Source)
	if e != nil {
		t.Fatal(e)
	}
	v.in.Input.SourceDigest = p.SourceDigest
}

func characterReferenceBoundaryChecks(t *testing.T, v *characterImageFixture, pack data.CharacterMethodPublishedPackageV1, reuse data.CharacterMethodReuseRequestV1) {
	t.Helper()
	f, ctx := v.f, context.Background()
	id := domain.CharacterMethodDerivedID(reuse.CommandID, "reference", "fixed-package")
	var raw []byte
	var rev int64
	if e := f.s.Pool.QueryRow(ctx, `SELECT spec,revision FROM reference_bindings WHERE id=$1`, id).Scan(&raw, &rev); e != nil {
		t.Fatal(e)
	}
	var spec domain.ReferenceSpec
	if e := json.Unmarshal(raw, &spec); e != nil {
		t.Fatal(e)
	}
	if spec.DetailPin == nil || spec.DetailPin.IdentityVersionID != pack.Manifest.Source.Identity.VersionID || spec.CharacterPackagePin == nil || spec.CharacterPackagePin.PackageID != pack.PackageID {
		t.Fatal("missing actual fixed identity and reviewed package pin")
	}
	command := func(kind, binding string, s domain.ReferenceSpec) error {
		_, e := f.s.Execute(ctx, f.p, domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: kind, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{spec.SourceEntityID, spec.TargetEntityID}}, ExpectedRevisions: map[string]int64{spec.SourceEntityID: reuse.SourceRevision, spec.TargetEntityID: reuse.TargetRevision, id: rev}, Payload: marshal(domain.Row{"id": binding, "spec": s})})
		return e
	}
	if e := command("reference.bind", domain.ID(), spec); e == nil {
		t.Fatal("ordinary bind copied valid reviewed lineage")
	} else {
		var d *domain.Error
		if !errors.As(e, &d) || d.Code != "character_method_reuse_required" {
			t.Fatal("spoof failed for unrelated reason", e)
		}
	}
	changed := spec
	cp := *spec.CharacterPackagePin
	cp.PackageID = domain.ID()
	changed.CharacterPackagePin = &cp
	if e := command("reference.update", id, changed); e == nil {
		t.Fatal("ordinary update replaced package pin")
	}
	legacy := spec
	legacy.CharacterPackagePin = nil
	if pack.Manifest.Source.Identity.SourceImage != nil {
		if e := command("reference.bind", domain.ID(), legacy); e == nil {
			t.Fatal("legacy sourceTakeId mismatch was weakened")
		}
	}
	// The actual runtime path re-resolves the Brief before pinning/sending.
	f.a.Repo.LoadBrief = func(c context.Context, s Scope) (domain.BriefInputSnapshot, error) {
		return f.s.ResolveBriefInputs(c, f.p, s.ProjectID, s.BranchID, s.ObjectIDs)
	}
	scope := f.scope
	scope.ObjectIDs = []string{reuse.TargetEntityID}
	pinned, e := f.a.Repo.PinReferenceInputs(ctx, scope, []ReferenceInputSelection{{BindingID: id, ExpectedRevision: rev}}, "image", "image-01")
	if e != nil {
		t.Fatal(e)
	}
	read := func() error {
		_, e := f.a.PreparePinnedReferenceInputs(ctx, Run{Scope: scope, Modality: "image", ReferenceInputs: pinned}, pinned, "image-01")
		return e
	}
	if e := read(); e != nil {
		t.Fatal("actual provider reference preparation rejected valid reviewed image", e)
	}
	// Every negative fault is limited to this synthetic fixture and restored.
	var action string
	if e := f.s.Pool.QueryRow(ctx, `SELECT action_id FROM character_method_packages WHERE id=$1`, pack.PackageID).Scan(&action); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE character_method_actions SET state='received' WHERE message_id=$1`, action); e != nil {
		t.Fatal(e)
	}
	if e := read(); e == nil {
		t.Fatal("unpublished original package remained provider-usable")
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE character_method_actions SET state='applied' WHERE message_id=$1`, action); e != nil {
		t.Fatal(e)
	}
	var decision string
	if e := f.s.Pool.QueryRow(ctx, `SELECT action FROM entity_detail_decisions WHERE id=$1`, pack.Manifest.Source.Identity.DecisionID).Scan(&decision); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE entity_detail_decisions SET action='withdrawn' WHERE id=$1`, pack.Manifest.Source.Identity.DecisionID); e != nil {
		t.Fatal(e)
	}
	if e := read(); e == nil {
		t.Fatal("withdrawn identity remained provider-usable")
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE entity_detail_decisions SET action=$2 WHERE id=$1`, pack.Manifest.Source.Identity.DecisionID, decision); e != nil {
		t.Fatal(e)
	}
	if e := read(); e != nil {
		t.Fatal("restored exact authority failed", e)
	}
	var originalReview []byte
	entry := pack.Manifest.Entries[0]
	itemID := domain.CharacterMethodDerivedID(pack.InvocationID, "item/view", entry.Slot.Slot.Key)
	if e := f.s.Pool.QueryRow(ctx, `SELECT review FROM character_method_reviews WHERE item_id=$1 AND generation=1`, itemID).Scan(&originalReview); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE character_method_reviews SET review=jsonb_set(review,'{decision}','"rejected"') WHERE item_id=$1 AND generation=1`, itemID); e != nil {
		t.Fatal(e)
	}
	if e := read(); e == nil {
		t.Fatal("changed stored review bypassed immutable manifest")
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE character_method_reviews SET review=$2 WHERE item_id=$1 AND generation=1`, itemID, originalReview); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE character_method_packages SET branch_id=$2 WHERE id=$1`, pack.PackageID, domain.ID()); e != nil {
		t.Fatal(e)
	}
	if e := read(); e == nil {
		t.Fatal("same-project other-branch package remained usable")
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE character_method_packages SET branch_id=$2 WHERE id=$1`, pack.PackageID, f.project.BranchID); e != nil {
		t.Fatal(e)
	}
	if e := read(); e != nil {
		t.Fatal("restored original provenance failed", e)
	}
	bad := reuse
	bad.CommandID = domain.ID()
	bad.ImageTakeID = pack.Manifest.Baseline.Candidate.TakeID
	if _, e := f.s.ReuseCharacterMethodPackage(data.WithCharacterMethodImageVerifier(ctx, v.store.VerifyCharacterMethodImage), f.p, f.project.ID, bad); e == nil {
		t.Fatal("direction baseline substituted for six-check accepted view")
	}
	// Invalid source authority does not trap an author in a permanent binding.
	if _, e := f.s.Pool.Exec(ctx, `UPDATE character_method_actions SET state='received' WHERE message_id=$1`, action); e != nil {
		t.Fatal(e)
	}
	_, e = f.s.Execute(ctx, f.p, domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: "reference.delete", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{spec.TargetEntityID}}, ExpectedRevisions: map[string]int64{id: rev}, Payload: marshal(domain.Row{"id": id})})
	if e != nil {
		t.Fatal("unavailable package reference could not be removed", e)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE character_method_actions SET state='applied' WHERE message_id=$1`, action); e != nil {
		t.Fatal(e)
	}

	var commandCount, eventCount int
	if e := f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands),(SELECT count(*) FROM domain_events)`).Scan(&commandCount, &eventCount); e != nil {
		t.Fatal(e)
	}
	for n := 0; n < 2; n++ {
		receipt, e := f.s.CharacterMethodReuseReceipt(ctx, f.p, f.project.ID, f.project.BranchID, pack.PackageID, reuse.CommandID)
		if e != nil || receipt.State != "applied" || receipt.Result == nil || receipt.Result.CommandID != reuse.CommandID || receipt.Command == nil || receipt.Command.Type != "reference.bind" {
			t.Fatal("exact original reuse GET after removal", receipt, e)
		}
	}
	var afterCommands, afterEvents int
	if e := f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands),(SELECT count(*) FROM domain_events)`).Scan(&afterCommands, &afterEvents); e != nil || commandCount != afterCommands || eventCount != afterEvents {
		t.Fatal("reuse GET wrote", e)
	}
	if _, e := f.s.CharacterMethodReuseReceipt(ctx, f.p, f.project.ID, f.project.BranchID, domain.ID(), reuse.CommandID); e == nil {
		t.Fatal("cross-package receipt leaked")
	}
	if _, e := f.s.CharacterMethodReuseReceipt(ctx, f.p, f.project.ID, domain.ID(), pack.PackageID, reuse.CommandID); e == nil {
		t.Fatal("cross-branch receipt leaked")
	}
	other := f.p
	other.UserID = domain.ID()
	if _, e := f.s.CharacterMethodReuseReceipt(ctx, other, f.project.ID, f.project.BranchID, pack.PackageID, reuse.CommandID); e == nil {
		t.Fatal("cross-actor receipt leaked")
	}
	changedRequest := reuse
	changedRequest.Reason = "same ID different original purpose"
	if _, e := f.s.ReuseCharacterMethodPackage(data.WithCharacterMethodImageVerifier(ctx, v.store.VerifyCharacterMethodImage), f.p, f.project.ID, changedRequest); e == nil {
		t.Fatal("reuse changed original payload under same ID")
	}

}
