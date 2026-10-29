package data

import (
	"context"
	"errors"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func detailEntityTest(t *testing.T, s *Store, p Principal, pr domain.Project, kind string) string {
	t.Helper()
	id := domain.ID()
	_, e := s.Execute(context.Background(), p, envelope(p, pr, "entity.create", domain.Row{"id": id, "type": kind, "title": "实体细节验收", "content": "保留的人物原始正文"}, []string{id}, nil))
	if e != nil {
		t.Fatal(e)
	}
	return id
}
func detailBodyTest(kind string) domain.DetailBody {
	b := domain.DetailBody{SchemaVersion: 1, Name: kind, SourceNature: "creative", SourceNote: "人工设定，非现实测量", Fields: map[string]domain.DetailValue{}}
	for _, f := range domain.DetailFields("character", kind) {
		b.Fields[f.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	if kind == "identity" {
		b.Fields["distinctiveTraits"] = domain.DetailValue{Value: "短黑发", Knowledge: "known"}
	}
	if kind == "costume" {
		b.Fields["clothing"] = domain.DetailValue{Value: "深蓝棉布外套", Knowledge: "known"}
	}
	return b
}
func detailDocTest(t *testing.T, s *Store, p Principal, pr domain.Project, entityID, id string) domain.Row {
	t.Helper()
	v, e := s.EntityDetails(context.Background(), p, pr.ID, pr.BranchID, entityID)
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range v["documents"].([]domain.Row) {
		if r["id"] == id {
			return r
		}
	}
	t.Fatal("document missing")
	return nil
}
func saveDetailTest(t *testing.T, s *Store, p Principal, pr domain.Project, entityID, id, kind string, b domain.DetailBody, rev int64) domain.Row {
	t.Helper()
	expected := map[string]int64{}
	if rev > 0 {
		expected[id] = rev
	}
	c := envelope(p, pr, "entityDetails.save", domain.Row{"id": id, "entityId": entityID, "kind": kind, "body": b}, []string{entityID}, expected)
	a, e := s.Execute(context.Background(), p, c)
	if e != nil {
		t.Fatal(e)
	}
	replay, e := s.Execute(context.Background(), p, c)
	if e != nil || !replay.Replayed || replay.EventID != a.EventID {
		t.Fatal("save replay changed result", e)
	}
	return detailDocTest(t, s, p, pr, entityID, id)
}
func confirmDetailTest(t *testing.T, s *Store, p Principal, pr domain.Project, entityID string, d domain.Row) domain.Row {
	t.Helper()
	_, e := s.Execute(context.Background(), p, envelope(p, pr, "entityDetails.confirm", domain.Row{"id": d["id"], "versionId": d["draftVersionId"]}, []string{entityID}, map[string]int64{domain.String(d, "id"): int64(domain.Number(d, "revision"))}))
	if e != nil {
		t.Fatal(e)
	}
	return detailDocTest(t, s, p, pr, entityID, domain.String(d, "id"))
}
func detailReferenceTest(t *testing.T, s *Store, p Principal, pr domain.Project, entityID, targetID string, pin domain.DetailPin) string {
	t.Helper()
	id := domain.ID()
	spec := domain.ReferenceSpec{SourceEntityID: entityID, TargetEntityID: targetID, Name: "固定人物资料", Role: "text", VersionPolicy: "fixed", SourceRevision: 1, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}, DetailPin: &pin}
	_, e := s.Execute(context.Background(), p, envelope(p, pr, "reference.bind", domain.Row{"id": id, "spec": spec}, []string{entityID, targetID}, map[string]int64{entityID: 1}))
	if e != nil {
		t.Fatal(e)
	}
	return id
}

func TestEntityDetailsIndependentVersionsFixedInputsAndWithdraw(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity := detailEntityTest(t, s, p, pr, "character")
	identity := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.ID(), "identity", detailBodyTest("identity"), 0))
	costume := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.ID(), "costume", detailBodyTest("costume"), 0))
	target := createEntity(t, s, p, pr)
	pin := domain.DetailPin{IdentityVersionID: domain.String(identity, "confirmedVersionId"), StateVersionIDs: []string{domain.String(costume, "confirmedVersionId")}}
	detailReferenceTest(t, s, p, pr, entity, target, pin)
	before, e := s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, []string{target})
	if e != nil || !before.Ready || !strings.Contains(before.Text, "深蓝棉布外套") {
		t.Fatal("pin not compiled", e, before)
	}
	changed := detailBodyTest("costume")
	changed.Fields["clothing"] = domain.DetailValue{Value: "灰色羊毛", Knowledge: "known"}
	newer := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.String(costume, "id"), "costume", changed, int64(domain.Number(costume, "revision"))))
	after, e := s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, []string{target})
	if e != nil || !after.Ready || after.Text != before.Text {
		t.Fatal("new state redirected fixed pin", e)
	}
	if !reflect.DeepEqual(identity, detailDocTest(t, s, p, pr, entity, domain.String(identity, "id"))) {
		t.Fatal("costume save wrote identity")
	}
	_, e = s.Execute(ctx, p, envelope(p, pr, "entityDetails.withdraw", domain.Row{"id": newer["id"], "versionId": costume["confirmedVersionId"], "reason": "原件解释有误"}, []string{entity}, map[string]int64{domain.String(newer, "id"): int64(domain.Number(newer, "revision"))}))
	if e != nil {
		t.Fatal(e)
	}
	blocked, e := s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, []string{target})
	if e != nil || blocked.Ready {
		t.Fatal("withdrawn pin did not block", e)
	}
	if !strings.Contains(before.Text, "深蓝棉布外套") {
		t.Fatal("historical input mutated")
	}
}

func TestEntityDetailsLocksCASAndExactBindingUpgrade(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity := detailEntityTest(t, s, p, pr, "character")
	identity := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.ID(), "identity", detailBodyTest("identity"), 0))
	costume := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.ID(), "costume", detailBodyTest("costume"), 0))
	pin := domain.DetailPin{IdentityVersionID: domain.String(identity, "confirmedVersionId"), StateVersionIDs: []string{domain.String(costume, "confirmedVersionId")}}
	a, b := createEntity(t, s, p, pr), createEntity(t, s, p, pr)
	first, second := detailReferenceTest(t, s, p, pr, entity, a, pin), detailReferenceTest(t, s, p, pr, entity, b, pin)
	lock := domain.ID()
	_, e := s.Execute(ctx, p, envelope(p, pr, "constraint.set", domain.Row{"id": lock, "entityId": entity, "field": "entityDetails." + domain.String(costume, "id") + ".clothing", "reason": "服装连续性", "enabled": true}, []string{entity}, map[string]int64{domain.String(costume, "id"): int64(domain.Number(costume, "revision"))}))
	if e != nil {
		t.Fatal(e)
	}
	changed := detailBodyTest("costume")
	changed.Fields["clothing"] = domain.DetailValue{Value: "灰色羊毛", Knowledge: "known"}
	_, e = s.Execute(ctx, p, envelope(p, pr, "entityDetails.save", domain.Row{"id": costume["id"], "entityId": entity, "kind": "costume", "body": changed}, []string{entity}, map[string]int64{domain.String(costume, "id"): int64(domain.Number(costume, "revision"))}))
	if errorCode(e) != "constraint_violation" {
		t.Fatal("lock bypass", e)
	}
	overrides := pin
	overrides.Overrides = map[string]domain.DetailValue{"costume.clothing": {Value: "红衣", Knowledge: "known"}}
	if _, e = s.PreviewEntityDetailBindings(ctx, p, pr.ID, pr.BranchID, entity, DetailBindingRequest{[]string{first}, overrides}); errorCode(e) != "constraint_violation" {
		t.Fatal("override bypassed lock", e)
	}
	_, e = s.Execute(ctx, p, envelope(p, pr, "constraint.set", domain.Row{"id": lock, "entityId": entity, "field": "entityDetails." + domain.String(costume, "id") + ".clothing", "reason": "明确改版", "enabled": false}, []string{entity}, map[string]int64{lock: 1, domain.String(costume, "id"): int64(domain.Number(costume, "revision"))}))
	if e != nil {
		t.Fatal(e)
	}
	newer := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.String(costume, "id"), "costume", changed, int64(domain.Number(costume, "revision"))))
	newPin := domain.DetailPin{IdentityVersionID: pin.IdentityVersionID, StateVersionIDs: []string{domain.String(newer, "confirmedVersionId")}}
	preview, e := s.PreviewEntityDetailBindings(ctx, p, pr.ID, pr.BranchID, entity, DetailBindingRequest{[]string{first}, newPin})
	if e != nil {
		t.Fatal(e)
	}
	command := envelope(p, pr, "entityDetails.bindings.apply", domain.Row{"entityId": entity, "bindingIds": []string{first}, "detailPin": newPin, "previewDigest": preview.Digest}, preview.Scope.EntityIDs, preview.ExpectedRevisions)
	before, _ := s.Snapshot(ctx, p, pr.ID)
	if _, e = s.Execute(ctx, p, command); e != nil {
		t.Fatal(e)
	}
	after, _ := s.Snapshot(ctx, p, pr.ID)
	if !reflect.DeepEqual(before.Entities, after.Entities) || !reflect.DeepEqual(before.Takes, after.Takes) || !reflect.DeepEqual(before.Clips, after.Clips) {
		t.Fatal("binding upgrade changed media/work")
	}
	for _, r := range after.ReferenceBindings {
		if r["id"] == second && domain.Number(r, "revision") != 1 {
			t.Fatal("unselected binding changed")
		}
	}
	command.CommandID = domain.ID()
	if _, e = s.Execute(ctx, p, command); errorCode(e) != "preview_changed" {
		t.Fatal("stale preview accepted", e)
	}
}

func TestEntityDetailsReceiptReadOnlyAndScope(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity := detailEntityTest(t, s, p, pr, "character")
	id := domain.ID()
	c := envelope(p, pr, "entityDetails.save", domain.Row{"id": id, "entityId": entity, "kind": "identity", "body": detailBodyTest("identity")}, []string{entity}, nil)
	if _, e := s.Execute(ctx, p, c); e != nil {
		t.Fatal(e)
	}
	viewer := collabMember(t, s, p, "viewer")
	receipt, e := s.EntityDetailCommandReceipt(ctx, viewer, pr.ID, pr.BranchID, c.CommandID)
	if e != nil || receipt["actorId"] != p.UserID {
		t.Fatal("viewer could not read original receipt", e)
	}
	if _, e = s.EntityDetailCommandReceipt(ctx, viewer, pr.ID, pr.BranchID, domain.ID()); errorCode(e) != "not_found" {
		t.Fatal("missing receipt contract", e)
	}
	c.Actor.ID = viewer.UserID
	c.CommandID = domain.ID()
	if _, e = s.Execute(ctx, viewer, c); errorCode(e) != "forbidden" {
		t.Fatal("viewer wrote", e)
	}
	foreign := p
	foreign.WorkspaceID = domain.ID()
	if _, e = s.EntityDetails(ctx, foreign, pr.ID, pr.BranchID, entity); errorCode(e) != "not_found" {
		t.Fatal("cross workspace read", e)
	}
	if _, e = s.Pool.Exec(ctx, "UPDATE memberships SET disabled_at=now() WHERE user_id=$1", viewer.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.EntityDetailCommandReceipt(ctx, viewer, pr.ID, pr.BranchID, c.CommandID); errorCode(e) != "not_found" {
		t.Fatal("disabled member read", e)
	}
}

func TestEntityDetailsBranchAndDoubleImportPreservePinsWithoutFalseConfirmation(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity := detailEntityTest(t, s, p, pr, "character")
	identity := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.ID(), "identity", detailBodyTest("identity"), 0))
	costume := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.ID(), "costume", detailBodyTest("costume"), 0))
	target := createEntity(t, s, p, pr)
	detailReferenceTest(t, s, p, pr, entity, target, domain.DetailPin{IdentityVersionID: domain.String(identity, "confirmedVersionId"), StateVersionIDs: []string{domain.String(costume, "confirmedVersionId")}})
	lock := domain.ID()
	if _, e := s.Execute(ctx, p, envelope(p, pr, "constraint.set", domain.Row{"id": lock, "entityId": entity, "field": "entityDetails." + domain.String(identity, "id") + ".distinctiveTraits", "reason": "固定身份", "enabled": true}, []string{entity}, map[string]int64{domain.String(identity, "id"): int64(domain.Number(identity, "revision"))})); e != nil {
		t.Fatal(e)
	}
	fork, _ := forkFixture(t, s, p, pr)
	if len(fork.EntityDetailDocuments) != 2 || len(fork.EntityDetailVersions) != 2 || len(fork.EntityDetailDecisions) != 2 {
		t.Fatal("missing branch details")
	}
	var spec domain.ReferenceSpec
	if e := strictValue(fork.ReferenceBindings[0]["spec"], &spec); e != nil {
		t.Fatal(e)
	}
	if spec.DetailPin.IdentityVersionID == identity["confirmedVersionId"] {
		t.Fatal("branch pin leaked physical ID")
	}
	input, e := s.ResolveBriefInputs(ctx, p, pr.ID, fork.Project.BranchID, []string{spec.TargetEntityID})
	if e != nil || !input.Ready {
		t.Fatal("clone inputs unusable", e, input.Diagnostics)
	}
	for _, c := range fork.Constraints {
		docID, _, ok := detailProtectedField(domain.String(c, "field"))
		if !ok || docID == identity["id"] {
			t.Fatal("field lock not remapped")
		}
	}
	for i := 0; i < 2; i++ {
		out, e := s.ImportProject(ctx, p, domain.ID(), Hash("detail-import"+string(rune('0'+i))), "资料移植", fork, map[string]domain.Row{}, nil)
		if e != nil {
			t.Fatal(e)
		}
		fork, e = s.Snapshot(ctx, p, out.Project.ID)
		if e != nil {
			t.Fatal(e)
		}
		if len(fork.EntityDetailDocuments) != 2 || len(fork.EntityDetailVersions) != 2 || len(fork.EntityDetailDecisions) != 0 {
			t.Fatal("import approval or data corruption")
		}
		for _, d := range fork.EntityDetailDocuments {
			if domain.String(d, "confirmedVersionId") != "" {
				t.Fatal("import invented confirmation")
			}
		}
		for _, v := range fork.EntityDetailVersions {
			if len(domain.DecodeRow(v["sourceAudit"])) == 0 {
				t.Fatal("source audit lost")
			}
		}
		if _, e = ValidateArchiveGraph(fork); e != nil {
			t.Fatal("import cannot re-export", e)
		}
	}
}

func TestEntityDetailsDivergentVersionMergeDoesNotRewriteHistory(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity := detailEntityTest(t, s, p, pr, "character")
	doc := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.ID(), "identity", detailBodyTest("identity"), 0))
	fork, _ := forkFixture(t, s, p, pr)
	copyDoc := fork.EntityDetailDocuments[0]
	copyEntity := domain.String(copyDoc, "entityId")
	body := detailBodyTest("identity")
	body.Fields["distinctiveTraits"] = domain.DetailValue{Value: "主线短发", Knowledge: "known"}
	saveDetailTest(t, s, p, pr, entity, domain.String(doc, "id"), "identity", body, int64(domain.Number(doc, "revision")))
	body.Fields["distinctiveTraits"] = domain.DetailValue{Value: "备选长发", Knowledge: "known"}
	newDoc := saveDetailTest(t, s, p, fork.Project, copyEntity, domain.String(copyDoc, "id"), "identity", body, int64(domain.Number(copyDoc, "revision")))
	confirmDetailTest(t, s, p, fork.Project, copyEntity, newDoc)
	before, _ := s.Snapshot(ctx, p, pr.ID)
	cmd := mergeFixture(t, s, p, pr, fork.Project.BranchID, func(d BranchDifference) []string {
		if isDetailResource(d.ResourceType) {
			return allFields(d)
		}
		return nil
	})
	if _, e := executeWithEditLeases(t, s, ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	after, _ := s.Snapshot(ctx, p, pr.ID)
	if len(after.EntityDetailVersions) != 3 {
		t.Fatal("merge lost immutable drafts")
	}
	for _, old := range before.EntityDetailVersions {
		found := false
		for _, v := range after.EntityDetailVersions {
			if old["id"] == v["id"] {
				found = true
				if !reflect.DeepEqual(old, v) {
					t.Fatal("merge rewrote old fixed version")
				}
			}
		}
		if !found {
			t.Fatal("old fixed version deleted")
		}
	}
	if _, e := ValidateArchiveGraph(after); e != nil {
		t.Fatal(e)
	}
}

func TestEntityDetailsBriefFactsAndReplacementCannotBypassLocks(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	entity := detailEntityTest(t, s, p, pr, "character")
	identity := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.ID(), "identity", detailBodyTest("identity"), 0))
	costume := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.ID(), "costume", detailBodyTest("costume"), 0))
	target := createEntity(t, s, p, pr)
	pin := domain.DetailPin{IdentityVersionID: domain.String(identity, "confirmedVersionId"), StateVersionIDs: []string{domain.String(costume, "confirmedVersionId")}}
	binding := detailReferenceTest(t, s, p, pr, entity, target, pin)
	_, brief := currentBrief(t, s, p, pr)
	brief.Facts = []domain.BriefFact{{ID: domain.ID(), Field: "entityDetails.identity.distinctiveTraits", Value: "短黑发", Kind: "setting", Status: "confirmed", Source: domain.BriefSource{Kind: "user", Label: "已确认身份"}}}
	saveBriefTest(t, s, p, pr, brief)
	wrong := detailBodyTest("identity")
	wrong.Fields["distinctiveTraits"] = domain.DetailValue{Value: "长白发", Knowledge: "known"}
	if _, e := s.Execute(ctx, p, envelope(p, pr, "entityDetails.save", domain.Row{"id": identity["id"], "entityId": entity, "kind": "identity", "body": wrong}, []string{entity}, map[string]int64{domain.String(identity, "id"): int64(domain.Number(identity, "revision"))})); errorCode(e) != "fact_conflict" {
		t.Fatal("global Brief fact bypass", e)
	}
	lock := domain.ID()
	if _, e := s.Execute(ctx, p, envelope(p, pr, "constraint.set", domain.Row{"id": lock, "entityId": entity, "field": "entityDetails." + domain.String(costume, "id") + ".clothing", "reason": "连续性保护", "enabled": true}, []string{entity}, map[string]int64{domain.String(costume, "id"): int64(domain.Number(costume, "revision"))})); e != nil {
		t.Fatal(e)
	}
	red := detailBodyTest("costume")
	red.Name = "红衣替代"
	red.Fields["clothing"] = domain.DetailValue{Value: "红色衬衫", Knowledge: "known"}
	alternate := confirmDetailTest(t, s, p, pr, entity, saveDetailTest(t, s, p, pr, entity, domain.ID(), "costume", red, 0))
	next := domain.DetailPin{IdentityVersionID: pin.IdentityVersionID, StateVersionIDs: []string{domain.String(alternate, "confirmedVersionId")}}
	if _, e := s.PreviewEntityDetailBindings(ctx, p, pr.ID, pr.BranchID, entity, DetailBindingRequest{[]string{binding}, next}); errorCode(e) != "constraint_violation" {
		t.Fatal("new state bypassed existing binding field lock", e)
	}
	snap, e := s.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	var spec domain.ReferenceSpec
	if e = strictValue(snap.ReferenceBindings[0]["spec"], &spec); e != nil {
		t.Fatal(e)
	}
	spec.DetailPin = nil
	command := envelope(p, pr, "reference.update", domain.Row{"id": binding, "spec": spec}, []string{entity, target}, map[string]int64{entity: 1, binding: 1})
	_, e = s.Execute(ctx, p, command)
	// Reference commands already retain complete rejection receipts. The outer
	// code is command_rejected; the original protected-field refusal must remain
	// constraint_violation for this exact command and complete request.
	var rejected *domain.Error
	if !errors.As(e, &rejected) || rejected.Code != "command_rejected" {
		t.Fatal("dropping pin bypassed protected field", e)
	}
	var admission domain.CommandReceiptV1
	if e = strictValue(domain.DecodeRow(rejected.Details)["commandAdmission"], &admission); e != nil || admission.State != "rejected" || admission.Code != "constraint_violation" || admission.Identity.CommandID != command.CommandID || admission.Request == nil || admission.Request.CommandID != command.CommandID || admission.Result != nil || Hash(admission.CanonicalRequest) != admission.RequestHash || !sameTextRevisionJSON([]byte(admission.CanonicalRequest), marshalJSON(command)) || !sameTextRevisionJSON(marshalJSON(*admission.Request), marshalJSON(command)) {
		t.Fatal("protected field rejection lost its exact original command proof", admission, e)
	}
	after, e := s.Snapshot(ctx, p, pr.ID)
	if e != nil || !reflect.DeepEqual(snap, after) {
		t.Fatal("rejected pin removal changed the project snapshot", e)
	}
}
