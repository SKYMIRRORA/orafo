package data

import (
	"context"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func currentBrief(t *testing.T, s *Store, p Principal, pr domain.Project) (domain.Row, domain.BriefDocument) {
	t.Helper()
	snap, e := s.Snapshot(context.Background(), p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	return snap.Brief, briefDocument(fromAPI(snap.Brief))
}
func saveBriefTest(t *testing.T, s *Store, p Principal, pr domain.Project, d domain.BriefDocument) domain.Result {
	t.Helper()
	b, _ := currentBrief(t, s, p, pr)
	result, e := s.Execute(context.Background(), p, envelope(p, pr, "brief.updateDocument", domain.Row{"id": b["id"], "document": asRow(d), "source": "验收修订"}, nil, map[string]int64{domain.String(b, "id"): int64(domain.Number(b, "revision"))}))
	if e != nil {
		t.Fatal(e)
	}
	return result
}
func TestStructuredBriefRevisionPartialDecisionAndCAS(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	b, d := currentBrief(t, s, p, pr)
	d.Goal = "30秒横版新品短片"
	d.OriginalStatement = "客户原话"
	d.DurationSeconds = 30
	d.AspectRatio = "16:9"
	saveBriefTest(t, s, p, pr, d)
	stale := envelope(p, pr, "brief.updateDocument", domain.Row{"id": b["id"], "document": asRow(d), "source": "旧页面"}, nil, map[string]int64{domain.String(b, "id"): 1})
	if _, e := s.Execute(ctx, p, stale); errorCode(e) != "revision_conflict" {
		t.Fatalf("stale accepted: %v", e)
	}
	b, d = currentBrief(t, s, p, pr)
	d.DurationSeconds = 15
	d.AspectRatio = "9:16"
	id := domain.ID()
	_, e := s.Execute(ctx, p, envelope(p, pr, "brief.change.propose", domain.Row{"id": id, "briefId": b["id"], "document": asRow(d), "source": "客户需求改为15秒竖版"}, nil, map[string]int64{domain.String(b, "id"): int64(domain.Number(b, "revision"))}))
	if e != nil {
		t.Fatal(e)
	}
	_, unchanged := currentBrief(t, s, p, pr)
	if unchanged.DurationSeconds != 30 {
		t.Fatal("proposal changed active brief")
	}
	_, e = s.Execute(ctx, p, envelope(p, pr, "brief.change.decide", domain.Row{"id": id, "decisions": domain.Row{"durationSeconds": "accepted", "aspectRatio": "rejected"}}, nil, map[string]int64{id: 1, domain.String(b, "id"): int64(domain.Number(b, "revision"))}))
	if e != nil {
		t.Fatal(e)
	}
	_, now := currentBrief(t, s, p, pr)
	if now.DurationSeconds != 15 || now.AspectRatio != "16:9" || now.OriginalStatement != "客户原话" {
		t.Fatalf("partial decision corrupt: %+v", now)
	}
	context, e := s.BriefContext(ctx, p, pr.ID, pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if len(context["revisions"].([]domain.Row)) != 3 {
		t.Fatalf("immutable history missing: %#v", context["revisions"])
	}
	foreign := p
	foreign.WorkspaceID = domain.ID()
	if _, e = s.BriefContext(ctx, foreign, pr.ID, pr.BranchID); errorCode(e) != "not_found" {
		t.Fatal("cross workspace read")
	}
}
func TestBriefInputsScopedQuestionsFactsAndRevocation(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	a := createEntity(t, s, p, pr)
	b := createEntity(t, s, p, pr)
	_, d := currentBrief(t, s, p, pr)
	d.Goal = "确认商品资料后制作"
	source := domain.BriefSource{Kind: "user", Label: "负责人明确要求"}
	d.Facts = []domain.BriefFact{{ID: domain.ID(), Field: "主题", Value: "森林", Kind: "setting", Status: "confirmed", Source: source, ConfirmedBy: domain.ID()}, {ID: domain.ID(), Field: "销售渠道", Value: "只在森林销售", Kind: "interpretation", Status: "rejected", Source: source}}
	d.Questions = []domain.OpenQuestion{{ID: domain.ID(), Question: "批准价格？", Severity: "blocking", Status: "open", EntityIDs: []string{a}}}
	saveBriefTest(t, s, p, pr, d)
	va, e := s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, []string{a})
	if e != nil || va.Ready {
		t.Fatalf("blocking lost: %v %+v", e, va)
	}
	vb, e := s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, []string{b})
	if e != nil || !vb.Ready {
		t.Fatalf("unrelated work blocked: %v", e)
	}
	if strings.Contains(vb.Text, "只在森林销售") {
		t.Fatal("rejected claim entered prompt")
	}
	if vb.Document.Facts[0].ConfirmedBy != p.UserID {
		t.Fatal("confirmedBy spoof")
	}
	_, d = currentBrief(t, s, p, pr)
	d.Facts = append(d.Facts, domain.BriefFact{ID: domain.ID(), Field: "主题", Value: "城市", Kind: "setting", Status: "confirmed", Source: source})
	saveBriefTest(t, s, p, pr, d)
	v, e := s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, []string{b})
	if e != nil || v.Ready {
		t.Fatal("contradictory confirmed facts not blocked")
	}
	_, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, nil); errorCode(e) != "not_found" {
		t.Fatal("disabled member retained inputs")
	}
}
func TestReferenceBindingStableIdentitySnapshotDeletionAndScope(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	source := createEntity(t, s, p, pr)
	target := createEntity(t, s, p, pr)
	id := domain.ID()
	spec := domain.ReferenceSpec{SourceEntityID: source, TargetEntityID: target, Name: "批准原文", Role: "text", VersionPolicy: "fixed", SourceRevision: 1, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "text", Start: 0, End: 2, Quote: "原文"}}
	cmd := envelope(p, pr, "reference.bind", domain.Row{"id": id, "spec": asRow(spec)}, []string{source, target}, map[string]int64{source: 1})
	if _, e := s.Execute(ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	before, e := s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, []string{target})
	if e != nil || !before.Ready {
		t.Fatalf("resolve %v %+v", e, before)
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "entity.update", domain.Row{"id": source, "title": "已重命名", "content": "新文"}, []string{source}, map[string]int64{source: 1})); e != nil {
		t.Fatal(e)
	}
	after, e := s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, []string{target})
	if e != nil || !after.Ready || !strings.Contains(after.Text, "原文") {
		t.Fatalf("fixed source was redirected %v %+v", e, after)
	}
	if !strings.Contains(before.Text, "原文") {
		t.Fatal("snapshot mutated")
	}
	// A referenced note can be deleted after removing its board projection; the binding remains as missing evidence.
	snap, _ := s.Snapshot(ctx, p, pr.ID)
	for _, item := range snap.BoardItems {
		if domain.String(item, "entityId") == source {
			_, e = s.Execute(ctx, p, envelope(p, pr, "board.item.delete", domain.Row{"id": item["id"]}, []string{source}, map[string]int64{domain.String(item, "id"): int64(domain.Number(item, "revision"))}))
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "entity.delete", domain.Row{"id": source}, []string{source}, map[string]int64{source: 2})); e != nil {
		t.Fatal(e)
	}
	missing, e := s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, []string{target})
	if e != nil || missing.Ready {
		t.Fatalf("deleted reference silently reused: %v", e)
	}
	if _, e = s.Execute(ctx, p, envelope(p, pr, "reference.delete", domain.Row{"id": id}, []string{target}, map[string]int64{id: 1})); e != nil {
		t.Fatal(e)
	}
	cleared, e := s.ResolveBriefInputs(ctx, p, pr.ID, pr.BranchID, []string{target})
	if e != nil || !cleared.Ready {
		t.Fatalf("explicit unbind did not clear: %v", e)
	}
}

func TestBriefExactFieldProtectionAndExplicitChange(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	id := createEntity(t, s, p, pr)
	_, d := currentBrief(t, s, p, pr)
	d.Constraints = append(d.Constraints, domain.GoalConstraint{ID: domain.ID(), Field: "content", Value: "原文", Level: "hard", Status: "active", EntityIDs: []string{id}, Source: domain.BriefSource{Kind: "user", Label: "锁定原文"}})
	saveBriefTest(t, s, p, pr, d)
	if _, e := s.Execute(ctx, p, envelope(p, pr, "entity.update", domain.Row{"id": id, "content": "非法改文"}, []string{id}, map[string]int64{id: 1})); errorCode(e) != "constraint_violation" {
		t.Fatalf("hard field protection bypassed: %v", e)
	}
	if _, e := s.Execute(ctx, p, envelope(p, pr, "entity.update", domain.Row{"id": id, "title": "无关改名"}, []string{id}, map[string]int64{id: 1})); e != nil {
		t.Fatal(e)
	}
	_, d = currentBrief(t, s, p, pr)
	d.Constraints[0].Status = "retired"
	saveBriefTest(t, s, p, pr, d)
	if _, e := s.Execute(ctx, p, envelope(p, pr, "entity.update", domain.Row{"id": id, "content": "明确解除后修改"}, []string{id}, map[string]int64{id: 2})); e != nil {
		t.Fatal(e)
	}
}

func TestReferenceBindingBranchCloneRetainsIdentityAndHistory(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	source := createEntity(t, s, p, pr)
	target := createEntity(t, s, p, pr)
	id := domain.ID()
	spec := domain.ReferenceSpec{SourceEntityID: source, TargetEntityID: target, Name: "分支文字依据", Role: "text", VersionPolicy: "fixed", SourceRevision: 1, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}}
	if _, e := s.Execute(ctx, p, envelope(p, pr, "reference.bind", domain.Row{"id": id, "spec": asRow(spec)}, []string{source, target}, map[string]int64{source: 1})); e != nil {
		t.Fatal(e)
	}
	branch := domain.ID()
	snap, _ := s.Snapshot(ctx, p, pr.ID)
	cmd := envelope(p, pr, "branch.create", domain.Row{"id": branch, "name": "参考分支"}, []string{source, target}, map[string]int64{pr.BranchID: snap.Project.BranchHeadRevision})
	if _, e := s.Execute(ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	v, e := s.BriefContext(ctx, p, pr.ID, branch)
	if e != nil {
		t.Fatal(e)
	}
	bindings := v["bindings"].([]domain.Row)
	if len(bindings) != 1 {
		t.Fatalf("binding not cloned: %#v", bindings)
	}
	var copySpec domain.ReferenceSpec
	strictValue(bindings[0]["spec"], &copySpec)
	if copySpec.SourceEntityID == source || copySpec.TargetEntityID == target {
		t.Fatal("cloned binding leaked original branch ids")
	}
	input := v["input"].(domain.BriefInputSnapshot)
	if !input.Ready || len(input.References) != 1 {
		t.Fatalf("clone input not resolvable: %+v", input)
	}
	for _, rev := range v["revisions"].([]domain.Row) {
		if domain.String(rev, "branchId") != branch {
			t.Fatal("brief revision put in source branch")
		}
	}
}

func TestStructuredBriefArchiveKeepsReferencesWithoutFalseConfirmation(t *testing.T) {
	s, p, pr := fixture(t)
	ctx := context.Background()
	source := createEntity(t, s, p, pr)
	target := createEntity(t, s, p, pr)
	id := domain.ID()
	spec := domain.ReferenceSpec{SourceEntityID: source, TargetEntityID: target, Name: "文本证据", Role: "text", VersionPolicy: "fixed", SourceRevision: 1, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}}
	if _, e := s.Execute(ctx, p, envelope(p, pr, "reference.bind", domain.Row{"id": id, "spec": asRow(spec)}, []string{source, target}, map[string]int64{source: 1})); e != nil {
		t.Fatal(e)
	}
	_, d := currentBrief(t, s, p, pr)
	d.Facts = []domain.BriefFact{{ID: domain.ID(), Field: "资料结论", Value: "原文", Kind: "research", Status: "confirmed", SubjectEntityID: target, Source: domain.BriefSource{Kind: "binding", BindingID: id, Label: "固定原文证据"}}}
	d.Questions = []domain.OpenQuestion{{ID: domain.ID(), Question: "核实来源", Severity: "quality", Status: "answered", Answer: "已核实", AssigneeID: p.UserID, EntityIDs: []string{target}}}
	saveBriefTest(t, s, p, pr, d)
	snapshot, e := s.Snapshot(ctx, p, pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	out, e := s.ImportProject(ctx, p, domain.ID(), Hash("brief-archive-test"), "导入简报", snapshot, map[string]domain.Row{}, nil)
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.BriefContext(ctx, p, out.Project.ID, out.Project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	imported := v["document"].(domain.BriefDocument)
	if imported.Facts[0].Status != "assumed" || imported.Facts[0].ConfirmedBy != "" || imported.Questions[0].AssigneeID != "" {
		t.Fatal("import retained foreign confirmation or member assignment")
	}
	bindings := v["bindings"].([]domain.Row)
	var importedSpec domain.ReferenceSpec
	strictValue(bindings[0]["spec"], &importedSpec)
	if importedSpec.Status != "proposed" || importedSpec.SourceEntityID == source || importedSpec.TargetEntityID == target || imported.Facts[0].Source.BindingID == id {
		t.Fatalf("import missing semantic identity mapping: %+v %+v", imported, importedSpec)
	}
	if len(v["revisions"].([]domain.Row)) == 0 {
		t.Fatal("import brief history missing")
	}
}
